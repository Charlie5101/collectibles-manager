//go:build windows

package capture

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.design/x/clipboard"

	"collectibles-manager/internal/logging"
)

const (
	wmClose = 0x0010

	processQueryLimitedInformation = 0x1000

	vkLWin         = 0x5B
	vkShift        = 0x10
	vkS            = 0x53
	vkEscape       = 0x1B
	vkRButton      = 0x02
	keyeventfKeyup = 0x0002
)

var (
	initOnce sync.Once
	initErr  error
)

var (
	user32                         = syscall.NewLazyDLL("user32.dll")
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procKeybdEvent                 = user32.NewProc("keybd_event")
	procGetAsyncKeyState           = user32.NewProc("GetAsyncKeyState")
	procEnumWindows                = user32.NewProc("EnumWindows")
	procGetWindowThreadProcess     = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowTextW             = user32.NewProc("GetWindowTextW")
	procIsWindowVisible            = user32.NewProc("IsWindowVisible")
	procPostMessageW               = user32.NewProc("PostMessageW")
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procOpenProcess                = kernel32.NewProc("OpenProcess")
	procQueryFullProcessName       = kernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle                = kernel32.NewProc("CloseHandle")
	procGetCurrentProcessId        = kernel32.NewProc("GetCurrentProcessId")
)

// SystemSnip opens the Windows snipping overlay, polls for a new clipboard
// image and returns it as PNG bytes. New snipping-tool windows are closed so
// the user does not have to dismiss them.
func SystemSnip(ctx context.Context) ([]byte, error) {
	initOnce.Do(func() { initErr = clipboard.Init() })
	if initErr != nil {
		return nil, fmt.Errorf("剪贴板初始化失败：%w", initErr)
	}

	start := time.Now()
	lastSeq := clipboardSequence()

	// Snapshot existing snipping windows concurrently. Waiting for it must not
	// delay the hotkey, otherwise the overlay takes noticeably longer to open.
	beforeCh := make(chan map[uintptr]bool, 1)
	go func() { beforeCh <- snippingWindows() }()

	// Clear the "pressed since last call" flag so a key pressed before the
	// capture cannot cancel it immediately.
	clearKeyState(vkEscape)
	clearKeyState(vkRButton)

	if err := pressSnippingShortcut(); err != nil {
		return nil, err
	}
	hotkeyAt := time.Since(start)

	before := <-beforeCh

	var appearAt, imageAt, closeDur time.Duration
	summary := func(status string) {
		if !logging.Verbose() {
			return
		}
		appear := time.Duration(0)
		if appearAt > 0 {
			appear = appearAt - hotkeyAt
		}
		base := hotkeyAt
		if appearAt > 0 {
			base = appearAt
		}
		image := time.Duration(0)
		if imageAt > 0 {
			image = imageAt - base
		}
		log.Printf(
			"screenshot system: hotkey=%s appear=%s image=%s close=%s total=%s status=%s",
			hotkeyAt.Round(time.Millisecond), appear.Round(time.Millisecond), image.Round(time.Millisecond),
			closeDur.Round(time.Millisecond), time.Since(start).Round(time.Millisecond), status,
		)
	}
	finish := func(data []byte) ([]byte, error) {
		imageAt = time.Since(start)
		closeStart := time.Now()
		closeNewSnippingWindows(before)
		closeDur = time.Since(closeStart)
		summary("ok")
		return data, nil
	}

	keyTicker := time.NewTicker(50 * time.Millisecond)
	defer keyTicker.Stop()
	windowTicker := time.NewTicker(350 * time.Millisecond)
	defer windowTicker.Stop()
	clipTicker := time.NewTicker(100 * time.Millisecond)
	defer clipTicker.Stop()
	sawNew := false
	var closedAt time.Time

	for {
		select {
		case <-ctx.Done():
			summary("timeout")
			return nil, errors.New("未检测到截图，可能已取消；可重试或按 Ctrl+V 粘贴")
		case <-clipTicker.C:
			if data, ok := readNewClipboardImage(ctx, &lastSeq); ok {
				return finish(data)
			}
		case <-keyTicker.C:
			if !cancelKeyPressed() {
				continue
			}
			if data, ok := readNewClipboardImage(ctx, &lastSeq); ok {
				return finish(data)
			}
			summary("cancelled")
			return nil, errors.New("截图已取消；可重试或按 Ctrl+V 粘贴")
		case <-windowTicker.C:
			current := snippingWindows()
			hasNew := false
			for hwnd := range current {
				if !before[hwnd] {
					hasNew = true
					break
				}
			}
			if hasNew {
				if !sawNew {
					appearAt = time.Since(start)
				}
				sawNew = true
				closedAt = time.Time{}
				continue
			}
			if !sawNew {
				continue
			}
			if closedAt.IsZero() {
				closedAt = time.Now()
				continue
			}
			if time.Since(closedAt) < time.Second {
				continue
			}
			if data, ok := readNewClipboardImage(ctx, &lastSeq); ok {
				return finish(data)
			}
			summary("cancelled")
			return nil, errors.New("截图已取消；可重试或按 Ctrl+V 粘贴")
		}
	}
}

