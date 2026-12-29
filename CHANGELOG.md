# Changelog

> License note: relicensed from MIT to AGPL-3.0-or-later since 2026-11-06 (`v2.6.4` onward). Releases up to and including `v2.6.3` remain available under the MIT License.

## 2.8.3

### 新增功能
- **表格高度调节与双通道鼠标拖拽**：支持通过编辑栏「增加/减少行高」按钮、表内右键「表格高度」菜单（默认/增加/减少/自定义 28–400px）以及底部整表把手与单行下边框拖拽自由调整行高；全端（编辑/预览/分享/历史/长图导出）排版一致，双端严格白名单安全消毒。
- **Windows 桌面端系统托盘驻留与单实例唤醒**：新增原生系统托盘（零新增依赖），支持左键快速呼出主窗口、右键菜单「打开 Sticky note / 立即同步 / 退出 Sticky note」、资源管理器重启图标自恢复与系统关机自动放行退出；窗口隐藏在托盘时再次双击桌面快捷方式可直接唤醒主窗口置顶。
- **桌面端关闭主窗口首次确认框与「桌面设置」页签**：首次点击右上角关闭按钮弹出确认框（默认「最小化到系统托盘（推荐）」+「记住我的选择，以后不再提示」）；个人中心新增桌面专属「桌面设置」页签，可随时切换最小化到系统托盘或直接退出应用，配置仅存本机档案目录不写注册表，保持绿色版零残留。

### 修复与优化
- **修复思维导图移动端按钮溢出、左侧节点调宽与两段式展开折叠**：移动端思维导图四字工具按钮自适应 2×2 折行零溢出；左侧节点支持左右双边调宽、折叠圆点留出净空、修复连续调宽回弹；「全部展开 / 全部折叠」升级为分支与正文两段式联动，兼容单层与多级标题。
- **修复调高表格后悬停/按下列边框引起的变形与闪烁**：升级自定义行高单元格段落选择器并重写表格视图增量更新与按下锁定逻辑，彻底消除悬停列边框时行高回弹、闪宽、100% 宽表 2px 溢出与边角把手冲突。
- **优化表格四类拖拽实时跟手与可视化参考线**：解决高度拖拽松手才跳变问题，补齐整体宽度、内部列宽、整表与单行高度拖拽期间的全高/全宽蓝色参考线与无裁切实时数值提示胶囊，移除整体宽度 2% 吸附死区（按住 `Shift` 吸附预设档位）；同步加固 5 处附件预览固定高度按钮。

## 2.8.2

### 修复与优化
- **修复多标签页跨标签借票自动登录问题**：`refreshSession()` 刷新成功时同步落盘最新 `user`，跨标签借票分支改为调用真实路由 `GET /api/auth/session-check` 校验会话活性并复用共享 `user`，彻底移除不存在的 `/auth/me` 请求。
- **修复桌面端批量删除异常提示与即时同步触发**：桌面端 `BatchDelete` 不再静默吞错返 200，`BatchDelete`、`RestoreNote`、`CopyNote` 变更入队后均立即唤醒同步调度器。
- **加固桌面端认证时间、连接池校验与运行时临时目录清理**：修复 `localauth` 畸形时间格式（保留对存量库回退兼容）；修复 `OpenGenDB` 双物理连接 PRAGMA 校验逻辑；启动与构建阶段自动清扫异常中断残留的 `.webview2-runtime.tmp-*` / `.old-*` 目录防磁盘泄漏。
- **优化服务端日志与版本比较逻辑**：移除与 `middleware.RequestLog()` 重复的 `gin.Logger()` 消除双倍请求日志；`upgrade_records` 改用语义版本比较替代 SQL 字典序 `MAX(version)`。
- **工程与文档对齐**：补齐 CI 生命周期钩子与 `./dpapi` `-race` 检查，修正公开仓 `Makefile` 端口配置，对齐 2.8.1 单设备退出与全量 118 路由文档说明。

## 2.8.1

### 新增功能
- **笔记大纲思维导图只读预览**：根据笔记大纲一键生成思维导图，支持 4 种结构切换、全屏预览、节点拖拽自由调宽（云同步记忆）、分支/正文折叠、画布缩放拖拽及节点右键跳转定位。
- **笔记预览与编辑全态大纲**：预览态右侧大纲支持「收起 / 展开」（收起后「展开」按钮原地悬浮且不占列宽、不随正文滚动）；编辑栏新增「大纲」开关，编辑态实时展示大纲并可一键调起思维导图。
- **窗口锁定**：个人中心菜单新增「锁定窗口」入口并支持独立本地锁定密码，刷新页面仍保持锁定；忘记密码内置二级确认视图，一键安全退出并重置。
- **个人中心「设备管理」（Web + 桌面端）**：查看账号下全部已登录设备的在线/离线状态，支持单独强制下线或一键下线其他设备（在线设备立即退出，离线设备首次连服立即切换为离线未登录状态且不同步任何数据）。
- **表格整体宽度调节与单元格背景填充**：支持拖拽右边缘把手或右键档位调宽，禁用表格及表内文字拖拽防误操作，支持复用背景颜色控件填充/清除单个及框选多个单元格背景色。

