#!/usr/bin/env python3
"""release_prepare.py — 版本升版助手与发布前体检（2026-11-03 发布工程轮）。

借鉴 fn-knock release helper：版本号以 VERSION 为唯一事实源，升版一条命令改全部
登记处（VERSION + fnpack/manifest + release-notes 骨架），发布前体检逐处比对，
任何不一致拒绝出包（正面解决「版本号五处漂移」类事故）。永不执行 git 写操作。

用法:
  python3 release_prepare.py check [--tag vX.Y.Z]
  python3 release_prepare.py prepare <X.Y.Z|patch|minor|major> [--dry-run]
"""
import argparse
import datetime
import json
import re
import sys
from pathlib import Path

# Windows 控制台默认 GBK/cp1252，中文+emoji 输出会 UnicodeEncodeError（v21.133 同款坑），
# 在脚本内自修复，不依赖 PYTHONIOENCODING
for _stream in (sys.stdout, sys.stderr):
    if hasattr(_stream, "reconfigure"):
        _stream.reconfigure(encoding="utf-8", errors="replace")

ROOT = Path(__file__).resolve().parent.parent
VERSION_FILE = ROOT / "VERSION"
MANIFEST_FILE = ROOT / "fnpack" / "manifest"
WAILS_FILE = ROOT / "desktop" / "wails.json"
NOTES_DIR = ROOT / "release-notes"
SEMVER = re.compile(r"^\d+\.\d+\.\d+$")


def _semver_tuple(v: str) -> tuple[int, int, int]:
    a, b, c = v.split(".")
    return (int(a), int(b), int(c))

ISSUES: list[str] = []


def issue(msg: str) -> None:
    ISSUES.append(msg)
    print(f"  ❌ {msg}")


def ok(msg: str) -> None:
    print(f"  ✅ {msg}")


def read_version() -> str:
    if not VERSION_FILE.is_file():
        issue(f"缺少 {VERSION_FILE}")
        return ""
    v = VERSION_FILE.read_text(encoding="utf-8").strip()
    if not SEMVER.match(v):
        issue(f"VERSION 格式非法（应为 X.Y.Z）: {v!r}")
    else:
        ok(f"VERSION = {v}")
    return v


def manifest_version() -> str:
    if not MANIFEST_FILE.is_file():
        issue(f"缺少 {MANIFEST_FILE}")
        return ""
    m = re.search(r"^version\s*=\s*(\S+)\s*$", MANIFEST_FILE.read_text(encoding="utf-8"), re.M)
    if not m:
        issue("manifest 缺少 version 行")
        return ""
    ok(f"manifest version = {m.group(1)}")
    return m.group(1)


def notes_path(version: str) -> Path:
    return NOTES_DIR / f"{version}.md"


def check(tag: str | None) -> int:
    print("===== 发布前体检（release prepare check） =====")
    v = read_version()
    mv = manifest_version()
    if v and mv:
        if v == mv:
            ok("VERSION == manifest.version")
        else:
            issue(f"版本漂移：VERSION={v} vs manifest={mv}")
    if v and WAILS_FILE.is_file():
        try:
            wails_data = json.loads(WAILS_FILE.read_text(encoding="utf-8"))
            wv = ((wails_data.get("info") or {}).get("productVersion") or "").strip()
            if wv == v:
                ok("VERSION == desktop/wails.json productVersion")
            else:
                issue(f"版本漂移：VERSION={v} vs desktop/wails.json={wv}")
        except Exception as exc:
            issue(f"desktop/wails.json 解析失败: {exc}")
    if v:
        p = notes_path(v)
        if p.is_file() and p.read_text(encoding="utf-8").strip():
            ok(f"release-notes/{v}.md 存在且非空")
        else:
            issue(f"release-notes/{v}.md 缺失或为空（发 Release 前必须先写好）")
    if tag:
        if tag == f"v{v}":
            ok(f"tag {tag} 与 VERSION 一致")
        else:
            issue(f"tag {tag} 与 VERSION v{v} 不一致")
    if ISSUES:
        print(f"🛑 体检未通过（{len(ISSUES)} 项），禁止出包")
        return 1
    print("🎉 体检通过")
    return 0