func pressSnippingShortcut() error {
	if err := procKeybdEvent.Find(); err != nil {
		return fmt.Errorf("无法调用键盘接口：%w", err)
	}
	press := func(vk uintptr) {
		procKeybdEvent.Call(vk, 0, 0, 0)
		time.Sleep(4 * time.Millisecond)
	}
	release := func(vk uintptr) {
		procKeybdEvent.Call(vk, 0, keyeventfKeyup, 0)
		time.Sleep(4 * time.Millisecond)
	}
	press(vkLWin)
	press(vkShift)
	press(vkS)
	release(vkS)
	release(vkShift)
	release(vkLWin)
	return nil
}

func clearKeyState(vk uintptr) {
	if procGetAsyncKeyState.Find() != nil {
		return
	}
	procGetAsyncKeyState.Call(vk)
}

// cancelKeyPressed reports Esc or a right click anywhere on the desktop.
// Windows' snipping overlay treats both as cancel gestures.
func cancelKeyPressed() bool {
	return cancelKeyReason() != ""
}

func cancelKeyReason() string {
	if asyncKeyPressed(vkEscape) {
		return "escape"
	}
	if asyncKeyPressed(vkRButton) {
		return "right-click"
	}
	return ""
}

func asyncKeyPressed(vk uintptr) bool {
	if procGetAsyncKeyState.Find() != nil {
		return false
	}
	state, _, _ := procGetAsyncKeyState.Call(vk)
	return state&0x8000 != 0 || state&0x0001 != 0
}

func clipboardSequence() uint32 {
	if procGetClipboardSequenceNumber.Find() != nil {
		return 0
	}
	r, _, _ := procGetClipboardSequenceNumber.Call()
	return uint32(r)
}

// readNewClipboardImage reads the image only when the clipboard sequence has
// changed. This avoids the registration race of a clipboard watcher.
func readNewClipboardImage(ctx context.Context, lastSeq *uint32) ([]byte, bool) {
	cur := clipboardSequence()
	if cur == *lastSeq {
		return nil, false
	}
	data, err := clipboard.Read(ctx, clipboard.FmtImage)
	if err == nil && len(data) > 0 {
		*lastSeq = cur
		return data, true
	}
	if errors.Is(err, clipboard.ErrNoData) || errors.Is(err, clipboard.ErrUnsupported) {
		*lastSeq = cur
	}
	return nil, false
}

var (
	snipEnumMu  sync.Mutex
	snipNames   map[uint32]string
	snipResult  map[uintptr]bool
	snipSelfPID uint32
)

var snipEnumProc = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
	if visible, _, _ := procIsWindowVisible.Call(hwnd); visible == 0 {
		return 1
	}
	var pid uint32
	procGetWindowThreadProcess.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || pid == snipSelfPID {
		return 1
	}
	name, ok := snipNames[pid]
	if !ok {
		name = processImageName(pid)
		snipNames[pid] = name
	}
	if isSnippingWindow(name, windowTitle(hwnd)) {
		snipResult[hwnd] = true
	}
	return 1
})

func snippingWindows() map[uintptr]bool {
	snipEnumMu.Lock()
	defer snipEnumMu.Unlock()
	snipNames = map[uint32]string{}
	snipResult = map[uintptr]bool{}
	pid, _, _ := procGetCurrentProcessId.Call()
	snipSelfPID = uint32(pid)
	procEnumWindows.Call(snipEnumProc, 0)
	return snipResult
}

func windowTitle(hwnd uintptr) string {
	buf := make([]uint16, 512)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:int(n)])
}

func processImageName(pid uint32) string {
	handle, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if handle == 0 {
		return ""
	}
	defer procCloseHandle.Call(handle)

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	ok, _, _ := procQueryFullProcessName.Call(
		handle, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)),
	)
	if ok == 0 || size == 0 {
		return ""
	}
	return strings.ToLower(filepath.Base(syscall.UTF16ToString(buf[:int(size)])))
}

func isSnippingWindow(name, title string) bool {
	if strings.Contains(name, "snippingtool") || strings.Contains(name, "screensket") ||
		strings.Contains(name, "screenclippinghost") || strings.Contains(name, "snipsketch") {
		return true
	}
	t := strings.ToLower(title)
	for _, marker := range []string{"snipping tool", "snip & sketch", "截图工具", "截图和草图"} {
		if strings.Contains(t, marker) {
			return true
		}
	}
	return false
}

func closeNewSnippingWindows(before map[uintptr]bool) {
	for hwnd := range snippingWindows() {
		if before[hwnd] {
			continue
		}
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
}
