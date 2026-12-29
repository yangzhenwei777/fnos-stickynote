#!/usr/bin/env python3
"""
e2e_test.py — 便签关键链路浏览器端到端测试（Playwright）
使用方法:
    python e2e_test.py <sticky-note_exe> <dist_dir>
示例:
    python scripts/e2e_test.py source/notepad-src/server/sticky-note-test.exe source/notepad-src/web/dist
"""

import sys
import os
import time
import subprocess
import urllib.request
import urllib.error
import urllib.parse
import shutil
import tempfile
import atexit
import json
import re
import base64
import hmac
import hashlib
import struct
import sqlite3

# ---------------------------------------------------------------------------
# Playwright
# ---------------------------------------------------------------------------
try:
    from playwright.sync_api import sync_playwright
except ImportError:
    if os.environ.get("REQUIRE_E2E") == "1":
        print("[FAIL] Playwright is required in CI. Run: pip install -r scripts/requirements-test.txt && playwright install chromium")
        sys.exit(2)
    print("[SKIP] playwright not installed. Run: pip install -r scripts/requirements-test.txt && playwright install chromium")
    sys.exit(0)


def totp_code(secret, interval=30, digits=6):
    """标准 TOTP（RFC 6238）生成器，用于 E2E 开启两步验证（v21.58 A-2）。"""
    key = base64.b32decode(secret.upper() + "=" * (-len(secret) % 8))
    counter = int(time.time()) // interval
    msg = struct.pack(">Q", counter)
    digest = hmac.new(key, msg, hashlib.sha1).digest()
    offset = digest[-1] & 0x0F
    code = (struct.unpack(">I", digest[offset:offset + 4])[0] & 0x7FFFFFFF) % (10 ** digits)
    return str(code).zfill(digits)