### 修复与优化
- **修复多设备退出登录联动问题**：退出登录改为仅退出当前设备，不再误踢其他已登录设备或导致桌面端停止同步。
- **修复表格调宽与移动端搜索显示问题**：修复先调表格整体宽度再调中间列宽闪变铺满的问题，以及移动端短词搜索提示被首条卡片遮挡的问题。
- **优化分享页阅读体验**：默认 1040px 黄金阅读宽，桌面大屏支持右下角一键切换 1040px / 1280px，右侧新增可收起大纲与思维导图只读预览，统一表格与窄屏样式。
- **优化加密笔记查看、新建表格默认宽度、移动端笔记列表与个人中心菜单布局**：加密笔记点击自动弹密码框（PC 取消关窗、移动端取消返列表）；新建表格按列数自动分配宽度（2→35% / 3→50% / 4→75% / 5+→100%）；移动端新增右下角悬浮新建按钮与右上角更多菜单、返回列表自动定位；个人中心菜单调整为用量-我的分享-密码修改-安全问题-窗口锁定-两步验证-设备管理并默认进入「用量」。

## 2.8.0

### 新增功能
- **通用非图片附件与纯前端只读预览中心**：支持 24 类常见文档、文本、压缩包与音视频以单行紧凑胶囊插入正文（完整展示文件名且单行不换行），点击即可按需预览 PDF、Markdown、文本/代码、音视频、DOCX/XLSX/PPTX 与 ZIP 目录树，或按原文件名安全下载；支持当前笔记附件弹窗集中查看与引用保护删除。
- **视频附件默认平铺播放体验**：新插入 `.mp4` / `.mov` / `.webm` 默认平铺展示，支持编辑态拖拽缩放、1X / 1.5X / 2X / 3X 倍速、全屏播放、原文件名一键下载及「收起为胶囊 ↔ 平铺展示」双向切换；导出长图自动抓取首帧渲染 16:9 视频封面。
- **个人中心【我的分享】与分享附件动态权限（Web + PC 桌面端）**：
  - 个人中心新增【我的分享】页签，按「笔记名称 · 笔记链接 · 到期时间 · 附件（允许下载复选框） · 操作（取消分享）」5 列集中管理全部生效中分享链接；
  - 创建分享链接弹框新增「允许下载附件」选项；后台切换附件下载权限实时生效（访客无需刷新分享页面）；
  - PC 桌面端同步开放「分享链接」创建/撤销与【我的分享】管理。
- **分享页图片高清大图预览**：分享页点击图片打开全屏高清查看器，采用原图真实像素尺寸渲染缩放（杜绝放大模糊），新增显式放大/缩小/1:1 原图切换、双击缩放与移动端双指捏合，全面兼容桌面与移动端浏览器。
- **多选批量文档导入（Web + PC 桌面端）**：支持一次选择多个 `.md` / `.html` / `.txt` 文件连续导入并单条汇总结果。
- **笔记总大小实时徽标**：阅读与编辑态标签栏最右侧实时展示正文、图片与附件占用合计与悬停明细。
- **动态附件大小上限与「配额与限额」页重构**：新增 `max_attachment_mb`（1~512 MB）后台热生效配置，将 10 项高频配额/历史/开关卡片统一归口至「配额与限额」页；「全部配置项」页左上角新增返回上一级页面箭头按钮。

### 优化与修复
- **修复分享链接媒体加载**：新增受控分享媒体端点并修复子路径网关锚点冲突，解决分享页图片与视频无法加载问题；平铺视频支持流式播放与下载，未开启附件下载权限时弹窗提示「此文档禁止下载附件。」。
- **修复桌面端与 Web 端笔记列表排序一致性**：统一全链路 SQLite UTC 时间格式、Pull 透传服务端时间、移动/置顶不再误刷更新时间、ACK 回写权威时间及存量旧库启动自动自愈。
- **精简分享与导出长图界面及胶囊文件名完整展示**：分享页移除顶部栏与更新时间（保留底栏「由 Sticky note 分享 · 只读」）；导出长图移除更新时间并将底栏统一为「由 Sticky note 分享」，同时解除长图胶囊截断限制，支持超宽文件名自适应软换行完整展示。
- **性能与稳定性优化**：Element Plus 图标按需注册、代码块复制模块懒加载、编辑/预览切换保留编辑器实例并新增加载占位、并发请求去重与防乱序覆盖、Service Worker 等待型更新保护（编辑中不自动强刷）、自研 Gzip 中间件修复 `HEAD` 协议合规并补齐静态资源 `ETag`。

