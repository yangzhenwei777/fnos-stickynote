#!/bin/bash
# pack-fpk.sh — FPK 组包单一事实源（2026-11-03 发布工程轮）
#
# 本地 build-fnpack.sh 与 CI release workflow 共用同一组包逻辑，两条路产出的
# fpk 结构一致（决策 3：抽一个脚本，本地和 CI 都调它）。
#
# 输入（环境变量）：
#   SRC_ROOT        项目根（默认：脚本目录的上级）
#   VERSION         版本号（默认：读 $SRC_ROOT/VERSION）
#   ARCH / PLATFORM / LABEL   amd64 / x86 / fnos-amd64
#   APP_NAME        二进制名（默认 sticky-note）
#   FPK_NAME        fpk 标识 = manifest.appname（默认 stickynote）
#   RELEASE_DIR     必须已含 ${APP_NAME}-${VERSION}-linux-${ARCH}/{sticky-note,www/}
#   FNPACK          fnpack 可执行文件路径（本地 Windows exe / CI Linux 二进制）
#   VERIFY_FPK_BIN  产物校验脚本（默认 $SRC_ROOT/scripts/verify-fpk.sh；自测可注入假实现）
#
# 行为：组包污染门禁 → 复制模板到临时 stage（源 fnpack/manifest 永不被修改，
# 取代旧 manifest.bak 备份/恢复环节）→ 重写 stage 内 platform/version → fnpack build
# → 核心后置断言（manifest 三项 / server/ 恰一个二进制 / 禁 macOS 元数据与 .bak）
# → verify-fpk 强制校验（失败即中止）→ 改名落到 RELEASE_DIR。
# stdout 最后一行输出 fpk 最终路径。
#
# 改本脚本必须同步跑：bash scripts/test-pack-fpk.sh（含故障注入反向验证）。

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")" && pwd)"
SRC_ROOT="${SRC_ROOT:-$(cd "$SCRIPT_DIR/.." && pwd)}"

log()  { printf '[pack-fpk] %s\n' "$*"; }
fail() { printf '[pack-fpk] ERROR: %s\n' "$*" >&2; exit 1; }

# Git Bash 下 mktemp 可能返回 Windows 路径，tar 只认 POSIX 路径
posix_tmp() {
    local t
    t="$(mktemp -d "${TMPDIR:-/tmp}/pack-fpk.XXXXXX")"
    case "$t" in
        [A-Za-z]:*) t="$(cygpath -u "$t")" ;;
    esac
    printf '%s\n' "$t"
}

# 跨平台 sed -i（GNU/Linux 与 BSD/macOS 均可运行，沿 build-fnpack.sh v21.57 封装）
pack_sed() {
    if sed --version >/dev/null 2>&1; then
        sed -i "$1" "$2"
    else
        sed -i '' "$1" "$2"
    fi
}

VERSION="${VERSION:-}"
[ -n "$VERSION" ] || VERSION="$(tr -d '[:space:]' < "${SRC_ROOT}/VERSION")"
[ -n "$VERSION" ] || fail "无法获取版本号（VERSION 为空）"

ARCH="${ARCH:-amd64}"
PLATFORM="${PLATFORM:-x86}"
LABEL="${LABEL:-fnos-amd64}"
APP_NAME="${APP_NAME:-sticky-note}"
FPK_NAME="${FPK_NAME:-stickynote}"
RELEASE_DIR="${RELEASE_DIR:?必须设置 RELEASE_DIR}"
FNPACK="${FNPACK:?必须设置 FNPACK 可执行文件路径}"
VERIFY_FPK_BIN="${VERIFY_FPK_BIN:-${SRC_ROOT}/scripts/verify-fpk.sh}"

SRC_PAYLOAD_DIR="${RELEASE_DIR}/${APP_NAME}-${VERSION}-linux-${ARCH}"
SRC_BIN="${SRC_PAYLOAD_DIR}/${APP_NAME}"
SRC_WWW="${SRC_PAYLOAD_DIR}/www"

[ -x "$FNPACK" ] || [ -f "$FNPACK" ] || fail "fnpack 不存在：${FNPACK}"
[ -f "$SRC_BIN" ] || fail "缺少二进制：${SRC_BIN}（请先按正确顺序构建：前端 dist → 同步 → go build）"
[ -d "$SRC_WWW" ] || fail "缺少 www 目录：${SRC_WWW}"
[ -f "${SRC_WWW}/index.html" ] || fail "www 不完整：缺 index.html"
[ -f "${SRC_ROOT}/fnpack/manifest" ] || fail "缺少组包模板：${SRC_ROOT}/fnpack/manifest"
[ -f "$VERIFY_FPK_BIN" ] || fail "缺少校验脚本：${VERIFY_FPK_BIN}"