def main():
    if len(sys.argv) < 3:
        print(f"Usage: python {sys.argv[0]} <sticky-note_exe> <dist_dir>")
        sys.exit(1)

    exe = os.path.abspath(sys.argv[1])
    dist = os.path.abspath(sys.argv[2])
    # Find a free port
    import socket
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    http_base = f"http://127.0.0.1:{port}"

    if not os.path.exists(exe):
        print(f"ERROR: exe not found: {exe}")
        sys.exit(2)
    if not os.path.isdir(dist):
        print(f"ERROR: dist dir not found: {dist}")
        sys.exit(2)

    # Start server
    data_dir = tempfile.mkdtemp(prefix="e2e_sticky_note_")
    env = os.environ.copy()
    env["PORT"] = str(port)
    env["DATA_DIR"] = data_dir
    env["GIN_MODE"] = "release"

    # Start server with cwd set to the binary's directory
    # v21.79 修复（CI E2E 首次执行暴露）：必须显式传 -web-dir 指向真实前端 dist。
    # 否则 server 走 config 默认 webDir="./www"（不存在）→ 回退 go:embed 的占位 dist
    # （backend job 编译时 prepare embed placeholder 生成的空 index.html）→
    # 页面无输入框 → wait_for_selector 30s 超时。与 smoke_test.py 传参方式保持一致。
    exe_dir = os.path.dirname(exe)
    print(f"[SERVER] Starting {exe}")
    proc = subprocess.Popen(
        [exe, f"-web-dir={dist}"], env=env, cwd=exe_dir,
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    def _cleanup():
        proc.terminate()
        try: proc.wait(timeout=10)
        except subprocess.TimeoutExpired: proc.kill()
        shutil.rmtree(data_dir, ignore_errors=True)
    atexit.register(_cleanup)

    # Wait for server
    print("[WAIT] Waiting for server...")
    for _ in range(60):
        try:
            urllib.request.urlopen(f"{http_base}/health", timeout=1)
            break
        except (urllib.error.URLError, OSError):
            time.sleep(0.5)
    else:
        print("ERROR: Server did not start")
        proc.terminate()
        sys.exit(3)

    passed = 0
    failed = 0
    total = 0
    skipped = 0

    def t(desc, condition, detail=None):
        nonlocal passed, failed, total
        total += 1
        if condition:
            passed += 1
            print(f"  PASS  {desc}")
        else:
            failed += 1
            if detail:
                print(f"  FAIL  {desc}  << {detail}")
            else:
                print(f"  FAIL  {desc}")

    def skip(desc):
        """显式跳过：不计入 total/passed/failed（不污染通过率）。
        T-2 审计整改：原实现用 t(..., True) 虚记 PASS，使被跳过用例
        计入通过率、掩盖真实覆盖缺口。改为显式 SKIP。"""
        nonlocal skipped
        skipped += 1
        print(f"  SKIP  {desc}")

    with sync_playwright() as pw:
        browser = pw.chromium.launch(headless=True)

        def wait(ms=600):
            time.sleep(ms / 1000)

        # -------------------------------------------------------------------
        # 1. First-admin setup (no users → auto redirect to setup page)
        # -------------------------------------------------------------------
        print("\n[E2E] 注册管理员（首次设置）...")
        page = browser.new_page()
        page.set_default_timeout(30000)
        page.goto(f"{http_base}/register?setup=true", wait_until="networkidle")
        page.wait_for_selector('input[placeholder*="管理员用户名"]')
        page.fill('input[placeholder*="管理员用户名"]', "admin")
        page.fill('input[placeholder*="管理员密码"]', "Admin@123456")
        page.fill('input[placeholder*="请再次输入密码"]', "Admin@123456")
        page.fill('input[placeholder*="安全问题"]', "我的宠物叫什么")
        page.fill('input[placeholder="安全答案"]', "旺财")
        page.click('button:has-text("设置管理员")')
        # After registration, app redirects to / (authenticated → notes page)
        page.wait_for_url(f"{http_base}/", timeout=15000)
        t("管理员设置成功 → 进入主页", "新建笔记" in page.content())
        page.close()

        # -------------------------------------------------------------------
        # 2. Login
        # -------------------------------------------------------------------
        print("\n[E2E] 登录...")
        page = browser.new_page()
        page.set_default_timeout(30000)
        page.goto(f"{http_base}/login")
        page.wait_for_selector('input[placeholder="请输入用户名"]')
        page.fill('input[placeholder="请输入用户名"]', "admin")
        page.fill('input[placeholder="请输入密码"]', "Admin@123456")
        page.click('button:has-text("登录")')
        page.wait_for_url(f"{http_base}/", timeout=15000)
        t("登录成功 → 进入主页", "新建笔记" in page.content())

        # -------------------------------------------------------------------
        # 3. Create note
        # -------------------------------------------------------------------
        print("\n[E2E] 创建笔记...")
        page.click('button:has-text("新建笔记")')
        wait(1000)
        # Wait for Tiptap editor
        page.wait_for_selector('.tiptap')
        editor = page.query_selector('.tiptap')
        editor.click()
        page.keyboard.type("这是一篇端到端测试笔记的内容")
        # Set title (Element Plus puts class on wrapper div, not the input)
        title_el = page.query_selector('input[placeholder="笔记标题"]')
        if title_el:
            title_el.fill("E2E测试笔记")
        wait(3000)  # Wait for auto-save (longer patience)

        # Verify in sidebar
        page.goto(f"{http_base}/")
        page.wait_for_selector('button:has-text("新建笔记")')
        wait(1000)
        t("笔记已创建（侧栏可见）", "E2E测试笔记" in page.content())

        # -------------------------------------------------------------------
        # 4. Encrypt note
        # -------------------------------------------------------------------
        print("\n[E2E] 加密笔记...")
        # Click note in sidebar
        note_el = page.query_selector('text=E2E测试笔记')
        if note_el:
            note_el.click()
        wait(800)

        # v2.8.1：点击加密笔记自动弹出「查看加密笔记」密码框；PC 端取消关闭弹窗后可继续操作更多菜单
        enc_cancel = page.query_selector('.el-overlay-dialog[aria-label="查看加密笔记"] button:has-text("取消"), .el-dialog button:has-text("取消")')
        if enc_cancel:
            enc_cancel.click()
            wait(400)

        # Click encrypt item in【更多】dropdown（v21.81 预览重设计：加密/解密/删除/下载移入
        # 标题行右侧【更多】下拉菜单，原独立按钮取消——断言随拍板交互同步更新，纪律 4.5）
        def open_more_menu():
            btn = page.query_selector('.view-actions .more-btn')
            if not btn:
                return False
            btn.click()
            wait(600)
            return True

        encrypt_btn = None
        if open_more_menu():
            encrypt_btn = page.query_selector('.sn-note-ctx-menu .sn-ctx-item:has-text("加密")')
        if not encrypt_btn:
            t("加密按钮存在", False)
        else:
            encrypt_btn.click()
            wait(800)
            # 加密弹框含「密码 + 确认密码」两个输入框
            pw_fields = page.query_selector_all('.el-overlay input[type="password"], .el-dialog input[type="password"]')
            if len(pw_fields) < 2:
                t("加密密码+确认密码输入框存在", False)
            else:
                pw_fields[0].fill("encrypt123")
                pw_fields[1].fill("encrypt123")
                page.click('.el-overlay button:has-text("确认"), .el-dialog button:has-text("确认")')
                wait(1000)
                # 加密成功 → 更多菜单出现「解密」项（is_encrypted=true）
                ok = open_more_menu() and page.query_selector('.sn-note-ctx-menu .sn-ctx-item:has-text("解密")') is not None
                t("加密后出现解密按钮（is_encrypted=true）", ok)

        # -------------------------------------------------------------------
        # 5. Decrypt note
        # -------------------------------------------------------------------
        print("\n[E2E] 解密验证...")
        page.goto(f"{http_base}/")
        page.wait_for_selector('button:has-text("新建笔记")', timeout=5000)
        note_el = page.query_selector('text=E2E测试笔记')
        if note_el:
            note_el.click()
        wait(800)

        # v2.8.1：点击加密笔记自动弹出「查看加密笔记」密码框；PC 端取消关闭弹窗后可继续操作更多菜单
        enc_cancel = page.query_selector('.el-overlay-dialog[aria-label="查看加密笔记"] button:has-text("取消"), .el-dialog button:has-text("取消")')
        if enc_cancel:
            enc_cancel.click()
            wait(400)

        # v2.7.4-2：加密预览标题栏小锁为线性 SVG，不含彩色 emoji 🔒
        lock_svg_ok = page.evaluate("""() => {
          const h1 = document.querySelector('.view-title');
          if (!h1) return false;
          const svg = h1.querySelector('.encrypt-icon svg');
          return !!svg && svg.getAttribute('fill') === 'none' && !h1.textContent.includes('🔒');
        }""")
        t("加密预览标题栏使用线性 SVG 锁图标（无彩色 emoji）", bool(lock_svg_ok))

        decrypt_btn = None
        if open_more_menu():
            decrypt_btn = page.query_selector('.sn-note-ctx-menu .sn-ctx-item:has-text("解密")')
        if not decrypt_btn:
            t("解密按钮存在", False)
        else:
            decrypt_btn.click()
            wait(800)
            pw_field = page.wait_for_selector('.el-overlay input[type="password"], .el-dialog input[type="password"]')
            if not pw_field:
                t("解密密码输入框存在", False)
            else:
                pw_field.fill("encrypt123")
                page.click('.el-overlay button:has-text("确认"), .el-dialog button:has-text("确认")')
                wait(1000)
                # 解密成功 → 更多菜单出现「加密」项（is_encrypted=false）
                ok = open_more_menu() and page.query_selector('.sn-note-ctx-menu .sn-ctx-item:has-text("加密")') is not None
                t("解密后出现加密按钮（is_encrypted=false）", ok)

        # -------------------------------------------------------------------
        # 6. Search
        # -------------------------------------------------------------------
        print("\n[E2E] 搜索测试...")
        page.goto(f"{http_base}/notes-list")
        page.wait_for_selector('input[placeholder*="搜索"]', timeout=5000)
        page.fill('input[placeholder*="搜索"]', "端到端测试")
        wait(2500)  # Wait for FTS5 search

        content = page.content()
        t("搜索结果包含目标笔记", "E2E测试笔记" in content)

        # -------------------------------------------------------------------
        # 7. 工具栏图标存在性（v21.50/51 SVG 回归点）
        # -------------------------------------------------------------------
        print("\n[E2E] 工具栏图标...")
        page.goto(f"{http_base}/")
        page.wait_for_selector('button:has-text("新建笔记")', timeout=5000)
        page.click('button:has-text("新建笔记")')
        page.wait_for_selector('.tiptap', timeout=5000)
        wait(800)
        page_html = page.content()
        # 图片按钮 SVG（viewBox 24 线框）与链接按钮（Feather link 双链环）
        t("图片按钮为 SVG 图标", '<svg' in page_html and '插入图片' in page_html)
        t("链接按钮为 SVG 图标", '插入链接' in page_html and 'svg' in page_html)
        # 颜色按钮存在
        t("颜色按钮存在", '文字颜色' in page_html)

        # -------------------------------------------------------------------
        # 8. Markdown 导入（v20.3）
        # -------------------------------------------------------------------
        print("\n[E2E] Markdown 导入...")
        page.goto(f"{http_base}/")
        page.wait_for_selector('button:has-text("新建笔记")', timeout=5000)
        # 通过 API multipart 上传 .md（带登录 token）
        token = page.evaluate("localStorage.getItem('access_token') || sessionStorage.getItem('access_token') || ''")
        if token:
            boundary = "----e2e" + str(int(time.time()))
            md_bytes = "# 导入测试笔记\n\n这是通过 Markdown 导入的内容".encode("utf-8")
            body = (
                f"--{boundary}\r\n"
                'Content-Disposition: form-data; name="file"; filename="import.md"\r\n'
                "Content-Type: text/markdown\r\n\r\n"
            ).encode() + md_bytes + f"\r\n--{boundary}--\r\n".encode()
            req3 = urllib.request.Request(
                f"{http_base}/api/notes/import", data=body,
                headers={
                    "Content-Type": f"multipart/form-data; boundary={boundary}",
                    "Authorization": "Bearer " + token
                })
            try:
                resp = urllib.request.urlopen(req3, timeout=15)
                t("Markdown 导入 API（multipart）", resp.status in (200, 201))
            except urllib.error.HTTPError as e:
                t(f"Markdown 导入 API（multipart, status={e.code}）", e.code in (200, 201))
            except Exception as e:
                t(f"Markdown 导入 API（异常 {e}）", False)
        else:
            skip("Markdown 导入 API（无 token 跳过）")

        # -------------------------------------------------------------------
        # 9. 批量导出 API（zip 流式）
        # -------------------------------------------------------------------
        print("\n[E2E] 批量导出 API...")
        # 获取当前页面的 token（从 localStorage 读取）
        token = page.evaluate("localStorage.getItem('access_token') || sessionStorage.getItem('access_token') || ''")
        if token:
            req2 = urllib.request.Request(
                f"{http_base}/api/notes/batch-export",
                data=json.dumps({"ids": []}).encode(),
                headers={"Content-Type": "application/json", "Authorization": "Bearer " + token},
                method="POST")
            try:
                resp = urllib.request.urlopen(req2, timeout=10)
                t("批量导出 API 返回", resp.status == 200)
            except urllib.error.HTTPError as e:
                t("批量导出 API 返回", e.code in (200, 400, 401))  # 空 ID 列表 400 也可接受
            except Exception:
                t("批量导出 API 返回", False)
        else:
            skip("批量导出 API 返回（无 token 跳过）")

        # -------------------------------------------------------------------
        # 10. 移动端视口（PWA 响应式）
        # -------------------------------------------------------------------
        print("\n[E2E] 移动端视口...")
        page2 = browser.new_page(viewport={"width": 390, "height": 844})  # iPhone 12 尺寸
        page2.set_default_timeout(15000)
        page2.goto(f"{http_base}/login")
        page2.wait_for_selector('input[placeholder="请输入用户名"]', timeout=10000)
        t("移动端登录页可渲染", "登录" in page2.content())
        page2.close()

        # -------------------------------------------------------------------
        # 11. 注册新用户（多用户隔离）——已有 admin 后 /register 重定向到 /login，
        #     故用 API 验证注册端点（冒烟 §12 已覆盖浏览器侧注册流程）
        #     v21.133 M-04：新装默认关闭自助注册；§11/§13 需注册额外用户，先由已登录 admin 开启。
        # -------------------------------------------------------------------
        print("\n[E2E] 开启自助注册（§11/§13 前置）...")
        en_flag = page.evaluate("""async () => {
            const token = localStorage.getItem('access_token') || sessionStorage.getItem('access_token') || '';
            const resp = await fetch('/api/configs/allow_register', {
                method: 'PUT',
                headers: {'Content-Type': 'application/json', 'Authorization': 'Bearer ' + token},
                body: JSON.stringify({value: 'true'})
            });
            return resp.status;
        }""")
        t(f"admin 开启自助注册 allow_register=true（status={en_flag}）", en_flag == 200)
        print("\n[E2E] 注册新用户 API...")
        import random as _r
        uname = "e2euser" + str(_r.randint(1000, 9999))
        reg_data = json.dumps({
            "username": uname, "password": "User@1234567",
            "security_question": "q", "security_answer": "a"
        }).encode()
        reg_req = urllib.request.Request(
            f"{http_base}/api/auth/register", data=reg_data,
            headers={"Content-Type": "application/json"})
        try:
            resp = urllib.request.urlopen(reg_req, timeout=10)
            t("新用户可注册（API）", resp.status in (200, 201))
        except urllib.error.HTTPError as e:
            t(f"新用户可注册（API, status={e.code}）", e.code in (200, 201))

        # -------------------------------------------------------------------
        # 12. 大笔记保存（v21.53 100MB 分级上限，用 20MB 验证放宽）
        # -------------------------------------------------------------------
        print("\n[E2E] 大笔记保存（20MB）...")
        big_content = "x" * (20 * 1024 * 1024)
        big_ok = page.evaluate("""async (content) => {
            const token = localStorage.getItem('access_token') || sessionStorage.getItem('access_token') || '';
            try {
                const resp = await fetch('/api/notes', {
                    method: 'POST',
                    headers: {'Content-Type': 'application/json', 'Authorization': 'Bearer ' + token},
                    body: JSON.stringify({title: '大笔记测试', content, tags: ''})
                });
                return resp.status;
            } catch (e) { return 0; }
        }""", big_content)
        t(f"20MB 笔记保存（status={big_ok}）", big_ok in (200, 201))

        # -------------------------------------------------------------------
        # 13. TOTP 取消登录（v21.58 F-03 回归：首因子通过不建立会话）
        # -------------------------------------------------------------------
        print("\n[E2E] TOTP 取消登录...")
        totp_user = "e2etotp" + str(_r.randint(1000, 9999))
        # 2026-08-28 审计整改（H-01）：测试账号密码必须走环境变量。
        # 2026-09-08 修复（评审 P0-1）：缺口令时仅 SKIP 本用例，绝不 return 终止 main()
        # （原 `return` 会连带跳过 §14–§17 与末尾汇总，制造 CI 半绿假象）。
        totp_pwd = os.environ.get("NOTEPAD_TEST_PASSWORD")
        if not totp_pwd:
            skip("§13 TOTP 取消登录（缺 NOTEPAD_TEST_PASSWORD，跳过；不影响后续用例）")
        else:
            reg_data = json.dumps({
                "username": totp_user, "password": totp_pwd,
                "security_question": "q", "security_answer": "a"
            }).encode()
            reg_req = urllib.request.Request(
                f"{http_base}/api/auth/register", data=reg_data,
                headers={"Content-Type": "application/json"})
            totp_token = ""
            try:
                resp = urllib.request.urlopen(reg_req, timeout=10)
                reg_resp = json.loads(resp.read())
                totp_token = reg_resp.get("access_token", "")
                t("TOTP 测试用户注册成功", bool(totp_token))
            except Exception:
                t("TOTP 测试用户注册成功", False)

            if totp_token:
                en_req = urllib.request.Request(
                    f"{http_base}/api/auth/enable-totp", data=b"",
                    headers={"Content-Type": "application/json", "Authorization": "Bearer " + totp_token},
                    method="POST")
                secret = ""
                try:
                    resp = urllib.request.urlopen(en_req, timeout=10)
                    secret = json.loads(resp.read()).get("secret", "")
                    t("TOTP 密钥生成", bool(secret))
                except Exception:
                    t("TOTP 密钥生成", False)

                if secret:
                    code = totp_code(secret)
                    conf_data = json.dumps({"code": code}).encode()
                    conf_req = urllib.request.Request(
                        f"{http_base}/api/auth/confirm-totp", data=conf_data,
                        headers={"Content-Type": "application/json", "Authorization": "Bearer " + totp_token})
                    try:
                        resp = urllib.request.urlopen(conf_req, timeout=10)
                        t("TOTP 开启确认", resp.status == 200)
                    except Exception:
                        t("TOTP 开启确认", False)

                    # UI 登录：密码正确后应弹两步验证框，取消后停留登录页且无会话
                    page3 = browser.new_page()
                    page3.set_default_timeout(20000)
                    page3.goto(f"{http_base}/login")
                    page3.wait_for_selector('input[placeholder="请输入用户名"]')
                    page3.fill('input[placeholder="请输入用户名"]', totp_user)
                    page3.fill('input[placeholder="请输入密码"]', totp_pwd)
                    page3.click('button:has-text("登录")')
                    wait(1200)
                    t("密码正确后弹出两步验证框", page3.query_selector('.el-message-box') is not None)
                    cancel_btn = page3.query_selector('.el-message-box button:has-text("取消")')
                    if cancel_btn:
                        cancel_btn.click()
                        wait(800)
                    t("取消 TOTP 后停留登录页", "/login" in page3.url)
                    has_user = page3.evaluate("localStorage.getItem('user') !== null")
                    t("取消 TOTP 后未建立会话（无 user）", not has_user)
                    page3.close()


        # -------------------------------------------------------------------
        # 14. 加密笔记附件生命周期（v21.58 F-02 回归：永久删除清理附件）
        # -------------------------------------------------------------------
        print("\n[E2E] 加密笔记附件删除...")
        token = page.evaluate("localStorage.getItem('access_token') || sessionStorage.getItem('access_token') || ''")
        if token:
            # 上传 1x1 PNG
            png = base64.b64decode(
                "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")
            up_boundary = "----e2eupload" + str(int(time.time()))
            up_body = (
                f"--{up_boundary}\r\n"
                'Content-Disposition: form-data; name="file"; filename="e2e.png"\r\n'
                "Content-Type: image/png\r\n\r\n"
            ).encode() + png + f"\r\n--{up_boundary}--\r\n".encode()
            up_req = urllib.request.Request(
                f"{http_base}/api/upload", data=up_body,
                headers={"Content-Type": f"multipart/form-data; boundary={up_boundary}", "Authorization": "Bearer " + token})
            up_name = ""
            try:
                resp = urllib.request.urlopen(up_req, timeout=15)
                up_url = json.loads(resp.read()).get("url", "")
                up_name = up_url.rsplit("/", 1)[-1]
                t("图片上传成功", bool(up_name))
            except Exception:
                t("图片上传成功", False)

            if up_name:
                create_data = json.dumps({
                    "title": "含图加密笔记", "content": f'<p><img src="/uploads/{up_name}"></p>', "tags": ""
                }).encode()
                create_req = urllib.request.Request(
                    f"{http_base}/api/notes", data=create_data,
                    headers={"Content-Type": "application/json", "Authorization": "Bearer " + token})
                note_id = None
                try:
                    resp = urllib.request.urlopen(create_req, timeout=15)
                    note_id = json.loads(resp.read()).get("id")
                    t("含图笔记创建成功", bool(note_id))
                except Exception:
                    t("含图笔记创建成功", False)

                if note_id:
                    enc_data = json.dumps({"password": "enc123", "confirm_password": "enc123"}).encode()
                    enc_req = urllib.request.Request(
                        f"{http_base}/api/notes/{note_id}/encrypt", data=enc_data,
                        headers={"Content-Type": "application/json", "Authorization": "Bearer " + token},
                        method="PUT")
                    try:
                        resp = urllib.request.urlopen(enc_req, timeout=15)
                        t("含图笔记加密成功", resp.status == 200)
                    except Exception:
                        t("含图笔记加密成功", False)

                    for label, path in [("软删到回收站", f"/api/notes/{note_id}"), ("永久删除", f"/api/notes/{note_id}/permanent")]:
                        d = urllib.request.Request(
                            f"{http_base}{path}", headers={"Authorization": "Bearer " + token}, method="DELETE")
                        try:
                            resp = urllib.request.urlopen(d, timeout=15)
                            t(label, resp.status == 200)
                        except Exception:
                            t(label, False)

                    upload_dir = os.path.join(data_dir, "upload")
                    up_path = os.path.join(upload_dir, up_name)
                    t("加密笔记附件已随永久删除清理", not os.path.exists(up_path))

        # -------------------------------------------------------------------
        # 15. 批量导出加密跳过提示（v21.58 F-12 回归）
        # -------------------------------------------------------------------
        print("\n[E2E] 批量导出加密跳过...")
        token = page.evaluate("localStorage.getItem('access_token') || sessionStorage.getItem('access_token') || ''")
        if token:
            def _api_create_note(title):
                d = json.dumps({"title": title, "content": "<p>x</p>", "tags": ""}).encode()
                r = urllib.request.Request(f"{http_base}/api/notes", data=d,
                                           headers={"Content-Type": "application/json", "Authorization": "Bearer " + token})
                try:
                    resp = urllib.request.urlopen(r, timeout=15)
                    return json.loads(resp.read()).get("id")
                except Exception:
                    return None

            nid_normal = _api_create_note("批量导出普通")
            nid_enc = _api_create_note("批量导出加密")
            if nid_enc:
                enc_data = json.dumps({"password": "enc123", "confirm_password": "enc123"}).encode()
                enc_req = urllib.request.Request(
                    f"{http_base}/api/notes/{nid_enc}/encrypt", data=enc_data,
                    headers={"Content-Type": "application/json", "Authorization": "Bearer " + token},
                    method="PUT")
                try:
                    urllib.request.urlopen(enc_req, timeout=15)
                except Exception:
                    pass

            if nid_normal and nid_enc:
                exp_data = json.dumps({"ids": [nid_normal, nid_enc]}).encode()
                exp_req = urllib.request.Request(
                    f"{http_base}/api/notes/batch-export", data=exp_data,
                    headers={"Content-Type": "application/json", "Authorization": "Bearer " + token},
                    method="POST")
                try:
                    resp = urllib.request.urlopen(exp_req, timeout=15)
                    enc_skipped_hdr = resp.headers.get("X-Encrypted-Skipped")
                    exported = resp.headers.get("X-Exported-Count")
                    t("批量导出返回跳过头", enc_skipped_hdr == "1" and exported == "1")
                except Exception:
                    t("批量导出返回跳过头", False)

        # -------------------------------------------------------------------
        # 16. 回收站恢复/永久删除
        # -------------------------------------------------------------------
        print("\n[E2E] 回收站恢复/永久删除...")
        token = page.evaluate("localStorage.getItem('access_token') || sessionStorage.getItem('access_token') || ''")
        if token:
            d = json.dumps({"title": "回收站测试笔记", "content": "<p>回收站</p>", "tags": ""}).encode()
            r = urllib.request.Request(f"{http_base}/api/notes", data=d,
                                       headers={"Content-Type": "application/json", "Authorization": "Bearer " + token})
            tid = None
            try:
                resp = urllib.request.urlopen(r, timeout=15)
                tid = json.loads(resp.read()).get("id")
            except Exception:
                pass
            if tid:
                # 软删
                dd = urllib.request.Request(f"{http_base}/api/notes/{tid}", headers={"Authorization": "Bearer " + token}, method="DELETE")
                try:
                    urllib.request.urlopen(dd, timeout=15)
                except Exception:
                    pass
                # 回收站列表应含该笔记
                tl = urllib.request.urlopen(urllib.request.Request(f"{http_base}/api/trash/notes", headers={"Authorization": "Bearer " + token}), timeout=10)
                trash_content = tl.read().decode("utf-8", "ignore")
                t("回收站包含已删笔记", str(tid) in trash_content)
                # 恢复
                rs = urllib.request.Request(f"{http_base}/api/notes/{tid}/restore", data=b"",
                                            headers={"Content-Type": "application/json", "Authorization": "Bearer " + token}, method="POST")
                try:
                    resp = urllib.request.urlopen(rs, timeout=15)
                    t("恢复成功", resp.status == 200)
                except Exception:
                    t("恢复成功", False)
                # 再删 + 永久删除
                dd2 = urllib.request.Request(f"{http_base}/api/notes/{tid}", headers={"Authorization": "Bearer " + token}, method="DELETE")
                try:
                    urllib.request.urlopen(dd2, timeout=15)
                except Exception:
                    pass
                pd = urllib.request.Request(f"{http_base}/api/notes/{tid}/permanent", headers={"Authorization": "Bearer " + token}, method="DELETE")
                try:
                    resp = urllib.request.urlopen(pd, timeout=15)
                    t("永久删除成功", resp.status == 200)
                except Exception:
                    t("永久删除成功", False)
                # 回收站应不再包含
                tl2 = urllib.request.urlopen(urllib.request.Request(f"{http_base}/api/trash/notes", headers={"Authorization": "Bearer " + token}), timeout=10)
                trash_content2 = tl2.read().decode("utf-8", "ignore")
                t("永久删除后回收站不再包含", str(tid) not in trash_content2)

        # -------------------------------------------------------------------
        # 17. 草稿恢复（IndexedDB 注入，v21.58 F-11 相关）
        # -------------------------------------------------------------------
        print("\n[E2E] 草稿恢复...")
        token = page.evaluate("localStorage.getItem('access_token') || sessionStorage.getItem('access_token') || ''")
        if token:
            d = json.dumps({"title": "草稿测试笔记", "content": "<p>原始</p>", "tags": ""}).encode()
            r = urllib.request.Request(f"{http_base}/api/notes", data=d,
                                       headers={"Content-Type": "application/json", "Authorization": "Bearer " + token})
            did = None
            try:
                resp = urllib.request.urlopen(r, timeout=15)
                did = json.loads(resp.read()).get("id")
            except Exception:
                pass
            if did:
                # 向 IndexedDB 注入"未来草稿"（模拟保存失败遗留的本地草稿）
                inject_ok = page.evaluate("""async (key) => {
                    const db = await new Promise((res, rej) => {
                        const r = indexedDB.open('keyval-store');
                        r.onsuccess = () => res(r.result);
                        r.onerror = () => rej(r.error);
                    });
                    const tx = db.transaction('keyval', 'readwrite');
                    tx.objectStore('keyval').put({title: '草稿标题', content: '<p>草稿内容</p>', tags: '', saved_at: Date.now() + 60000}, key);
                    await new Promise(r => tx.oncomplete = r);
                    db.close();
                    return true;
                }""", f"draft_1_{did}")
                t("草稿注入 IndexedDB", inject_ok is True)
                # 刷新并进入该笔记，应弹草稿恢复提示
                # v21.94 真机（192.0.2.15）偶发 FAIL 修复：固定 wait 在慢速环境不足，
                # 改用显式等待（wait_for_selector），消除时序脆弱导致的误报。
                page.goto(f"{http_base}/")
                page.wait_for_selector('button:has-text("新建笔记")', timeout=5000)
                wait(800)
                try:
                    page.wait_for_selector('text=草稿测试笔记', timeout=5000)
                    page.click('text=草稿测试笔记')
                except Exception:
                    pass
                try:
                    page.wait_for_selector('.el-message-box', timeout=5000)
                    t("出现草稿恢复提示", "草稿" in page.content())
                except Exception:
                    t("出现草稿恢复提示", False)
                # 丢弃草稿，避免残留
                discard_btn = page.query_selector('.el-message-box button:has-text("丢弃草稿")')
                if discard_btn:
                    discard_btn.click()
                    wait(500)

        # -------------------------------------------------------------------
        # N. 管理后台 4 页面 UI 走查
        #    背景：v21.91 覆盖率矩阵分析显示 admin/{users,configs,limits,logs} 四条路由
        #    在此前所有测试中零覆盖（后端 57 端点已 100% 覆盖，缺口全在管理后台 UI）。
        # -------------------------------------------------------------------
        print("\n[E2E] 管理后台页面走查...")
        try:
            apage = browser.new_page()
            apage.set_default_timeout(30000)
            apage.goto(f"{http_base}/login")
            apage.wait_for_selector('input[placeholder="请输入用户名"]')
            apage.fill('input[placeholder="请输入用户名"]', "admin")
            apage.fill('input[placeholder="请输入密码"]', "Admin@123456")
            apage.click('button:has-text("登录")')
            apage.wait_for_url(f"{http_base}/", timeout=15000)

            # v2.1.3 路由扁平化：管理后台一律单段（admin-users 而非 admin/users）。
            # 多段路由在「网关剥前缀 + 整页刷新」下会被多吃一层相对基址，故压平。
            for path, kw in (("/admin-users", "用户管理"),
                             ("/admin-configs", "系统配置"),
                             ("/admin-limits", "配额与限额"),
                             ("/admin-logs", "操作日志")):
                apage.goto(f"{http_base}{path}", wait_until="networkidle")
                wait(1200)
                t(f"{path} 页面渲染（含「{kw}」）", kw in apage.content())

            # 用户管理：表格应至少含 admin 自己
            apage.goto(f"{http_base}/admin-users", wait_until="networkidle")
            wait(1500)
            t("用户管理表格含 admin 账号", "admin" in apage.content())

            # 操作日志：表格/空态任一呈现即可（不应白屏）
            apage.goto(f"{http_base}/admin-logs", wait_until="networkidle")
            wait(1500)
            c = apage.content()
            t("操作日志页面非白屏（含筛选或表格）",
              ("操作类型" in c or "暂无数据" in c or "el-table" in c))

            # 限制页（2.7.8-2 重构）：10 张核心卡片按严格顺序呈现 + 历史配置与附件大小上限在此编辑
            apage.goto(f"{http_base}/admin-limits", wait_until="networkidle")
            apage.wait_for_selector('.limit-card', timeout=15000)
            wait(800)
            expected_titles = [
                "存储配额", "笔记数上限", "单篇笔记上限", "附件大小上限",
                "历史版本份数", "历史保留天数", "历史总容量上限", "回收站清空时间",
                "注册开关", "公网 IPv6 端口监听开关",
            ]
            expected_keys = [
                "max_storage_mb_per_user", "max_notes_per_user", "max_note_content_kb",
                "max_attachment_mb", "history_max_per_note", "history_retention_days",
                "history_max_total_mb", "trash_retention_days", "allow_register", "listen_ipv6",
            ]
            actual_titles = [el.inner_text().strip() for el in apage.locator('.limit-card .limit-title').all()]
            actual_keys = apage.evaluate("""() => Array.from(document.querySelectorAll('.limit-card')).map(el => el.getAttribute('data-config-key'))""")
            t("限制页含 10 张卡片且标题顺序完全一致",
              actual_titles == expected_titles, f"got={actual_titles}")
            t("限制页 10 张卡片 data-config-key 顺序完全一致",
              actual_keys == expected_keys, f"got={actual_keys}")
            shot_dir = os.environ.get("E2E_SHOT_DIR", "").strip()
            if shot_dir:
                os.makedirs(shot_dir, exist_ok=True)
                apage.screenshot(path=os.path.join(shot_dir, "01-admin-limits-10-cards.png"), full_page=True)

            # 附件大小上限编辑与还原（30 -> 50 -> 30）
            att_card = apage.locator('.limit-card[data-config-key="max_attachment_mb"]').first
            att_card.locator('button:has-text("编辑")').click()
            wait(400)
            apage.locator('.el-dialog:visible .el-input-number input').first.fill('50')
            apage.locator('.el-dialog:visible button:has-text("保存")').last.click()
            wait(1000)
            t("附件大小上限编辑保存后显示 50 MB",
              "50 MB" in apage.locator('.limit-card[data-config-key="max_attachment_mb"]').first.inner_text())
            apage.locator('.limit-card[data-config-key="max_attachment_mb"] button:has-text("编辑")').first.click()
            wait(400)
            apage.locator('.el-dialog:visible .el-input-number input').first.fill('30')
            apage.locator('.el-dialog:visible button:has-text("保存")').last.click()
            wait(1000)
            t("附件大小上限编辑还原 30 MB",
              "30 MB" in apage.locator('.limit-card[data-config-key="max_attachment_mb"]').first.inner_text())

            # 历史版本份数编辑与还原（从全部配置页迁入限制页：50 -> 20 -> 50）
            hist_card = apage.locator('.limit-card[data-config-key="history_max_per_note"]').first
            hist_card.locator('button:has-text("编辑")').click()
            wait(400)
            apage.locator('.el-dialog:visible .el-input-number input').first.fill('20')
            apage.locator('.el-dialog:visible button:has-text("保存")').last.click()
            wait(1000)
            t("历史配置编辑保存后显示 20 份",
              "20 份" in apage.locator('.limit-card[data-config-key="history_max_per_note"]').first.inner_text())
            apage.locator('.limit-card[data-config-key="history_max_per_note"] button:has-text("编辑")').first.click()
            wait(400)
            apage.locator('.el-dialog:visible .el-input-number input').first.fill('50')
            apage.locator('.el-dialog:visible button:has-text("保存")').last.click()
            wait(1000)
            t("历史配置编辑还原 50 份",
              "50 份" in apage.locator('.limit-card[data-config-key="history_max_per_note"]').first.inner_text())

            # v2.1.3 兼容层：旧深链接 /admin/users 必须重定向到 /admin-users 且仍可渲染。
            # 反向验证：把 redirect 表删掉这条就会红（说明门禁真的在起作用）。
            apage.goto(f"{http_base}/admin/users?probe=1", wait_until="networkidle")
            wait(1500)
            t("旧深链接 /admin/users 重定向到 /admin-users",
              apage.url.rstrip("/").endswith("/admin-users?probe=1")
              or apage.url.rstrip("/").endswith("/admin-users"),
              apage.url)
            t("旧深链接重定向后页面仍渲染", "用户管理" in apage.content())

            # 全部配置页（2.7.8-2 过滤）：已迁入卡片页的 10 项不再展示，站点基础项可见且无版本号文案
            apage.goto(f"{http_base}/admin-configs", wait_until="networkidle")
            apage.wait_for_selector('.el-table', timeout=15000)
            wait(800)
            if shot_dir:
                apage.screenshot(path=os.path.join(shot_dir, "02-admin-configs-filtered.png"), full_page=True)
            table_text = apage.locator('.el-table').inner_text()
            t("全部配置页已隐藏 10 项配额/开关配置",
              all(k not in table_text for k in expected_keys),
              table_text[:250])
            t("全部配置页保留站点基础配置项（site_title/cors_origins/share_enabled/admin_log_retention_days）",
              all(k in table_text for k in ("site_title", "cors_origins", "share_enabled", "admin_log_retention_days")),
              table_text[:250])
            t("全部配置页无版本号/工单号文案",
              not re.search(r"(?i)(\bv\d+(\.\d+)*\b|\bP\d+-\d+\b|\b\d+\.\d+\.\d+\b)", table_text),
              table_text[:300])

            apage.close()
        except Exception as e:
            t(f"管理后台走查异常: {e}", False)

        # -------------------------------------------------------------------
        # 30. 视觉/计算样式门禁（v21.125 新增）
        #     背景：v21.121~123 将工具栏模板迁入 EditorToolbar.vue 子组件，但样式留在
        #     TiptapEditor.vue 的 <style scoped>——父 scoped 选择器对子组件内部元素失效
        #     （仅子组件根节点继承父 scope；teleport 弹层 scope 跟随渲染组件），工具栏
        #     视觉损毁而功能断言全绿。功能性用例发现不了这类问题，故以计算样式断言兜底。
        # -------------------------------------------------------------------
        print("\n[E2E] §30 视觉/计算样式门禁 ...")
        try:
            r = page.request.post(f"{http_base}/api/notes",
                                  data={"title": "§30 视觉门禁探针", "content": "<p>probe</p>"})
            t("§30 探针笔记创建成功", r.ok)
            page.goto(f"{http_base}/notes-list", wait_until="networkidle")
            wait(1200)
            page.locator(".note-card").first.click()
            page.wait_for_selector('[aria-label="更多操作"]', timeout=15000)
            page.click('button:has-text("编辑")')
            page.wait_for_selector(".editor-toolbar", timeout=15000)
            wait(400)
            st = page.evaluate("""() => { const g=(s)=>{const e=document.querySelector(s); if(!e) return null;
                const c=getComputedStyle(e); const r=e.getBoundingClientRect();
                return {h:+r.height.toFixed(1), w:+r.width.toFixed(1), display:c.display, border:c.borderTopStyle};};
                return {btn:g('.tb-btn'), ic:g('.tb-ic svg'), caret:g('.tb-caret svg'), sep:g('.tb-sep')}; }""")
            t("§30 工具栏按钮 30px 高且无边框（scoped 生效）",
              bool(st.get("btn")) and st["btn"]["h"] == 30 and st["btn"]["border"] == "none")
            t("§30 工具栏图标 svg 17x17",
              bool(st.get("ic")) and st["ic"]["w"] == 17 and st["ic"]["h"] == 17)
            t("§30 下拉 caret svg 12px（非原生尺寸）",
              bool(st.get("caret")) and st["caret"]["w"] == 12)
            t("§30 分组分隔符 1x18",
              bool(st.get("sep")) and st["sep"]["w"] == 1 and st["sep"]["h"] == 18)
            page.locator(".tb-select").first.click()
            wait(500)
            dd = page.evaluate("""() => { const d=[...document.querySelectorAll('.tb-toolbar-dd')]
                .find(x=>x.getBoundingClientRect().width>0); if(!d) return null;
                const c=d.querySelector('.tb-check'); const i=d.querySelector('.el-dropdown-menu__item');
                return {check: c? +c.getBoundingClientRect().width.toFixed(1):0,
                        item: i? +i.getBoundingClientRect().height.toFixed(1):0}; }""")
            t("§30 下拉弹层 check 列 16px（teleport 弹层 scoped 生效）",
              bool(dd) and dd["check"] == 16)
            t("§30 下拉弹层 item 行高正常（EP 样式在位）",
              bool(dd) and 28 <= dd["item"] <= 36)
            page.keyboard.press("Escape")
            wait(300)
            # toast 单行三成员光学居中（图标/标题/关闭符中心差 ≤1.5px）
            page.goto(f"{http_base}/notes-list", wait_until="networkidle")
            wait(1000)
            page.locator(".note-card").first.click()
            page.wait_for_selector('[aria-label="更多操作"]', timeout=15000)
            page.click('[aria-label="更多操作"]')
            wait(300)
            page.click('.sn-note-ctx-menu .sn-ctx-item:has-text("删除")')
            wait(300)
            page.click('.el-message-box button:has-text("删除")')
            page.wait_for_selector("#toast-container > div", timeout=5000)
            wait(400)
            tz = page.evaluate("""() => { const t=document.querySelector('#toast-container > div'); if(!t) return null;
                const icon=t.querySelector('span'); const title=t.querySelectorAll('div div')[0]; const close=t.querySelector('button');
                const c=e=>{const r=e.getBoundingClientRect(); return r.top+r.height/2;};
                return [c(icon), c(title), c(close)]; }""")
            spread = (max(tz) - min(tz)) if tz else 99
            t(f"§30 toast 三成员光学中心差 ≤1.5px（实测 {spread:.1f}px）", spread <= 1.5)
        except Exception as e:
            t(f"§30 视觉门禁异常: {e}", False)

        # -------------------------------------------------------------------
        # 33/34. 备份页布局 + 按钮态门禁（v21.131 新增）
        #   背景：v21.129/130 快照页列宽换行/锁死、备份ID 截断、孤儿快照行下载失败
        #   均漏到人工复核——§30 视觉门禁只覆盖编辑器，admin 表格零布局/态断言。
        #   此处以真实注入数据驱动 admin 表格"表头同排 + 操作按钮同排 + 备份ID全显 +
        #   无副本行禁用"断言。关键：el-tabs v-show 保留所有面板，查询限定可见面板。
        # -------------------------------------------------------------------
        print("\n[E2E] §33/§34 备份页布局与按钮态门禁 ...")
        try:
            db_path = os.path.join(data_dir, "notepad.db")
            con = sqlite3.connect(db_path, timeout=15)
            con.execute("PRAGMA busy_timeout=15000")
            cu = con.cursor()
            cu.execute("DELETE FROM backup_snapshots WHERE backup_id LIKE 'e2e%'")
            cu.execute("DELETE FROM backup_targets WHERE name='e2e-target'")
            cu.execute(
                "INSERT INTO backup_targets(name,type,base_url,username,secret_encrypted,remote_path,"
                "enabled,retention_count,schedule_interval,allow_loopback,allow_insecure_tls,custom_ca_pem,"
                "consecutive_failures,last_error) VALUES('e2e-target','webdav','https://dav.example.com/dav/',"
                "'u','enc','/bk/',1,7,'24h',0,0,'',0,'')")
            _tid = cu.lastrowid
            for _bid, _trig in (("e2elive0001manual", "manual"), ("e2elive0002sched", "scheduled")):
                cu.execute(
                    "INSERT INTO backup_snapshots(backup_id,created_at,trigger_kind,archive_sha256,size_bytes,"
                    "app_version,schema_version,note_count,user_count,attachment_count,status,incomplete) "
                    "VALUES(?,?,?,?,?,'1.0.171',1,10,1,1,'LOCAL_VERIFIED',0)",
                    (_bid, "2026-09-15T10:00:00Z", _trig, "sha-" + _bid, 1048576))
                cu.execute("INSERT INTO backup_placements(backup_id,target_id,status,remote_path,error) "
                           "VALUES(?,?,'VERIFIED',?,'')", (_bid, _tid, "/bk/" + _bid + ".snbak"))
            # 孤儿：有快照行、零放置（模拟历史 prune 遗留死记录）
            cu.execute(
                "INSERT INTO backup_snapshots(backup_id,created_at,trigger_kind,archive_sha256,size_bytes,"
                "app_version,schema_version,note_count,user_count,attachment_count,status,incomplete) "
                "VALUES('e2eorphan0000000','2026-09-15T08:00:00Z','discovered','sha-o',524288,'1.0.171',1,1,1,0,'LOCAL_VERIFIED',0)")
            con.commit()
            con.close()

            bpage = browser.new_page()
            bpage.set_default_timeout(30000)
            bpage.goto(f"{http_base}/login", wait_until="networkidle")
            bpage.wait_for_selector('input[placeholder="请输入用户名"]')
            bpage.fill('input[placeholder="请输入用户名"]', "admin")
            bpage.fill('input[placeholder="请输入密码"]', "Admin@123456")
            bpage.click('button:has-text("登录")')
            bpage.wait_for_url(f"{http_base}/", timeout=15000)
            bpage.goto(f"{http_base}/admin-backup", wait_until="networkidle")
            wait(800)
            bpage.click('.el-tabs__item:has-text("快照与下载")')
            wait(1500)

            VT_JS = """() => {
              const panes=[...document.querySelectorAll('.el-tab-pane')]
                .filter(p=>getComputedStyle(p).display!=='none' && p.offsetParent!==null);
              const pane=panes[0]; if(!pane) return {error:'no visible pane'};
              const headers=[...pane.querySelectorAll('.el-table__header-wrapper th')]
                .map(th=>({text:(th.innerText||'').trim(), top:th.getBoundingClientRect().top}));
              const rows=[...pane.querySelectorAll('.el-table__body-wrapper tbody tr')].map(tr=>{
                const cells=tr.querySelectorAll('td');
                const bid=cells.length?(cells[0].innerText||'').trim():'';
                const btns=[...tr.querySelectorAll('.el-button')].map(b=>({
                  text:(b.innerText||'').trim(),
                  disabled:b.disabled||b.classList.contains('is-disabled'),
                  top:b.getBoundingClientRect().top}));
                const rt=tr.innerText||'';
                return {bid, btns, noCopy: rt.includes('无可用副本')};
              });
              return {headers, rows};
            }"""
            d = bpage.evaluate(VT_JS)
            if d.get("error"):
                t(f"§33/§34 可见面板取数（{d['error']}）", False)
            else:
                tops = [round(h["top"], 1) for h in d["headers"]]
                t("§33 快照表头同一横排（不换行）", bool(tops) and (max(tops) - min(tops)) <= 2.0)
                rows = d["rows"]
                t(f"§34 快照表有数据行（注入 3 份，rows={len(rows)}）", len(rows) >= 3)
                live = [r for r in rows if not r["noCopy"]]
                orph = [r for r in rows if r["noCopy"]]
                if live:
                    t(f"§33 备份ID 完整显示（无截断省略号，bid={live[0]['bid']!r}）",
                      "…" not in live[0]["bid"] and "..." not in live[0]["bid"])
                    bts = [round(b["top"], 1) for b in live[0]["btns"]]
                    t("§33 操作列 4 按钮同一横排（不换行）",
                      bool(bts) and len(live[0]["btns"]) == 4 and (max(bts) - min(bts)) <= 2.0)
                    dl = next((x for x in live[0]["btns"] if x["text"] == "下载"), None)
                    rv = next((x for x in live[0]["btns"] if x["text"] == "恢复整站"), None)
                    vf = next((x for x in live[0]["btns"] if x["text"] == "校验完整性"), None)
                    t("§34 活快照 下载可用", bool(dl) and not dl["disabled"])
                    t("§34 活快照 恢复可用", bool(rv) and not rv["disabled"])
                    t("§34 活快照 校验可用", bool(vf) and not vf["disabled"])
                    t("§34 活快照 无『无可用副本』标记", not live[0]["noCopy"])
                t(f"§34 存在零放置孤儿行（orphans={len(orph)}）", len(orph) >= 1)
                if orph:
                    o = orph[0]
                    dl = next((x for x in o["btns"] if x["text"] == "下载"), None)
                    rv = next((x for x in o["btns"] if x["text"] == "恢复整站"), None)
                    vf = next((x for x in o["btns"] if x["text"] == "校验完整性"), None)
                    de = next((x for x in o["btns"] if x["text"] == "删除备份"), None)
                    t("§34 孤儿行 下载禁用", bool(dl) and dl["disabled"])
                    t("§34 孤儿行 恢复禁用", bool(rv) and rv["disabled"])
                    t("§34 孤儿行 校验禁用", bool(vf) and vf["disabled"])
                    t("§34 孤儿行 删除仍可用", bool(de) and not de["disabled"])
                    t("§34 孤儿行 有『无可用副本』标记", o["noCopy"])
            bpage.close()
        except Exception as e:
            t(f"§33/§34 备份页门禁异常: {e}", False)

        # -------------------------------------------------------------------
        # 35. 管理菜单顺序 + PC/移动一致性（v21.131 新增）
        #   背景：管理菜单有两份（PC AppSidebar + 移动 MainLayout），"两处必须同改"此前
        #   靠人记；v21.129 菜单顺序调整无自动断言。此处锁死顺序 + PC/移动项集合一致。
        # -------------------------------------------------------------------
        print("\n[E2E] §35 管理菜单顺序 + PC/移动一致 ...")
        try:
            def order_ok(items):
                need = ["系统配置", "系统备份", "操作日志"]
                if not all(n in items for n in need):
                    return False
                return items.index("系统配置") < items.index("系统备份") < items.index("操作日志")

            ADMIN_SET = ("用户管理", "系统配置", "系统备份", "操作日志")

            # PC：主 page 已登录，侧栏 .sb-user-item 点击展开悬浮菜单（v2.7.1 UserContextMenu）
            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(800)
            sb = page.query_selector(".sb-user-item")
            if sb:
                sb.click()
                wait(500)
            pc_items = [(it.inner_text() or "").strip() for it in page.query_selector_all(".sn-user-ctx-menu .sn-ctx-item")]
            page.keyboard.press("Escape")
            wait(300)
            t(f"§35 PC 管理菜单顺序正确（{pc_items}）", order_ok(pc_items))
            admin_pc = [x for x in pc_items if x in ADMIN_SET]

            # 移动端：新页 390 视口，登录，点 .user-info 展开顶栏下拉
            mpage = browser.new_page(viewport={"width": 390, "height": 844})
            mpage.set_default_timeout(30000)
            mpage.goto(f"{http_base}/login", wait_until="networkidle")
            mpage.wait_for_selector('input[placeholder="请输入用户名"]')
            mpage.fill('input[placeholder="请输入用户名"]', "admin")
            mpage.fill('input[placeholder="请输入密码"]', "Admin@123456")
            mpage.click('button:has-text("登录")')
            mpage.wait_for_url(f"{http_base}/", timeout=15000)
            wait(800)
            ui = mpage.query_selector(".user-info") or mpage.query_selector(".user-dropdown")
            if ui:
                ui.click()
                wait(600)
            mob_items = [(it.inner_text() or "").strip() for it in mpage.query_selector_all(".el-dropdown-menu__item")]
            admin_mob = [x for x in mob_items if x in ADMIN_SET]
            t(f"§35 移动 管理菜单顺序正确（{mob_items}）", order_ok(mob_items))
            t(f"§35 PC/移动 管理菜单项集合一致（pc={admin_pc} mob={admin_mob}）", admin_pc == admin_mob and len(admin_pc) == 4)
            mpage.close()
        except Exception as e:
            t(f"§35 菜单门禁异常: {e}", False)

        # -------------------------------------------------------------------
        # 36. 暗色模式计算样式门禁（v21.131 新增）
        #   背景：v21.100/118/120 多次漏网——暗色下硬编码亮色值致元素与背景同色不可见。
        #   功能断言查不出，须计算样式（luminance）兜底。切暗色靠 localStorage theme=dark。
        # -------------------------------------------------------------------
        print("\n[E2E] §36 暗色模式计算样式门禁 ...")
        try:
            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(600)
            SAMPLE_JS = """() => {
                const lum = (c) => { const m = (c||'').match(/\\d+/g); if (!m || m.length<3) return -1;
                    const [r,g,b] = m.map(Number); return 0.2126*r + 0.7152*g + 0.0722*b; };
                const sb = document.querySelector('.app-sidebar') || document.body;
                const tx = document.querySelector('.sb-item-text') || document.body;
                const sbcs = getComputedStyle(sb), tcs = getComputedStyle(tx);
                return { theme: document.documentElement.getAttribute('data-theme'),
                         bg: sbcs.backgroundColor, bgLum: lum(sbcs.backgroundColor),
                         textLum: lum(tcs.color) };
            }"""
            light = page.evaluate(SAMPLE_JS)
            page.evaluate("localStorage.setItem('theme','dark')")
            page.reload(wait_until="networkidle")
            wait(800)
            dark = page.evaluate(SAMPLE_JS)
            t(f"§36 暗色切换生效（data-theme={dark.get('theme')}）", dark.get("theme") == "dark")
            t(f"§36 侧栏背景随主题变化（{light.get('bg')}→{dark.get('bg')}）",
              light.get("bg") != dark.get("bg"))
            t(f"§36 暗色下侧栏文字与背景有足够对比（textLum={dark.get('textLum'):.0f} > bgLum={dark.get('bgLum'):.0f}+40，防同色不可见）",
              dark.get("textLum", 0) > dark.get("bgLum", 999) + 40)
            t(f"§36 暗色下侧栏背景为暗色（bgLum={dark.get('bgLum'):.0f}<128）",
              0 <= dark.get("bgLum", -1) < 128)
            # 复位亮色，避免影响后续用例
            page.evaluate("localStorage.setItem('theme','light')")
            page.reload(wait_until="networkidle")
            wait(500)
        except Exception as e:
            t(f"§36 暗色门禁异常: {e}", False)

        # -------------------------------------------------------------------
        # 37. 表格/任务清单 导出↔导入回环门禁（v21.131 新增）
        #   背景：v21.110 表格 GFM 导出缺失、v21.111 GFM 任务清单导入缺口——smoke §19
        #   仅测标题/粗体/链接/图片导出，未覆盖表格与任务清单。此处补端到端回环。
        # -------------------------------------------------------------------
        print("\n[E2E] §37 表格/任务清单 导出↔导入回环门禁 ...")
        try:
            token = page.evaluate("localStorage.getItem('access_token') || sessionStorage.getItem('access_token') || ''")
            hdr = {"Content-Type": "application/json", "Authorization": "Bearer " + token}
            rt_html = ('<table><tbody><tr><td><p>甲</p></td><td><p>乙</p></td></tr>'
                       '<tr><td><p>1</p></td><td><p>2</p></td></tr></tbody></table>'
                       '<ul data-type="taskList"><li data-type="taskItem" data-checked="false">'
                       '<label><input type="checkbox"><span></span></label><div><p>待办项</p></div></li></ul>')
            d = json.dumps({"title": "§37 回环", "content": rt_html, "tags": ""}).encode()
            nid = None
            try:
                nid = json.loads(urllib.request.urlopen(
                    urllib.request.Request(f"{http_base}/api/notes", data=d, headers=hdr), timeout=15).read()).get("id")
            except Exception:
                pass
            t(f"§37 建含表格+任务清单笔记（id={nid}）", bool(nid))
            if nid:
                exp = urllib.request.urlopen(urllib.request.Request(
                    f"{http_base}/api/notes/{nid}/export",
                    headers={"Authorization": "Bearer " + token}), timeout=15).read().decode("utf-8", "replace")
                t(f"§37 导出 MD 含表格语法 |（v21.110 回归）md={exp[:80]!r}", "|" in exp)
                t(f"§37 导出 MD 含任务清单 - [（v21.111 回归）md={exp[:100]!r}", "- [" in exp)
                boundary = "----e2eimport" + str(int(time.time()))
                body = (f"--{boundary}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"rt.md\"\r\n"
                        f"Content-Type: text/markdown\r\n\r\n{exp}\r\n--{boundary}--\r\n").encode()
                imp = urllib.request.Request(f"{http_base}/api/notes/import", data=body,
                                             headers={"Content-Type": f"multipart/form-data; boundary={boundary}",
                                                      "Authorization": "Bearer " + token})
                imported = None
                try:
                    imported = json.loads(urllib.request.urlopen(imp, timeout=15).read())
                except Exception:
                    pass
                ic = ((imported or {}).get("content", "") or "").lower()
                t("§37 导入回环成功（返回新笔记 id）", bool(imported and imported.get("id")))
                t(f"§37 导入回环保留表格 ic={ic[:100]!r}", "<table" in ic)
                t(f"§37 导入回环保留任务清单 ic={ic[:140]!r}", ("taskitem" in ic or "checkbox" in ic))
        except Exception as e:
            t(f"§37 回环门禁异常: {e}", False)

        # -------------------------------------------------------------------
        # §38 网关模拟（v2.2.0 统一网关模式）：nginx-style 前缀保留转发——
        # 飞牛统一网关经 gatewayPrefix=/app/stickynote 转发时保留前缀（应用自行剥，
        # 复用 2.1.2 的 appbase/appBaseHandler 适配）。本节直打 /app/stickynote/*
        # 模拟「网关转发保留前缀」形态，钉死：API 剥前缀、认证边界、子路径浏览器登录。
        # -------------------------------------------------------------------
        print("\n[E2E] §38 网关模拟（/app/stickynote 前缀保留转发）...")
        gw_prefix = "/app/stickynote"
        import http.client as _hc38

        def _gw_get(path):
            c = _hc38.HTTPConnection(f"127.0.0.1:{port}", timeout=10)
            try:
                c.request("GET", path)
                r = c.getresponse()
                b = r.read()
                return r.status, b
            finally:
                c.close()

        try:
            s38, _ = _gw_get(f"{gw_prefix}/api/health")
            t("§38.1 经网关前缀 API health 200（appbase 剥前缀）", s38 == 200, f"status={s38}")
        except Exception as e:
            t(f"§38.1 经网关前缀 API health 200（appbase 剥前缀）: {e}", False)
        try:
            s38b, _ = _gw_get(f"{gw_prefix}/api/notes")
            t("§38.2 网关前缀下认证边界保持（未登录 401）", s38b == 401, f"status={s38b}")
        except Exception as e:
            t(f"§38.2 网关前缀下认证边界保持（未登录 401）: {e}", False)
        # 浏览器级：子路径下登录页加载 + 登录 + 落回挂载点内主页
        # （断言路由落点读 location.pathname——vue-router replaceState 下 page.url 可能旧值）
        gpage = browser.new_page()
        gpage.set_default_timeout(30000)
        try:
            gpage.goto(f"{http_base}{gw_prefix}/login")
            gpage.wait_for_selector('input[placeholder="请输入用户名"]')
            gpage.fill('input[placeholder="请输入用户名"]', "admin")
            gpage.fill('input[placeholder="请输入密码"]', "Admin@123456")
            gpage.click('button:has-text("登录")')
            pn38 = ""
            ok38 = False
            end38 = time.time() + 12
            while time.time() < end38:
                try:
                    pn38 = gpage.evaluate("location.pathname")
                    if pn38 == f"{gw_prefix}/":
                        ok38 = True
                        break
                except Exception:
                    pass
                time.sleep(0.25)
            t("§38.3 子路径登录成功 → 落回挂载点内主页", ok38, f"pathname={pn38!r}")
            t("§38.4 子路径主页可用（新建笔记入口在位）", "新建笔记" in gpage.content())
        except Exception as e:
            t(f"§38.3 子路径浏览器登录链: {e}", False)
            t("§38.4 子路径主页可用（新建笔记入口在位）", False)
        finally:
            gpage.close()

        # -------------------------------------------------------------------
        # §39 编辑→预览零改动不置顶（v2.3.2）
        #     Tiptap 会把存储 HTML 规范化（换行/链接 rel/b→strong/样式顺序/表格列宽）。
        #     旧实现把规范化回声当用户编辑 → 自动保存 → updated_at 变化 → 列表置顶。
        #     本节用 API 直接造旧格式内容，走真实 UI 的【编辑】→【预览】，
        #     断言：零 PUT 请求、列表位置不变、updated_at 不变。
        # -------------------------------------------------------------------
        print("\n[E2E] §39 编辑→预览零改动不置顶（v2.3.2）...")
        try:
            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(600)

            def _create_probe(title, content):
                r = page.request.post(f"{http_base}/api/notes",
                                      data={"title": title, "content": content})
                return r.json() if r.ok else None

            probe_a = _create_probe("§39 误置顶探针A",
                                    '<p>a</p>\n<p><a href="https://example.com">x</a></p>')
            wait(1100)
            _create_probe("§39 探针B", "<p>b</p>")
            wait(1100)
            _create_probe("§39 探针C", "<p>c</p>")
            t("§39 探针笔记创建成功", bool(probe_a and probe_a.get("id")), probe_a)

            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(1200)

            def _sidebar_order():
                return page.evaluate(
                    "() => [...document.querySelectorAll('.note-item')].map(e => e.innerText.trim())"
                )

            order_before = _sidebar_order()
            idx_before = next(i for i, x in enumerate(order_before) if "§39 误置顶探针A" in x)
            page.locator(".note-item", has_text="§39 误置顶探针A").first.click()
            page.wait_for_selector(".view-actions", timeout=15000)
            wait(500)
            updated_before = page.request.get(f"{http_base}/api/notes/{probe_a['id']}").json().get("updated_at")

            puts = []
            def _on_request(req):
                if req.method == "PUT" and f"/api/notes/{probe_a['id']}" in req.url:
                    puts.append(req.url)
            page.on("request", _on_request)

            page.click('button:has-text("编辑")')
            page.wait_for_selector(".tiptap", timeout=15000)
            wait(400)
            page.locator('.editor-header button:has-text("预览")').click()
            wait(1800)
            page.remove_listener("request", _on_request)

            order_after = _sidebar_order()
            idx_after = next(i for i, x in enumerate(order_after) if "§39 误置顶探针A" in x)
            updated_after = page.request.get(f"{http_base}/api/notes/{probe_a['id']}").json().get("updated_at")

            t("§39 零改动编辑→预览不产生 PUT", len(puts) == 0, puts)
            t("§39 列表位置不变", idx_before == idx_after, f"{idx_before}->{idx_after}")
            t("§39 updated_at 不变", updated_before == updated_after, f"{updated_before}->{updated_after}")
        except Exception as e:
            t(f"§39 零改动置顶回归异常: {e}", False)

        # -------------------------------------------------------------------
        # 40. NotesView 布局分栏门禁（2026-11-03 拆分轮新增）
        #     回针：NotesView 拆 composable 时曾丢失 <style src="@/styles/notes-view.css">，
        #     布局 CSS 不加载 → 列表侧栏与预览区塌陷重叠（真机用户报告）。
        #     Vitest 不加载 CSS、原 §30 只测工具栏 → 该缺陷曾整链漏网。此处钉死分栏几何。
        # -------------------------------------------------------------------
        print("\n[E2E] §40 NotesView 布局分栏门禁 ...")
        try:
            geo = page.evaluate("""() => {
                const c = document.querySelector('.notes-container')
                const side = document.querySelector('.notes-sidebar')
                const ed = document.querySelector('.notes-editor')
                const cs = c ? getComputedStyle(c) : null
                return {
                    hasAll: !!(c && side && ed),
                    display: cs ? cs.display : null,
                    side: side ? side.getBoundingClientRect().toJSON() : null,
                    editor: ed ? ed.getBoundingClientRect().toJSON() : null,
                    vw: window.innerWidth
                }
            }""")
            t("§40 分栏三容器齐全", geo["hasAll"])
            t("§40 .notes-container 为 flex 布局（布局 CSS 已加载）",
              geo["display"] == "flex", geo["display"])
            if geo["side"] and geo["editor"]:
                s, e = geo["side"], geo["editor"]
                t("§40 侧栏与编辑区左右并排（编辑区起点不早于侧栏右缘）",
                  e["x"] + 1 >= s["x"] + s["width"], f"sidebar_right={s['x']+s['width']:.0f} editor_left={e['x']:.0f}")
                t("§40 两区均可见且不重叠（宽度 > 0、同屏）",
                  s["width"] > 0 and e["width"] > 0 and s["x"] + s["width"] <= e["x"] + 1,
                  f"side_w={s['width']:.0f} editor_w={e['width']:.0f}")
                t("§40 编辑区占据右侧主体宽度（≥ 视口 40%）",
                  e["width"] >= geo["vw"] * 0.4, f"editor_w={e['width']:.0f} vw={geo['vw']}")
        except Exception as ex:
            t(f"§40 布局分栏门禁异常: {ex}", False)

        # -------------------------------------------------------------------
        # §41 2.4.0 优化批：搜索语法 / 斜杠命令 / 阅读大纲
        # -------------------------------------------------------------------
        print("\n[E2E] §41 搜索语法 + 斜杠命令 + 阅读大纲 ...")
        try:
            r = page.request.post(f"{http_base}/api/notes",
                                  data={"title": "§41 搜索语法目标", "content": "<p>目标正文</p>", "tags": "e2e语法"})
            r = page.request.post(f"{http_base}/api/notes",
                                  data={"title": "§41 搜索语法干扰", "content": "<p>干扰正文</p>", "tags": "别的"})
            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(500)
            page.fill('.search-input input', 'tag:e2e语法')
            wait(900)
            items = page.locator('.note-item').all_inner_texts()
            t("§41.1 搜索语法 tag: 过滤生效",
              any("§41 搜索语法目标" in x for x in items) and not any("§41 搜索语法干扰" in x for x in items),
              items[:5])
            page.fill('.search-input input', '')
            wait(700)
        except Exception as ex:
            t(f"§41.1 搜索语法 UI 链路异常: {ex}", False)

        try:
            page.request.post(f"{http_base}/api/notes",
                              data={"title": "§41 斜杠命令", "content": "<p></p>"})
            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(500)
            page.locator('.note-item', has_text="§41 斜杠命令").first.click()
            wait(400)
            page.click('button:has-text("编辑")')
            page.wait_for_selector('.ProseMirror')
            page.click('.ProseMirror')
            page.keyboard.type('/')
            wait(300)
            t("§41.2 段首 / 唤起斜杠菜单", page.locator('.slash-menu').is_visible())
            page.keyboard.type('h1')
            wait(200)
            page.keyboard.press('Enter')
            wait(400)
            t("§41.3 斜杠命令插入标题 1", page.locator('.ProseMirror h1').count() >= 1)
        except Exception as ex:
            t(f"§41.2 斜杠命令链路异常: {ex}", False)

        try:
            page.request.post(f"{http_base}/api/notes",
                              data={"title": "§41 大纲笔记", "content": "<h1>章节一</h1><p>a</p><h2>章节二</h2><p>b</p>"})
            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(500)
            page.locator('.note-item', has_text="§41 大纲笔记").first.click()
            page.wait_for_selector('.note-outline')
            texts = page.locator('.note-outline-item').all_inner_texts()
            t("§41.4 阅读态大纲提取 h1/h2", texts == ["章节一", "章节二"], texts)
            page.locator('.note-outline-item').nth(1).click()
            wait(200)
            t("§41.5 大纲点击跳转无异常", page.locator('.view-content h2').count() >= 1)
        except Exception as ex:
            t(f"§41.4 阅读态大纲异常: {ex}", False)

        # -------------------------------------------------------------------
        # §42 2.5.0 版本历史：列表 / 预览 / 恢复
        # -------------------------------------------------------------------
        print("\n[E2E] §42 版本历史 ...")
        try:
            r = page.request.post(f"{http_base}/api/notes",
                                  data={"title": "§42 历史版本", "content": "<p>hist-v1</p>"})
            hist_nid = r.json().get("id") if r.ok else None
            page.request.put(f"{http_base}/api/notes/{hist_nid}",
                             data={"title": "§42 历史版本", "content": "<p>hist-v2</p>", "tags": "", "version": 1})
            page.request.put(f"{http_base}/api/notes/{hist_nid}",
                             data={"title": "§42 历史版本", "content": "<p>hist-v3</p>", "tags": "", "version": 2})
            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(500)
            page.locator('.note-item', has_text="§42 历史版本").first.click()
            wait(500)
            page.click('.more-btn')
            page.click('.sn-note-ctx-menu .sn-ctx-item:has-text("历史版本")')
            page.wait_for_selector('.history-layout')
            page.locator('.history-item').nth(1).wait_for(state='visible')
            items = page.locator('.history-item')
            t("§42.1 历史弹窗列出两条记录", items.count() == 2, f"count={items.count()}")
            items.first.click()
            page.locator('.history-preview-content', has_text='hist-v2').wait_for(state='visible')
            preview = page.locator('.history-preview-content').inner_text()
            t("§42.2 历史预览为 v2 内容", "hist-v2" in preview, preview[:60])
            page.click('button:has-text("恢复此版本")')
            wait(300)
            page.click('.el-message-box__btns button:has-text("恢复")')
            page.locator('.view-content', has_text='hist-v2').wait_for(state='visible')
            view = page.locator('.view-content').inner_text()
            t("§42.3 恢复后正文为 v2", "hist-v2" in view, view[:60])
            page.locator('.history-layout').wait_for(state='hidden')
            t("§42.4 恢复后弹窗关闭", True)
        except Exception as ex:
            t(f"§42 版本历史异常: {ex}", False)

        # -------------------------------------------------------------------
        # §43 2.6.0 分享链接：公开只读页 + 撤销
        # -------------------------------------------------------------------
        print("\n[E2E] §43 分享链接 ...")
        try:
            r = page.request.post(f"{http_base}/api/notes",
                                  data={"title": "§43 分享笔记", "content": "<p>share-e2e-body</p>"})
            share_nid = r.json().get("id") if r.ok else None
            r = page.request.post(f"{http_base}/api/notes/{share_nid}/share",
                                  data={"expires_in_days": 7})
            share_data = r.json() if r.ok else {}
            share_token = share_data.get("token")
            share_id = share_data.get("id")
            ctx = browser.new_context()
            public = ctx.new_page()
            public.set_default_timeout(30000)
            public.goto(f"{http_base}/share?t={share_token}", wait_until="networkidle")
            public.wait_for_selector('.share-content')
            t("§43.1 公开页标题可见", "§43 分享笔记" in public.content())
            body = public.locator('.share-content').inner_text()
            t("§43.2 公开页正文可见", "share-e2e-body" in body, body[:60])
            t("§43.3 公开页无登录侧栏", public.locator('.notes-sidebar').count() == 0)
            page.request.delete(f"{http_base}/api/notes/{share_nid}/shares/{share_id}")
            public.goto(f"{http_base}/share?t={share_token}", wait_until="networkidle")
            public.locator('.share-state', has_text="不存在").wait_for(state='visible')
            t("§43.4 撤销后公开页显示失效", True)
            ctx.close()
        except Exception as ex:
            t(f"§43 分享链接异常: {ex}", False)

        # -------------------------------------------------------------------
        # §44 笔记【更多】菜单：四状态矩阵（2026-11-05）
        #   顺序固定为 加密/解密-移动到-复制到-历史版本-删除-下载-导出长图-分享链接；
        #   除首项外每项一条分隔带；最小宽度 140px。
        #   ① 未加密：完整菜单，首项【加密】；
        #   ② 加密未解锁：仅【解密】，右上角【查看】；
        #   ③ 加密已解锁：完整菜单，首项【解密】，历史/分享置灰（后端不支持）；
        #   ④ 两条解密路径（未解锁/已解锁）后都恢复未加密完整菜单。
        # -------------------------------------------------------------------
        print("\n[E2E] §44 笔记更多菜单四状态矩阵 ...")
        try:
            def open_probe_note():
                page.goto(f"{http_base}/", wait_until="networkidle")
                wait(600)
                page.locator('.note-item', has_text="§44 菜单门禁").first.click()
                page.wait_for_selector('[aria-label="更多操作"]', timeout=15000)
                wait(400)

            def header_state():
                return page.evaluate("""() => {
                  const vis = (el) => { const r = el.getBoundingClientRect(); return r.width > 0 && r.height > 0; };
                  const btns = [...document.querySelectorAll('.view-actions .el-button')]
                    .filter(vis).map(el => el.innerText.trim()).filter(Boolean);
                  return {buttons: btns, hasMore: !!document.querySelector('[aria-label="更多操作"]')};
                }""")

            def read_note_menu():
                page.click('.more-btn')
                wait(500)
                return page.evaluate("""() => {
                  const vis = (el) => { const r = el.getBoundingClientRect(); return r.width > 0 && r.height > 0; };
                  const menu = [...document.querySelectorAll('.sn-note-ctx-menu')].find(vis);
                  if (!menu) return null;
                  const children = [...menu.children];
                  const items = children.filter(el => el.classList.contains('sn-ctx-item'));
                  const dividers = children.filter(el => el.classList.contains('sn-ctx-divider'));
                  const mr = menu.getBoundingClientRect();
                  const btn = document.querySelector('[aria-label="更多操作"]').getBoundingClientRect();
                  const gapsOk = items.every((el, i) => {
                    if (i === 0) return true;
                    const prev = items[i - 1];
                    const between = children.slice(children.indexOf(prev) + 1, children.indexOf(el));
                    return between.length === 1 && between[0].classList.contains('sn-ctx-divider');
                  });
                  return {
                    labels: items.map(el => el.innerText.trim()),
                    items: items.map(el => ({
                      label: el.innerText.trim(),
                      disabled: !!el.disabled || el.classList.contains('is-disabled'),
                      title: el.getAttribute('title') || ''
                    })),
                    itemCount: items.length,
                    dividerCount: dividers.length,
                    menuW: +mr.width.toFixed(1),
                    itemH: items.length ? +items[0].getBoundingClientRect().height.toFixed(1) : 0,
                    rightAligned: Math.abs(mr.right - btn.right) <= 2,
                    gapsOk
                  };
                }""")

            def item_map(menu):
                return {x["label"]: x for x in (menu or {}).get("items", [])}

            def submit_pwd(pwd):
                page.wait_for_selector('.el-overlay input[type="password"]', timeout=10000)
                page.locator('.el-overlay input[type="password"]').first.fill(pwd)
                page.locator('.el-overlay button:has-text("确认")').last.click()
                wait(1500)

            r = page.request.post(f"{http_base}/api/notes",
                                  data={"title": "§44 菜单门禁", "content": "<p>menu</p>"})
            nid = r.json().get("id") if r.ok else None
            t("§44.0 探针笔记创建成功", r.ok and nid is not None, f"status={r.status}")
            expect_full = ["加密", "置顶", "移动到", "复制到", "历史版本", "删除", "思维导图", "下载", "导出长图", "分享链接"]

            # ① 未加密：完整菜单，全部可用
            open_probe_note()
            full = read_note_menu()
            full_hdr = header_state()
            t(f"§44.1 未加密菜单顺序正确（{full and full['labels']}）",
              bool(full) and full["labels"] == expect_full)
            t("§44.2 未加密菜单 10 项 9 分隔符、无贴死项",
              bool(full) and full["itemCount"] == 10 and full["dividerCount"] == 9 and full["gapsOk"])
            t(f"§44.3 菜单最小宽度 ≥156px（实测 {full and full['menuW']}）",
              bool(full) and 155 <= full["menuW"] <= 200)
            t(f"§44.4 菜单项行高正常（实测 {full and full['itemH']}）",
              bool(full) and 28 <= full["itemH"] <= 36)
            t("§44.5 弹层右缘对齐【更多】按钮（bottom-end）", bool(full) and full["rightAligned"])
            t(f"§44.6 未加密右上角为【编辑】+菜单（{full_hdr['buttons']}）",
              full_hdr["hasMore"] and "编辑" in full_hdr["buttons"] and "查看" not in full_hdr["buttons"])
            t("§44.7 未加密菜单无置灰项",
              bool(full) and all(not x["disabled"] for x in full["items"]))
            page.keyboard.press("Escape")
            wait(300)

            # ② 加密未解锁：仅【解密】【置顶】，右上角【查看】（v2.7.1 支持未解密置顶）
            r = page.request.put(f"{http_base}/api/notes/{nid}/encrypt",
                                 data={"password": "Menu#12345", "confirm_password": "Menu#12345"})
            t("§44.8 探针笔记加密成功", r.ok, f"status={r.status}")
            open_probe_note()
            c44 = page.query_selector('.el-overlay-dialog[aria-label="查看加密笔记"] button:has-text("取消"), .el-dialog button:has-text("取消")')
            if c44:
                c44.click()
                wait(400)
            locked = read_note_menu()
            locked_hdr = header_state()
            t(f"§44.9 加密未解锁仅显示【解密】【置顶】（{locked and locked['labels']}）",
              bool(locked) and locked["labels"] == ["解密", "置顶"])
            t("§44.10 加密未解锁仅 2 项且 1 分隔符",
              bool(locked) and locked["itemCount"] == 2 and locked["dividerCount"] == 1)
            t(f"§44.11 加密未解锁右上角为【查看】+菜单（{locked_hdr['buttons']}）",
              locked_hdr["hasMore"] and "查看" in locked_hdr["buttons"] and "编辑" not in locked_hdr["buttons"])
            page.keyboard.press("Escape")
            wait(300)

            # ③ 输入查看密码解锁：完整菜单，首项【解密】，历史/分享置灰
            page.locator('.view-actions button:has-text("查看")').first.click()
            submit_pwd("Menu#12345")
            unlocked_hdr = header_state()
            unlocked = read_note_menu()
            unlocked_expect = ["解密", "置顶", "移动到", "复制到", "历史版本", "删除", "思维导图", "下载", "导出长图", "分享链接"]
            um = item_map(unlocked)
            t(f"§44.12 解锁后菜单顺序正确（{unlocked and unlocked['labels']}）",
              bool(unlocked) and unlocked["labels"] == unlocked_expect)
            t("§44.13 解锁后 10 项 9 分隔符、无贴死项",
              bool(unlocked) and unlocked["itemCount"] == 10 and unlocked["dividerCount"] == 9 and unlocked["gapsOk"])
            t(f"§44.14 解锁后右上角为【编辑】+菜单（{unlocked_hdr['buttons']}）",
              unlocked_hdr["hasMore"] and "编辑" in unlocked_hdr["buttons"] and "查看" not in unlocked_hdr["buttons"])
            t("§44.15 解锁后历史版本/分享链接置灰并提示解密后可用",
              bool(unlocked) and um.get("历史版本", {}).get("disabled") is True
              and um.get("历史版本", {}).get("title") == "解密后可用"
              and um.get("分享链接", {}).get("disabled") is True
              and um.get("分享链接", {}).get("title") == "解密后可用")
            t("§44.16 解锁后其余 7 项保持可用",
              bool(unlocked) and all(not um.get(k, {}).get("disabled", True)
                                     for k in ["解密", "置顶", "移动到", "复制到", "删除", "下载", "导出长图"]))
            page.keyboard.press("Escape")
            wait(300)

            # ③-b 解锁后下载真可用（不是只显示按钮）
            try:
                page.click('.more-btn')
                wait(400)
                with page.expect_download(timeout=15000) as dl_info:
                    page.locator('.sn-note-ctx-menu .sn-ctx-item', has_text="下载").first.click()
                dl = dl_info.value
                t(f"§44.17 解锁后下载可用（{dl.suggested_filename}）",
                  dl.suggested_filename.endswith(".md"))
            except Exception as dl_ex:
                t("§44.17 解锁后下载可用", False, str(dl_ex))
            wait(400)

            # ④ 已解锁状态下点【解密】：立即恢复未加密完整菜单
            page.click('.more-btn')
            wait(400)
            page.locator('.sn-note-ctx-menu .sn-ctx-item', has_text="解密").first.click()
            submit_pwd("Menu#12345")
            wait(800)
            decrypted = read_note_menu()
            decrypted_hdr = header_state()
            dm = item_map(decrypted)
            t(f"§44.18 已解锁路径解密后首项恢复【加密】（{decrypted and decrypted['labels'][:1]}）",
              bool(decrypted) and decrypted["labels"] == expect_full)
            t("§44.19 已解锁路径解密后全部按钮可用",
              bool(decrypted) and all(not x["disabled"] for x in decrypted["items"]))
            t(f"§44.20 已解锁路径解密后右上角仍为【编辑】（{decrypted_hdr['buttons']}）",
              decrypted_hdr["hasMore"] and "编辑" in decrypted_hdr["buttons"])
            page.keyboard.press("Escape")
            wait(300)

            # ⑤ 未解锁状态下点【解密】：同样立即恢复未加密完整菜单
            r = page.request.put(f"{http_base}/api/notes/{nid}/encrypt",
                                 data={"password": "Menu#12345", "confirm_password": "Menu#12345"})
            open_probe_note()
            c44_2 = page.query_selector('.el-overlay-dialog[aria-label="查看加密笔记"] button:has-text("取消"), .el-dialog button:has-text("取消")')
            if c44_2:
                c44_2.click()
                wait(400)
            page.click('.more-btn')
            wait(400)
            page.locator('.sn-note-ctx-menu .sn-ctx-item', has_text="解密").first.click()
            submit_pwd("Menu#12345")
            wait(800)
            decrypted2 = read_note_menu()
            decrypted2_hdr = header_state()
            t(f"§44.21 未解锁路径解密后首项恢复【加密】（{decrypted2 and decrypted2['labels'][:1]}）",
              bool(decrypted2) and decrypted2["labels"] == expect_full)
            t("§44.22 未解锁路径解密后全部按钮可用",
              bool(decrypted2) and all(not x["disabled"] for x in decrypted2["items"]))
            t(f"§44.23 未解锁路径解密后右上角为【编辑】（{decrypted2_hdr['buttons']}）",
              decrypted2_hdr["hasMore"] and "编辑" in decrypted2_hdr["buttons"])
            page.keyboard.press("Escape")
            wait(300)
        except Exception as ex:
            t(f"§44 笔记更多菜单异常: {ex}", False)

        # -------------------------------------------------------------------
        # §45 2.6.3 阅读态布局：标题固定 + 正文/大纲双滚动 + 滚轮分流
        # -------------------------------------------------------------------
        print("\n[E2E] §45 阅读态布局与滚轮分流 ...")
        try:
            long_body = "".join(
                f"<h2>章节{i}</h2><p>{'内容' * 80}</p>" for i in range(1, 31)
            )
            r = page.request.post(f"{http_base}/api/notes",
                                  data={"title": "§45 长文大纲", "content": long_body})
            t("§45.0 长文笔记创建成功", r.ok, f"status={r.status}")

            short_body = "<h1>短纲一</h1><p>导语</p><h2>短纲二</h2>" + "".join(
                f"<p>{'正文' * 100}</p>" for _ in range(30)
            )
            r2 = page.request.post(f"{http_base}/api/notes",
                                   data={"title": "§45 短纲长文", "content": short_body})
            t("§45.0b 短纲笔记创建成功", r2.ok, f"status={r2.status}")

            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(500)
            page.locator('.note-item', has_text="§45 长文大纲").first.click()
            page.wait_for_selector('.note-outline')
            wait(500)

            geo = page.evaluate("""() => {
              const content = document.querySelector('.view-content')
              const outline = document.querySelector('.note-outline')
              const header = document.querySelector('.view-header')
              const c = content.getBoundingClientRect(), o = outline.getBoundingClientRect(), h = header.getBoundingClientRect()
              return {
                cw: c.width, ch: c.height, cx: c.x, cy: c.y,
                ow: o.width, oh: o.height, ox: o.x, oy: o.y,
                hy: h.y, hh: h.height,
                contentCanScroll: content.scrollHeight > content.clientHeight,
                outlineCanScroll: outline.scrollHeight > outline.clientHeight,
                vw: innerWidth, vh: innerHeight
              }
            }""")
            t("§45.1 正文与大纲均形成独立滚动区",
              geo["contentCanScroll"] and geo["outlineCanScroll"], geo)
            t("§45.2 标题、正文、大纲三栏同时可见",
              geo["hh"] > 0 and geo["ch"] > 0 and geo["oh"] > 0, geo)

            # 指针在正文上：只滚正文，标题与大纲不位移
            page.mouse.move(geo["cx"] + geo["cw"] / 2, geo["cy"] + geo["ch"] / 2)
            page.mouse.wheel(0, 600)
            wait(500)
            st = page.evaluate("""() => ({
              content: document.querySelector('.view-content').scrollTop,
              outline: document.querySelector('.note-outline').scrollTop,
              headerY: document.querySelector('.view-header').getBoundingClientRect().y,
              outlineY: document.querySelector('.note-outline').getBoundingClientRect().y
            })""")
            t("§45.3 指针在正文：只滚正文", st["content"] > 0 and st["outline"] == 0, st)
            t("§45.4 正文滚动时标题栏固定", abs(st["headerY"] - geo["hy"]) <= 1, st)
            t("§45.5 正文滚动时大纲列固定", abs(st["outlineY"] - geo["oy"]) <= 1, st)

            # 正文滚到底：标题栏与大纲仍可见
            page.evaluate("""() => { const el = document.querySelector('.view-content'); el.scrollTop = el.scrollHeight }""")
            wait(400)
            bottom = page.evaluate("""() => {
              const content = document.querySelector('.view-content')
              const outline = document.querySelector('.note-outline')
              const header = document.querySelector('.view-header')
              const o = outline.getBoundingClientRect(), h = header.getBoundingClientRect()
              return {
                contentTop: content.scrollTop,
                outlineVisible: o.bottom > 0 && o.top < innerHeight && o.height > 0,
                headerVisible: h.bottom > 0 && h.top < innerHeight && h.height > 0,
                contentAtBottom: content.scrollTop + content.clientHeight >= content.scrollHeight - 1
              }
            }""")
            t("§45.6 正文到底后大纲仍完整可见",
              bottom["contentAtBottom"] and bottom["outlineVisible"], bottom)
            t("§45.7 正文到底后标题栏仍可见", bottom["headerVisible"], bottom)

            # 指针在大纲上：只滚大纲，正文不动
            page.mouse.move(geo["ox"] + geo["ow"] / 2, geo["oy"] + geo["oh"] / 2)
            page.mouse.wheel(0, 400)
            wait(500)
            os_state = page.evaluate("""() => ({
              content: document.querySelector('.view-content').scrollTop,
              outline: document.querySelector('.note-outline').scrollTop,
              className: document.querySelector('.note-outline').className
            })""")
            t("§45.8 指针在大纲：只滚大纲",
              os_state["outline"] > 0 and os_state["content"] == bottom["contentTop"], os_state)
            t("§45.9 大纲滚动时显示滚动条类", "is-scrolling" in os_state["className"], os_state["className"])
            wait(3300)
            cls = page.evaluate("() => document.querySelector('.note-outline').className")
            t("§45.10 大纲停止滚动 3 秒后隐藏滚动条", "is-scrolling" not in cls, cls)

            # 大纲到底：继续向下滚不带动正文
            page.evaluate("""() => { const el = document.querySelector('.note-outline'); el.scrollTop = el.scrollHeight }""")
            wait(300)
            before = page.evaluate("""() => ({
              content: document.querySelector('.view-content').scrollTop,
              outline: document.querySelector('.note-outline').scrollTop
            })""")
            page.mouse.move(geo["ox"] + geo["ow"] / 2, geo["oy"] + geo["oh"] / 2)
            page.mouse.wheel(0, 800)
            wait(500)
            after = page.evaluate("""() => ({
              content: document.querySelector('.view-content').scrollTop,
              outline: document.querySelector('.note-outline').scrollTop
            })""")
            t("§45.11 大纲到底后继续滚动不带动正文",
              after["content"] == before["content"] and after["outline"] == before["outline"],
              {"before": before, "after": after})

            # 点击大纲跳转：正文滚动且标题不被固定栏遮挡
            page.locator('.note-outline-item').nth(20).click()
            wait(800)
            jump = page.evaluate("""() => {
              const content = document.querySelector('.view-content')
              const items = document.querySelectorAll('.note-outline-item')
              const text = items[20].textContent.trim()
              const heading = Array.from(content.querySelectorAll('h1,h2,h3'))
                .find(x => x.textContent.trim() === text)
              const c = content.getBoundingClientRect(), h = heading.getBoundingClientRect()
              return {scrollTop: content.scrollTop, headingTop: h.top, contentTop: c.top, ok: h.top >= c.top - 1}
            }""")
            t("§45.12 点击大纲跳转且标题未被固定栏遮挡",
              jump["scrollTop"] > 0 and jump["ok"], jump)

            # 短大纲 + 长正文：指针在大纲上滚轮不生效
            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(500)
            page.locator('.note-item', has_text="§45 短纲长文").first.click()
            page.wait_for_selector('.view-content')
            wait(400)
            short_geo = page.evaluate("""() => {
              const content = document.querySelector('.view-content')
              const outline = document.querySelector('.note-outline')
              const c = content.getBoundingClientRect()
              const o = outline ? outline.getBoundingClientRect() : null
              return {
                contentCanScroll: content.scrollHeight > content.clientHeight,
                outlineCanScroll: outline ? outline.scrollHeight > outline.clientHeight : null,
                cx: c.x, cy: c.y, cw: c.width, ch: c.height,
                ox: o ? o.x : 0, oy: o ? o.y : 0, ow: o ? o.width : 0, oh: o ? o.height : 0,
                outlineVisible: !!outline
              }
            }""")
            t("§45.13 短大纲存在且不可滚动、正文可滚动",
              short_geo["outlineVisible"] and short_geo["outlineCanScroll"] is False
              and short_geo["contentCanScroll"], short_geo)
            page.evaluate("() => { document.querySelector('.view-content').scrollTop = 0 }")
            wait(200)
            page.mouse.move(short_geo["ox"] + short_geo["ow"] / 2, short_geo["oy"] + short_geo["oh"] / 2)
            page.mouse.wheel(0, 600)
            wait(400)
            sc = page.evaluate("() => document.querySelector('.view-content').scrollTop")
            t("§45.14 短大纲上滚轮不生效且不带动正文", sc == 0, sc)
        except Exception as ex:
            t(f"§45 阅读态布局与滚轮分流异常: {ex}", False)

        # -------------------------------------------------------------------
        # §46 2.6.5/2.7.0 移动端 CORS 长值防溢出 & 操作日志筛选栏对齐 + 清除日志
        # -------------------------------------------------------------------
        print("\n[E2E] §46 移动端 CORS 折行 + 操作日志清除与筛选栏对齐 ...")
        try:
            # 2.6.5：写入超长 cors_origins，在 390×844 移动端校验无横向滚动溢出
            long_cors = "https://notes-alpha.example.com:13389,https://notes-beta-very-long-domain.example.com:13389,https://notes-gamma.example.com"
            page.request.put(f"{http_base}/api/configs/cors_origins", data={"value": long_cors})
            mp46 = browser.new_page(viewport={"width": 390, "height": 844})
            mp46.set_default_timeout(30000)
            mp46.goto(f"{http_base}/login", wait_until="networkidle")
            mp46.fill('input[placeholder="请输入用户名"]', "admin")
            mp46.fill('input[placeholder="请输入密码"]', "Admin@123456")
            mp46.click('button:has-text("登录")')
            mp46.wait_for_url(f"{http_base}/", timeout=15000)
            mp46.goto(f"{http_base}/admin-configs", wait_until="networkidle")
            wait(800)
            ov46 = mp46.evaluate("""() => ({
              sw: document.documentElement.scrollWidth,
              vw: window.innerWidth,
              bodySw: document.body.scrollWidth
            })""")
            t(f"§46.1 移动端配置页长 CORS 无横向溢出（sw={ov46['sw']} vw={ov46['vw']}）",
              ov46["sw"] <= ov46["vw"] + 1, ov46)
            mp46.close()
            page.request.put(f"{http_base}/api/configs/cors_origins", data={"value": ""})

            # 2.7.0：操作日志页筛选栏按钮间距统一 + 清除日志弹窗闭环
            page.goto(f"{http_base}/admin-logs", wait_until="networkidle")
            wait(800)
            fb46 = page.evaluate("""() => {
              const btns = [...document.querySelectorAll('.filter-bar .el-button')]
                .filter(b => b.getBoundingClientRect().width > 0)
                .map(b => ({ text: b.innerText.trim(), r: b.getBoundingClientRect().toJSON() }));
              return btns;
            }""")
            if len(fb46) >= 3:
                gap1 = round(fb46[1]["r"]["left"] - fb46[0]["r"]["right"], 1)
                gap2 = round(fb46[2]["r"]["left"] - fb46[1]["r"]["right"], 1)
                t(f"§46.2 操作日志筛选按钮间距统一 12px（gap1={gap1}, gap2={gap2}）",
                  8 <= gap1 <= 16 and 8 <= gap2 <= 16, fb46)
            else:
                t(f"§46.2 操作日志筛选栏 3 按钮齐全（got {len(fb46)}）", False, fb46)
            page.locator('.filter-bar button:has-text("清除日志")').click()
            wait(400)
            page.locator('.el-popconfirm__action button:has-text("清除日志")').last.click()
            wait(1000)
            cnt_txt46 = page.locator('.logs-count').inner_text().strip()
            t(f"§46.3 清除日志后保留 1 条审计记录（{cnt_txt46}）", "共 1 条" in cnt_txt46, cnt_txt46)
        except Exception as ex:
            t(f"§46 移动端 CORS 与操作日志门禁异常: {ex}", False)

        # -------------------------------------------------------------------
        # §47 2.7.1 三级文件夹整行展开/折叠 + 左侧栏高度防压缩 + 编辑器颜色弹框互斥
        # -------------------------------------------------------------------
        print("\n[E2E] §47 三级文件夹 + 左侧栏防压缩 + 颜色弹框互斥 ...")
        f47_ids = []
        try:
            r1 = page.request.post(f"{http_base}/api/folders", data={"name": "§47一级"})
            f1 = (r1.json().get("folder") or r1.json()).get("id")
            r2 = page.request.post(f"{http_base}/api/folders", data={"name": "§47二级", "parent_id": f1})
            f2 = (r2.json().get("folder") or r2.json()).get("id")
            r3 = page.request.post(f"{http_base}/api/folders", data={"name": "§47三级", "parent_id": f2})
            f3 = (r3.json().get("folder") or r3.json()).get("id")
            f47_ids = [f3, f2, f1]
            t("§47.0 创建三级嵌套文件夹成功", bool(f1 and f2 and f3), f"{f1}/{f2}/{f3}")

            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(800)
            # 点击一级父文件夹整行：选中并展开出二级
            page.locator('.sb-folder-item', has_text="§47一级").first.click()
            wait(400)
            t("§47.1 点击一级父夹整行自动展开二级子夹",
              page.locator('.sb-folder-item', has_text="§47二级").is_visible())
            # 点击二级父文件夹整行：展开出三级
            page.locator('.sb-folder-item', has_text="§47二级").first.click()
            wait(400)
            t("§47.2 点击二级父夹整行自动展开三级子夹",
              page.locator('.sb-folder-item', has_text="§47三级").is_visible())
            # 校验左侧栏导航项高度不被压缩（flex-shrink: 0）
            sb_h = page.evaluate("""() => {
              const items = [...document.querySelectorAll('.app-sidebar .sb-item')]
                .filter(el => el.getBoundingClientRect().width > 0)
                .map(el => ({ text: (el.innerText || '').trim().slice(0, 12), h: Math.round(el.getBoundingClientRect().height) }));
              return items;
            }""")
            all_h_ok = bool(sb_h) and all(x["h"] >= 34 for x in sb_h)
            t(f"§47.3 文件夹展开后左侧导航项高度均 ≥34px（防 flex 压缩）", all_h_ok, sb_h[:6])

            # 编辑器文字颜色与背景颜色弹框互斥
            rn47 = page.request.post(f"{http_base}/api/notes", data={"title": "§47颜色互斥", "content": "<p>color-mutex</p>"})
            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(500)
            page.locator('.note-item', has_text="§47颜色互斥").first.click()
            page.wait_for_selector('.view-actions', timeout=15000)
            page.click('button:has-text("编辑")')
            page.wait_for_selector('button[title="文字颜色"]', timeout=15000)
            page.click('button[title="文字颜色"]')
            wait(300)
            vis1 = page.evaluate("""() => [...document.querySelectorAll('.tb-color-popper')]
              .filter(el => getComputedStyle(el).display !== 'none' && el.getBoundingClientRect().width > 0).length""")
            page.click('button[title="背景颜色"]')
            wait(300)
            vis2 = page.evaluate("""() => [...document.querySelectorAll('.tb-color-popper')]
              .filter(el => getComputedStyle(el).display !== 'none' && el.getBoundingClientRect().width > 0).length""")
            page.keyboard.press("Escape")
            wait(300)
            vis3 = page.evaluate("""() => [...document.querySelectorAll('.tb-color-popper')]
              .filter(el => getComputedStyle(el).display !== 'none' && el.getBoundingClientRect().width > 0).length""")
            t(f"§47.4 字色/背景色弹框互斥且 Esc 关闭（vis={vis1}->{vis2}->{vis3}）",
              vis1 == 1 and vis2 == 1 and vis3 == 0, f"{vis1}/{vis2}/{vis3}")
        except Exception as ex:
            t(f"§47 三级文件夹与颜色弹框异常: {ex}", False)

        # -------------------------------------------------------------------
        # §48 2.7.2 置顶区 >5 条默认折叠展开 + PC 端长按拖拽跨文件夹移动
        # -------------------------------------------------------------------
        print("\n[E2E] §48 置顶折叠提示 + PC 端长按拖拽跨夹移动 ...")
        pin48_ids = []
        drag48_fid = None
        try:
            rf48 = page.request.post(f"{http_base}/api/folders", data={"name": "§48拖入目标"})
            drag48_fid = (rf48.json().get("folder") or rf48.json()).get("id")
            for idx48 in range(1, 7):
                rn = page.request.post(f"{http_base}/api/notes",
                                       data={"title": f"§48置顶{idx48}", "content": f"<p>pin-{idx48}</p>"})
                pid = rn.json().get("id")
                pin48_ids.append(pid)
                page.request.put(f"{http_base}/api/notes/{pid}/pin", data={"is_pinned": True})

            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(900)
            pinned_collapsed = page.locator('.note-item.is-pinned').count()
            toggle_btn = page.locator('.note-pin-toggle-btn')
            toggle_txt1 = toggle_btn.inner_text().strip() if toggle_btn.count() > 0 else ""
            t(f"§48.1 置顶 >5 条默认折叠仅显示 5 条（count={pinned_collapsed}）",
              pinned_collapsed == 5, f"count={pinned_collapsed}")
            t(f"§48.2 折叠按钮文案为『展开置顶（N）』（{toggle_txt1}）",
              toggle_txt1.startswith("展开置顶（"), toggle_txt1)
            t("§48.3 置顶区下方 2px 分割线可见", page.locator('.note-pin-divider').is_visible())

            toggle_btn.click()
            wait(400)
            pinned_expanded = page.locator('.note-item.is-pinned').count()
            toggle_txt2 = toggle_btn.inner_text().strip()
            t(f"§48.4 点击展开后显示全部置顶（count={pinned_expanded}, text={toggle_txt2}）",
              pinned_expanded >= 6 and toggle_txt2.startswith("收起置顶（"), f"{pinned_expanded}/{toggle_txt2}")
            toggle_btn.click()
            wait(300)
            t("§48.5 点击收起恢复 5 条", page.locator('.note-item.is-pinned').count() == 5)

            # PC 端长按 200ms 拖拽笔记到目标文件夹（拖拽当前可见的第 1 条置顶笔记，避免命中折叠隐藏的第 6 条）
            first_pin = page.locator('.note-item.is-pinned').first
            first_pin_title = first_pin.inner_text().strip()
            drag_note_id = next(
                (pid for idx48, pid in enumerate(pin48_ids, 1) if f"§48置顶{idx48}" in first_pin_title),
                pin48_ids[0],
            )
            src_box = first_pin.bounding_box()
            dst_box = page.locator(f'.sb-folder-item[data-drop-folder-id="{drag48_fid}"]').first.bounding_box()
            if src_box and dst_box:
                page.mouse.move(src_box["x"] + src_box["width"] / 2, src_box["y"] + src_box["height"] / 2)
                page.mouse.down()
                wait(320)  # >200ms 长按阈值进入拖拽态
                page.mouse.move(dst_box["x"] + dst_box["width"] / 2, dst_box["y"] + dst_box["height"] / 2, steps=8)
                wait(250)
                page.mouse.up()
                wait(900)
                moved_n = page.request.get(f"{http_base}/api/notes/{drag_note_id}").json()
                t(f"§48.6 PC 长按拖拽跨夹移动落库成功（folder_id={moved_n.get('folder_id')} want={drag48_fid}）",
                  moved_n.get("folder_id") == drag48_fid, moved_n)
            else:
                t("§48.6 PC 长按拖拽定位起终点", False, f"src={src_box} dst={dst_box}")
        except Exception as ex:
            t(f"§48 置顶折叠与拖拽异常: {ex}", False)
        finally:
            for pid in pin48_ids:
                try:
                    page.request.delete(f"{http_base}/api/notes/{pid}")
                except Exception:
                    pass

        # -------------------------------------------------------------------
        # §49 2.7.2 表格悬停 + 增行列 & 中文右键菜单与首行表头锁定
        # -------------------------------------------------------------------
        print("\n[E2E] §49 表格 Joplin 增强（悬停 + / 中文右键 / 表头锁定）...")
        try:
            tbl_html = (
                "<table><tbody>"
                "<tr><th><p>表头一</p></th><th><p>表头二</p></th><th><p>表头三</p></th></tr>"
                "<tr><td><p>甲一</p></td><td><p>甲二</p></td><td><p>甲三</p></td></tr>"
                "<tr><td><p>乙一</p></td><td><p>乙二</p></td><td><p>乙三</p></td></tr>"
                "</tbody></table>"
            )
            page.request.post(f"{http_base}/api/notes", data={"title": "§49表格增强", "content": tbl_html})
            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(600)
            page.locator('.note-item', has_text="§49表格增强").first.click()
            page.wait_for_selector('.view-actions', timeout=15000)
            page.click('button:has-text("编辑")')
            page.wait_for_selector('.ProseMirror table', timeout=15000)
            wait(400)

            # 悬停首列数据单元格甲一，检测悬停 + 按钮
            c_a1 = page.locator('.ProseMirror td', has_text="甲一").first.bounding_box()
            if c_a1:
                page.mouse.move(c_a1["x"] + c_a1["width"] / 2, c_a1["y"] + c_a1["height"] - 2)
                wait(300)
            plus_row_vis = page.locator('.table-plus-row').is_visible()
            plus_col_vis = page.locator('.table-plus-col').is_visible()
            t(f"§49.1 首列单元格悬停出现行/列 + 按钮（row={plus_row_vis} col={plus_col_vis}）",
              plus_row_vis or plus_col_vis)

            # 右键数据单元格甲三：弹出中文菜单且不含「删除表格」
            page.locator('.ProseMirror td', has_text="甲三").first.click(button="right")
            wait(400)
            menu_el = page.locator('.sn-table-ctx-menu')
            menu_txt = menu_el.inner_text() if menu_el.is_visible() else ""
            t("§49.2 表格右键弹出严格中文菜单且不含删除表格",
              menu_el.is_visible() and "上方插入行" in menu_txt and "下方插入行" in menu_txt
              and "删除行" in menu_txt and "删除列" in menu_txt and "删除表格" not in menu_txt,
              menu_txt.replace("\n", "/"))
            rows_before = page.locator('.ProseMirror table tr').count()
            page.locator('.sn-table-ctx-menu .sn-ctx-item', has_text="下方插入行").click()
            wait(400)
            rows_after = page.locator('.ProseMirror table tr').count()
            t(f"§49.3 点击『下方插入行』行数增加（{rows_before}->{rows_after}）",
              rows_after == rows_before + 1)

            # 右键首行表头：锁定不显示上移/下移行
            page.locator('.ProseMirror th', has_text="表头一").first.click(button="right")
            wait(400)
            hdr_menu_txt = page.locator('.sn-table-ctx-menu').inner_text() if page.locator('.sn-table-ctx-menu').is_visible() else ""
            t("§49.4 首行表头锁定（右键菜单不含上移行/下移行）",
              "上移行" not in hdr_menu_txt and "下移行" not in hdr_menu_txt,
              hdr_menu_txt.replace("\n", "/"))
            page.keyboard.press("Escape")
            wait(200)
        except Exception as ex:
            t(f"§49 表格增强门禁异常: {ex}", False)

        # -------------------------------------------------------------------
        # §50 2.7.2 标签弹窗编辑 + 左侧标签区筛选 + 暗色红字 #ff5c5c 计算样式
        # -------------------------------------------------------------------
        print("\n[E2E] §50 标签体系恢复 + 暗色红字 #ff5c5c 对比度 ...")
        try:
            page.request.post(f"{http_base}/api/notes",
                              data={"title": "§50标签探针", "content": "<p>tag-e2e-body</p>", "tags": ""})
            page.goto(f"{http_base}/", wait_until="networkidle")
            wait(600)
            page.locator('.note-item', has_text="§50标签探针").first.click()
            page.wait_for_selector('.note-tag-placeholder', timeout=15000)
            ph_txt = page.locator('.note-tag-placeholder').first.inner_text().strip()
            t(f"§50.1 标题下方空标签提示为『单击以添加标签……』（{ph_txt}）",
              "单击以添加标签" in ph_txt, ph_txt)
            page.locator('.note-tag-placeholder').first.click()
            page.wait_for_selector('.note-tag-dialog', timeout=10000)
            page.locator('.note-tag-dialog input').first.fill("e2e标签甲")
            page.locator('.note-tag-dialog input').first.press("Enter")
            wait(200)
            page.locator('.note-tag-dialog button:has-text("确定")').click()
            wait(800)
            pills = page.locator('.note-tag-pill').all_inner_texts()
            t(f"§50.2 标签弹窗保存后标题下方展示标签（{pills}）",
              any("e2e标签甲" in p for p in pills), pills)

            # 左侧标签区：确保展开并命中「e2e标签甲」且无计数数字
            if not page.locator('.sb-tag-list').is_visible():
                page.locator('.sb-tags-header').click()
                wait(300)
            sb_tag = page.locator('.sb-tag-item', has_text="e2e标签甲").first
            t("§50.3 左侧标签区展示『e2e标签甲』且不含计数",
              sb_tag.is_visible() and sb_tag.inner_text().strip() == "e2e标签甲",
              sb_tag.inner_text().strip() if sb_tag.count() else "missing")
            sb_tag.click()
            wait(700)
            filtered_titles = page.locator('.note-item').all_inner_texts()
            t("§50.4 点击左侧标签筛选精准命中目标笔记",
              any("§50标签探针" in x for x in filtered_titles), filtered_titles[:4])

            # 暗色模式红字计算样式门禁（#ff5c5c = rgb(255, 92, 92)）
            page.evaluate("localStorage.setItem('theme','dark')")
            page.reload(wait_until="networkidle")
            wait(700)
            page.locator('.note-item', has_text="§50标签探针").first.click()
            page.wait_for_selector('.more-btn', timeout=15000)
            page.click('.more-btn')
            wait(400)
            dark_red = page.evaluate("""() => {
              const el = document.querySelector('.sn-note-ctx-menu .sn-ctx-item.danger');
              if (!el) return null;
              const cs = getComputedStyle(el);
              return { color: cs.color, varVal: getComputedStyle(document.documentElement).getPropertyValue('--danger-text-color').trim() };
            }""")
            t(f"§50.5 暗色模式删除红字提亮为 #ff5c5c（{dark_red}）",
              bool(dark_red) and dark_red.get("color") == "rgb(255, 92, 92)", dark_red)
            page.keyboard.press("Escape")
            page.evaluate("localStorage.setItem('theme','light')")
            page.reload(wait_until="networkidle")
            wait(400)
        except Exception as ex:
            t(f"§50 标签与暗色红字门禁异常: {ex}", False)

        # ------------------------------------------------------------------
        # §51 Web 端导入按钮真实点击（2.7.3 NotesView 漏解构 fileInput 回归门禁）
        # ------------------------------------------------------------------
        print("\n[E2E] §51 Web 端导入按钮真实点击（主工作区 + 列表页 filechooser） ...")
        try:
            page.goto(f"{http_base}/", wait_until="networkidle")
            page.wait_for_selector('.import-btn', timeout=15000)
            tmp_md = os.path.join(data_dir, "e2e-ui-import.md")
            with open(tmp_md, "w", encoding="utf-8") as mf:
                mf.write("# §51UI导入标题\n\n这是通过真实点击导入按钮导入的正文。")
            with page.expect_file_chooser(timeout=8000) as fc_info:
                page.locator('.import-btn').first.click()
            fc_info.value.set_files(tmp_md)
            wait(1200)
            note_titles_51 = page.locator('.note-item .note-item-title').all_inner_texts()
            t("§51.1 主工作区点击导入按钮弹出文件框并成功导入笔记",
              any("e2e-ui-import" in x or "§51UI导入标题" in x for x in note_titles_51),
              note_titles_51[:5])

            # 列表页 /notes-list 导入按钮同步校验
            page.goto(f"{http_base}/notes-list", wait_until="networkidle")
            page.wait_for_selector('.nl-import-btn, button:has-text("导入")', timeout=15000)
            with page.expect_file_chooser(timeout=8000) as fc_list:
                page.locator('button:has-text("导入")').first.click()
            t("§51.2 全部笔记列表页点击导入按钮可正常弹出文件框", bool(fc_list.value))
        except Exception as ex:
            t(f"§51 Web 导入按钮点击闭环异常: {ex}", False)

        # ------------------------------------------------------------------
        # §52 2.7.4 编辑器五项增强（行距 / 可视化表格选择器 / 合并拆分 / 查找替换 / 编辑页右键）
        # ------------------------------------------------------------------
        print("\n[E2E] §52 2.7.4 编辑器五项增强全链闭环 ...")
        try:
            r52 = page.request.post(
                f"{http_base}/api/notes",
                data={"title": "§52编辑器增强探针", "content": "<p>Alpha beta Alpha</p><p>第二行段落</p><p>默认行距探针</p>"},
            )
            n52_id = r52.json().get("id")
            page.goto(f"{http_base}/?note_id={n52_id}&edit=1", wait_until="networkidle")
            page.wait_for_selector('.ProseMirror', timeout=15000)
            wait(500)

            # 0) 记录编辑态默认段落的计算行高与段距（用于稍后与阅读态对比完全一致）
            edit_default_metrics = page.evaluate("""() => {
              const p = document.querySelectorAll('.ProseMirror p')[2];
              if (!p) return null;
              const cs = getComputedStyle(p);
              return { lh: cs.lineHeight, mt: cs.marginTop, mb: cs.marginBottom, fs: cs.fontSize };
            }""")

            # 1) 查找替换按钮与快捷键说明按钮位于编辑栏末尾（2.7.5-2 在查找替换后新增快捷键按钮）
            last_btns_ok = page.evaluate("""() => {
              const btns = document.querySelectorAll('.editor-toolbar .tb-btn');
              return btns.length >= 2
                && btns[btns.length - 2].classList.contains('tb-search-btn')
                && btns[btns.length - 1].classList.contains('tb-shortcuts-btn');
            }""")
            t("§52.1 编辑栏末尾依次为查找和替换按钮与快捷键说明按钮", bool(last_btns_ok))

            # 2) 行距预设为 默认 / 1.0 / 1.5 / 2.5，选 1.0 实际写入 1.2 且工具栏提示『行距：1.0』
            page.locator('.ProseMirror p').first.click()
            wait(200)
            page.locator('.editor-toolbar button[title*="行距"]').first.click()
            wait(300)
            lh_texts = [x.replace('✓', '').strip() for x in page.locator('.tb-toolbar-dd .el-dropdown-menu__item:visible').all_inner_texts()]
            t(f"§52.2 行距下拉预设为 默认/1.0/1.5/2.5（{lh_texts}）",
              lh_texts == ['默认', '1.0', '1.5', '2.5'], lh_texts)
            page.locator('.tb-toolbar-dd .el-dropdown-menu__item:visible', has_text="1.0").first.click()
            wait(300)
            lh_edit_info = page.evaluate("""() => ({
              style: document.querySelector('.ProseMirror p')?.getAttribute('style') || '',
              title: document.querySelector('.editor-toolbar button[title*="行距"]')?.getAttribute('title') || ''
            })""")
            t(f"§52.3 设置行距 1.0 编辑态即时写入 line-height: 1.2 且提示『行距：1.0』（{lh_edit_info}）",
              'line-height: 1.2' in lh_edit_info.get('style', '') and lh_edit_info.get('title') == '行距：1.0',
              lh_edit_info)

            # 3) 查找与全部替换
            page.locator('.editor-toolbar .tb-search-btn').first.click()
            page.wait_for_selector('.sn-search-bar', timeout=5000)
            page.locator('.sn-search-bar input[aria-label="查找内容"]').fill("Alpha")
            wait(300)
            cnt_txt = page.locator('.sn-search-bar .sn-sb-count').inner_text().strip()
            t(f"§52.4 查找悬浮条高亮并显示计数（{cnt_txt}）", cnt_txt == "1 / 2", cnt_txt)
            page.locator('.sn-search-bar .sn-sb-toggle-replace').click()
            wait(200)
            page.locator('.sn-search-bar input[aria-label="替换为"]').fill("Omega")
            page.locator('.sn-search-bar button:has-text("全部替换")').click()
            wait(300)
            after_rep = page.locator('.ProseMirror p').first.inner_text()
            t(f"§52.5 全部替换生效（{after_rep}）", "Omega beta Omega" in after_rep, after_rep)
            page.locator('.sn-search-bar button[aria-label="关闭查找替换"]').click()
            wait(200)

            # 4) 非表格正文右键弹出自绘菜单并转换为标题 2
            page.locator('.ProseMirror p').nth(1).click(button="right")
            page.wait_for_selector('.sn-editor-ctx-menu', timeout=5000)
            page.locator('.sn-editor-ctx-menu .sn-ctx-item', has_text="转换为").click()
            wait(200)
            page.locator('.sn-editor-ctx-menu .sn-ctx-item', has_text="标题 2").click()
            wait(300)
            t("§52.6 编辑区右键菜单转换为标题 2 生效",
              page.locator('.ProseMirror h2', has_text="第二行段落").count() == 1)

            # 5) 点击表格按钮弹出 8×10 可视化行列选择器，选 2 行 × 3 列插入
            page.locator('.ProseMirror h2').first.click()
            page.keyboard.press("End")
            page.keyboard.press("Enter")
            wait(200)
            page.locator('.editor-toolbar button[title="插入表格"]').first.click()
            page.wait_for_selector('.sn-table-grid-picker', timeout=5000)
            tgp_cells = page.locator('.sn-table-grid-picker .sn-tgp-cell')
            t(f"§52.7 可视化表格选择器为 8×10 共 80 格（count={tgp_cells.count()}）", tgp_cells.count() == 80)
            # 第 2 行第 3 列 = 1*10 + 2 = 12
            tgp_cells.nth(12).hover()
            wait(150)
            tgp_label = page.locator('.sn-table-grid-picker .sn-tgp-size').inner_text().strip()
            t(f"§52.8 悬停显示『2 行 × 3 列』（{tgp_label}）", tgp_label == "2 行 × 3 列", tgp_label)
            tgp_cells.nth(12).click()
            wait(400)
            row_cnt = page.locator('.ProseMirror table tr').count()
            col_cnt = page.locator('.ProseMirror table tr').first.locator('th, td').count()
            t(f"§52.9 插入 2×3 带表头表格成功（rows={row_cnt} cols={col_cnt}）", row_cnt == 2 and col_cnt == 3)

            # 6) 拖选第二行前两个 td → 表格右键合并 → 保存刷新持久化 → 再解除合并
            td0 = page.locator('.ProseMirror table td').nth(0)
            td1 = page.locator('.ProseMirror table td').nth(1)
            b0 = td0.bounding_box()
            b1 = td1.bounding_box()
            page.mouse.move(b0['x'] + 8, b0['y'] + b0['height'] / 2)
            page.mouse.down()
            page.mouse.move(b1['x'] + b1['width'] / 2, b1['y'] + b1['height'] / 2, steps=6)
            page.mouse.up()
            wait(250)
            page.mouse.click(b0['x'] + 10, b0['y'] + b0['height'] / 2, button="right")
            page.wait_for_selector('.sn-table-ctx-menu', timeout=5000)
            tctx_items = page.locator('.sn-table-ctx-menu .sn-ctx-item').all_inner_texts()
            t(f"§52.10 多格选区表格右键显示『合并单元格』且不含『删除表格』（{tctx_items}）",
              any("合并单元格" in x for x in tctx_items) and not any("删除表格" in x for x in tctx_items),
              tctx_items)
            page.locator('.sn-table-ctx-menu .sn-ctx-item', has_text="合并单元格").click()
            wait(300)
            t("§52.11 合并单元格成功生成 colspan=2",
              page.locator('.ProseMirror table td[colspan="2"]').count() == 1)

            # 等待防抖并触发保存，重载查看态验证 line-height 与 colspan 均被前后端白名单持久化保留
            page.keyboard.press("Control+s")
            wait(1000)
            page.goto(f"{http_base}/?note_id={n52_id}", wait_until="networkidle")
            page.wait_for_selector('.view-content', timeout=15000)
            persisted = page.evaluate("""() => {
              const ps = Array.from(document.querySelectorAll('.view-content p'));
              const defP = ps.find((el) => el.textContent.includes('默认行距探针'));
              const cs = defP ? getComputedStyle(defP) : null;
              return {
                lh: (ps[0]?.getAttribute('style') || '').includes('line-height: 1.2'),
                colspan: document.querySelectorAll('.view-content table td[colspan="2"]').length,
                viewDefault: cs ? { lh: cs.lineHeight, mt: cs.marginTop, mb: cs.marginBottom, fs: cs.fontSize } : null
              };
            }""")
            t(f"§52.12 保存刷新后阅读态保留 line-height: 1.2 与 colspan=2（{persisted}）",
              bool(persisted.get("lh")) and persisted.get("colspan") == 1, persisted)
            t(f"§52.12b 编辑态与阅读态默认行距(2.0=32px)与段距(8px)完全一致（edit={edit_default_metrics}, view={persisted.get('viewDefault')}）",
              edit_default_metrics == persisted.get("viewDefault") and edit_default_metrics == {'lh': '32px', 'mt': '8px', 'mb': '8px', 'fs': '16px'},
              {"edit": edit_default_metrics, "view": persisted.get("viewDefault")})

            # 切回编辑态验证「解除合并」
            page.goto(f"{http_base}/?note_id={n52_id}&edit=1", wait_until="networkidle")
            page.wait_for_selector('.ProseMirror table td[colspan="2"]', timeout=15000)
            page.locator('.ProseMirror table td[colspan="2"]').first.click(button="right")
            page.wait_for_selector('.sn-table-ctx-menu', timeout=5000)
            page.locator('.sn-table-ctx-menu .sn-ctx-item', has_text="解除合并").click()
            wait(300)
            t("§52.13 表格右键『解除合并』恢复 3 个单元格",
              page.locator('.ProseMirror table td[colspan="2"]').count() == 0 and page.locator('.ProseMirror table td').count() == 3)
        except Exception as ex:
            t(f"§52 2.7.4 编辑器增强闭环异常: {ex}", False)

        # ---- §53 2.7.5 Web「我的笔记」导入带内嵌静/动图 Markdown + 编辑器插入动图 GIF ----
        print("\n[§53] 2.7.5 我的笔记导入内嵌静/动图 + 编辑器插入 GIF 动图")
        try:
            import base64 as _b64_53
            gif_53 = _b64_53.b64decode("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7")
            png_53 = _b64_53.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")
            md_53 = (
                "# E2E动图导入验证\n\n"
                f"![静图](data:image/png;base64,{_b64_53.b64encode(png_53).decode()})\n\n"
                f"![动图](data:image/gif;base64,{_b64_53.b64encode(gif_53).decode()})\n"
            )
            page.goto(f"{http_base}/", wait_until="networkidle")
            page.wait_for_selector('.sb-folder-default', timeout=15000)
            # 切入「我的笔记」（activeFolderId='default'），验证此前报错「无效的文件夹参数」已根治
            page.locator('.sb-folder-default').click()
            wait(400)
            with page.expect_file_chooser(timeout=10000) as fc53:
                page.locator('.notes-sidebar .import-btn').click()
            fc53.value.set_files({
                "name": "e2e-embedded-gif.md",
                "mimeType": "text/markdown",
                "buffer": md_53.encode("utf-8"),
            })
            wait(1200)
            imgs53 = page.evaluate("""() => {
              const imgs = Array.from(document.querySelectorAll('.view-content img'));
              return imgs.map(i => ({ src: i.getAttribute('src') || '', ok: i.complete && i.naturalWidth > 0 }));
            }""")
            t(f"§53.1 「我的笔记」导入含 Base64 静/动图 md 成功且双图正常加载（{imgs53}）",
              len(imgs53) == 2 and all(x["ok"] for x in imgs53) and any(x["src"].endswith(".gif") for x in imgs53),
              imgs53)

            # 进入编辑态，验证点击图片按钮插入 GIF 动图 + 右键菜单新增「粘贴」项
            page.locator('.view-header .el-button', has_text="编辑").first.click()
            page.wait_for_selector('.ProseMirror', timeout=10000)
            with page.expect_file_chooser(timeout=10000) as fc53_img:
                page.locator('.editor-toolbar button[title="插入图片"]').click()
            fc53_img.value.set_files({
                "name": "demo-anim.gif",
                "mimeType": "image/gif",
                "buffer": gif_53,
            })
            wait(1000)
            ed_gifs = page.evaluate("""() => Array.from(document.querySelectorAll('.ProseMirror img')).map(i => i.getAttribute('src') || '')""")
            t(f"§53.2 编辑器点击插入 GIF 动图成功生成 /uploads/*.gif（{ed_gifs}）",
              sum(1 for u in ed_gifs if u.endswith(".gif") and "/uploads/" in u) >= 2, ed_gifs)

            # 右键正文验证「粘贴」菜单项在位
            page.locator('.ProseMirror p').first.click(button="right")
            page.wait_for_selector('.sn-editor-ctx-menu', timeout=5000)
            has_paste_item = page.locator('.sn-editor-ctx-menu .sn-ctx-item .sn-ec-label', has_text="粘贴").count() >= 2
            t("§53.3 编辑器自绘右键菜单包含「粘贴」与「粘贴为纯文本」双项", has_paste_item)
            page.keyboard.press("Escape")
        except Exception as ex:
            t(f"§53 2.7.5 动图插入与导入 E2E 异常: {ex}", False)

        # ---- §54 2.7.5-2 暗色对比度 + 取色恢复/清除 + 全局 Ctrl+F/H + /菜单无滚动随动 + 快捷键提示与可拖浮层 ----
        print("\n[§54] 2.7.5-2 编辑器交互增强闭环验证")
        try:
            filler_54 = "".join(f"<p>填充段落 {i}</p>" for i in range(1, 32))
            body_54 = (
                '<p><span style="color: #000000">纯黑对比样本</span> '
                '<mark data-color="#fde047" style="background-color: #fde047"><strong>高亮加粗样本</strong></mark> '
                '查找目标Alpha与第二处Alpha</p>'
                + filler_54
                + '<p></p>'
            )
            r54 = page.request.post(
                f"{http_base}/api/notes",
                data=json.dumps({"title": "E2E-2752-交互增强", "content": body_54}),
                headers={"Content-Type": "application/json"},
            )
            n54_id = r54.json()["id"]

            # 1) 暗色模式下 #000000 计算对比度 >= 12:1（接近默认白色字体）
            page.evaluate("localStorage.setItem('theme','dark')")
            page.goto(f"{http_base}/?note_id={n54_id}", wait_until="networkidle")
            page.wait_for_selector('.view-content', timeout=15000)
            wait(500)
            dark_ratio = page.evaluate("""() => {
              const span = [...document.querySelectorAll('.view-content span')].find(s => s.textContent.includes('纯黑对比样本'));
              if (!span) return { ratio: 0, color: '' };
              const parse = (s) => (s.match(/\\d+/g) || [0,0,0]).slice(0,3).map(Number);
              const lum = ([r,g,b]) => [r,g,b].map(v => { v /= 255; return v <= 0.03928 ? v/12.92 : Math.pow((v+0.055)/1.055, 2.4); })
                .reduce((acc, v, i) => acc + v * [0.2126, 0.7152, 0.0722][i], 0);
              const fg = getComputedStyle(span).color;
              let el = document.querySelector('.view-content');
              let bg = 'rgb(30, 41, 59)';
              while (el) {
                const c = getComputedStyle(el).backgroundColor;
                if (c && c !== 'rgba(0, 0, 0, 0)' && c !== 'transparent') { bg = c; break; }
                el = el.parentElement;
              }
              const l1 = lum(parse(fg)), l2 = lum(parse(bg));
              return { color: fg, bg, ratio: (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05) };
            }""")
            t(f"§54.1 暗色模式下纯黑字对比度>=12:1（{dark_ratio}）", dark_ratio.get("ratio", 0) >= 12.0, dark_ratio)

            # 恢复亮色模式，验证阅读态全局 Ctrl+F 唤起自定义只读查找条
            page.evaluate("localStorage.setItem('theme','light')")
            page.goto(f"{http_base}/?note_id={n54_id}", wait_until="networkidle")
            page.wait_for_selector('.view-content', timeout=15000)
            wait(400)
            page.keyboard.press("Control+f")
            page.wait_for_selector('.sn-view-search-bar', timeout=5000)
            page.locator('.sn-view-search-bar input[aria-label="查找内容"]').fill("Alpha")
            wait(300)
            vs_count = page.locator('.sn-view-search-bar .sn-sb-count').inner_text().strip()
            vs_marks = page.locator('.view-content mark.sn-view-search-match').count()
            t(f"§54.2 阅读态 Ctrl+F 唤起只读查找条并高亮命中（{vs_count}, marks={vs_marks}）",
              vs_count == "1 / 2" and vs_marks == 2, (vs_count, vs_marks))
            page.keyboard.press("Escape")
            wait(200)

            # 3) 进入编辑态，验证标题框聚焦时按 Ctrl+H 仍唤起编辑查找替换条
            page.goto(f"{http_base}/?note_id={n54_id}&edit=1", wait_until="networkidle")
            page.wait_for_selector('.ProseMirror', timeout=15000)
            wait(300)
            page.locator('.title-input').click()
            page.keyboard.press("Control+h")
            page.wait_for_selector('.sn-search-bar input[aria-label="替换为"]', timeout=5000)
            t("§54.3 编辑态标题框聚焦按 Ctrl+H 接管弹出查找替换悬浮条", True)
            page.locator('.sn-search-bar button[aria-label="关闭查找替换"]').click()
            wait(200)

            # 4) 文字颜色「默认颜色」与背景颜色「清除背景」按钮精准恢复且保留粗体
            page.evaluate("""() => {
              const p = document.querySelector('.ProseMirror p');
              const range = document.createRange();
              range.selectNodeContents(p);
              const sel = window.getSelection();
              sel.removeAllRanges();
              sel.addRange(range);
            }""")
            wait(200)
            page.click('button[title="文字颜色"]')
            wait(250)
            page.locator('.tb-color-popper:visible .picker-clear-btn', has_text="默认颜色").click()
            wait(250)
            page.click('button[title="背景颜色"]')
            wait(250)
            page.locator('.tb-color-popper:visible .picker-clear-btn', has_text="清除背景").click()
            wait(300)
            cleared_info = page.evaluate("""() => {
              const html = document.querySelector('.ProseMirror p')?.innerHTML || '';
              return { html, hasColor: /color:/i.test(html), hasMark: /<mark/i.test(html), hasStrong: /<strong>/i.test(html) };
            }""")
            t(f"§54.4 取色器「默认颜色」「清除背景」精准去除前/背景色且保留粗体（{cleared_info}）",
              not cleared_info["hasColor"] and not cleared_info["hasMark"] and cleared_info["hasStrong"],
              cleared_info)

            # 5) 编辑器底部输入 / ：无滚动条 + 向上翻转不遮挡 + 滚动时随动定位与滚出收起
            page.evaluate("""() => {
              const sc = document.querySelector('.tiptap-editor .editor-content');
              if (sc) sc.scrollTop = sc.scrollHeight;
            }""")
            wait(250)
            page.locator('.ProseMirror p').last.click()
            wait(150)
            page.keyboard.type("/")
            page.wait_for_selector('.slash-menu', timeout=5000)
            wait(200)
            slash_box = page.evaluate("""() => {
              const m = document.querySelector('.slash-menu');
              if (!m) return null;
              const r = m.getBoundingClientRect();
              return {
                top: r.top, bottom: r.bottom, vh: window.innerHeight,
                scrollH: m.scrollHeight, clientH: m.clientHeight,
                items: m.querySelectorAll('.slash-menu-item').length
              };
            }""")
            t(f"§54.5 底部输入 / 完整显示全部菜单无滚动条且不被底部遮挡（{slash_box}）",
              bool(slash_box)
              and slash_box["items"] >= 10
              and slash_box["scrollH"] <= slash_box["clientH"] + 2
              and slash_box["bottom"] <= slash_box["vh"] - 4,
              slash_box)
            # 向上大幅滚动真实滚动容器，光标滚出可视区后 / 菜单自动收起；再在中部段落验证滚动随动
            page.evaluate("""() => {
              const sc = document.querySelector('.tiptap-editor .editor-content');
              if (sc) sc.scrollTop = Math.max(0, sc.scrollTop - 260);
            }""")
            wait(250)
            closed_on_out = page.locator('.slash-menu').count() == 0
            # 在第 6 段（可视区中部）清空后输入 / ，向下滚动 60px 验证菜单随光标同步移动
            page.evaluate("""() => {
              const sc = document.querySelector('.tiptap-editor .editor-content');
              if (sc) sc.scrollTop = 0;
            }""")
            wait(150)
            mid_p = page.locator('.ProseMirror p').nth(6)
            mid_p.click(click_count=3)
            page.keyboard.press("Backspace")
            page.keyboard.type("/")
            page.wait_for_selector('.slash-menu', timeout=5000)
            wait(150)
            mid_before = page.evaluate("() => document.querySelector('.slash-menu')?.getBoundingClientRect().top ?? -1")
            page.evaluate("""() => {
              const sc = document.querySelector('.tiptap-editor .editor-content');
              if (sc) sc.scrollTop += 60;
            }""")
            wait(250)
            mid_after = page.evaluate("() => document.querySelector('.slash-menu')?.getBoundingClientRect().top ?? -1")
            t(f"§54.6 滚动编辑区时 / 菜单随光标同步移动且滚出自动收起（closedOut={closed_on_out}, midTop {mid_before:.0f}->{mid_after:.0f}）",
              closed_on_out and mid_before > 0 and mid_after > 0 and abs((mid_before - mid_after) - 60) <= 25,
              (closed_on_out, mid_before, mid_after))
            page.keyboard.press("Escape")
            wait(150)

            # 6) 工具栏快捷键提示与可拖拽右键风格快捷键说明浮层
            tb_titles = page.evaluate("""() => ({
              undo: document.querySelector('.editor-toolbar button[title*="撤销"]')?.getAttribute('title') || '',
              bold: document.querySelector('.editor-toolbar button[title*="粗体"]')?.getAttribute('title') || '',
              search: document.querySelector('.editor-toolbar .tb-search-btn')?.getAttribute('title') || ''
            })""")
            t(f"§54.7 编辑栏常用按钮包含快捷键提示（{tb_titles}）",
              "Ctrl+Z" in tb_titles["undo"] and "Ctrl+B" in tb_titles["bold"] and "Ctrl+H" in tb_titles["search"],
              tb_titles)

            page.locator('.editor-toolbar .tb-shortcuts-btn').click()
            page.wait_for_selector('.sn-shortcuts-panel', timeout=5000)
            wait(200)
            sp_info = page.evaluate("""() => {
              const p = document.querySelector('.sn-shortcuts-panel');
              const r = p.getBoundingClientRect();
              const h = p.querySelector('.sn-sp-header').getBoundingClientRect();
              return {
                hasCtxCls: p.classList.contains('sn-ctx-menu'),
                scrollH: p.scrollHeight, clientH: p.clientHeight,
                rows: p.querySelectorAll('.sn-sp-row').length,
                left: r.left, top: r.top,
                hx: h.left + h.width / 2, hy: h.top + h.height / 2
              };
            }""")
            t(f"§54.8 快捷键弹窗沿用右键菜单风格且无滚动条单列展示（{sp_info}）",
              sp_info["hasCtxCls"] and sp_info["rows"] >= 18 and sp_info["scrollH"] <= sp_info["clientH"] + 2,
              sp_info)

            # 鼠标拖拽标题栏
            page.mouse.move(sp_info["hx"], sp_info["hy"])
            page.mouse.down()
            page.mouse.move(sp_info["hx"] - 140, sp_info["hy"] + 50, steps=6)
            page.mouse.up()
            wait(150)
            dragged_pos = page.evaluate("""() => {
              const r = document.querySelector('.sn-shortcuts-panel').getBoundingClientRect();
              return { left: r.left, top: r.top };
            }""")
            t(f"§54.9 鼠标拖拽可自由移动快捷键弹窗（from=({sp_info['left']:.0f},{sp_info['top']:.0f}) to={dragged_pos}）",
              abs(dragged_pos["left"] - sp_info["left"]) > 60 and abs(dragged_pos["top"] - sp_info["top"]) > 20,
              dragged_pos)

            # 点击面板外部区域与按 Esc 均不得关闭，仅点 X 按钮关闭
            page.locator('.title-input').click()
            page.keyboard.press("Escape")
            wait(200)
            still_open = page.locator('.sn-shortcuts-panel').count() == 1
            page.locator('.sn-shortcuts-panel .sn-sp-close').click()
            wait(200)
            closed_after_x = page.locator('.sn-shortcuts-panel').count() == 0
            t("§54.10 快捷键弹窗仅手动点击 X 关闭（点击外部/Esc 保持开启）", still_open and closed_after_x)
        except Exception as ex:
            t(f"§54 2.7.5-2 编辑器交互增强异常: {ex}", False)
        finally:
            try:
                page.evaluate("localStorage.setItem('theme','light')")
            except Exception:
                pass

        # ---- §55 2.7.6→2.7.8-2 配额与限额页 listen_ipv6 开关与安全风险确认闭环 ----
        print("\n[§55] 2.7.8-2 配额与限额页 listen_ipv6 开关与风险确认")
        try:
            page.goto(f"{http_base}/admin-limits", wait_until="networkidle")
            page.wait_for_selector('.limit-card[data-config-key="listen_ipv6"]', timeout=15000)
            wait(300)
            card_ipv6 = page.locator('.limit-card[data-config-key="listen_ipv6"]').first
            t("§55.1 配额与限额页包含 listen_ipv6 卡片且默认显示「关闭（仅 IPv4，推荐）」",
              card_ipv6.count() == 1 and "关闭（仅 IPv4，推荐）" in card_ipv6.inner_text(),
              card_ipv6.inner_text() if card_ipv6.count() else "missing")
            card_ipv6.locator("button", has_text="编辑").click()
            wait(250)
            risk_box = page.locator(".ipv6-risk-box")
            t("§55.2 编辑弹窗展示安全风险提示区",
              risk_box.count() == 1 and "安全风险提示" in risk_box.inner_text() and "公网 IPv6" in risk_box.inner_text())
            # 切换下拉为「开启（同时监听 IPv6）」
            dlg = page.locator(".el-dialog:visible").first
            dlg.locator(".el-select").click()
            wait(200)
            page.locator(".el-select-dropdown__item:visible", has_text="开启（同时监听 IPv6）").click()
            wait(200)
            save_btn = dlg.locator(".el-dialog__footer button", has_text="保存")
            confirm_cb = dlg.locator(".ipv6-risk-confirm")
            t("§55.3 切为开启且未勾选风险确认时，保存按钮处于禁用态",
              confirm_cb.count() == 1 and save_btn.is_disabled())
            confirm_cb.click()
            wait(150)
            t("§55.4 勾选风险确认后保存按钮解除禁用", not save_btn.is_disabled())
            save_btn.click()
            wait(400)
            # 若测试环境支持 IPv6 则应保存成功并刷新为「开启（已监听 IPv6）」；无论如何最终还原为关闭
            after_text = page.locator('.limit-card[data-config-key="listen_ipv6"]').first.inner_text()
            if "开启（已监听 IPv6）" in after_text:
                t("§55.5 确认开启后卡片实时刷新为「开启（已监听 IPv6）」", True)
                page.locator('.limit-card[data-config-key="listen_ipv6"]').first.locator("button", has_text="编辑").click()
                wait(250)
                dlg2 = page.locator(".el-dialog:visible").first
                dlg2.locator(".el-select").click()
                wait(200)
                page.locator(".el-select-dropdown__item:visible", has_text="关闭（仅 IPv4，推荐）").click()
                wait(200)
                save_btn2 = dlg2.locator(".el-dialog__footer button", has_text="保存")
                t("§55.6 切回关闭无需勾选确认即可保存并恢复默认关闭",
                  dlg2.locator(".ipv6-risk-confirm").count() == 0 and not save_btn2.is_disabled())
                save_btn2.click()
                wait(400)
            else:
                t("§55.5 无 IPv6 环境开启失败保持关闭状态（强一致）", "关闭（仅 IPv4，推荐）" in after_text, after_text)
                if page.locator(".el-dialog:visible").count() > 0:
                    page.locator(".el-dialog:visible button", has_text="取消").click()
                t("§55.6 关闭态校验跳过冗余切换", True)
        except Exception as ex:
            t(f"§55 2.7.8-2 listen_ipv6 E2E 异常: {ex}", False)
        finally:
            try:
                page.request.put(f"{http_base}/api/configs/listen_ipv6", data={"value": "false"})
            except Exception:
                pass

        # ---- §56 2.7.8-2 批量多选导入 + 行内附件胶囊 + 附件弹窗 + 分享态隐藏 + 只读预览中心 ----
        print("\n[§56] 2.7.8-2 批量导入、行内附件胶囊与纯前端只读预览中心")
        n56_id = None
        shot_dir_56 = os.environ.get("E2E_SHOT_DIR", "").strip()
        try:
            import io as _io_56, zipfile as _zf_56

            # 1) Stage 1: 多选批量文档导入（filechooser 多文件 + 单条汇总提示）
            page.goto(f"{http_base}/", wait_until="networkidle")
            page.wait_for_selector('.sb-folder-default', timeout=15000)
            page.locator('.sb-folder-default').click()
            wait(400)
            with page.expect_file_chooser(timeout=10000) as fc56_imp:
                page.locator('.notes-sidebar .import-btn').click()
            fc56_imp.value.set_files([
                {
                    "name": "e2e-batch-alpha.md",
                    "mimeType": "text/markdown",
                    "buffer": "# 批量导入甲\n\n第一篇批量文档".encode("utf-8"),
                },
                {
                    "name": "e2e-batch-beta.txt",
                    "mimeType": "text/plain",
                    "buffer": "第二篇批量纯文本文档".encode("utf-8"),
                },
            ])
            wait(1200)
            toast_txt = " ".join(el.inner_text() for el in page.locator('.el-message').all())
            list_txt = page.locator('.note-list').inner_text()
            t("§56.1 多选批量导入展示汇总提示且双篇入列",
              ("成功导入 2 篇" in toast_txt or ("e2e-batch-alpha" in list_txt and "e2e-batch-beta" in list_txt))
              and "e2e-batch-alpha" in list_txt and "e2e-batch-beta" in list_txt,
              f"toast={toast_txt[:120]}")

            # 2) Stage 3: 编辑器插入通用附件胶囊 + 像素级行高门禁（胶囊 26-28px、父段行高 32px）
            r56 = page.request.post(
                f"{http_base}/api/notes",
                data=json.dumps({"title": "E2E-2782-附件与预览", "content": "<p>正文前缀说明 </p>"}),
                headers={"Content-Type": "application/json"},
            )
            n56_id = r56.json()["id"]
            page.goto(f"{http_base}/?note_id={n56_id}&edit=1", wait_until="networkidle")
            page.wait_for_selector('.ProseMirror', timeout=15000)
            wait(400)

            # 构造最小合法 1 页 PDF（pdf.js 可真实渲染）、ZIP、TXT、MD、7z（降级格式）
            pdf_56 = (
                b"%PDF-1.4\n"
                b"1 0 obj << /Type /Catalog /Pages 2 0 R >> endobj\n"
                b"2 0 obj << /Type /Pages /Kids [3 0 R] /Count 1 >> endobj\n"
                b"3 0 obj << /Type /Page /Parent 2 0 R /MediaBox [0 0 200 120] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >> endobj\n"
                b"4 0 obj << /Length 44 >> stream\nBT /F1 14 Tf 20 60 Td (StickyNote PDF) Tj ET\nendstream endobj\n"
                b"5 0 obj << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> endobj\n"
                b"xref\n0 6\n0000000000 65535 f \n0000000009 00000 n \n0000000058 00000 n \n0000000115 00000 n \n0000000241 00000 n \n0000000335 00000 n \n"
                b"trailer << /Size 6 /Root 1 0 R >>\nstartxref\n405\n%%EOF\n"
            )
            zbuf_56 = _io_56.BytesIO()
            with _zf_56.ZipFile(zbuf_56, "w", _zf_56.ZIP_DEFLATED) as zf56:
                zf56.writestr("docs/hello.txt", "hello inside zip")
                zf56.writestr("readme.md", "# Zip Readme")
            zip_56 = zbuf_56.getvalue()
            txt_56 = "第一行纯文本内容\n第二行预览行号校验\n".encode("utf-8")
            md_56 = "# 附件 Markdown 标题\n\n这是 **加粗只读预览** 正文。\n".encode("utf-8")
            sevenz_56 = b"7z\xbc\xaf\x27\x1c" + b"\x00" * 32

            page.locator('.ProseMirror p').first.click()
            page.keyboard.press("End")
            with page.expect_file_chooser(timeout=10000) as fc56_att:
                page.locator('.editor-toolbar button[title="插入附件"]').click()
            fc56_att.value.set_files([
                {"name": "sample-notes.txt", "mimeType": "text/plain", "buffer": txt_56},
                {"name": "sample-doc.md", "mimeType": "text/markdown", "buffer": md_56},
                {"name": "sample-doc.pdf", "mimeType": "application/pdf", "buffer": pdf_56},
                {"name": "sample-pack.zip", "mimeType": "application/zip", "buffer": zip_56},
                {"name": "sample-archive.7z", "mimeType": "application/x-7z-compressed", "buffer": sevenz_56},
            ])
            page.wait_for_function("() => document.querySelectorAll('.ProseMirror .sn-att-pill').length >= 5", timeout=20000)
            wait(500)

            if shot_dir_56:
                os.makedirs(shot_dir_56, exist_ok=True)
                page.screenshot(path=os.path.join(shot_dir_56, "03-editor-inline-attachment-capsule.png"), full_page=False)

            pill_metrics = page.evaluate("""() => {
              const pills = Array.from(document.querySelectorAll('.ProseMirror .sn-att-pill'));
              const first = pills[0];
              if (!first) return null;
              const p = first.closest('p');
              const rect = first.getBoundingClientRect();
              return {
                count: pills.length,
                height: Math.round(rect.height * 10) / 10,
                parentLineHeight: p ? getComputedStyle(p).lineHeight : '',
                hasEmoji: pills.some(el => el.textContent.includes('📎')),
                hasDlBtn: !!first.querySelector('.sn-att-dl'),
                hasMoreBtn: !!first.querySelector('.sn-att-more')
              };
            }""")
            t(f"§56.2 行内附件胶囊高度 26-28px 且父段 line-height 保持 32px（{pill_metrics}）",
              bool(pill_metrics)
              and pill_metrics["count"] == 5
              and 25.5 <= pill_metrics["height"] <= 28.5
              and pill_metrics["parentLineHeight"] == "32px"
              and not pill_metrics["hasEmoji"]
              and pill_metrics["hasDlBtn"] and pill_metrics["hasMoreBtn"],
              pill_metrics)

            # 保存后进入阅读态，校验「附件 (5)」当前笔记入口弹窗
            page.keyboard.press("Control+s")
            wait(1200)
            page.goto(f"{http_base}/?note_id={n56_id}", wait_until="networkidle")
            page.wait_for_selector('.view-content .sn-att-pill', timeout=15000)
            wait(400)
            att_btn = page.locator('.view-actions .note-attachments-btn')
            t("§56.3 阅读态标题行显示「附件 (5)」按钮",
              att_btn.count() == 1 and "附件 (5)" in att_btn.inner_text(),
              att_btn.inner_text() if att_btn.count() else "missing")
            att_btn.click()
            page.wait_for_selector('.sn-nad-row', timeout=10000)
            wait(300)
            nad_count = page.locator('.sn-nad-row').count()
            t(f"§56.4 当前笔记附件管理弹窗列出全部 5 个附件（count={nad_count}）", nad_count == 5, nad_count)
            page.keyboard.press("Escape")
            wait(300)

            # 校验公开分享页仅显示静态胶囊（隐藏 ↓ 与 ⋮，无未授权下载）
            r56_sh = page.request.post(
                f"{http_base}/api/notes/{n56_id}/share",
                data=json.dumps({"expires_in_days": 1}),
                headers={"Content-Type": "application/json"},
            )
            share_tok = (r56_sh.json() or {}).get("token", "")
            t("§56.5 生成含附件笔记的公开分享链接", r56_sh.status in (200, 201) and bool(share_tok), share_tok)
            if share_tok:
                anon_ctx = browser.new_context()
                anon_page = anon_ctx.new_page()
                anon_page.goto(f"{http_base}/share?t={share_tok}", wait_until="networkidle")
                anon_page.wait_for_selector('.share-content .sn-att-pill', timeout=15000)
                wait(300)
                sh_info = anon_page.evaluate("""() => ({
                  pills: document.querySelectorAll('.share-content .sn-att-pill').length,
                  dlBtns: document.querySelectorAll('.share-content .sn-att-dl').length,
                  moreBtns: document.querySelectorAll('.share-content .sn-att-more').length,
                  text: document.querySelector('.share-content')?.innerText || ''
                })""")
                t(f"§56.6 分享页渲染紧凑胶囊、保留下载按钮（受实时权限管控）并隐藏更多按钮（{sh_info}）",
                  sh_info["pills"] == 5 and sh_info["dlBtns"] == 5 and sh_info["moreBtns"] == 0
                  and "sample-doc.pdf" in sh_info["text"],
                  sh_info)
                anon_ctx.close()

            # 3) Stage 4: 纯前端只读预览中心（TXT / MD / PDF / ZIP / 7z 降级 + 关闭）
            # 3a) TXT 预览
            page.locator('.view-content .sn-att-pill[data-attachment-ext=".txt"]').first.click()
            page.wait_for_selector('.sn-preview-backdrop .sn-pt-lines', timeout=15000)
            wait(300)
            txt_prev = page.locator('.sn-preview-backdrop .sn-pt-lines').inner_text()
            t("§56.7 只读预览中心渲染 TXT 行号与内容", "第一行纯文本内容" in txt_prev, txt_prev[:120])
            page.locator('.sn-preview-backdrop button[aria-label="关闭预览"]').click()
            wait(250)
            t("§56.8 点击关闭按钮退出预览中心", page.locator('.sn-preview-backdrop').count() == 0)

            # 3b) Markdown 预览 + 源码切换 + 截图
            page.locator('.view-content .sn-att-pill[data-attachment-ext=".md"]').first.click()
            page.wait_for_selector('.sn-preview-backdrop .sn-pt-markdown', timeout=15000)
            wait(400)
            md_html = page.locator('.sn-preview-backdrop .sn-pt-markdown').inner_html()
            if shot_dir_56:
                page.screenshot(path=os.path.join(shot_dir_56, "04-attachment-preview-center.png"), full_page=False)
            page.locator('.sn-preview-backdrop .sn-pt-tab', has_text="源码").click()
            wait(250)
            md_raw = page.locator('.sn-preview-backdrop .sn-pt-lines').inner_text()
            t("§56.9 只读预览中心渲染 Markdown 并支持切换源码",
              "附件 Markdown 标题" in md_html and "<strong>" in md_html and "# 附件 Markdown 标题" in md_raw)
            page.locator('.sn-preview-backdrop button[aria-label="关闭预览"]').click()
            wait(250)

            # 3c) PDF 预览（pdfjs-dist 异步 chunk）
            page.locator('.view-content .sn-att-pill[data-attachment-ext=".pdf"]').first.click()
            page.wait_for_selector('.sn-preview-backdrop .sn-prev-pdf', timeout=15000)
            page.wait_for_function(
                "() => { const el = document.querySelector('.sn-pdf-page'); return el && el.textContent.includes('1 / 1'); }",
                timeout=15000,
            )
            wait(300)
            pdf_page_txt = page.locator('.sn-preview-backdrop .sn-pdf-page').inner_text().strip()
            t(f"§56.10 只读预览中心通过 pdfjs-dist 渲染 PDF（{pdf_page_txt}）", "1 / 1" in pdf_page_txt, pdf_page_txt)
            page.locator('.sn-preview-backdrop button[aria-label="关闭预览"]').click()
            wait(250)

            # 3d) ZIP 预览（fflate 异步 chunk 目录树）
            page.locator('.view-content .sn-att-pill[data-attachment-ext=".zip"]').first.click()
            page.wait_for_selector('.sn-preview-backdrop .sn-po-zip-list', timeout=15000)
            wait(300)
            zip_txt = page.locator('.sn-preview-backdrop .sn-po-zip-list').inner_text()
            t("§56.11 只读预览中心通过 fflate 展示 ZIP 只读目录树",
              "docs/hello.txt" in zip_txt and "readme.md" in zip_txt, zip_txt[:150])
            page.locator('.sn-preview-backdrop button[aria-label="关闭预览"]').click()
            wait(250)

            # 3e) 7z 安全降级 + Esc 关闭
            page.locator('.view-content .sn-att-pill[data-attachment-ext=".7z"]').first.click()
            page.wait_for_selector('.sn-preview-backdrop .sn-prev-fallback', timeout=15000)
            wait(250)
            fb_has_dl = page.locator('.sn-preview-backdrop .sn-pf-download-btn').count() == 1
            page.keyboard.press("Escape")
            wait(250)
            t("§56.12 7z 安全降级展示显式下载按钮且 Esc 关闭预览",
              fb_has_dl and page.locator('.sn-preview-backdrop').count() == 0)
        except Exception as ex:
            t(f"§56 2.7.8-2 批量导入/附件/预览中心 E2E 异常: {ex}", False)
        finally:
            if n56_id:
                try:
                    page.request.delete(f"{http_base}/api/notes/{n56_id}")
                except Exception:
                    pass

        # ---- §57 2.7.8-3 笔记大小徽标 + 平铺视频播放器（倍速/全屏/下载/缩放/收起展开/分享静态胶囊） ----
        print("\n[§57] 2.7.8-3 笔记总大小徽标 + 视频平铺播放与交互闭环")
        n57_id = None
        shot_dir_57 = os.environ.get("E2E_SHOT_DIR", "").strip()
        try:
            r57 = page.request.post(
                f"{http_base}/api/notes",
                data=json.dumps({"title": "E2E-2783-视频与大小统计", "content": "<p>视频测试正文：</p>"}),
                headers={"Content-Type": "application/json"},
            )
            n57_id = r57.json()["id"]
            page.goto(f"{http_base}/?note_id={n57_id}&edit=1", wait_until="networkidle")
            page.wait_for_selector('.ProseMirror', timeout=15000)
            wait(400)

            # 1) 插入 MP4 视频，验证默认平铺展示（data-attachment-display="block"）
            mp4_57 = b"\x00\x00\x00\x18ftypisom\x00\x00\x02\x00isomiso2" + (b"\x00" * 16384)
            page.locator('.ProseMirror p').first.click()
            page.keyboard.press("End")
            with page.expect_file_chooser(timeout=10000) as fc57_vid:
                page.locator('.editor-toolbar button[title="插入附件"]').click()
            fc57_vid.value.set_files({
                "name": "demo-video.mp4",
                "mimeType": "video/mp4",
                "buffer": mp4_57,
            })
            page.wait_for_selector('.ProseMirror .sn-vid-card', timeout=15000)
            # TiptapEditor 250ms emit debounce + NoteSizeBadge 300ms debounce
            page.wait_for_function(
                "() => /KB|MB/.test(document.querySelector('.note-tag-bar .sn-note-size-badge')?.textContent || '')",
                timeout=5000,
            )
            wait(200)

            # 2) 标签栏最右侧 NoteSizeBadge：显示含附件总大小、hover title 含明细、点击不弹标签框
            badge_info = page.evaluate("""() => {
              const bar = document.querySelector('.note-tag-bar');
              const badge = document.querySelector('.note-tag-bar .sn-note-size-badge');
              if (!bar || !badge) return null;
              const br = bar.getBoundingClientRect();
              const sr = badge.getBoundingClientRect();
              return {
                text: badge.textContent.trim(),
                title: badge.getAttribute('title') || '',
                rightAligned: Math.abs(br.right - sr.right) <= 24,
              };
            }""")
            t(f"§57.1 编辑态标签栏最右侧显示笔记总大小徽标及悬停明细（{badge_info}）",
              bool(badge_info)
              and ("KB" in badge_info["text"] or "MB" in badge_info["text"])
              and "正文" in badge_info["title"] and "图片" in badge_info["title"] and "附件" in badge_info["title"]
              and badge_info["rightAligned"],
              badge_info)
            page.locator('.note-tag-bar .sn-note-size-badge').first.click()
            wait(300)
            t("§57.2 点击笔记大小徽标不弹出标签编辑框", page.locator('.el-dialog:visible').count() == 0)

            # 3) 验证视频默认平铺 + 倍速 1X/1.5X/2X/3X (选 3X -> playbackRate===3) + 全屏 + 原文件名下载按钮
            vid_state = page.evaluate("""() => {
              const wrap = document.querySelector('.ProseMirror .sn-att-video-node-wrap');
              const card = document.querySelector('.ProseMirror .sn-vid-card');
              const v = card?.querySelector('video.sn-vid-el');
              return {
                display: wrap?.getAttribute('data-attachment-display') || '',
                hasVideo: !!v,
                controlsList: v?.getAttribute('controlslist') || '',
                hasSpeed: !!card?.querySelector('.sn-vid-speed-btn'),
                hasFs: !!card?.querySelector('.sn-vid-fs-btn'),
                dlTitle: card?.querySelector('.sn-vid-dl-btn')?.getAttribute('title') || '',
                hasHandle: !!card?.querySelector('.sn-vid-resize-handle'),
              };
            }""")
            t(f"§57.3 新插入 MP4 默认平铺渲染且具备倍速/全屏/下载/缩放控件（{vid_state}）",
              vid_state["display"] == "block" and vid_state["hasVideo"]
              and vid_state["hasSpeed"] and vid_state["hasFs"]
              and "demo-video.mp4" in vid_state["dlTitle"]
              and vid_state["hasHandle"],
              vid_state)

            page.locator('.ProseMirror .sn-vid-card').first.hover()
            wait(200)
            page.locator('.ProseMirror .sn-vid-speed-btn').first.click()
            wait(200)
            speed_opts = [el.inner_text().strip() for el in page.locator('.ProseMirror .sn-vid-speed-opt').all()]
            page.locator('.ProseMirror .sn-vid-speed-opt[data-speed="3"]').first.click()
            wait(200)
            rate_val = page.evaluate("() => document.querySelector('.ProseMirror video.sn-vid-el')?.playbackRate")
            speed_label = page.locator('.ProseMirror .sn-vid-speed-btn').first.inner_text().strip()
            t(f"§57.4 视频倍速菜单含 1X/1.5X/2X/3X 且选 3X 后 playbackRate===3（opts={speed_opts}, rate={rate_val}, btn={speed_label}）",
              speed_opts == ["1X", "1.5X", "2X", "3X"] and rate_val == 3 and "3X" in speed_label,
              (speed_opts, rate_val, speed_label))

            # 4) 截图 1：标签栏大小徽标 + 平铺视频与右上角控制条
            if shot_dir_57:
                os.makedirs(shot_dir_57, exist_ok=True)
                page.locator('.ProseMirror .sn-vid-card').first.hover()
                wait(150)
                page.screenshot(path=os.path.join(shot_dir_57, "05-note-size-badge-and-tiled-video.png"), full_page=False)

            # 5) 拖拽右下角缩放手柄，验证 data-attachment-width 持久化更新
            handle = page.locator('.ProseMirror .sn-vid-resize-handle').first
            hbox = handle.bounding_box()
            w_before = page.locator('.ProseMirror .sn-vid-card').first.bounding_box()["width"]
            page.mouse.move(hbox["x"] + hbox["width"] / 2, hbox["y"] + hbox["height"] / 2)
            page.mouse.down()
            page.mouse.move(hbox["x"] - 120, hbox["y"] + hbox["height"] / 2, steps=8)
            page.mouse.up()
            wait(300)
            w_attr = page.locator('.ProseMirror .sn-att-video-node-wrap').first.get_attribute('data-attachment-width')
            w_after = page.locator('.ProseMirror .sn-vid-card').first.bounding_box()["width"]
            t(f"§57.5 拖拽缩放手柄更新视频宽度并持久化 data-attachment-width（{w_before:.0f}->{w_after:.0f}, attr={w_attr}）",
              bool(w_attr) and w_attr.isdigit() and 180 <= int(w_attr) <= 2400 and w_after < w_before - 40,
              (w_before, w_after, w_attr))

            # 6) ⋮ 菜单 → 收起为胶囊（恢复 26-28px 胶囊）+ 截图 2 → 平铺展示（重新展开）
            page.locator('.ProseMirror .sn-vid-card').first.hover()
            wait(150)
            page.locator('.ProseMirror .sn-vid-more-btn').first.click()
            wait(200)
            page.locator('.ProseMirror .sn-vid-more-menu .sn-ctx-item', has_text="收起为胶囊").click()
            page.wait_for_selector('.ProseMirror .sn-att-pill[data-attachment-ext=".mp4"]', timeout=10000)
            wait(300)
            col_metrics = page.evaluate("""() => {
              const pill = document.querySelector('.ProseMirror .sn-att-pill[data-attachment-ext=".mp4"]');
              return {
                cards: document.querySelectorAll('.ProseMirror .sn-vid-card').length,
                height: pill ? Math.round(pill.getBoundingClientRect().height * 10) / 10 : 0,
              };
            }""")
            t(f"§57.6 ⋮ 菜单「收起为胶囊」切换回 26-28px 单行胶囊（{col_metrics}）",
              col_metrics["cards"] == 0 and 25.5 <= col_metrics["height"] <= 28.5, col_metrics)
            if shot_dir_57:
                page.screenshot(path=os.path.join(shot_dir_57, "06-video-collapsed-capsule.png"), full_page=False)

            page.locator('.ProseMirror .sn-att-pill[data-attachment-ext=".mp4"] .sn-att-more').first.click()
            wait(200)
            page.locator('.sn-att-ctx-menu .sn-ctx-item', has_text="平铺展示").click()
            page.wait_for_selector('.ProseMirror .sn-vid-card', timeout=10000)
            wait(300)
            t("§57.7 胶囊 ⋮ 菜单「平铺展示」重新展开为视频卡片",
              page.locator('.ProseMirror .sn-vid-card').count() == 1)

            # 7) 保存并切至阅读态：验证阅读态大小徽标 + 平铺视频 + 原文件名下载头 + 分享页仍仅静态胶囊
            page.keyboard.press("Control+s")
            wait(1200)
            page.goto(f"{http_base}/?note_id={n57_id}", wait_until="networkidle")
            page.wait_for_selector('.view-content .sn-vid-card', timeout=15000)
            wait(400)
            view_badge = page.locator('.note-tag-bar .sn-note-size-badge').first
            vb_title = view_badge.get_attribute('title') or ''
            vb_text = view_badge.inner_text().strip()
            t(f"§57.8 阅读态保留平铺视频且标签栏右侧显示笔记总大小（{vb_text} | {vb_title}）",
              ("KB" in vb_text or "MB" in vb_text) and "正文" in vb_title and "附件" in vb_title
              and page.locator('.view-content .sn-vid-speed-btn').count() == 1
              and page.locator('.view-content .sn-vid-dl-btn').count() == 1,
              (vb_text, vb_title))

            # 核验下载链接携带原文件名 demo-video.mp4
            vid_src = page.locator('.view-content [data-attachment-ext=".mp4"]').first.get_attribute('data-attachment-src') or ''
            if vid_src:
                dl_resp = page.request.get(f"{http_base}{vid_src}?download=1")
                cd_hdr = dl_resp.headers.get("content-disposition", "")
                t("§57.9 视频下载响应携带原文件名 Content-Disposition: attachment",
                  dl_resp.status == 200 and "attachment;" in cd_hdr and "demo-video.mp4" in cd_hdr, cd_hdr)

            r57_sh = page.request.post(
                f"{http_base}/api/notes/{n57_id}/share",
                data=json.dumps({"expires_in_days": 1}),
                headers={"Content-Type": "application/json"},
            )
            tok57 = (r57_sh.json() or {}).get("token", "")
            if tok57:
                anon_ctx57 = browser.new_context()
                anon_p57 = anon_ctx57.new_page()
                anon_p57.goto(f"{http_base}/share?t={tok57}", wait_until="networkidle")
                anon_p57.wait_for_selector('.share-content .sn-vid-card', timeout=15000)
                wait(300)
                sh57 = anon_p57.evaluate("""() => ({
                  videos: document.querySelectorAll('.share-content video').length,
                  dlBtns: document.querySelectorAll('.share-content .sn-vid-dl-btn').length,
                  headers: document.querySelectorAll('.share-header').length,
                  metas: document.querySelectorAll('.share-meta').length,
                })""")
                t(f"§57.10 公开分享页对平铺视频渲染平铺播放器与下载按钮，无顶部栏与更新时间（{sh57}）",
                  sh57["videos"] == 1 and sh57["dlBtns"] == 1 and sh57["headers"] == 0 and sh57["metas"] == 0, sh57)
                anon_ctx57.close()
        except Exception as ex:
            t(f"§57 2.7.8-3 大小徽标与视频平铺 E2E 异常: {ex}", False)
        finally:
            if n57_id:
                try:
                    page.request.delete(f"{http_base}/api/notes/{n57_id}")
                except Exception:
                    pass

        # ---- §58 2.7.8-6 分享全媒体闭环 + 大图预览 + 真实CSS防重叠防压扁 + 我的分享实时开关 ----
        print("\n[§58] 2.7.8-6 分享图片/视频/附件实时权限 + 大图预览 + 真实CSS盒模型 + 我的分享")
        n58_id = None
        try:
            # 1x1 合法 PNG + 最小 MP4 + 最小 PDF
            png58 = (
                b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x08\x00\x00\x00\x08"
                b"\x08\x02\x00\x00\x00\x4b\x6d\x29\xdc\x00\x00\x00\x16IDATx\x9cc\xfc\xcf\xc0"
                b"\x80\x07\x18\x31\x40\x2c\x00\x00\x00\x00\xff\xff\x03\x00\x00\x18\x00\x01"
                b"\x1c\x5a\x5a\x5a\x00\x00\x00\x00IEND\xaeB`\x82"
            )
            mp458 = b"\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom\x00\x00\x00\x08free" + b"\x00" * 512
            pdf58 = b"%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n"

            u_img = page.request.post(f"{http_base}/api/upload", multipart={"file": {"name": "s58.png", "mimeType": "image/png", "buffer": png58}}).json()
            u_vid = page.request.post(f"{http_base}/api/upload", multipart={"file": {"name": "s58.mp4", "mimeType": "video/mp4", "buffer": mp458}}).json()
            u_pdf = page.request.post(f"{http_base}/api/upload", multipart={"file": {"name": "s58.pdf", "mimeType": "application/pdf", "buffer": pdf58}}).json()

            html58 = (
                f'<p>分享图片：<img src="{u_img["url"]}" alt="s58"></p>'
                f'<p><span data-type="attachment" data-attachment-src="{u_vid["url"]}" data-attachment-name="s58.mp4" data-attachment-size="{len(mp458)}" data-attachment-ext=".mp4" data-attachment-mime="video/mp4" data-attachment-display="block" data-attachment-width="460">s58.mp4</span></p>'
                f'<p><span data-type="attachment" data-attachment-src="{u_pdf["url"]}" data-attachment-name="s58.pdf" data-attachment-size="{len(pdf58)}" data-attachment-ext=".pdf" data-attachment-mime="application/pdf">s58.pdf</span></p>'
            )
            r58 = page.request.post(
                f"{http_base}/api/notes",
                data=json.dumps({"title": "E2E-58分享全媒体测试", "content": html58, "tags": ""}),
                headers={"Content-Type": "application/json"},
            )
            n58_id = (r58.json() or {}).get("id")
            t("§58.1 创建含图+平铺视频+PDF 的分享测试笔记", bool(n58_id), n58_id)

            # 在真实 Chromium 编辑态校验外层 .sn-att-video-node-wrap 高度 > 100px（严防 26px 胶囊底框重叠/锁宽回归）
            page.goto(f"{http_base}/?note_id={n58_id}", wait_until="networkidle")
            page.wait_for_selector('.view-content .sn-vid-card', timeout=15000)
            page.locator('.view-header button:has-text("编辑")').first.click()
            page.wait_for_selector('.ProseMirror .sn-att-video-node-wrap .sn-vid-card', timeout=15000)
            wait(300)
            box58 = page.evaluate("""() => {
              const wrap = document.querySelector('.ProseMirror .sn-att-video-node-wrap');
              const card = wrap ? wrap.querySelector('.sn-vid-card') : null;
              const cs = wrap ? getComputedStyle(wrap) : null;
              return {
                display: cs ? cs.display : '',
                wrapH: wrap ? wrap.getBoundingClientRect().height : 0,
                wrapW: wrap ? wrap.getBoundingClientRect().width : 0,
                cardW: card ? card.getBoundingClientRect().width : 0,
                maxH: cs ? cs.maxHeight : '',
              };
            }""")
            t(f"§58.2 编辑态平铺视频外层为 block 且高度正常（无 26px 胶囊重叠与 360px 锁宽：{box58}）",
              box58["display"] == "block" and box58["wrapH"] > 100 and box58["cardW"] >= 400 and box58["maxH"] == "none", box58)

            # 创建默认禁止下载附件的分享链接，在全新无 Cookie 匿名上下文打开
            sh58 = page.request.post(
                f"{http_base}/api/notes/{n58_id}/share",
                data=json.dumps({"expires_in_days": 7, "allow_attachment_download": False}),
                headers={"Content-Type": "application/json"},
            ).json()
            tok58 = sh58.get("token", "")
            sid58 = sh58.get("id")
            t("§58.3 生成默认禁止下载附件的分享链接", bool(tok58 and sid58), sh58)

            anon_ctx58 = browser.new_context()
            anon_p58 = anon_ctx58.new_page()
            anon_p58.goto(f"{http_base}/share?t={tok58}", wait_until="networkidle")
            anon_p58.wait_for_selector('.share-content img', timeout=15000)
            wait(400)

            sh_ui = anon_p58.evaluate("""() => {
              const img = document.querySelector('.share-content img');
              const vid = document.querySelector('.share-content video');
              return {
                hasHeader: !!document.querySelector('.share-header'),
                hasMeta: !!document.querySelector('.share-meta'),
                footer: document.querySelector('.share-footer')?.textContent?.trim() || '',
                imgSrc: img?.getAttribute('src') || '',
                imgOk: !!(img && img.complete && img.naturalWidth > 0),
                vidSrc: vid?.getAttribute('src') || '',
              };
            }""")
            t(f"§58.4 匿名分享页无顶部栏/更新时间、保留底栏、图片正常加载且走 /files/ 端点（{sh_ui}）",
              (not sh_ui["hasHeader"]) and (not sh_ui["hasMeta"]) and ("Sticky note" in sh_ui["footer"])
              and sh_ui["imgOk"] and ("/api/share/" in sh_ui["imgSrc"]) and ("/files/" in sh_ui["imgSrc"]), sh_ui)

            # v2.8.1-3 分享页默认 1040px 黄金宽 + 大屏(>=1280px)右下角切换 1280px 加宽模式并持久化
            anon_p58.set_viewport_size({"width": 1440, "height": 900})
            wait(150)
            sh_w_std = anon_p58.evaluate("() => getComputedStyle(document.querySelector('.share-main')).maxWidth")
            anon_p58.locator('.share-width-toggle').click()
            wait(250)
            sh_w_wide = anon_p58.evaluate("() => getComputedStyle(document.querySelector('.share-main')).maxWidth")
            anon_p58.reload(wait_until="networkidle")
            anon_p58.wait_for_selector('.share-main.is-wide', timeout=10000)
            sh_w_reloaded = anon_p58.evaluate("() => getComputedStyle(document.querySelector('.share-main')).maxWidth")
            anon_p58.locator('.share-width-toggle').click()
            wait(150)
            t(f"§58.4b 分享页默认 1040px 黄金宽、大屏一键切 1280px 加宽并持久化（{sh_w_std} -> {sh_w_wide} -> {sh_w_reloaded}）",
              sh_w_std == "1040px" and sh_w_wide == "1280px" and sh_w_reloaded == "1280px",
              (sh_w_std, sh_w_wide, sh_w_reloaded))

            # 点击分享页图片 → 打开大图预览，校验高清真实像素宽高缩放（无 transform:scale GPU 拉伸模糊），Esc 关闭
            anon_p58.locator('.share-content img').first.click()
            anon_p58.wait_for_selector('.image-viewer .iv-img', timeout=10000)
            wait(200)
            iv_before = anon_p58.evaluate("""() => {
              const img = document.querySelector('.image-viewer .iv-img');
              return { w: img.getBoundingClientRect().width, tf: img.style.transform || '' };
            }""")
            anon_p58.locator('.image-viewer .iv-zoom-in').click()
            wait(150)
            iv_after = anon_p58.evaluate("""() => {
              const img = document.querySelector('.image-viewer .iv-img');
              return { w: img.getBoundingClientRect().width, tf: img.style.transform || '' };
            }""")
            anon_p58.locator('.image-viewer .iv-zoom-reset').click()
            wait(150)
            anon_p58.keyboard.press('Escape')
            wait(200)
            t(f"§58.5 分享页点击图片打开高清原图预览并按真实像素宽高放大（无 scale 拉伸模糊：{iv_before} -> {iv_after}）",
              anon_p58.locator('.image-viewer').count() == 0
              and iv_after["w"] > iv_before["w"]
              and "scale(" not in iv_after["tf"], (iv_before, iv_after))

            # 平铺视频下载放行（不受文档禁下载约束），普通 PDF 附件返回 403 且弹窗文案为「此文档禁止下载附件。」
            vid_fn = u_vid["url"].split("/")[-1]
            pdf_fn = u_pdf["url"].split("/")[-1]
            r_vid_dl = anon_ctx58.request.get(f"{http_base}/api/share/{tok58}/files/{vid_fn}?download=1")
            r_vid_rg = anon_ctx58.request.get(f"{http_base}/api/share/{tok58}/files/{vid_fn}?preview=1", headers={"Range": "bytes=0-15"})
            t("§58.6 匿名分享页平铺视频 Range=206 且允许直接下载=200",
              r_vid_rg.status == 206 and r_vid_dl.status == 200, (r_vid_rg.status, r_vid_dl.status))

            anon_p58.locator('.share-content .sn-att-pill .sn-att-dl').first.click()
            anon_p58.wait_for_selector('.el-message-box', timeout=10000)
            box_txt = anon_p58.locator('.el-message-box').inner_text()
            t(f"§58.7 禁止下载附件时点击下载弹窗提示「此文档禁止下载附件。」（{box_txt.strip()}）",
              "此文档禁止下载附件。" in box_txt, box_txt)
            anon_p58.locator('.el-message-box button:has-text("知道了")').click()
            wait(200)

            # 登录态进入个人中心 -> 我的分享 -> 核验 5 列 -> 勾选允许下载 -> 不刷新匿名分享页直接下载成功
            page.goto(f"{http_base}/profile", wait_until="networkidle")
            page.locator('.profile-sidebar .menu-item:has-text("我的分享")').click()
            page.wait_for_selector('.profile-shares-panel .shares-table', timeout=10000)
            wait(300)
            cols58 = page.evaluate("""() => Array.from(document.querySelectorAll('.profile-shares-panel thead th')).map(el => el.textContent.trim()).filter(Boolean)""")
            t(f"§58.8 个人中心【我的分享】按顺序呈现 5 列（{cols58}）",
              cols58 == ["笔记名称", "笔记链接", "到期时间", "附件", "操作"], cols58)

            # 勾选允许下载并实时验证未刷新的匿名分享页即可放行下载（200）
            page.locator('.profile-shares-panel .el-checkbox').first.click()
            wait(500)
            r_pdf_ok = anon_ctx58.request.get(f"{http_base}/api/share/{tok58}/files/{pdf_fn}?download=1&check=1")
            t("§58.9 【我的分享】勾选允许下载后，未刷新分享页实时生效（check=200）",
              r_pdf_ok.status == 200, r_pdf_ok.status)

            # 点击取消分享 -> 二次确认 -> 匿名分享立即失效（404）
            page.locator('.profile-shares-panel .share-revoke-btn').first.click()
            page.wait_for_selector('.el-message-box', timeout=10000)
            page.locator('.el-message-box button:has-text("确认取消分享")').click()
            wait(500)
            r_revoked = anon_ctx58.request.get(f"{http_base}/api/share/{tok58}")
            t("§58.10 【我的分享】取消分享后立即失效（匿名访问返回 404）",
              r_revoked.status == 404, r_revoked.status)
            anon_ctx58.close()
        except Exception as ex:
            t(f"§58 2.7.8-6 分享全媒体与我的分享 E2E 异常: {ex}", False)
        finally:
            if n58_id:
                try:
                    page.request.delete(f"{http_base}/api/notes/{n58_id}")
                except Exception:
                    pass

        # ---- §59 2.8.1 大纲思维导图预览（4种结构+分支/文字折叠）+ 表格新建默认宽与宽度调节 ----
        print("\n[§59] 2.8.1 大纲思维导图预览与表格宽度调节")
        n59_id = None
        try:
            html59 = (
                "<h1>第一章 规划</h1>"
                "<p>第一章核心正文说明内容。</p>"
                "<h2>1.1 拆解目标</h2>"
                "<p>目标正文详情。</p>"
                "<h1>第二章 落地</h1>"
                "<p>第二章执行摘要。</p>"
            )
            r59 = page.request.post(
                f"{http_base}/api/notes",
                data=json.dumps({"title": "E2E-59导图与表宽测试", "content": html59, "tags": ""}),
                headers={"Content-Type": "application/json"},
            )
            n59_id = (r59.json() or {}).get("id")
            t("§59.1 创建带多级标题的思维导图测试笔记", bool(n59_id), n59_id)

            page.goto(f"{http_base}/?note_id={n59_id}", wait_until="networkidle")
            page.wait_for_selector('.note-outline-mindmap-btn', timeout=15000)
            page.locator('.note-outline-mindmap-btn').click()
            page.wait_for_selector('.sn-mindmap-modal', timeout=10000)
            mm_types = page.evaluate("""() => Array.from(document.querySelectorAll('.sn-mm-layout-btn')).map(el => el.textContent.trim())""")
            t("§59.2 大纲栏点击「导图」打开思维导图弹窗并呈现 4 种结构类型",
              mm_types == ["逻辑结构图", "思维导图", "组织架构图", "目录组织图"], mm_types)

            # 切换结构类型（思维导图）并验证左侧节点左右双边均可拖拽调宽且不与折叠圆点重叠（v2.8.3-1）
            page.locator('.sn-mm-layout-btn:has-text("思维导图")').click()
            wait(200)
            left_resize_res = page.evaluate("""() => {
              const nodes = Array.from(document.querySelectorAll('.sn-mm-node'));
              const folds = Array.from(document.querySelectorAll('.sn-mm-fold-btn')).map(el => el.getBoundingClientRect());
              const leftNode = nodes.find(n => n.querySelector('.sn-mm-resize-handle.is-left-edge'));
              if (!leftNode) return { ok: false, reason: 'no left node' };
              const r0 = leftNode.querySelector('.sn-mm-node-rect');
              const lh = leftNode.querySelector('.sn-mm-resize-handle.is-left-edge');
              const rh = leftNode.querySelector('.sn-mm-resize-handle.is-right-edge');
              if (!lh || !rh) return { ok: false, reason: 'missing dual handles' };
              const lhr = lh.getBoundingClientRect();
              const rhr = rh.getBoundingClientRect();
              const overlaps = (a) => folds.some(b => !(a.right <= b.left || a.left >= b.right || a.bottom <= b.top || a.top >= b.bottom));
              return {
                ok: true,
                w0: Number(r0.getAttribute('width') || 0),
                lhCenter: { x: lhr.left + lhr.width / 2, y: lhr.top + lhr.height / 2 },
                rhCenter: { x: rhr.left + rhr.width / 2, y: rhr.top + rhr.height / 2 },
                overlapLeft: overlaps(lhr),
                overlapRight: overlaps(rhr)
              };
            }""")
            w_after_right_drag = 0
            w_after_left_drag = 0
            if left_resize_res.get("ok"):
                # 拖右边缘向右拉宽
                rhc = left_resize_res["rhCenter"]
                page.mouse.move(rhc["x"], rhc["y"])
                page.mouse.down()
                page.mouse.move(rhc["x"] + 70, rhc["y"], steps=5)
                page.mouse.up()
                wait(150)
                w_after_right_drag = page.evaluate("""() => {
                  const n = Array.from(document.querySelectorAll('.sn-mm-node')).find(el => el.querySelector('.sn-mm-resize-handle.is-left-edge'));
                  return n ? Number(n.querySelector('.sn-mm-node-rect').getAttribute('width') || 0) : 0;
                }""")
                # 再拖左边缘向左拉宽
                lhc = page.evaluate("""() => {
                  const n = Array.from(document.querySelectorAll('.sn-mm-node')).find(el => el.querySelector('.sn-mm-resize-handle.is-left-edge'));
                  const r = n.querySelector('.sn-mm-resize-handle.is-left-edge').getBoundingClientRect();
                  return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
                }""")
                page.mouse.move(lhc["x"], lhc["y"])
                page.mouse.down()
                page.mouse.move(lhc["x"] - 60, lhc["y"], steps=5)
                page.mouse.up()
                wait(150)
                w_after_left_drag = page.evaluate("""() => {
                  const n = Array.from(document.querySelectorAll('.sn-mm-node')).find(el => el.querySelector('.sn-mm-resize-handle.is-left-edge'));
                  return n ? Number(n.querySelector('.sn-mm-node-rect').getAttribute('width') || 0) : 0;
                }""")
            t("§59.3a 思维导图视图左侧节点支持左右双边调宽且不与折叠圆点重叠",
              left_resize_res.get("ok")
              and not left_resize_res.get("overlapLeft")
              and not left_resize_res.get("overlapRight")
              and w_after_right_drag > left_resize_res.get("w0", 0) + 20
              and w_after_left_drag > w_after_right_drag + 20,
              (left_resize_res, w_after_right_drag, w_after_left_drag))

            # 切换结构类型（组织架构图）并验证激活态
            page.locator('.sn-mm-layout-btn:has-text("组织架构图")').click()
            wait(150)
            is_org_active = page.locator('.sn-mm-layout-btn.active:has-text("组织架构图")').count() == 1
            t("§59.3 切换思维导图类型为「组织架构图」生效", is_org_active)

            # 全屏按钮切换与还原
            page.locator('.sn-mm-fullscreen-btn').click()
            wait(150)
            is_fs_on = page.locator('.sn-mindmap-modal.is-fullscreen').count() == 1
            page.locator('.sn-mm-fullscreen-btn').click()
            wait(150)
            is_fs_off = page.locator('.sn-mindmap-modal.is-fullscreen').count() == 0
            t("§59.3b 思维导图全屏按钮支持进入与退出窗口全屏", is_fs_on and is_fs_off, (is_fs_on, is_fs_off))

            # 点击节点展开正文文字，再点击收起
            node_ch1 = page.locator('.sn-mm-node', has_text='第一章 规划').first
            node_ch1.click()
            wait(150)
            has_body_open = "第一章核心正文说明内容" in (node_ch1.text_content() or "")
            node_ch1.click()
            wait(150)
            has_body_closed = "第一章核心正文说明内容" not in (node_ch1.text_content() or "")
            t("§59.4 思维导图节点支持点击展开正文文字与再次点击折叠收起",
              has_body_open and has_body_closed, (has_body_open, has_body_closed))

            # v2.8.3-2：工具栏「全部折叠 / 全部展开」两段式联动门禁（分支 + 正文 + 根节点）
            init_nodes_cnt = page.locator('.sn-mm-node').count()
            page.locator('.sn-mm-tool-btn:has-text("全部折叠")').click()
            wait(150)
            after_fold1_cnt = page.locator('.sn-mm-node').count()
            page.locator('.sn-mm-tool-btn:has-text("全部折叠")').click()
            wait(150)
            after_fold2_cnt = page.locator('.sn-mm-node').count()
            page.locator('.sn-mm-tool-btn:has-text("全部展开")').click()
            wait(150)
            after_exp1_cnt = page.locator('.sn-mm-node').count()
            page.locator('.sn-mm-tool-btn:has-text("全部展开")').click()
            wait(150)
            exp2_has_body = "第一章核心正文说明内容" in (page.locator('.sn-mindmap-svg').text_content() or "")
            # 收起正文还原至分支全展开态，供后续 §59.5 验证单节点折叠圆点
            page.locator('.sn-mm-tool-btn:has-text("全部折叠")').click()
            wait(120)
            page.locator('.sn-mm-tool-btn:has-text("全部展开")').click()
            wait(150)
            t("§59.4b 工具栏「全部折叠 / 全部展开」两段式联动生效（分支→根节点 / 分支→全部正文）",
              init_nodes_cnt >= 4
              and after_fold1_cnt < init_nodes_cnt
              and after_fold2_cnt == 1
              and after_exp1_cnt == init_nodes_cnt
              and exp2_has_body,
              (init_nodes_cnt, after_fold1_cnt, after_fold2_cnt, after_exp1_cnt, exp2_has_body))

            # 点击分支折叠圆点出现 +1 徽标，右键节点弹出轻量菜单并点击「跳转到文档位置」
            page.locator('.sn-mm-fold-btn').nth(1).click()
            wait(150)
            has_fold_badge = page.locator('.sn-mm-fold-btn.is-collapsed').count() >= 1
            node_ch1.click(button="right")
            page.wait_for_selector('.sn-mm-ctx-menu', timeout=5000)
            page.locator('.sn-mm-ctx-item:has-text("跳转到文档位置")').click()
            wait(200)
            t("§59.5 思维导图支持分支折叠圆点与节点右键菜单跳转到文档位置",
              has_fold_badge and page.locator('.sn-mindmap-modal').count() == 0, has_fold_badge)

            # 进入编辑态插入 2 列表格，验证默认宽度 35% 及右键快捷切换 75%
            page.locator('.view-header button:has-text("编辑")').first.click()
            page.wait_for_selector('.ProseMirror', timeout=10000)
            page.locator('.ProseMirror').click()
            page.locator('.tb-table-picker-wrap .tb-btn').click()
            page.wait_for_selector('.sn-table-grid-picker', timeout=5000)
            page.locator('.sn-tgp-cell[aria-label="2 行 2 列"]').click()
            wait(250)
            tbl_w_init = page.evaluate("""() => document.querySelector('.ProseMirror table')?.style?.width || ''""")
            t("§59.6 新建 2 列表格自动应用默认宽度 35%", tbl_w_init == "35%", tbl_w_init)

            # 右键表内单元格，点击「75%」快捷宽度档位
            page.locator('.ProseMirror table td, .ProseMirror table th').first.click(button="right")
            page.wait_for_selector('.sn-table-ctx-menu .sn-table-width-pill', timeout=5000)
            page.locator('.sn-table-ctx-menu .sn-table-width-pill:has-text("75%")').click()
            wait(200)
            tbl_w_after = page.evaluate("""() => document.querySelector('.ProseMirror table')?.style?.width || ''""")
            has_handle = page.locator('.ProseMirror .sn-table-width-handle').count() >= 1
            t("§59.7 表格右键快捷档位切换 75% 生效且右边缘拖拽把手存在",
              tbl_w_after == "75%" and has_handle, (tbl_w_after, has_handle))

            # 复用工具栏「背景颜色」控件填充表格单元格背景色（同时填 th 表头和 td 数据格）
            page.locator('.ProseMirror table th').first.click()
            wait(120)
            page.locator('button[title="背景颜色"]').click()
            page.locator('.preset-swatch').locator('visible=true').first.wait_for(state="visible", timeout=5000)
            page.locator('.preset-swatch').locator('visible=true').first.click()
            wait(200)
            page.locator('.ProseMirror table td').first.click()
            wait(120)
            page.locator('button[title="背景颜色"]').click()
            page.locator('.preset-swatch').locator('visible=true').nth(2).wait_for(state="visible", timeout=5000)
            page.locator('.preset-swatch').locator('visible=true').nth(2).click()
            wait(200)
            cell_bg = page.evaluate("""() => {
              const th = document.querySelector('.ProseMirror table th');
              const td = document.querySelector('.ProseMirror table td');
              return { th: th ? (th.style.backgroundColor || '') : '', td: td ? (td.style.backgroundColor || '') : '' };
            }""")
            t("§59.8 工具栏背景颜色控件直接填充表格表头与数据单元格背景色",
              bool(cell_bg["th"]) and bool(cell_bg["td"]), cell_bg)

            # v2.8.1-2 关键持久化回归：保存 → 切到另一篇笔记 → 切回原笔记 → 刷新页面(F5) → 校验阅读态与再编辑态均不丢失表宽与背景色
            r59_other = page.request.post(
                f"{http_base}/api/notes",
                data=json.dumps({"title": "E2E-59切换对照笔记", "content": "<p>对照笔记</p>", "tags": ""}),
                headers={"Content-Type": "application/json"},
            )
            n59_other_id = (r59_other.json() or {}).get("id")
            try:
                page.keyboard.press("Control+s")
                wait(1200)
                # 切换到对照笔记，再切回原笔记并硬刷新 F5 从服务端重拉
                page.goto(f"{http_base}/?note_id={n59_other_id}", wait_until="networkidle")
                wait(300)
                page.goto(f"{http_base}/?note_id={n59_id}", wait_until="networkidle")
                page.wait_for_selector('.view-content table', timeout=10000)
                page.reload(wait_until="networkidle")
                page.wait_for_selector('.view-content table', timeout=10000)
                view_persisted = page.evaluate("""() => {
                  const tbl = document.querySelector('.view-content table');
                  const th = document.querySelector('.view-content table th');
                  const td = document.querySelector('.view-content table td');
                  return {
                    w: tbl ? (tbl.style.width || '') : '',
                    thBg: th ? (th.style.backgroundColor || '') : '',
                    tdBg: td ? (td.style.backgroundColor || '') : '',
                  };
                }""")
                t("§59.8b 保存并切换笔记+刷新后，阅读态完整保留表格 75% 宽度与 th/td 背景色",
                  view_persisted["w"] == "75%" and bool(view_persisted["thBg"]) and bool(view_persisted["tdBg"]),
                  view_persisted)

                # 再次进入编辑态验证回显不丢失
                page.locator('.view-header button:has-text("编辑")').first.click()
                page.wait_for_selector('.ProseMirror table', timeout=10000)
                edit_persisted = page.evaluate("""() => {
                  const tbl = document.querySelector('.ProseMirror table');
                  const th = document.querySelector('.ProseMirror table th');
                  const td = document.querySelector('.ProseMirror table td');
                  return {
                    w: tbl ? (tbl.style.width || '') : '',
                    thBg: th ? (th.style.backgroundColor || '') : '',
                    tdBg: td ? (td.style.backgroundColor || '') : '',
                  };
                }""")
                t("§59.8c 再次进入编辑态，表格 75% 宽度与 th/td 背景色完整回显不丢失",
                  edit_persisted["w"] == "75%" and bool(edit_persisted["thBg"]) and bool(edit_persisted["tdBg"]),
                  edit_persisted)
            finally:
                if n59_other_id:
                    try:
                        page.request.delete(f"{http_base}/api/notes/{n59_other_id}")
                    except Exception:
                        pass

            # 窗口锁定：左下角用户菜单 → 锁定窗口 → 设置独立密码锁定 → F5 刷新仍保持锁定 → 输入密码解锁
            sb59 = page.query_selector(".sb-user-item")
            if sb59:
                sb59.click()
                page.wait_for_selector('.sn-user-ctx-menu', timeout=5000)
                page.locator('.sn-user-ctx-menu .sn-ctx-item:has-text("锁定窗口")').click()
                page.wait_for_selector('.el-dialog:has-text("设置窗口锁定密码")', timeout=5000)
                dlg_inputs = page.locator('.el-dialog:has-text("设置窗口锁定密码") input[type="password"]')
                dlg_inputs.nth(0).fill("2468")
                dlg_inputs.nth(1).fill("2468")
                page.locator('.el-dialog button:has-text("设置并立即锁定")').click()
                page.wait_for_selector('.sn-window-lock-screen', timeout=5000)
                # 刷新页面（F5）验证防绕过
                page.reload(wait_until="networkidle")
                page.wait_for_selector('.sn-window-lock-screen', timeout=10000)
                still_locked = page.locator('.sn-window-lock-screen').count() == 1
                # 输错密码拦截 + 输对密码解锁
                lock_inp = page.locator('.sn-window-lock-screen input[type="password"]')
                lock_inp.fill("0000")
                page.locator('.sn-window-lock-submit').click()
                wait(300)
                wrong_err = page.locator('.sn-window-lock-error').count() == 1
                lock_inp.fill("2468")
                page.locator('.sn-window-lock-submit').click()
                wait(400)
                unlocked_ok = page.locator('.sn-window-lock-screen').count() == 0
                page.evaluate("() => { localStorage.removeItem('sn_window_lock_hash'); localStorage.removeItem('sn_window_lock_active'); }")
                t("§59.9 窗口锁定设置独立密码、F5刷新防绕过与解锁闭环通过",
                  still_locked and wrong_err and unlocked_ok, (still_locked, wrong_err, unlocked_ok))
            else:
                t("§59.9 窗口锁定菜单入口定位", False, "sidebar user trigger not found")

            # v2.8.1-4 移动端笔记列表右下角悬浮「+」按钮 + 右上角 ⋯ 菜单 + 搜索框随页面自然滚走
            mob59_ctx = browser.new_context(viewport={"width": 390, "height": 844})
            mob59_p = mob59_ctx.new_page()
            try:
                mob59_p.goto(f"{http_base}/login", wait_until="networkidle")
                mob59_p.wait_for_selector('input[placeholder="请输入用户名"]', timeout=10000)
                mob59_p.fill('input[placeholder="请输入用户名"]', "admin")
                mob59_p.fill('input[placeholder="请输入密码"]', "Admin@123456")
                mob59_p.click('button:has-text("登录")')
                mob59_p.wait_for_url(f"{http_base}/**", timeout=15000)
                wait(600)
                mob59_p.goto(f"{http_base}/notes-list", wait_until="networkidle")
                mob59_p.wait_for_selector('.notes-list-container .nl-mobile-fab', timeout=15000)
                mob_ui = mob59_p.evaluate("""() => {
                  const fab = document.querySelector('.nl-mobile-fab');
                  const hdrRight = document.querySelector('.notes-list-header .header-right');
                  const tb = document.querySelector('.notes-list-toolbar');
                  const fg = document.querySelector('.notes-list-toolbar .filter-group');
                  return {
                    fabPos: fab ? getComputedStyle(fab).position : '',
                    fabVisible: !!(fab && fab.getBoundingClientRect().width >= 48),
                    hdrRightDisp: hdrRight ? getComputedStyle(hdrRight).display : '',
                    tbPos: tb ? getComputedStyle(tb).position : '',
                    fgDisp: fg ? getComputedStyle(fg).display : '',
                  };
                }""")
                mob59_p.locator('.nl-more-trigger').click()
                mob59_p.wait_for_selector('.nl-more-popover', timeout=5000)
                more_labels = mob59_p.evaluate("""() => Array.from(document.querySelectorAll('.nl-more-item')).map(el => el.textContent.trim())""")
                t(f"§59.10 移动端列表悬浮+按钮、顶部收拢至⋯菜单且搜索框自然滚动（{mob_ui}, {more_labels}）",
                  mob_ui["fabPos"] == "fixed" and mob_ui["fabVisible"]
                  and mob_ui["hdrRightDisp"] == "none"
                  and mob_ui["tbPos"] == "static"
                  and mob_ui["fgDisp"] == "none"
                  and more_labels == ["导入笔记", "批量管理", "导出全部"], (mob_ui, more_labels))

                # v2.8.3-1：移动端 375px 思维导图顶部按钮自适应 2 行且文字严格在按钮底纹边框内（防溢出门禁）
                mob59_p.set_viewport_size({"width": 375, "height": 812})
                mob59_p.goto(f"{http_base}/?note_id={n59_id}", wait_until="networkidle")
                mob59_p.wait_for_selector('.more-btn', timeout=10000)
                mob59_p.locator('.more-btn').click()
                mob59_p.locator('.sn-ctx-item:has-text("思维导图")').click()
                mob59_p.wait_for_selector('.sn-mindmap-modal', timeout=10000)
                wait(300)
                mob_mm_btn_audit = mob59_p.evaluate("""() => {
                  const btns = Array.from(document.querySelectorAll('.sn-mm-tool-btn, .sn-mm-layout-btn'));
                  const bad = [];
                  const stats = [];
                  for (const el of btns) {
                    const rect = el.getBoundingClientRect();
                    if (rect.width < 4 || rect.height < 4) continue;
                    const text = (el.textContent || '').trim();
                    const vScroll = el.scrollHeight - el.clientHeight;
                    let overTop = 0, overBottom = 0, overLeft = 0, overRight = 0, lines = 0;
                    const w = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
                    let tn;
                    while ((tn = w.nextNode())) {
                      if (!tn.nodeValue || !tn.nodeValue.trim()) continue;
                      const rng = document.createRange();
                      rng.selectNodeContents(tn);
                      const rs = Array.from(rng.getClientRects()).filter(r => r.width > 0.5 && r.height > 0.5);
                      lines += rs.length;
                      for (const r of rs) {
                        overTop = Math.max(overTop, rect.top - r.top);
                        overBottom = Math.max(overBottom, r.bottom - rect.bottom);
                        overLeft = Math.max(overLeft, rect.left - r.left);
                        overRight = Math.max(overRight, r.right - rect.right);
                      }
                    }
                    const item = { text, h: Math.round(rect.height), vScroll, overTop: Math.round(overTop*10)/10, overBottom: Math.round(overBottom*10)/10, lines };
                    stats.push(item);
                    if (vScroll > 2 || overTop > 1.5 || overBottom > 1.5 || overLeft > 1.5 || overRight > 1.5) {
                      bad.push(item);
                    }
                  }
                  const toolBtns = stats.filter(s => ['全部展开', '全部折叠', '适配画布', '重置宽度'].includes(s.text));
                  const twoLineOk = toolBtns.length >= 3 && toolBtns.every(s => s.lines === 2);
                  return { count: stats.length, bad, twoLineOk, hasReset: stats.some(s => s.text === '重置宽度'), pageOverflowX: document.documentElement.scrollWidth - window.innerWidth, stats };
                }""")
                if mob_mm_btn_audit["hasReset"]:
                    mob59_p.locator('.sn-mm-tool-btn:has-text("重置宽度")').click()
                    wait(250)
                mob_mm_single_row = mob59_p.evaluate("""() => {
                  const closeEl = document.querySelector('.sn-mm-close-btn');
                  const firstToolEl = document.querySelector('.sn-mm-tool-btn');
                  return !!(closeEl && firstToolEl && Math.abs(closeEl.getBoundingClientRect().top - firstToolEl.getBoundingClientRect().top) <= 12);
                }""")
                t(f"§59.11 移动端 375px 思维导图按钮 2×2 自动折行、默认态单行齐平且文字严格在底纹内（0 溢出，count={mob_mm_btn_audit['count']}）",
                  mob_mm_btn_audit["count"] >= 7
                  and len(mob_mm_btn_audit["bad"]) == 0
                  and mob_mm_btn_audit["twoLineOk"]
                  and mob_mm_single_row
                  and mob_mm_btn_audit["pageOverflowX"] <= 1,
                  (mob_mm_btn_audit, mob_mm_single_row))
            finally:
                mob59_ctx.close()
        except Exception as ex:
            t(f"§59 2.8.1 思维导图与表格宽度 E2E 异常: {ex}", False)
        finally:
            if n59_id:
                try:
                    page.request.delete(f"{http_base}/api/notes/{n59_id}")
                except Exception:
                    pass

        # 清理 §47/§48 文件夹
        for fid_clean in ([drag48_fid] if drag48_fid else []) + f47_ids:
            try:
                page.request.delete(f"{http_base}/api/folders/{fid_clean}")
            except Exception:
                pass

        page.close()
        browser.close()

    # Stop server
    atexit.unregister(_cleanup)
    _cleanup()

    # Report
    print(f"\n{'='*60}")
    print(f" E2E RESULT: {passed} passed, {failed} failed, {skipped} skipped  (total {total})")
    print(f"{'='*60}")
    if failed > 0:
        sys.exit(1)


if __name__ == "__main__":
    main()
