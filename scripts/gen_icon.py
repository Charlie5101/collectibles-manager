#!/usr/bin/env python3
"""Generate build/icon.png and build/icon.ico without external dependencies."""
import math
import os
import struct
import zlib

OUT_DIR = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "build")
S = 1024  # supersampled canvas

# ---------- tiny raster helpers ----------

def new_canvas():
    return [[(0, 0, 0, 0)] * S for _ in range(S)]

def blend(dst, src):
    sa = src[3] / 255.0
    if sa <= 0:
        return dst
    da = dst[3] / 255.0
    out_a = sa + da * (1 - sa)
    if out_a <= 0:
        return (0, 0, 0, 0)
    return tuple(
        int(round((src[i] * sa + dst[i] * da * (1 - sa)) / out_a)) for i in range(3)
    ) + (int(round(out_a * 255)),)

def put(canvas, x, y, color):
    if 0 <= x < S and 0 <= y < S:
        canvas[y][x] = blend(canvas[y][x], color)

def fill_rounded_rect(canvas, x0, y0, x1, y1, radius, color_fn):
    for y in range(max(0, int(y0)), min(S, int(math.ceil(y1)))):
        for x in range(max(0, int(x0)), min(S, int(math.ceil(x1)))):
            cx = min(max(x + 0.5, x0 + radius), x1 - radius)
            cy = min(max(y + 0.5, y0 + radius), y1 - radius)
            if (x + 0.5 - cx) ** 2 + (y + 0.5 - cy) ** 2 <= radius ** 2:
                put(canvas, x, y, color_fn(x, y))

def fill_rect(canvas, x0, y0, x1, y1, color):
    for y in range(max(0, int(y0)), min(S, int(y1))):
        for x in range(max(0, int(x0)), min(S, int(x1))):
            put(canvas, x, y, color)

def fill_polygon(canvas, points, color_fn):
    ys = [p[1] for p in points]
    for y in range(max(0, int(math.floor(min(ys)))), min(S, int(math.ceil(max(ys))))):
        yc = y + 0.5
        xs = []
        n = len(points)
        for i in range(n):
            x1, y1 = points[i]
            x2, y2 = points[(i + 1) % n]
            if (y1 <= yc < y2) or (y2 <= yc < y1):
                xs.append(x1 + (yc - y1) * (x2 - x1) / (y2 - y1))
        xs.sort()
        for i in range(0, len(xs) - 1, 2):
            for x in range(max(0, int(math.ceil(xs[i] - 0.5))), min(S, int(math.floor(xs[i + 1] - 0.5)) + 1)):
                put(canvas, x, y, color_fn(x, y))

def fill_ellipse(canvas, cx, cy, rx, ry, color_fn):
    for y in range(max(0, int(cy - ry)), min(S, int(cy + ry))):
        for x in range(max(0, int(cx - rx)), min(S, int(cx + rx))):
            if ((x + 0.5 - cx) / rx) ** 2 + ((y + 0.5 - cy) / ry) ** 2 <= 1:
                put(canvas, x, y, color_fn(x, y))

# ---------- artwork ----------

def gradient(top, bottom):
    def fn(x, y):
        t = y / (S - 1)
        return tuple(int(round(top[i] + (bottom[i] - top[i]) * t)) for i in range(3)) + (255,)
    return fn

def draw():
    canvas = new_canvas()

    # app tile
    fill_rounded_rect(canvas, 32, 32, S - 32, S - 32, 190, gradient((44, 55, 72), (19, 25, 35)))
    # gold inner border
    fill_rounded_rect(canvas, 52, 52, S - 52, S - 52, 174, lambda x, y: (201, 146, 47, 46))
    fill_rounded_rect(canvas, 66, 66, S - 66, S - 66, 164, gradient((40, 50, 66), (17, 22, 31)))

    # soft glow behind the piece
    fill_ellipse(canvas, 512, 470, 270, 210, lambda x, y: (201, 146, 47, 16))

    # pedestal shadow
    fill_ellipse(canvas, 512, 792, 250, 44, lambda x, y: (0, 0, 0, 90))
    # pedestal base
    fill_polygon(canvas, [(300, 760), (724, 760), (668, 812), (356, 812)], gradient((154, 106, 26), (103, 70, 15)))
    # pedestal top slab
    fill_polygon(canvas, [(286, 712), (738, 712), (712, 768), (312, 768)], gradient((232, 196, 122), (185, 138, 51)))
    # slab highlight
    fill_rect(canvas, 330, 720, 694, 730, (247, 227, 180, 150))

    # gem: crown
    fill_polygon(canvas, [(512, 214), (690, 330), (512, 388), (334, 330)], gradient((255, 240, 202), (226, 184, 104)))
    # gem: left facet
    fill_polygon(canvas, [(334, 330), (512, 388), (512, 690), (300, 470)], gradient((235, 202, 132), (169, 116, 28)))
    # gem: right facet
    fill_polygon(canvas, [(690, 330), (512, 388), (512, 690), (724, 470)], gradient((201, 155, 74), (128, 86, 17)))
    # gem: bottom point
    fill_polygon(canvas, [(300, 470), (512, 690), (724, 470), (512, 742)], gradient((207, 163, 84), (143, 96, 22)))
    # gem inner lines
    fill_polygon(canvas, [(512, 214), (512, 388), (430, 330)], lambda x, y: (255, 247, 222, 60))

    # tiny four-point sparkle
    cx, cy, outer, inner = 764, 246, 36, 11
    fill_polygon(canvas, [
        (cx, cy - outer), (cx + inner, cy - inner), (cx + outer, cy), (cx + inner, cy + inner),
        (cx, cy + outer), (cx - inner, cy + inner), (cx - outer, cy), (cx - inner, cy - inner),
    ], lambda x, y: (255, 247, 226, 225))

    return canvas

def downsample(canvas, size):
    factor = S // size
    out = bytearray()
    for y in range(size):
        out.append(0)  # PNG filter byte
        for x in range(size):
            r = g = b = a = 0
            for yy in range(factor):
                row = canvas[y * factor + yy]
                for xx in range(factor):
                    px = row[x * factor + xx]
                    r += px[0] * px[3]
                    g += px[1] * px[3]
                    b += px[2] * px[3]
                    a += px[3]
            count = factor * factor
            if a == 0:
                out.extend((0, 0, 0, 0))
            else:
                out.extend((r // a, g // a, b // a, a // count))
    return bytes(out)

def png_bytes(width, height, raw):
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF)
    ihdr = struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", zlib.compress(raw, 9)) + chunk(b"IEND", b"")

def ico_bytes(images):
    count = len(images)
    header = struct.pack("<HHH", 0, 1, count)
    entries = b""
    offset = 6 + 16 * count
    for size, data in images:
        dim = 0 if size >= 256 else size
        entries += struct.pack("<BBBBHHII", dim, dim, 0, 0, 1, 32, len(data), offset)
        offset += len(data)
    return header + entries + b"".join(data for _, data in images)

def main():
    os.makedirs(OUT_DIR, exist_ok=True)
    canvas = draw()
    sizes = [256, 128, 64, 48, 32, 24, 16]
    images = []
    for size in sizes:
        raw = downsample(canvas, size)
        data = png_bytes(size, size, raw)
        images.append((size, data))
        if size == 256:
            with open(os.path.join(OUT_DIR, "icon.png"), "wb") as f:
                f.write(data)
    with open(os.path.join(OUT_DIR, "icon.ico"), "wb") as f:
        f.write(ico_bytes(images))
    print("wrote", os.path.join(OUT_DIR, "icon.png"), "and icon.ico")

if __name__ == "__main__":
    main()