## 2.7.7

- Predictable document import titles: Web and desktop imports (`.md` / `.txt` / `.html` / `.htm`) now always default to the filename (without extension) as the note title instead of extracting the first `# ` heading from the body; control-char sanitization, empty-title fallback and the 200-char limit remain unchanged while the full document body is preserved intact.
- Multi-level folder click ergonomics: clicking the row of an already-expanded parent folder now only selects it without collapsing its children (collapse is triggered exclusively by the left fold arrow); clicking a collapsed parent still selects and auto-expands it.
- Sidebar & divider visual polish: bolded level-1 folder names and "我的笔记" (`font-weight: 600`) for clearer hierarchy; replaced the flat 5px exposed gap next to column resizers with a subtle 10px primary-blue gradient shadow (paired for light and dark themes).
- History preview table fix: added missing borders, cell padding and rich-text block styles (headings, lists, blockquotes, code, tables, images) to `NoteHistoryDialog.vue` so table columns no longer run together in version previews.
- Docs & showcase refresh: reorganized Chinese/English READMEs, updated the fnOS package description and refreshed website/README demo screenshots to showcase 3-level folders, tags, pinning, linear lock icons and the fixed history preview table.
- No breaking schema changes, no new runtime dependencies. Baseline at the time remained `2.7.6` (regular release).

## 2.7.6

- Public IPv6 listener disabled by default (`listen_ipv6=false`): the server now binds IPv4 (`tcp4 0.0.0.0:<port>`) plus the fnOS gateway unix socket (`app.sock`) by default, eliminating accidental public IPv6 port exposure on NAS devices while keeping fnOS App / FN Connect / LAN IPv4 access unaffected.
- Hot-toggle IPv6 listener with explicit risk confirmation: administrators can enable or disable `listen_ipv6` anytime under **System Config → All Configs** (`/admin-configs`) without restarting the app; the IPv6 listener runs independently with `IPV6_V6ONLY=1` so toggling never interrupts IPv4 traffic, and enabling requires acknowledging an explicit security risk warning.
- Container healthcheck alignment: updated `Dockerfile` and `build-docker.sh` `HEALTHCHECK` URLs to `http://127.0.0.1:13389/api/health` for deterministic IPv4 loopback probing.
- Established as the baseline release at the time (`2.7.6`, 2026-12-23; now previous baseline read-only); no breaking schema changes, no new runtime dependencies.

## 2.7.5

- Animated image insertion end to end: click-insert, clipboard paste and drag-drop now accept GIF / animated WebP / APNG with all frames preserved (binary frame detection skips Canvas re-compression); Windows desktop adds native `CF_HDROP` / bitmap / text clipboard reading for locally copied animated files.
- Embedded image extraction on import: Markdown and HTML imports unpack Base64 `data:image/*` images (static PNG/JPG/WebP and animated GIF/WebP/APNG) into `/uploads/` with SHA-256 de-duplication, rollback on failure and a post-extraction note-size check.
- Image safety hardening: zero-re-encode `DecodeConfig` header validation plus a pure-Go WebP dimension check (max 8192 px per edge, 40 MP total) against pixel-bomb files, Base64 import caps with rollback, and a desktop symlink/size guard for dropped files.
- Web import fix: importing from the "My Notes" view no longer fails with "invalid folder parameter" (`folder_id=default` is handled consistently on both frontend and backend).
- Dark-mode contrast: black and neutral dark text colors map to the same near-white range as the default body text on dark backgrounds; chromatic dark text is lifted to WCAG AAA (7:1).
- Color pickers: the text color picker gains a "Default color" button and the background picker a "Clear background" button beside Reset, removing only that attribute without touching other formatting.
- Find & shortcuts: `Ctrl+F` / `Ctrl+H` are now taken over in reading and editing views (including when the title input is focused) with a custom find bar instead of the browser dialog; toolbar buttons show shortcut hints on hover; a new keyboard button opens a draggable, scrollbar-free shortcut reference panel that closes only via its close button.
- Slash menu: the `/` menu no longer scrolls, flips above the caret near the page bottom and follows the caret while the editor scrolls (closing once the caret leaves the visible area).
- No breaking schema changes, no new runtime dependencies.

## 2.7.4

