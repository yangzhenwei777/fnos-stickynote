#!/bin/bash
# test-pack-fpk.sh — 组包链自测（故障注入反向验证）
# 2026-11-03 发布工程轮。纪律：任何门禁上线都要「注入假失败必被阻断」，本脚本是
# pack-fpk.sh 的常驻反向验证——用假 fnpack + 故障模式验证组包核心门禁真的会拦。
# 改 pack-fpk.sh / 本脚本后必须跑：bash scripts/test-pack-fpk.sh
# 本地（Git Bash）与 CI（Linux）均可运行。

set -uo pipefail
# 注意：故意不用 set -e——本脚本大量依赖「预期失败」的返回码。

ROOT_DIR="$(cd "$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")/.." && pwd)"
PACK="${ROOT_DIR}/scripts/pack-fpk.sh"

PASS=0
FAILED=0

fail_case() { printf '  ❌ %s\n' "$*"; FAILED=$((FAILED + 1)); }
pass_case() { printf '  ✅ %s\n' "$*"; PASS=$((PASS + 1)); }

posix_tmp() {
    local t
    t="$(mktemp -d "${TMPDIR:-/tmp}/test-pack-fpk.XXXXXX")"
    case "$t" in
        [A-Za-z]:*) t="$(cygpath -u "$t")" ;;
    esac
    printf '%s\n' "$t"
}

# ---------- 搭建假项目树 ----------
setup_fixture() {
    local root="$1"
    mkdir -p "${root}/fnpack/cmd" "${root}/fnpack/config" "${root}/fnpack/wizard" \
             "${root}/fnpack/app/ui/images"
    # 回针：真实 fnpack 会向 manifest 注入全量 checksum 清单（实测 ~170KB，超 64KB
    # 管道缓冲区）。这里撑到同级尺寸，保证「grep -q 提前退出 → 上游 EPIPE」类竞态
    # 在自测中必现而非侥幸通过（2026-11-03 CI 演练 Broken pipe 事故回针）。
    {
        printf 'appname               = stickynote\nversion               = 0.0.1\nplatform              = x86\ndesktop_uidir         = ui\nos_min_version        = 1.2.0\n'
        i=1
        while [ "$i" -le 4000 ]; do
            printf 'checksum-file-%04d    = 0123456789abcdef0123456789abcdef\n' "$i"
            i=$((i + 1))
        done
    } > "${root}/fnpack/manifest"
    printf '#!/bin/sh\nexit 0\n' > "${root}/fnpack/cmd/main"
    printf '#!/bin/sh\nexit 0\n' > "${root}/fnpack/cmd/install_init"
    printf '{}\n' > "${root}/fnpack/config/privilege"
    printf '{}\n' > "${root}/fnpack/config/resource"
    printf 'install\n' > "${root}/fnpack/wizard/install"
    printf '{"stickynote.Application":{"title":"t","icon":"images/icon_{0}.png","type":"url"}}\n' > "${root}/fnpack/app/ui/config"
    printf 'PNG' > "${root}/fnpack/app/ui/images/icon_0.png"
    printf 'ICON' > "${root}/fnpack/ICON.PNG"
    printf 'ICON256' > "${root}/fnpack/ICON_256.PNG"
    # 授权文件（pack-fpk.sh 强制随包分发）
    printf 'LICENSE' > "${root}/LICENSE"
    printf 'NOTICE' > "${root}/NOTICE"

    # 假交付物：release/v0.0.1/sticky-note-0.0.1-linux-amd64/{sticky-note,www/}
    mkdir -p "${root}/release/v0.0.1/sticky-note-0.0.1-linux-amd64/www/assets"
    printf 'FAKE-BINARY-v0.0.1' > "${root}/release/v0.0.1/sticky-note-0.0.1-linux-amd64/sticky-note"
    printf '<html><script src="./assets/index-abc.js"></script></html>\n' > "${root}/release/v0.0.1/sticky-note-0.0.1-linux-amd64/www/index.html"
    printf 'console.log(1)\n' > "${root}/release/v0.0.1/sticky-note-0.0.1-linux-amd64/www/assets/index-abc.js"

    # 假 fnpack：按 FAKE_MODE 注入故障；产物形态与真 fnpack 一致（manifest + app.tgz + 外层条目）
    cat > "${root}/fake-fnpack" <<'FNEOF'
#!/bin/bash
set -euo pipefail
case "${FAKE_MODE:-ok}" in
  wrong-platform)
    sed -i 's/^platform.*/platform              = arm/' manifest ;;
  extra-binary)
    cp app/server/sticky-note app/server/sticky-note-old ;;
  ok) ;;
