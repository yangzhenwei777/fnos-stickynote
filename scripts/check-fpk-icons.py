#!/usr/bin/env python3
"""FPK 桌面图标校验：{0} 兜底槽、尺寸阶梯、四角透明度、体积上限。

用法: check-fpk-icons.py <app_inner_dir> <desktop_uidir> <pkg_root>
退出码: 0 全部通过（WARN 不阻断）；1 存在 FAIL；2 用法错误。

背景：fnOS 的 serviceicon 端点按 <template>_{size}.png 取图，{0} 模板缺 _0 兜底槽时
桌面磁贴/应用列表可能取不到图标；根 ICON.PNG 走独立的详情通道。
"""
import json
import re
import struct
import sys
from pathlib import Path

PLACEHOLDER = re.compile(r"\{[^{}]*\}")
ICON_NAME = re.compile(r"^icon_(\d+)\.(png|jpg|jpeg)$", re.IGNORECASE)
MAX_ICON_BYTES = 1024 * 1024
REQUIRED_VARIANTS = (64, 256)
OPTIONAL_VARIANTS = (128, 512)


def image_size(path):
    data = path.read_bytes()
    if data.startswith(b"\x89PNG\r\n\x1a\n") and len(data) >= 24:
        return "PNG", struct.unpack(">II", data[16:24])
    if data.startswith(b"\xff\xd8"):
        offset = 2
        while offset + 9 < len(data):
            if data[offset] != 0xFF:
                offset += 1
                continue
            marker = data[offset + 1]
            if marker in (0xC0, 0xC1, 0xC2):
                h = int.from_bytes(data[offset + 5 : offset + 7], "big")
                w = int.from_bytes(data[offset + 7 : offset + 9], "big")
                return "JPEG", (w, h)
            seg = int.from_bytes(data[offset + 2 : offset + 4], "big")
            if seg < 2:
                break
            offset += 2 + seg
    return None, None


def corner_alpha(path):
    try:
        from PIL import Image
    except ImportError:
        return None
    with Image.open(path) as im:
        rgba = im.convert("RGBA")
        w, h = rgba.size
        a = rgba.split()[3]
        return [a.getpixel(p) for p in ((0, 0), (w - 1, 0), (0, h - 1), (w - 1, h - 1))]


def main():
    try:
        sys.stdout.reconfigure(encoding="utf-8")
    except Exception:
        pass
    if len(sys.argv) != 4:
        print("用法: check-fpk-icons.py <app_inner_dir> <desktop_uidir> <pkg_root>")
        return 2
    inner = Path(sys.argv[1])
    uidir = sys.argv[2]
    pkg_root = Path(sys.argv[3])

    fails = []
    warns = []

    def ok(msg):
        print(f"  OK    {msg}")

    def fail(msg):
        fails.append(msg)
        print(f"  FAIL  {msg}")

    def warn(msg):
        warns.append(msg)
        print(f"  WARN  {msg}")

    def check_image(path, label, min_size=None, exact=None, warn_hd=True):
        if not path.exists():
            return
        if path.stat().st_size > MAX_ICON_BYTES:
            fail(f"{label} 体积 {path.stat().st_size}B 超过 1MB 上限")
        fmt, size = image_size(path)
        if size is None:
            fail(f"{label} 不是可解析的 PNG/JPEG")
            return
        w, h = size
        if w != h:
            fail(f"{label} 非正方形 {w}x{h}")
            return
        if exact is not None and (w, h) != (exact, exact):
            fail(f"{label} 尺寸应为 {exact}x{exact}，实际 {w}x{h}")
            return
        if min_size is not None and w < min_size:
            fail(f"{label} 尺寸 {w}x{h} 小于下限 {min_size}，fnOS 放大后发虚")
            return
        ok(f"{label} {w}x{h} ({path.stat().st_size}B)")
        if warn_hd and min_size is not None and w < 512:
            warn(f"{label} 为 {w}x{h}，未达到 ≥512 HD recipe（官方契约仍接受）")
        alphas = corner_alpha(path)
        if alphas is None:
            # 环境缺 Pillow 只能跳过（CI/Linux runner 无 venv）；正式发版的
            # release.yml 会预装 Pillow，本机 venv 运行时同样全强度校验
            warn(f"{label} 缺少 Pillow，跳过四角透明度校验（装 Pillow 或用项目 venv 后复跑即全强度）")
        elif any(a != 0 for a in alphas):
            fail(f"{label} 四角 alpha={alphas}，非全透明；fnOS 图标可能显示为直角方块")
        else:
            ok(f"{label} 四角 alpha=0")

    config_path = inner / uidir / "config"
    icon_dir = inner / uidir / "images"
    if not config_path.is_file():
        fail(f"缺少 {uidir}/config，无法校验入口图标")
    else:
        try:
            config = json.loads(config_path.read_text(encoding="utf-8"))
        except Exception as exc:
            fail(f"{uidir}/config 不是合法 JSON: {exc}")
            config = {}
        entries = (config.get(".url") or {}) if isinstance(config, dict) else {}
        if not entries:
            warn(f"{uidir}/config 未声明 .url 入口")
        for entry_id, spec in entries.items():
            icon = (spec or {}).get("icon") if isinstance(spec, dict) else None
            if not icon:
                continue
            if "{" in icon:
                fallback = PLACEHOLDER.sub("0", icon)
                variants = {n: PLACEHOLDER.sub(str(n), icon) for n in REQUIRED_VARIANTS + OPTIONAL_VARIANTS}
                fb_path = inner / uidir / fallback
                if fb_path.exists():
                    ok(f"入口 {entry_id} {icon} → 兜底槽 {fallback} 存在")
                else:
                    fail(f"入口 {entry_id} {icon} → 兜底槽 {fallback} 缺失（桌面磁贴/应用列表可能无图标）")
                for n in REQUIRED_VARIANTS:
                    p = inner / uidir / variants[n]
                    if p.exists():
                        ok(f"入口 {entry_id} 官方变体 {n} 存在 ({variants[n]})")
                    else:
                        fail(f"入口 {entry_id} 缺少官方 {n} 变体 {variants[n]}")
                for n in OPTIONAL_VARIANTS:
                    p = inner / uidir / variants[n]
                    if not p.exists():
                        warn(f"入口 {entry_id} 缺少 {n} 变体 {variants[n]}（?size={n} 将回落到小图）")
            else:
                if (inner / uidir / icon).exists():
                    ok(f"入口 {entry_id} 图标 {icon} 存在")
                else:
                    fail(f"入口 {entry_id} 图标 {icon} 不存在")

    if icon_dir.is_dir():
        for p in sorted(icon_dir.iterdir()):
            m = ICON_NAME.match(p.name)
            if m:
                n = int(m.group(1))
                # icon_0 是 {0} 兜底槽，不是 "0 像素"：只要求方形且不小于 64
                if n == 0:
                    check_image(p, f"{uidir}/images/{p.name}", min_size=64)
                else:
                    check_image(p, f"{uidir}/images/{p.name}", exact=n)

    root_icon = pkg_root / "ICON.PNG"
    root_256 = pkg_root / "ICON_256.PNG"
    if root_icon.exists():
        check_image(root_icon, "根 ICON.PNG", min_size=64)
    else:
        fail("根 ICON.PNG 缺失")
    if root_256.exists():
        check_image(root_256, "根 ICON_256.PNG", min_size=256, warn_hd=False)
    else:
        fail("根 ICON_256.PNG 缺失")

    print(f"  [图标校验] FAIL={len(fails)} WARN={len(warns)}")
    return 1 if fails else 0


if __name__ == "__main__":
    sys.exit(main())