- Editor line height & edit/preview typography parity: added block-level line-height presets (`默认` = CSS `2.0`, `1.0` = CSS `1.2` to prevent CJK overlap, `1.5`, `2.5`) with Ctrl multi-selection batch apply and sanitized persistence (`line-height` 1.0–3.0); unified default `line-height: 2`, `font-size: 16px`, paragraph/list/heading margins, empty-paragraph height (`2em`), and task-list checkbox alignment across Edit, Preview, View, Share, and History surfaces.
- Find & Replace: added a non-destructive floating search-and-replace bar (`EditorSearchBar.vue`, `searchReplace.js`) triggered by `Ctrl+F`/`Ctrl+H` or the last toolbar button, supporting case-sensitive, whole-word, regex (with safe invalid-regex fallback), replace current, and single-undo replace-all while preserving inline marks.
- Visual 8×10 table grid picker & cell merge/split: clicking the Insert Table button opens a visual 8×10 grid picker (`TableGridPicker.vue`, with-header checked by default); preserved multi-cell `CellSelection` on right-click and added "合并单元格" / "解除合并" in both `TableContextMenu.vue` (without Delete Table) and the toolbar Table dropdown, with `colspan`/`rowspan` sanitized and persisted end-to-end.
- Editor non-table context menu & desktop clipboard bridge: added `EditorContextMenu.vue` / `useEditorContextMenu.js` with clipboard, inline formatting, block conversion, find & replace, and delete-block actions, preserving native right-click on images and `Shift+Right-Click`, plus native Wails `ReadClipboardText` paste on Windows desktop.
- Web import bug fix & linear lock icons: fixed main workspace Web import button (`NotesView.vue` missing `fileInput` destructuring + tag-scope folder alignment); replaced remaining colored lock emojis (`🔒`) in encrypted note preview headers, All Notes cards, and Trash with a uniform linear SVG `LockIcon.vue`.
- Established as the baseline release at the time (`2.7.4`, now previous baseline read-only); no breaking schema changes, no new runtime dependencies.

## 2.7.3

- Mobile tag filter & management: added a tag filter button (`TagFilterDropdown.vue`) next to the folder filter in `/notes-list` that syncs the left header title to `[tag icon] <tag>` (mutually exclusive with folder filter); added top-level "New Tag" and "Manage Tags" entries (`TagManageDialog.vue`) matching "Manage Folders" (move up/down, rename, delete).
- Full tag lifecycle & cross-device sync: added the `user_tags` per-user catalog table (`POST /api/notes/tags`, `PUT /api/notes/tags/move`) supporting empty explicit tags and persistent custom ordering across PC/Web/Mobile while preserving locked-folder privacy; added sidebar `+ New Tag` button and 4-direction context menu sorting (`Move Up / Down / Top / Bottom`); synchronized across devices via `TAG_CATALOG` ops and Bootstrap snapshot projection.
- Windows desktop self-signed HTTPS certificate trust & manager: added fail-closed TLS verification with explicit certificate risk dialog (showing host, exact error category, Subject/Issuer, validity, and SHA-256 fingerprint), per-host SHA-256 pinning persisted outside Bootstrap generations, automatic re-prompt on cert rotation, and a permanent "Trusted Certificates" manager modal (`TrustedCertsDialog.vue`) in Account & Device for viewing, revoking, or clearing all trusted certs.
- Windows desktop crash fix: replaced HTML `<input type="file">` with native Wails `OpenFileDialog` (`PickAndImportNote`, `PickAndUploadImage`) to eliminate instant client crashes when closing file dialogs (Open / Cancel / ESC) under WebView2 Evergreen.
- Global browser context menu guard: added `contextMenuGuard.js` across both Web and Windows desktop to suppress native browser right-click menus on blank areas, toolbars, and buttons while preserving all custom context menus and allowing native right-click on text inputs, non-table editor paragraphs, note/lightbox content images (copy/save image, including images inside editor tables), and active text selections.
- Codebase maintainability (`TD-008 ~ TD-015` paid off): split all 8 oversized hotspot files (`sync_bindings.go`, `main.go`, `upgrade.go`, `bootstrap.go`, `worker.go`, `snapshot.go`, `manager.go`, `AppSidebar.vue`) below soft limits (`hotspot_lines.py` PASS with `FAIL=0, WARN=0`).
- No breaking schema changes, no new runtime dependencies.

## 2.7.2