esac
tar -czf app.tgz -C app .
tar -czf stickynote.fpk manifest app.tgz cmd config wizard ICON.PNG ICON_256.PNG
FNEOF
    chmod 755 "${root}/fake-fnpack"

    # 假 verify-fpk：按 FAKE_VERIFY_RESULT 决定通过/失败
    cat > "${root}/fake-verify.sh" <<'VFEOF'
#!/bin/bash
[ "${FAKE_VERIFY_RESULT:-ok}" = "ok" ] && exit 0
echo "  ❌ (fake verify) 注入的失败" >&2
exit 1
VFEOF
    chmod 755 "${root}/fake-verify.sh"
}

# 运行一次组包，返回 (退出码, 输出)
run_pack() {
    local root="$1"; shift
    local out
    out="$( \
    VERSION="0.0.1" APP_NAME="sticky-note" FPK_NAME="stickynote" \
    ARCH="amd64" PLATFORM="x86" LABEL="fnos-amd64" \
    RELEASE_DIR="${root}/release/v0.0.1" SRC_ROOT="${root}" \
    FNPACK="${root}/fake-fnpack" VERIFY_FPK_BIN="${root}/fake-verify.sh" \
      bash "${PACK}" 2>&1 )"
    local rc=$?
    printf '%s' "$out"
    return "$rc"
}

expect_failure() {
    local desc="$1" expect="$2"; shift 2
    local out rc
    out="$(run_pack "$@")"
    rc=$?
    if [ "$rc" -eq 0 ]; then
        fail_case "${desc}：预期失败却成功"
    elif printf '%s' "$out" | grep -F "${expect}" >/dev/null; then
        pass_case "${desc}"
    else
        fail_case "${desc}：失败但未命中期望信息「${expect}」；实际输出：$(printf '%s' "$out" | tail -3 | tr '\n' '|')"
    fi
}

WORK="$(posix_tmp)"
trap 'rm -rf "$WORK"' EXIT

echo "===== 组包链自测（假 fnpack + 故障注入） ====="

# 1) 正常路径
setup_fixture "${WORK}/t1"
if out="$(run_pack "${WORK}/t1")" && [ -f "${WORK}/t1/release/v0.0.1/stickynote-v0.0.1-fnos-amd64.fpk" ]; then
    pass_case "正常路径产出 ${FPK_NAME:-stickynote}-v0.0.1-fnos-amd64.fpk"
else
    fail_case "正常路径失败：$(printf '%s' "$out" | tail -3 | tr '\n' '|')"
fi

# 1b) 授权文件必须随 fpk 分发
fpk1="${WORK}/t1/release/v0.0.1/stickynote-v0.0.1-fnos-amd64.fpk"
if [ -f "$fpk1" ]; then
    if tar -xOzf "$fpk1" app.tgz > "${WORK}/t1/app.tgz" 2>/dev/null \
       && tar -tzf "${WORK}/t1/app.tgz" | grep -Eq '^(\./)?LICENSE$' \
       && tar -tzf "${WORK}/t1/app.tgz" | grep -Eq '^(\./)?NOTICE$'; then
        pass_case "授权文件随 fpk 分发（LICENSE + NOTICE）"
    else
        fail_case "fpk 未包含 LICENSE/NOTICE"
    fi
fi

