//go:build windows

package capture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log"
	"runtime"
	"sort"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"collectibles-manager/internal/logging"
)

// Built-in overlay capture. One frozen, dimmed window is created per monitor
// so monitors with different DPI scales keep a 1:1 pixel mapping.

const (
	wmPaint        = 0x000F
	wmEraseBkgnd   = 0x0014
	wmSetCursor    = 0x0020
	wmKeyDown      = 0x0100
	wmTimer        = 0x0113
	wmMouseMove    = 0x0200
	wmLButtonDown  = 0x0201
	wmLButtonUp    = 0x0202
	wmRButtonDown  = 0x0204
	wmOverlayQuit  = 0x8000 + 1
	swShow         = 5
	swHide         = 0
	idcCross       = 32515
	nullBrush      = 5
	defaultGuiFont = 17
	transparent    = 1
	srcCopy        = 0x00CC0020
	captureBLT     = 0x40000000
	pmRemove       = 0x0001
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winPoint struct {
	X, Y int32
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

type paintStruct struct {
	HDC         uintptr
	FErase      int32
	RcPaint     winRect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type msgStruct struct {
	Hwnd     uintptr
	Message  uint32
	_        uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       winPoint
	LPrivate uint32
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

var (
	gdi32 = syscall.NewLazyDLL("gdi32.dll")

	procSetDIBitsToDevice      = gdi32.NewProc("SetDIBitsToDevice")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procCreateDIBSection       = gdi32.NewProc("CreateDIBSection")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procCreatePen              = gdi32.NewProc("CreatePen")
	procRectangle              = gdi32.NewProc("Rectangle")
	procSetBkMode              = gdi32.NewProc("SetBkMode")
	procSetTextColor           = gdi32.NewProc("SetTextColor")
	procTextOutW               = gdi32.NewProc("TextOutW")
	procCreateFontW            = gdi32.NewProc("CreateFontW")
	procGetStockObject         = gdi32.NewProc("GetStockObject")
	procSaveDC                 = gdi32.NewProc("SaveDC")
	procRestoreDC              = gdi32.NewProc("RestoreDC")
	procIntersectClipRect      = gdi32.NewProc("IntersectClipRect")
	procGetDC                  = user32.NewProc("GetDC")
	procReleaseDC              = user32.NewProc("ReleaseDC")
	procEnumDisplayMonitors    = user32.NewProc("EnumDisplayMonitors")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procShowWindow             = user32.NewProc("ShowWindow")
	procUpdateWindow           = user32.NewProc("UpdateWindow")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procSetFocus               = user32.NewProc("SetFocus")
	procSetCapture             = user32.NewProc("SetCapture")
	procReleaseCapture         = user32.NewProc("ReleaseCapture")
	procInvalidateRect         = user32.NewProc("InvalidateRect")
	procBeginPaint             = user32.NewProc("BeginPaint")
	procEndPaint               = user32.NewProc("EndPaint")
	procLoadCursorW            = user32.NewProc("LoadCursorW")
	procSetCursor              = user32.NewProc("SetCursor")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procPeekMessageW           = user32.NewProc("PeekMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procSetTimer               = user32.NewProc("SetTimer")
	procSetThreadDpiAwareness  = user32.NewProc("SetThreadDpiAwarenessContext")
	procGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
)

type monitorOverlay struct {
	rect    winRect
	hwnd    uintptr
	width   int
	height  int
	source  []byte // original BGRA, top-down
	dimmed  []byte // darkened BGRA, top-down
	bmi     bitmapInfo
	backDC  uintptr
	backBmp uintptr
	backOld uintptr
}

type overlaySession struct {
	monitors  []*monitorOverlay
	active    int
	dragging  bool
	start     winPoint
	end       winPoint
	selected  int
	selection winRect
	finished  bool
	cleaning  bool
	reason    string
	err       error
	font      uintptr
}

var (
	overlayMu         sync.Mutex
	overlayCurrent    *overlaySession
	overlayClassOnce  sync.Once
	overlayClassAtom  uintptr
	overlayClassName  *uint16
	overlayWndProcPtr uintptr
	crossCursor       uintptr
	monitorRects      []winRect
)

var monitorEnumProc = syscall.NewCallback(func(_ uintptr, _ uintptr, lprc uintptr, _ uintptr) uintptr {
	if lprc != 0 {
		monitorRects = append(monitorRects, *(*winRect)(unsafe.Pointer(lprc)))
	}
	return 1
})

var errOverlayCancelled = errors.New("截图已取消；可重试或按 Ctrl+V 粘贴")

// drainThreadMessages removes messages left on the locked OS thread by a
// previous overlay. Destroying overlay windows used to post WM_QUIT after the
// loop had already exited; a later screenshot on the same thread then ended
// immediately. Draining here also cleans up any stale state from older builds.
func drainThreadMessages() {
	var msg msgStruct
	for {
		r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmRemove)
		if r == 0 {
			return
		}
	}
}

// CustomSnip shows a frozen, per-monitor selection overlay and returns the
// selected region as PNG.
func CustomSnip(ctx context.Context) ([]byte, error) {
	overlayMu.Lock()
	defer overlayMu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	drainThreadMessages()

	if procSetThreadDpiAwareness.Find() == nil {
		procSetThreadDpiAwareness.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
	}

	start := time.Now()
	monitors, err := captureMonitors()
	if err != nil {
		return nil, err
	}
	if len(monitors) == 0 {
		return nil, errors.New("没有找到可截图的显示器")
	}
	captureEnd := time.Now()

	session := &overlaySession{monitors: monitors, active: -1, selected: -1}
	overlayCurrent = session
	defer func() { overlayCurrent = nil }()
	if err := createOverlayWindows(session); err != nil {
		return nil, err
	}
	overlayAt := time.Now()

	clearKeyState(vkEscape)
	clearKeyState(vkRButton)
	first := session.monitors[0].hwnd
	procSetForegroundWindow.Call(first)
	procSetFocus.Call(first)
	procSetTimer.Call(first, 1, 50, 0)

	hwnds := make([]uintptr, 0, len(session.monitors))
	for _, m := range session.monitors {
		hwnds = append(hwnds, m.hwnd)
	}
	stop := context.AfterFunc(ctx, func() {
		for _, hwnd := range hwnds {
			procPostMessageW.Call(hwnd, wmOverlayQuit, 0, 0)
		}
	})
	defer stop()

	var msg msgStruct
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	selectionAt := time.Now()
	var encodeDur time.Duration
	summary := func(status string) {
		if !logging.Verbose() {
			return
		}
		log.Printf(
			"screenshot custom: capture=%s overlay=%s select=%s encode=%s total=%s status=%s reason=%s",
			captureEnd.Sub(start).Round(time.Millisecond), overlayAt.Sub(captureEnd).Round(time.Millisecond),
			selectionAt.Sub(overlayAt).Round(time.Millisecond), encodeDur.Round(time.Millisecond),
			time.Since(start).Round(time.Millisecond), status, session.reason,
		)
	}

	// Stop the window procedure from posting another WM_QUIT while we tear
	// down the overlays; the message loop has already ended.
	if !session.finished {
		session.finished = true
		session.reason = "message-loop-exit"
		session.err = errOverlayCancelled
	}
	session.cleaning = true
	for _, m := range session.monitors {
		destroyMonitor(m)
	}
	if session.font != 0 {
		procDeleteObject.Call(session.font)
	}
	drainThreadMessages()
	if session.err != nil {
		summary("cancelled")
		logUnexpectedCancel(session.reason, time.Since(start))
		return nil, session.err
	}
	if session.selected < 0 {
		session.reason = "no-selection"
		summary("cancelled")
		logUnexpectedCancel(session.reason, time.Since(start))
		return nil, errOverlayCancelled
	}
	encodeStart := time.Now()
	data, err := cropSelection(session)
	encodeDur = time.Since(encodeStart)
	if err != nil {
		summary("error")
		return nil, err
	}
	summary("ok")
	return data, nil
}

func logUnexpectedCancel(reason string, elapsed time.Duration) {
	if reason == "escape" || reason == "right-click" {
		return
	}
	log.Printf("screenshot custom failed: reason=%s elapsed=%s", reason, elapsed.Round(time.Millisecond))
}

func (s *overlaySession) indexOf(hwnd uintptr) int {
	for i, m := range s.monitors {
		if m.hwnd == hwnd {
			return i
		}
	}
	return -1
}

func (s *overlaySession) cancel(reason string) {
	if s.finished {
		return
	}
	s.finished = true
	s.reason = reason
	s.err = errOverlayCancelled
	s.hideAll()
	procPostQuitMessage.Call(0)
}

func (s *overlaySession) complete(index int, rect winRect) {
	if s.finished {
		return
	}
	s.finished = true
	s.reason = "complete"
	s.selected = index
	s.selection = rect
	s.hideAll()
	procPostQuitMessage.Call(0)
}

func (s *overlaySession) hideAll() {
	for _, m := range s.monitors {
		procShowWindow.Call(m.hwnd, swHide)
	}
}

func (s *overlaySession) paint(hwnd uintptr) {
	index := s.indexOf(hwnd)
	if index < 0 {
		return
	}
	m := s.monitors[index]
	var ps paintStruct
	procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	hdc := ps.HDC
	target := hdc
	if m.backDC != 0 {
		target = m.backDC
	}

	procSetDIBitsToDevice.Call(
		target, 0, 0, uintptr(uint32(m.width)), uintptr(uint32(m.height)),
		0, 0, 0, uintptr(uint32(m.height)),
		uintptr(unsafe.Pointer(&m.dimmed[0])), uintptr(unsafe.Pointer(&m.bmi)), 0,
	)

	if s.dragging && s.active == index {
		r := normalizeRect(s.start, s.end, m.width, m.height)
		if r.Right > r.Left && r.Bottom > r.Top {
			saved, _, _ := procSaveDC.Call(target)
			procIntersectClipRect.Call(target, uintptr(uint32(r.Left)), uintptr(uint32(r.Top)), uintptr(uint32(r.Right)), uintptr(uint32(r.Bottom)))
			procSetDIBitsToDevice.Call(
				target, 0, 0, uintptr(uint32(m.width)), uintptr(uint32(m.height)),
				0, 0, 0, uintptr(uint32(m.height)),
				uintptr(unsafe.Pointer(&m.source[0])), uintptr(unsafe.Pointer(&m.bmi)), 0,
			)
			procRestoreDC.Call(target, saved)

			pen, _, _ := procCreatePen.Call(0, 2, uintptr(colorRef(201, 146, 47)))
			oldPen, _, _ := procSelectObject.Call(target, pen)
			brush, _, _ := procGetStockObject.Call(nullBrush)
			oldBrush, _, _ := procSelectObject.Call(target, brush)
			procRectangle.Call(target, uintptr(uint32(r.Left)), uintptr(uint32(r.Top)), uintptr(uint32(r.Right)), uintptr(uint32(r.Bottom)))
			procSelectObject.Call(target, oldBrush)
			procSelectObject.Call(target, oldPen)
			procDeleteObject.Call(pen)

			label := fmt.Sprintf("%d × %d", r.Right-r.Left, r.Bottom-r.Top)
			ly := r.Top - 24
			if ly < 4 {
				ly = r.Top + 6
			}
			s.drawText(target, label, r.Left+8, ly)
		}
	}
	s.drawText(target, "拖选区域 · Esc / 右键取消", 16, 16)

	if target != hdc {
		procBitBlt.Call(
			hdc, 0, 0, uintptr(uint32(m.width)), uintptr(uint32(m.height)),
			target, 0, 0, srcCopy,
		)
	}
}

func (s *overlaySession) drawText(hdc uintptr, text string, x, y int32) {
	if text == "" {
		return
	}
	font := s.font
	if font == 0 {
		font, _, _ = procGetStockObject.Call(defaultGuiFont)
	}
	if font != 0 {
		old, _, _ := procSelectObject.Call(hdc, font)
		if old != 0 {
			defer procSelectObject.Call(hdc, old)
		}
	}
	procSetBkMode.Call(hdc, transparent)
	ptr, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	defer runtime.KeepAlive(ptr)
	n := len(utf16.Encode([]rune(text)))
	procSetTextColor.Call(hdc, 0)
	procTextOutW.Call(hdc, uintptr(uint32(x+1)), uintptr(uint32(y+1)), uintptr(unsafe.Pointer(ptr)), uintptr(n))
	procSetTextColor.Call(hdc, uintptr(colorRef(255, 255, 255)))
	procTextOutW.Call(hdc, uintptr(uint32(x)), uintptr(uint32(y)), uintptr(unsafe.Pointer(ptr)), uintptr(n))
}

func colorRef(r, g, b int) uint32 {
	return uint32(r) | uint32(g)<<8 | uint32(b)<<16
}

func normalizeRect(a, b winPoint, width, height int) winRect {
	left, right := a.X, b.X
	if left > right {
		left, right = right, left
	}
	top, bottom := a.Y, b.Y
	if top > bottom {
		top, bottom = bottom, top
	}
	if left < 0 {
		left = 0
	}
	if top < 0 {
		top = 0
	}
	if right > int32(width) {
		right = int32(width)
	}
	if bottom > int32(height) {
		bottom = int32(height)
	}
	return winRect{Left: left, Top: top, Right: right, Bottom: bottom}
}

func pointFromLParam(lparam uintptr) winPoint {
	return winPoint{
		X: int32(int16(lparam & 0xFFFF)),
		Y: int32(int16((lparam >> 16) & 0xFFFF)),
	}
}

func captureMonitors() ([]*monitorOverlay, error) {
	monitorRects = nil
	if ok, _, _ := procEnumDisplayMonitors.Call(0, 0, monitorEnumProc, 0); ok == 0 {
		return nil, errors.New("枚举显示器失败")
	}
	rects := append([]winRect(nil), monitorRects...)
	sort.Slice(rects, func(i, j int) bool {
		if rects[i].Top != rects[j].Top {
			return rects[i].Top < rects[j].Top
		}
		return rects[i].Left < rects[j].Left
	})

	type captureResult struct {
		rect   winRect
		width  int
		height int
		source []byte
		dimmed []byte
		bmi    bitmapInfo
		err    error
	}
	results := make([]captureResult, len(rects))
	var wg sync.WaitGroup
	for i, r := range rects {
		width := int(r.Right - r.Left)
		height := int(r.Bottom - r.Top)
		if width <= 0 || height <= 0 {
			results[i].err = errors.New("显示器尺寸无效")
			continue
		}
		wg.Add(1)
		go func(i int, r winRect, width, height int) {
			defer wg.Done()
			source, bmi, err := captureMonitor(r, width, height)
			if err != nil {
				results[i] = captureResult{err: err}
				return
			}
			results[i] = captureResult{
				rect: r, width: width, height: height,
				source: source, dimmed: dimBuffer(source), bmi: bmi,
			}
		}(i, r, width, height)
	}
	wg.Wait()

	monitors := make([]*monitorOverlay, 0, len(results))
	var lastErr error
	for _, res := range results {
		if res.err != nil {
			lastErr = res.err
			continue
		}
		monitors = append(monitors, &monitorOverlay{
			rect: res.rect, width: res.width, height: res.height,
			source: res.source, dimmed: res.dimmed, bmi: res.bmi,
		})
	}
	if len(monitors) == 0 {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, errors.New("没有找到可截图的显示器")
	}
	return monitors, nil
}

func captureMonitor(r winRect, width, height int) ([]byte, bitmapInfo, error) {
	bmi := topDownBMI(width, height)
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, bmi, errors.New("无法获取屏幕")
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return nil, bmi, errors.New("创建绘图上下文失败")
	}
	defer procDeleteDC.Call(memDC)

	var bits unsafe.Pointer
	bitmap, _, _ := procCreateDIBSection.Call(
		screenDC, uintptr(unsafe.Pointer(&bmi)), 0,
		uintptr(unsafe.Pointer(&bits)), 0, 0,
	)
	if bitmap == 0 || bits == nil {
		return nil, bmi, errors.New("创建位图失败")
	}
	defer procDeleteObject.Call(bitmap)

	old, _, _ := procSelectObject.Call(memDC, bitmap)
	defer procSelectObject.Call(memDC, old)

	ok, _, _ := procBitBlt.Call(
		memDC, 0, 0, uintptr(uint32(width)), uintptr(uint32(height)),
		screenDC, uintptr(uint32(r.Left)), uintptr(uint32(r.Top)),
		srcCopy|captureBLT,
	)
	if ok == 0 {
		return nil, bmi, errors.New("截取屏幕失败")
	}

	size := width * height * 4
	source := make([]byte, size)
	copy(source, unsafe.Slice((*byte)(bits), size))
	return source, bmi, nil
}

func topDownBMI(width, height int) bitmapInfo {
	var bmi bitmapInfo
	bmi.Header.Size = uint32(unsafe.Sizeof(bmi.Header))
	bmi.Header.Width = int32(width)
	bmi.Header.Height = -int32(height)
	bmi.Header.Planes = 1
	bmi.Header.BitCount = 32
	bmi.Header.Compression = 0
	bmi.Header.SizeImage = uint32(width * height * 4)
	return bmi
}

var dimLUT = func() [256]byte {
	var lut [256]byte
	for i := range lut {
		lut[i] = byte(i * 55 / 100)
	}
	return lut
}()

func dimBuffer(source []byte) []byte {
	out := make([]byte, len(source))
	for i := 0; i < len(source); i += 4 {
		out[i] = dimLUT[source[i]]
		out[i+1] = dimLUT[source[i+1]]
		out[i+2] = dimLUT[source[i+2]]
		out[i+3] = 255
	}
	return out
}

func createOverlayWindows(session *overlaySession) error {
	overlayClassOnce.Do(registerOverlayClass)
	if overlayClassAtom == 0 {
		return errors.New("注册截图窗口失败")
	}
	instance, _, _ := procGetModuleHandleW.Call(0)
	for _, m := range session.monitors {
		hwnd, _, _ := procCreateWindowExW.Call(
			0x00000008|0x00000080, // WS_EX_TOPMOST | WS_EX_TOOLWINDOW
			uintptr(unsafe.Pointer(overlayClassName)),
			0, 0x80000000, // WS_POPUP
			uintptr(uint32(m.rect.Left)), uintptr(uint32(m.rect.Top)),
			uintptr(uint32(m.width)), uintptr(uint32(m.height)),
			0, 0, instance, 0,
		)
		if hwnd == 0 {
			session.cleaning = true
			for _, created := range session.monitors {
				if created.hwnd != 0 {
					destroyMonitor(created)
				}
			}
			return errors.New("创建截图选择层失败")
		}
		m.hwnd = hwnd
		createBackBuffer(m)
		procShowWindow.Call(hwnd, swShow)
		procUpdateWindow.Call(hwnd)
	}
	face, _ := syscall.UTF16PtrFromString("Microsoft YaHei")
	session.font, _, _ = procCreateFontW.Call(
		16, 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(face)),
	)
	for _, m := range session.monitors {
		procInvalidateRect.Call(m.hwnd, 0, 0)
		procUpdateWindow.Call(m.hwnd)
	}
	return nil
}

func createBackBuffer(m *monitorOverlay) {
	hdc, _, _ := procGetDC.Call(m.hwnd)
	if hdc == 0 {
		return
	}
	defer procReleaseDC.Call(m.hwnd, hdc)
	dc, _, _ := procCreateCompatibleDC.Call(hdc)
	if dc == 0 {
		return
	}
	bmp, _, _ := procCreateCompatibleBitmap.Call(hdc, uintptr(uint32(m.width)), uintptr(uint32(m.height)))
	if bmp == 0 {
		procDeleteDC.Call(dc)
		return
	}
	old, _, _ := procSelectObject.Call(dc, bmp)
	m.backDC, m.backBmp, m.backOld = dc, bmp, old
}

func destroyMonitor(m *monitorOverlay) {
	if m.backDC != 0 {
		if m.backOld != 0 {
			procSelectObject.Call(m.backDC, m.backOld)
		}
		if m.backBmp != 0 {
			procDeleteObject.Call(m.backBmp)
		}
		procDeleteDC.Call(m.backDC)
		m.backDC, m.backBmp, m.backOld = 0, 0, 0
	}
	if m.hwnd != 0 {
		procDestroyWindow.Call(m.hwnd)
		m.hwnd = 0
	}
}

func registerOverlayClass() {
	instance, _, _ := procGetModuleHandleW.Call(0)
	crossCursor, _, _ = procLoadCursorW.Call(0, idcCross)
	name, err := syscall.UTF16PtrFromString("CollectiblesOverlayWindow")
	if err != nil {
		return
	}
	overlayClassName = name
	overlayWndProcPtr = syscall.NewCallback(overlayWndProc)
	wc := wndClassEx{
		WndProc:   overlayWndProcPtr,
		Instance:  instance,
		Cursor:    crossCursor,
		ClassName: name,
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	overlayClassAtom = atom
}

func overlayWndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	s := overlayCurrent
	if s == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, msg, wparam, lparam)
		return r
	}
	switch uint32(msg) {
	case wmPaint:
		s.paint(hwnd)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmSetCursor:
		procSetCursor.Call(crossCursor)
		return 1
	case wmLButtonDown:
		index := s.indexOf(hwnd)
		if index >= 0 {
			s.active = index
			s.dragging = true
			s.start = pointFromLParam(lparam)
			s.end = s.start
			procSetCapture.Call(hwnd)
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmMouseMove:
		if !s.dragging {
			return 0
		}
		index := s.indexOf(hwnd)
		if index != s.active {
			return 0
		}
		s.end = pointFromLParam(lparam)
		procInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case wmLButtonUp:
		if !s.dragging {
			return 0
		}
		index := s.indexOf(hwnd)
		if index != s.active {
			return 0
		}
		s.end = pointFromLParam(lparam)
		s.dragging = false
		procReleaseCapture.Call()
		m := s.monitors[index]
		r := normalizeRect(s.start, s.end, m.width, m.height)
		if r.Right-r.Left < 3 || r.Bottom-r.Top < 3 {
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
		s.complete(index, r)
		return 0
	case wmRButtonDown:
		s.cancel("right-click")
		return 0
	case wmClose:
		s.cancel("window-close")
		return 0
	case wmOverlayQuit:
		s.cancel("context-or-timeout")
		return 0
	case wmKeyDown:
		if uint32(wparam) == vkEscape {
			s.cancel("escape")
		}
		return 0
	case wmTimer:
		if uint32(wparam) == 1 {
			if reason := cancelKeyReason(); reason != "" {
				s.cancel(reason)
			}
		}
		return 0
	case 0x0002: // WM_DESTROY
		// Do not post WM_QUIT here. Normal cleanup destroys the windows after
		// the message loop has already ended; a leftover WM_QUIT would make
		// the next screenshot on the same OS thread exit immediately.
		if !s.cleaning && !s.finished {
			s.cancel("window-destroyed")
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

func cropSelection(s *overlaySession) ([]byte, error) {
	m := s.monitors[s.selected]
	r := s.selection
	left, top := int(r.Left), int(r.Top)
	width, height := int(r.Right-r.Left), int(r.Bottom-r.Top)
	if left < 0 || top < 0 || width <= 0 || height <= 0 || left+width > m.width || top+height > m.height {
		return nil, errOverlayCancelled
	}

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		src := ((top+y)*m.width + left) * 4
		dst := y * img.Stride
		for x := 0; x < width; x++ {
			img.Pix[dst+x*4] = m.source[src+x*4+2]
			img.Pix[dst+x*4+1] = m.source[src+x*4+1]
			img.Pix[dst+x*4+2] = m.source[src+x*4]
			img.Pix[dst+x*4+3] = 255
		}
	}

	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