- Pinned notes collapse toggle: `ListNotes` (FTS & non-FTS paths) returns exact `pinned_total`; when more than 5 notes are pinned in the workspace sidebar, the pinned section defaults to showing the first 5 with an "展开置顶（N）/ 收起置顶（N）" toggle that resets on folder/tag/search/page change.
- PC long-press drag-and-drop move: added `useNoteDragMove.js` (~200ms hold threshold, 500ms hover auto-expand on collapsed unlocked parents) across both the workspace list and the All Notes grid (non-batch mode) to move notes into "My Notes" or 1st/2nd/3rd-level folders.
- Folder hierarchy SVG & sidebar ergonomics: replaced text branch glyphs with crisp inline SVG (`FolderBranchIcon.vue`), added `flex-shrink: 0` on sidebar items to prevent height compression when folders expand, and enabled clicking an unlocked parent folder row to select and toggle expand/collapse (while the left chevron remains toggle-only).
- Editor `Ctrl` multi-selection & batch formatting: added `multiSelection.js` supporting discontinuous multi-range selection across paragraphs with persistent highlighting, batch inline marks/styles, block types/alignment/indent/lists/quotes, single-transaction `Backspace`/`Delete`, and newline-joined `Ctrl+C` copy.
- Joplin-style table enhancements: added `tableOps.js`, `useTableInteractions.js`, and `TableContextMenu.vue` with hover `+` quick column/row insertion (row `+` anchored to the first column), localized Chinese context menu (dynamic move row/column, insert/delete row/column, no accidental Delete Table), and locked first-row header (`th`).
- Tag system restoration & dark-mode danger legibility: added `PUT/DELETE /api/notes/tags` (preserving `updated_at`, honoring folder lock isolation, indexing encrypted note tags, and bridged through server ChangeLog + desktop Wails/Outbox), title-bar tag row with modal editor (`NoteTagDialog.vue`), collapsible sidebar tag section (`SidebarTagSection.vue`, 32px gap below Trash, count-free, right-click rename/delete), and lifted dark-mode danger/error text to `#ff5c5c` (WCAG AA 4.83:1).
- Comprehensive test & CI hardening: upgraded `hotspot_lines.py` (`.vue` 800 / non-test `.go` 700) & `coverage_matrix.py` (Method+Path 100% coverage across 101 APIs + 13 routes, 0 gaps) into CI, expanded backend 3-suite (smoke 501 / migrate 35 / edge 36), expanded Playwright E2E to §1–§50 (171/171), added desktop 6-package coverage floors & Playwright browser caching, and hardened `verify-fpk.sh` (`cmd/wizard/config` LF).
- No breaking schema changes, no new runtime dependencies.

## 2.7.1

- Multi-level folders (up to depth 3): supports nested 1st/2nd/3rd-level folders with per-level ordering, duplicate name checks, increased per-user quota (100), independent parent/child folder access locks (unlocking an encrypted parent auto-expands children), wider resizable sidebar, breadcrumb path hints, collapsed-ancestor active-note indicator dot, and indented mobile folder picker.
- Note pinning: pin/unpin notes in All Notes and their owning folder without altering `updated_at` or version history (supported on locked encrypted notes too); fixed sort displacement when creating/saving notes alongside pinned entries; displays muted lock & pin status icons (lock before pin) and a neutral 2px pin divider (light & dark themes).
- Unified context menus & popconfirms: unified PC folder/note hover & context menus (mutually exclusive across menus), mobile long-press bottom action sheet, and bottom-left user menu (bumped to 14px with an inline geometric info icon); unified all `el-popconfirm` dialogs to arrowless floating cards with content-fit width and equal-width centered buttons split across the dialog midline.
- List, card & About dialog polish: hid scrollbars while preserving wheel/touch scrolling on both the main note list and `/notes-list` grid view; enforced uniform 2-line preview height across all `/notes-list` cards; fixed context-active blue border clipping under list dividers and doubled spacing between Edit and More buttons (`24px -> 12px`); upgraded the About dialog (`AboutDialog.vue`) with a 15px version line matching body color and a footer GitHub repository icon button.
- Dark mode & editor color picker: fixed dark-mode danger plain buttons, danger tags, and error alerts turning near-black (`#180707` -> light red `#fce9e9`); lifted dark-mode info/table/overlay neutral greys to cohesive Slate blue tones (`#2a3a54`, etc.); made editor text-color and background-color popovers mutually exclusive with outside-click / Escape dismissal, and updated the 6 default color presets to `#A6A6A6`, `#C00000`, `#FFC000`, `#00B050`, `#0070C0`, `#7030A0`.
- Established as the baseline release at the time (archived read-only); no breaking schema changes, no new runtime dependencies.

## 2.7.0

- Admin Operation Logs management: added a "Clear Logs" danger button with popconfirm next to "Reset" in the Admin Logs page (`DELETE /api/logs`), clearing historical records while retaining one audit entry ("清除日志") and recording a structured `admin_logs_clear` audit event.
- Admin Operation Logs retention policy: added `admin_log_retention_days` to System Config → All Configs (default `180` days, range `0~3650`, `0` = keep forever). Expired rows are automatically cleaned on startup, every 24 hours, and immediately upon config update via signal.
- UI layout fix: fixed inconsistent horizontal spacing between filter inputs and action buttons in the Admin Logs filter bar by removing Element Plus's extra `.el-button + .el-button` left margin so all items share uniform `12px` flex gap with responsive wrapping.
- No breaking schema changes, no new runtime dependencies.