def next_version(current: str, target: str) -> str:
    if SEMVER.match(target):
        return target
    major, minor, patch = (int(x) for x in current.split("."))
    if target == "patch":
        return f"{major}.{minor}.{patch + 1}"
    if target == "minor":
        return f"{major}.{minor + 1}.0"
    if target == "major":
        return f"{major + 1}.0.0"
    raise SystemExit(f"❌ 非法目标版本: {target}（应为 X.Y.Z / patch / minor / major）")


def rewrite_manifest_version(content: str, new: str) -> str:
    new_content, n = re.subn(r"(^version\s*=\s*).*$", lambda m: m.group(1) + new, content,
                             count=1, flags=re.M)
    if n != 1:
        raise SystemExit("❌ manifest 中未找到唯一 version 行，拒绝盲改")
    return new_content


def prepare(target: str, dry_run: bool) -> int:
    current = read_version()
    if not SEMVER.match(current):
        return 1
    nxt = next_version(current, target)
    print(f"===== 升版 {current} → {nxt} {'（dry-run 预览，不落盘）' if dry_run else ''} =====")
    if SEMVER.match(target) and _semver_tuple(nxt) <= _semver_tuple(current):
        raise SystemExit(f"❌ 目标版本 {nxt} 必须大于当前 {current}")
    if notes_path(nxt).is_file():
        print(f"  ℹ️ release-notes/{nxt}.md 已存在，不覆盖")

    changes = [
        (VERSION_FILE, VERSION_FILE.read_text(encoding="utf-8").strip() + "\n",
         nxt + "\n"),
        (MANIFEST_FILE, None, rewrite_manifest_version(
            MANIFEST_FILE.read_text(encoding="utf-8"), nxt)),
    ]
    for path, old, new in changes:
        label = path.relative_to(ROOT)
        if dry_run:
            print(f"  [dry-run] 将改写 {label}")
        else:
            path.write_text(new, encoding="utf-8")
            print(f"  ✅ 已改写 {label}")

    if dry_run:
        print(f"  [dry-run] 将创建 release-notes/{nxt}.md（如不存在）")
    elif not notes_path(nxt).is_file():
        NOTES_DIR.mkdir(parents=True, exist_ok=True)
        today = datetime.date.today().strftime("%Y%m%d")
        notes_path(nxt).write_text(
            f"# Sticky note {nxt}\n\n"
            f"> 概述（一段话：本版核心内容）\n\n"
            f"## 变更\n\n- （从 CHANGELOG.md 当版章节提炼）\n\n"
            f"## 下载\n\n| 资产 | 说明 |\n|---|---|\n"
            f"| StickyNote-{today}-{nxt}.fpk | fnOS 应用包 |\n"
            f"| sticky-note-{nxt}-linux-amd64.tar.gz | Linux 裸机包 |\n\n"
            f"## 校验\n\nSHA256 见 Release 附件 SHA256SUMS.txt。\n",
            encoding="utf-8")
        print(f"  ✅ 已创建 release-notes/{nxt}.md 骨架（发布前补全文案）")

    if not dry_run:
        print("下一步：核对 diff → 补全 release-notes → 本地全量门禁 → 提交推送（需用户指令）")
    return 0


def main() -> int:
    ap = argparse.ArgumentParser()
    sub = ap.add_subparsers(dest="cmd", required=True)
    p_check = sub.add_parser("check")
    p_check.add_argument("--tag")
    p_prep = sub.add_parser("prepare")
    p_prep.add_argument("target")
    p_prep.add_argument("--dry-run", action="store_true")
    args = ap.parse_args()
    if args.cmd == "check":
        return check(args.tag)
    return prepare(args.target, args.dry_run)


if __name__ == "__main__":
    sys.exit(main())
