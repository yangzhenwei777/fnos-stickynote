#!/bin/bash
# make-linux-tarball.sh — Linux 交付 tar.gz 组装（CI release workflow 用）
# 结构 {sticky-note, start.sh, www/}，执行位 0755（notepad-fullstack-test L5 交付口径）。
# 与 build-all.sh compile() 的 Linux 分支同模板；CI 侧经此脚本与本地口径对齐。
# 用法: make-linux-tarball.sh <binary> <www_dir> <out.tar.gz>

set -euo pipefail

[ $# -eq 3 ] || { echo "用法: $0 <binary> <www_dir> <out.tar.gz>" >&2; exit 2; }

BIN_SRC="$1"
WWW_SRC="$2"
OUT="$3"

[ -f "$BIN_SRC" ] || { echo "❌ 缺少二进制: ${BIN_SRC}" >&2; exit 1; }
[ -f "${WWW_SRC}/index.html" ] || { echo "❌ www 不完整: 缺 index.html" >&2; exit 1; }

posix_tmp() {
    local t
    t="$(mktemp -d "${TMPDIR:-/tmp}/mk-tarball.XXXXXX")"
    case "$t" in
        [A-Za-z]:*) t="$(cygpath -u "$t")" ;;
    esac
    printf '%s\n' "$t"
}

STAGE="$(posix_tmp)"
trap 'rm -rf "$STAGE"' EXIT

cp "$BIN_SRC" "${STAGE}/sticky-note"
chmod 755 "${STAGE}/sticky-note"

# start.sh 与 build-all.sh compile() Linux 分支同模板（单一话术，勿单方漂移）
cat > "${STAGE}/start.sh" <<'SEOF'
#!/bin/bash
SCRIPT_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )"
cd "$SCRIPT_DIR"
chmod +x sticky-note 2>/dev/null || true
./sticky-note "$@"
SEOF
chmod 755 "${STAGE}/start.sh"

mkdir -p "${STAGE}/www"
cp -r "${WWW_SRC}/." "${STAGE}/www/"
find "${STAGE}" -name ".DS_Store" -delete 2>/dev/null || true

# 随包附带 AGPL-3.0 授权文件（LICENSE / NOTICE）
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SRC_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
TAR_ITEMS=(sticky-note start.sh www)
for lf in LICENSE NOTICE; do
    if [ -f "${SRC_ROOT}/${lf}" ]; then
        cp "${SRC_ROOT}/${lf}" "${STAGE}/${lf}"
        TAR_ITEMS+=("${lf}")
    fi
done

tar -czf "$OUT" -C "$STAGE" "${TAR_ITEMS[@]}"
echo "✅ tar.gz 已产出: ${OUT}"