# 1) 组包污染门禁（v21.171 教训：fnpack/app/ 顶层散落文件会被 cp 原样打进 fpk；
#    2026-11-30 增补：fnpack/ 顶层禁止残留 *.fpk / app.tgz，防拷贝旧产物或误拣旧包）
POLLUTE=0
for f in "${SRC_ROOT}"/fnpack/app/*; do
    [ -e "$f" ] || continue
    if [ ! -d "$f" ]; then
        echo "❌ 组包中止：fnpack/app/ 下存在顶层散落文件 $(basename "$f")" >&2
        echo "   该目录只应保留子目录（如 ui/）；残留二进制会被原样打进 fpk" >&2
        POLLUTE=1
    fi
done
for f in "${SRC_ROOT}"/fnpack/*.fpk "${SRC_ROOT}"/fnpack/app.tgz; do
    [ -e "$f" ] || continue
    echo "❌ 组包中止：fnpack/ 顶层存在历史产物残留 $(basename "$f")" >&2
    POLLUTE=1
done
[ "$POLLUTE" -eq 0 ] || fail "fnpack 污染门禁拦截，处理残留后重新组包"

# 2) 复制模板到临时 stage（跳过 *.bak，源树零改动）
STAGE="$(posix_tmp)"
cleanup() { rm -rf "$STAGE"; }
trap cleanup EXIT

for entry in "${SRC_ROOT}/fnpack"/*; do
    name="$(basename "$entry")"
    case "$name" in *.bak) log "跳过备份残留：${name}"; continue ;; esac
    cp -r "$entry" "${STAGE}/"
done
find "${STAGE}" -name ".DS_Store" -delete 2>/dev/null || true

# 3) 只改 stage 内的 manifest（platform 按架构、version 以 VERSION 唯一事实源对齐）
pack_sed "s/^platform.*/platform              = ${PLATFORM}/" "${STAGE}/manifest"
pack_sed "s/^version.*/version               = ${VERSION}/" "${STAGE}/manifest"

# 4) 放入本架构产物
mkdir -p "${STAGE}/app/server" "${STAGE}/app/www"
cp "${SRC_BIN}" "${STAGE}/app/server/${APP_NAME}"
cp -r "${SRC_WWW}/." "${STAGE}/app/www/"
chmod 755 "${STAGE}/app/server/${APP_NAME}" 2>/dev/null || true
for hook in "${STAGE}"/cmd/*; do
    [ -f "$hook" ] && chmod 755 "$hook" 2>/dev/null || true
done

# 可选：随包使用说明文档（release 目录下存在才带）
for doc in "${RELEASE_DIR}"/README-*.md; do
    if [ -f "$doc" ]; then cp "$doc" "${STAGE}/app/"; fi
done

# 授权文件随 fpk 分发（AGPL-3.0-or-later）
cp "${SRC_ROOT}/LICENSE" "${SRC_ROOT}/NOTICE" "${STAGE}/app/"

# 5) fnpack build（在 stage 内执行，避免向 Windows exe 传 POSIX 路径的转换坑）
( cd "${STAGE}" && "${FNPACK}" build ) || fail "fnpack build 失败"

built="$(find "${STAGE}" -maxdepth 1 -type f -name '*.fpk' | head -n1)"
[ -n "$built" ] || fail "fnpack 未产出 fpk"

# 6) 核心后置断言（组包不依赖 verify-fpk 也能拦住的三类事故）
manifest_out="$(tar -xOzf "$built" manifest)" || fail "fpk 内无法读取 manifest"
VERSION_ESC="${VERSION//./\\.}"
# 注：断言一律用无 -q 的 grep >/dev/null（读到 EOF）。manifest 由 fnpack 注入
# checksum 清单，实测 ~170KB，远超管道缓冲区；grep -q 首行命中即退出会令上游
# printf 收到 EPIPE（Broken pipe）误报失败（2026-11-03 CI 演练实测）。
printf '%s\n' "$manifest_out" | grep -E "^appname[[:space:]]*=[[:space:]]*${FPK_NAME}[[:space:]]*$" >/dev/null \
    || fail "unexpected FPK appname"
printf '%s\n' "$manifest_out" | grep -E "^version[[:space:]]*=[[:space:]]*${VERSION_ESC}[[:space:]]*$" >/dev/null \
    || fail "unexpected FPK version: 期望 ${VERSION}"
printf '%s\n' "$manifest_out" | grep -E "^platform[[:space:]]*=[[:space:]]*${PLATFORM}[[:space:]]*$" >/dev/null \
    || fail "unexpected FPK platform: 期望 ${PLATFORM}"

tar -xOzf "$built" app.tgz > "${STAGE}/inspect.tgz" || fail "fpk 内无法读取 app.tgz"
# 排除目录条目（tar -tzf 会列出 "server/" 目录项），只统计常规文件
listing="$(tar -tzf "${STAGE}/inspect.tgz" | sed 's#^\./##' | grep -v '/$')"
bin_count="$(printf '%s\n' "${listing}" | grep -Ec '^server/' || true)"
[ "$bin_count" -eq 1 ] || fail "app.tgz 内 server/ 必须恰好 1 个文件（实际 ${bin_count}）——防历史残留二进制混入（206 轮事故类型）"
if printf '%s\n' "${listing}" | grep -E '(^|/)\.DS_Store$|(^|/)\._|\.bak$' >/dev/null; then
    fail "app.tgz 含 macOS 元数据或 .bak 残留"
fi
printf '%s\n' "${listing}" | grep '^www/index.html$' >/dev/null || fail "app.tgz 缺 www/index.html"

# 7) verify-fpk 强制校验（v21.93 P2 语义：校验失败即中止，不许交付）
bash "${VERIFY_FPK_BIN}" "${built}" || fail "fpk 校验失败，中止发布"

# 8) 落到正式产物名
OUTPUT="${RELEASE_DIR}/${FPK_NAME}-v${VERSION}-${LABEL}.fpk"
mv "${built}" "${OUTPUT}"
log "built ${OUTPUT}"
printf '%s\n' "${OUTPUT}"
