#!/usr/bin/env python3
"""release_finalize.py — 交付清单与校验和生成（2026-11-03 发布工程轮）。

借鉴 fn-knock release-finalize：固定交付件名单（多一件少一件都失败），
生成机器可读的 release-manifest.json 与顶层 SHA256SUMS.txt（fpk + linux tar.gz 两行，
与 notepad-fullstack-test L5 口径一致）。桌面件不在自动 Release 名单内（用户决策 2）。

用法:
  python3 release_finalize.py --assets-dir DIR --version V --tag vX.Y.Z \
      --commit SHA --fpk-name NAME.fpk --tar-name NAME.tar.gz
  python3 release_finalize.py --selftest
"""
import argparse
import hashlib
import json
import sys
import tempfile
from pathlib import Path

# Windows 控制台默认 GBK/cp1252，中文+emoji 输出会 UnicodeEncodeError（v21.133 同款坑），
# 在脚本内自修复，不依赖 PYTHONIOENCODING
for _stream in (sys.stdout, sys.stderr):
    if hasattr(_stream, "reconfigure"):
        _stream.reconfigure(encoding="utf-8", errors="replace")

SCHEMA_VERSION = 1
METADATA_FILES = {"SHA256SUMS.txt", "release-manifest.json"}


def sha256_of(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def finalize(assets_dir: Path, version: str, tag: str, commit: str,
             fpk_name: str, tar_name: str) -> dict:
    expected = {fpk_name, tar_name}
    actual = {p.name for p in assets_dir.iterdir() if p.is_file()}
    missing = expected - actual
    extra = actual - expected - METADATA_FILES
    if missing:
        raise SystemExit(f"❌ 交付清单缺少资产: {sorted(missing)}")
    if extra:
        raise SystemExit(f"❌ 交付目录出现名单外文件: {sorted(extra)}（多一件少一件都不许交付）")
    if tag != f"v{version}":
        raise SystemExit(f"❌ tag {tag} 与 version {version} 不匹配")
    if len(commit) != 40 or any(c not in "0123456789abcdefABCDEF" for c in commit):
        raise SystemExit(f"❌ 源码 commit 非法: {commit}")

    artifacts = []
    for name in sorted(expected):
        p = assets_dir / name
        kind = "fnos-fpk" if name.endswith(".fpk") else "linux-tarball"
        artifacts.append({
            "name": name,
            "kind": kind,
            "platform": "fnos" if kind == "fnos-fpk" else "linux",
            "architecture": "amd64",
            "size": p.stat().st_size,
            "sha256": sha256_of(p),
        })

    manifest = {
        "schema_version": SCHEMA_VERSION,
        "version": version,
        "tag": tag,
        "source_commit": commit.lower(),
        "built_at": __import__("datetime").datetime.now(
            __import__("datetime").timezone.utc).isoformat(),
        "artifacts": artifacts,
        "metadata_files": sorted(METADATA_FILES),
    }
    (assets_dir / "release-manifest.json").write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    lines = [f"{a['sha256']}  {a['name']}" for a in artifacts]
    (assets_dir / "SHA256SUMS.txt").write_text("\n".join(lines) + "\n", encoding="utf-8")
    print(f"✅ 交付清单就绪：{len(artifacts)} 件资产 + SHA256SUMS.txt + release-manifest.json")
    return manifest


def selftest() -> int:
    failures = []

    def expect_fail(desc, **kwargs):
        with tempfile.TemporaryDirectory() as td:
            d = Path(td)
            for name in kwargs.pop("present", []):
                (d / name).write_bytes(b"content-" + name.encode())
            for name in kwargs.pop("extra", []):
                (d / name).write_bytes(b"extra")
            try:
                finalize(d, **kwargs)
                failures.append(f"{desc}: 预期失败却成功")
            except SystemExit:
                pass

    def expect_ok(desc, **kwargs):
        with tempfile.TemporaryDirectory() as td:
            d = Path(td)
            for name in kwargs.pop("present", []):
                (d / name).write_bytes(b"content-" + name.encode())
            try:
                finalize(d, **kwargs)
            except SystemExit as e:
                failures.append(f"{desc}: 预期成功却失败: {e}")

    good = dict(version="2.3.3", tag="v2.3.3", commit="a" * 40,
                fpk_name="StickyNote-20261103-2.3.3.fpk",
                tar_name="sticky-note-2.3.3-linux-amd64.tar.gz")

    expect_ok("正常路径", present=list(good[k] for k in ("fpk_name", "tar_name")), **good)
    expect_fail("缺 fpk 资产", present=[good["tar_name"]], **good)
    expect_fail("名单外多余文件", present=list(good[k] for k in ("fpk_name", "tar_name")),
                extra=["rogue.bin"], **good)
    bad_tag = dict(good, tag="v9.9.9")
    expect_fail("tag 与 version 不匹配", present=list(good[k] for k in ("fpk_name", "tar_name")), **bad_tag)
    bad_commit = dict(good, commit="xyz")
    expect_fail("commit 非法", present=list(good[k] for k in ("fpk_name", "tar_name")), **bad_commit)

    if failures:
        for f in failures:
            print(f"❌ {f}")
        return 1
    print("✅ release_finalize 自测通过（正常 + 4 项故障注入全部按预期拦截）")
    return 0


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--assets-dir")
    ap.add_argument("--version")
    ap.add_argument("--tag")
    ap.add_argument("--commit", default="0" * 40)
    ap.add_argument("--fpk-name", required=False)
    ap.add_argument("--tar-name", required=False)
    ap.add_argument("--selftest", action="store_true")
    args = ap.parse_args()

    if args.selftest:
        return selftest()

    missing = [k for k in ("assets_dir", "version", "tag", "fpk_name", "tar_name")
               if not getattr(args, k)]
    if missing:
        ap.error(f"缺少参数: {missing}")
    finalize(Path(args.assets_dir), args.version, args.tag, args.commit,
             args.fpk_name, args.tar_name)
    return 0


if __name__ == "__main__":
    sys.exit(main())