# 2) fnpack 篡改 platform → 核心后置断言拦截
setup_fixture "${WORK}/t2"
out="$( cd "${WORK}/t2" && \
VERSION="0.0.1" APP_NAME="sticky-note" FPK_NAME="stickynote" \
ARCH="amd64" PLATFORM="x86" LABEL="fnos-amd64" \
RELEASE_DIR="${WORK}/t2/release/v0.0.1" SRC_ROOT="${WORK}/t2" \
FNPACK="${WORK}/t2/fake-fnpack" VERIFY_FPK_BIN="${WORK}/t2/fake-verify.sh" \
FAKE_MODE=wrong-platform bash "${PACK}" 2>&1 )"
if [ $? -ne 0 ] && printf '%s' "$out" | grep -F "unexpected FPK platform" >/dev/null; then
    pass_case "fnpack 产出 platform=arm 被核心断言拦截"
else
    fail_case "wrong-platform 故障未按预期拦截：$(printf '%s' "$out" | tail -2 | tr '\n' '|')"
fi

# 3) fnpack 多塞一个二进制 → server/ 唯一性断言拦截
setup_fixture "${WORK}/t3"
out="$( cd "${WORK}/t3" && \
VERSION="0.0.1" APP_NAME="sticky-note" FPK_NAME="stickynote" \
ARCH="amd64" PLATFORM="x86" LABEL="fnos-amd64" \
RELEASE_DIR="${WORK}/t3/release/v0.0.1" SRC_ROOT="${WORK}/t3" \
FNPACK="${WORK}/t3/fake-fnpack" VERIFY_FPK_BIN="${WORK}/t3/fake-verify.sh" \
FAKE_MODE=extra-binary bash "${PACK}" 2>&1 )"
if [ $? -ne 0 ] && printf '%s' "$out" | grep -F "恰好 1 个文件" >/dev/null; then
    pass_case "多余二进制被 server/ 唯一性断言拦截"
else
    fail_case "extra-binary 故障未按预期拦截：$(printf '%s' "$out" | tail -2 | tr '\n' '|')"
fi

# 4) verify-fpk 失败 → 中止交付
setup_fixture "${WORK}/t4"
out="$( cd "${WORK}/t4" && \
VERSION="0.0.1" APP_NAME="sticky-note" FPK_NAME="stickynote" \
ARCH="amd64" PLATFORM="x86" LABEL="fnos-amd64" \
RELEASE_DIR="${WORK}/t4/release/v0.0.1" SRC_ROOT="${WORK}/t4" \
FNPACK="${WORK}/t4/fake-fnpack" VERIFY_FPK_BIN="${WORK}/t4/fake-verify.sh" \
FAKE_VERIFY_RESULT=fail bash "${PACK}" 2>&1 )"
if [ $? -ne 0 ] && printf '%s' "$out" | grep -F "fpk 校验失败" >/dev/null; then
    pass_case "verify-fpk 失败即中止（115 停用事故防线）"
else
    fail_case "假 verify 失败未按预期中止：$(printf '%s' "$out" | tail -2 | tr '\n' '|')"
fi

# 5) fnpack/app 顶层散落文件 → 污染门禁拦截
setup_fixture "${WORK}/t5"
printf 'STRAY' > "${WORK}/t5/fnpack/app/stray.bin"
expect_failure "fnpack/app 顶层散落文件被污染门禁拦截" "顶层散落文件" "${WORK}/t5"

# 6) 缺二进制 → 前置校验拦截
setup_fixture "${WORK}/t6"
rm -f "${WORK}/t6/release/v0.0.1/sticky-note-0.0.1-linux-amd64/sticky-note"
expect_failure "缺二进制被前置校验拦截" "缺少二进制" "${WORK}/t6"

# 7) 源 manifest 不可被组包改动（stage 副本原则）
setup_fixture "${WORK}/t7"
run_pack "${WORK}/t7" >/dev/null 2>&1
if grep -q '^version               = 0.0.1$' "${WORK}/t7/fnpack/manifest" \
   && [ ! -e "${WORK}/t7/fnpack/manifest.bak" ]; then
    pass_case "源 fnpack/manifest 零改动（无 .bak 残留）"
else
    fail_case "源 fnpack/manifest 被组包改动或残留 .bak"
fi

echo ""
echo "===== 自测结果：PASS=${PASS} FAILED=${FAILED} ====="
[ "$FAILED" -eq 0 ] || exit 1
exit 0
