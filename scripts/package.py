#!/usr/bin/env python3
"""Package the portable Windows build into a zip."""
import os
import sys
import zipfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
DIST = os.path.join(ROOT, "dist")
VERSION = sys.argv[1] if len(sys.argv) > 1 else "1.2.20"

EXE = os.path.join(DIST, "收藏品管理.exe")
GUIDE = os.path.join(ROOT, "build", "使用说明.txt")
LICENSE = os.path.join(ROOT, "LICENSE")
if not os.path.exists(EXE):
    raise SystemExit("missing " + EXE)
if not os.path.exists(GUIDE):
    raise SystemExit("missing " + GUIDE)
if not os.path.exists(LICENSE):
    raise SystemExit("missing " + LICENSE)

SOURCE = """收藏品管理源码
版本：{version}
许可证：GNU General Public License v3.0
源码地址：https://github.com/Charlie5101/collectibles-manager
""".format(version=VERSION)

out = os.path.join(DIST, f"收藏品管理-{VERSION}-win64.zip")
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
    z.write(EXE, "收藏品管理.exe")
    z.write(GUIDE, "使用说明.txt")
    z.write(LICENSE, "LICENSE")
    z.writestr("SOURCE.txt", SOURCE)
print("wrote", out, f"({os.path.getsize(out)/1024/1024:.1f} MB)")