## 2.6.9

- Windows desktop client slimming & crash protection (Plan A): the default portable zip drops from ~272 MB to **~7.7 MB** (-97%) by using the system WebView2 Evergreen runtime instead of bundling ~252 MB Fixed Version inside the main archive. Added a startup crash sentinel (`startup-guard.json`) with automatic tiered safe rendering fallback (`safe_gpu` → `safe_full` → Chinese recovery guidance), CLI flags (`--safe-mode` / `--disable-gpu` / `--reset-safe-mode`), one-click standard rendering restore in Profile → Account & Device, and an optional standalone trimmed compatible WebView2 156 pack (`webview2-runtime-156.0.4314.50.tar.xz`, 183.6 MB) that auto-extracts when placed next to the exe.
- Desktop client UX: added manual "Check for Updates" against GitHub Releases (never phones home automatically, never auto-downloads), surfaced local device name / last revalidation / last TOTP verification timestamps in Account & Device (preserving per-login 2FA verification), and polished section & button spacing in the Account & Device settings panel.
- Server & editor fixes: fixed `tableExt.parseCellColWidth` logical column mapping for legacy merged tables with `colspan`/`rowspan`, added `ServeUpload` regression tests for Windows lowercase drive paths and access control, fixed a `RestorationGate` `TryEnterRequest` high-concurrency polling livelock, and refreshed Go `govulncheck` vulnerability baselines ahead of 2026-12-31 expiry (server 231→1, desktop 1→1, renewed to 2027-06-30).
- No breaking schema changes, no new runtime dependencies.

## 2.6.8

- Security & data consistency: bootstrap snapshots now build a fresh allowlisted SQLite database (eliminating non-first-user FK failures and freelist/sensitive-table residue; download strictly scoped to owner); folder access locks enforced across all mutation/trash/public-share exits; `sync/push` enforces HTML sanitization, note/content quotas, and encrypted-column updates; TOTP/password `bcrypt` moved out of write-lock transactions; `RestorationGate` atomic TOCTOU fix and graceful background-worker draining.
- Frontend security & UX: eliminated `v-html` XSS risk in note list previews, tightened `DOMPurify` style/input allowlists, unified single-flight session refresh, hid unimplemented desktop-only 501 menu entries, fixed Workbox `/api/` and `/uploads/` `NetworkOnly` rules, dark-mode primary button hover, and poster syntax highlight CSS.
- Desktop client reliability: fixed worker re-attachment on bootstrap failure, single-flight token exchange drain, cross-server portable import rebind guard, `SENDING`/`CONFLICT` outbox head-of-line blocking, folder ID remapping on generation carry-over, and WebView2 runtime trimming with atomic upgrade refresh.
- Performance & fnOS lifecycle: narrowed `notes_fts_au` trigger to `OF title, content_text`, added 4 idempotent composite indexes, paginated history snapshots, excluded `/api/sync/snapshot/` from gzip, allowed clearing `cors_origins`, and hardened fnOS `cmd/main` two-stage orphan sweep, `app.sock` self-heal, and `$TRIM_TEMP_LOGFILE` diagnostics.

## 2.6.7

- All-notes view: selecting a note (preview/edit) now shows a small blue dot next to the folder that owns it in the left folder list, so the note's folder is identifiable at a glance.
- The dot uses the same style as the selected-note dot in the note list; it follows selection changes and disappears when no note is selected. Applies to the default "My Notes" folder and custom folders, and only in the All Notes view.
- Pure front-end change: no schema, API, backend or dependency changes.

## 2.6.6

- Autosave: saves now run through a serial queue keyed by an edit revision, so a stale save response can no longer overwrite newer input; pending saves are flushed before switching notes.
- Sync integrity: local business writes (note and folder mutations, restore, reorder, batch delete, trash purge) commit together with the desktop Outbox in a single transaction; sync cursor, state parsing and JSON serialization errors now fail closed instead of being ignored.
- Toolchain: Go 1.26.11 across server, desktop, CI and Docker images (GO-2026-6859).
- Large payloads: the default HTTP body limit is raised to 120 MB so 100 MB notes fit with JSON overhead; the business (100 MB) and transport (128 MB) caps are unchanged.
- Engineering: logger Init/Close lifecycle serialized (fixes handle leaks and Windows log-file delete failures); shared cross-boundary error contract fixture; Stylelint added to lint; desktop disables the Service Worker; web PWA precache slimmed; the editor is split into async chunks; `minimatch`/`glob` pinned via overrides.
- No schema changes. Only build-tooling devDependencies (Stylelint/postcss-html) and two transitive security override pins were added; runtime dependencies unchanged.

## 2.6.5

- Mobile System Config → All Configs: long unbroken values such as the CORS allowlist now wrap inside the card instead of causing horizontal scrolling.
- Desktop unchanged. No schema, API or dependency changes.

## 2.6.4

- Scrollbars: the PC note list, viewer and editor show a faint scrollbar while scrolling and hide it 3 seconds after scrolling stops; mobile hides scrollbars entirely while keeping scrolling functional.
- Mobile list page: restored 16px side padding and top spacing; removed the constant 56px false scroll on the profile page; header/sidebar logo now uses the app icon.
- System Config: added cards for history versions per note, retention days and total size cap; the all-config API no longer exposes five internal marker flags.
- No schema changes, no new dependencies.

## 2.6.3

- Reading layout: the title bar stays pinned; content and the right outline scroll independently; the outline remains visible when content reaches the bottom.
- Wheel routing follows the pointer: content scrolls content, outline scrolls outline. When the outline has no overflow or reaches its top/bottom, the wheel is ignored and does not move the content.
- The outline scrollbar appears while scrolling and hides 3 seconds after scrolling stops.
- No schema changes, no new dependencies.

## 2.6.2

- Note menu UX: fixed item order and a 140px minimum width; encrypted notes show only "Decrypt" until the view password is entered, then the full menu (History / Share are disabled with a "decrypt first" hint).
- History retention is configurable in System Config → All Configs: max versions per note (0 = stop creating new history), retention days, and a global size cap. The database is the runtime source; environment variables only seed the first creation. Per-note trimming happens on every save, and config changes trigger an asynchronous cleanup.
- All-config page copy cleanup: removed version/ticket references, renamed the legacy flag key, and removed the obsolete `allow_external_images` key. Existing databases are refreshed on startup.
- No schema changes, no new dependencies.

## 2.6.1

- Upgrade/restart hardening: `stop` now sweeps every leftover process by the app binary path (not just the pidfile PID), waits for exit and removes a stale `app.sock`; `start` clears the socket first and fails closed if the port is already served by an untracked instance.
- VM upgrade harness now asserts exactly one instance, socket presence, Unix/TCP health, gateway API 200 and no "Bad Gateway" response.
- CI: multi-arch Docker builds use `$BUILDPLATFORM` + `TARGETARCH` cross-compilation instead of QEMU rebuilding npm/vite/Go for arm64.
- No schema changes, no new dependencies.

## 2.6.0

- Share links for non-encrypted notes: create a read-only public link from the note menu with a 1 / 7 / 30-day expiry.
- The 32-byte random token is returned only once; only its SHA-256 hash is stored. Links can be revoked at any time and stop working immediately.
- Public page `/share?t=<token>` needs no login, sends `noindex` / `no-store`, and shows only the title, content and updated time.
- Encrypted notes cannot be shared; a global `share_enabled` switch is available in the admin settings.
- Folder-lock and ownership checks apply; create/revoke events are audited; share rows are removed with permanent deletion, trash purge and user deletion.
- No new dependencies.

## 2.5.0

- Version history for non-encrypted notes: the previous state is captured before every save, and a background job adds an automatic snapshot every 10 minutes for changed notes (content-hash deduped).
- Note menu → Version history: list (time / source / size), read-only preview, one-click restore. Restoring first snapshots the current state, so the restore itself can be undone.
- Retention defaults: 50 versions / 180 days / 2 GB (`HISTORY_MAX_PER_NOTE`, `HISTORY_RETENTION_DAYS`, `HISTORY_MAX_TOTAL_MB`). Cleanup runs in a single transaction and rolls back on any failure.
- History is removed with permanent note deletion, garbage collection of the trash, and user deletion.
- Boundary: encrypted notes are excluded in this version; history is server-side only (desktop shows a hint to view it in the web app). No new dependencies.

## 2.4.0

- Search syntax: `q` now accepts `tag:`, `folder:` (quote names containing spaces), `sort:updated|created|title`, `since:YYYY-MM-DD` and `until:YYYY-MM-DD`. Unrecognized or invalid tokens fall back to plain keywords. All values are parameterized.
- Editor: typing `/` at the start of a paragraph opens an insert menu (headings 1–3, bullet/ordered/task lists, quote, code block, table, divider) with keyword filtering, arrow-key navigation, Enter to run and Esc to close.
- Reading view: notes with two or more headings (h1–h3) show a sticky outline on the right; click to jump. Hidden on narrow screens and mobile.
- No schema changes, no new dependencies.

## 2.3.3

- Refactor: the six oversized Vue components (note list, editor toolbar, note workspace, profile, sidebar, desktop account card) are now all under the 800-line soft limit. Logic moved into composables; profile tabs became child components; list/profile styles moved to shared prefixed CSS. Zero UI or behavior change (templates/styles byte-compared against the 2.3.2 baseline).
- fpk: full icon set (icon_0/64/128/256/512, 512 root icon) and stricter package assertions (ELF arch, single binary, CRLF, transparent icon corners).
- No schema changes, no new dependencies.

## 2.3.2

- Fix: opening a note, entering edit mode without changing anything, then switching back to preview no longer marks the note as modified or moves it to the top of the list.
- Root cause: the editor's normalization of stored HTML (line breaks, link `target/rel`, `b`→`strong`, `div`→`p`, style order, table width projection) was treated as a user edit.
- Fix A: the editor flush baseline now uses the editor's normalized HTML (captured synchronously on `onMount`).
- Fix B: the save layer keeps a `title/content/tags` baseline and skips no-op writes entirely.
- Shared by desktop and web; no schema changes, no new dependencies.

## 2.3.1

- Desktop/web API contract alignment: the "Export all" summary now reports "N notes in encrypted folders"; the note list re-sorts by updated time after saving on desktop; operations on locked folders return 423 with an "unlock first" message; restored notes expose `folder_locked`; moved notes return `version`; desktop `public-config` carries the default trash retention days.
- No schema changes, no new dependencies.

## 2.3.0

- Folder encryption (access lock): any folder can be encrypted from its context menu. Once locked, its notes disappear from all notes/search/tags/trash/counts/exports; unlock per session with the folder password; relocks on logout, browser tab close, or desktop app exit. Orthogonal to per-note encryption. "Export all" follows the current unlock state. No in-app password reset — recovery is admin-side only.
- Backend adds three columns (`is_encrypted`, `encrypt_password_hash`, `encrypted_at`), lock/unlock endpoints and HMAC unlock grants bound to user/token version/password fingerprint; every read path fails closed; locked-folder writes/deletes return 423 `FOLDER_LOCKED`; the desktop keeps unlock state in process memory; sync payloads carry the lock fields (absent = keep current lock state).
- No new dependencies.

## 2.2.2

- New: export a note as a long image (PNG) from the note view "more" menu — fixed 800px light poster layout with title/date header and footer, task-list checkboxes rendered as static symbols, same-origin images inlined automatically. The menu entry sits above "Download" with a divider; long code lines soft-wrap in the exported image instead of being clipped.
- Very long notes are handled by windowed PNG encoding (no canvas height cap), with adaptive DPR fallback for size/sharpness balance.
- Markdown export now embeds images as base64 data URIs (single-file, renders in Typora/VSCode/Obsidian); failed or non-whitelisted sources gracefully fall back to the original reference.
- Table column widths resized in the editor are now persisted and preserved across read/preview/long-image views (new colgroup/col whitelist on both backend sanitizer and frontend sanitizer, plus visible drag handles).
- Encrypted notes require the note password before export; the plaintext is rendered in-browser only (nothing is stored, quota-free, excluded from backups).
- New dependency: @zumer/snapdom 3.5.0 (MIT, zero runtime dependencies), loaded lazily on first export.

## 2.2.1

- Preview: empty paragraphs now keep the same line height as the editor, so blank lines no longer collapse in read/preview mode.
- TXT import (and plain-text paste) now creates one paragraph per line, so block formatting (e.g. heading) applies to a single line instead of the whole block.
- Markdown paste is handled by the official editor paste hook (single insert) with a tightened trigger regex; plain text like `-2026` lists is no longer misconverted.
- Long unbroken tokens (Base64/URLs) now wrap in preview containers.
- Notes imported via the web UI now land in the currently selected folder.
- New admin endpoint and button to clear finished backup job records (running jobs are always preserved).

## 2.2.0

- Unified fnOS gateway mode: unix socket + TCP dual-track listeners.
- Desktop client improvements for session recovery, bootstrap visibility and local-first sync.
- CORS handling for fnOS App / FN Connect relay forms.
- Security hardening and dependency updates.

## 2.1.x

- Mobile startup fixes, CORS refinements and admin route compatibility.
- Blob payload channel and binding-layer timeout guards.
- Desktop sync and session recovery improvements.

## 2.0.0

- First public-facing stable baseline.
- Rich-text notes, full-text search, encryption, TOTP, multi-user isolation.
- fnOS FPK packaging and Windows desktop client.

Earlier changes are summarized in GitHub Releases.
