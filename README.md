<div align="center">

# Sticky note · 便签

**你的笔记，存在自己家里。**

专为飞牛 NAS（fnOS）与私有云打造的开源多用户富文本笔记应用。  
写作、检索、加密、版本历史、公开分享、定时备份与 Windows 离线同步，全部运行在你自己的硬盘上。

[![Release](https://img.shields.io/github/v/release/yangzhenwei777/fnos-stickynote?display_name=tag&sort=semver&label=release)](https://github.com/yangzhenwei777/fnos-stickynote/releases)
[![CI](https://github.com/yangzhenwei777/fnos-stickynote/actions/workflows/ci.yml/badge.svg)](https://github.com/yangzhenwei777/fnos-stickynote/actions/workflows/ci.yml)
[![Docker Pulls](https://img.shields.io/docker/pulls/davyang/sticky-note)](https://hub.docker.com/r/davyang/sticky-note)
[![License](https://img.shields.io/github/license/yangzhenwei777/fnos-stickynote)](LICENSE)
[![Platform](https://img.shields.io/badge/platform-fnOS%20%7C%20Linux%20%7C%20Windows-1d5ec4)](#快速开始)

简体中文 · [English](README.en.md)

[功能一览](#功能一览) · [界面预览](#界面预览) · [快速开始](#快速开始) · [安全与隐私](#安全与隐私) · [技术架构](#技术架构) · [常见问题](#常见问题)

<img src="docs/images/pc-main.jpg" alt="Sticky note 亮色阅读主界面" width="100%">

</div>

---

## 为什么选择 Sticky note

- **数据只属于你**：笔记、附件与账号全部落在本地硬盘。零遥测上报、零第三方云端中转，备份目标也由你指定。
- **一套部署，全家共用**：多用户严格隔离，首个注册用户自动成为管理员，并默认关闭后续公开注册，兼顾家庭便利与公网安全。
- **完整，但不臃肿**：富文本排版、中文全文搜索、笔记加密、文件夹访问锁、版本历史、公开分享、WebDAV 加密备份与 Windows 离线客户端，全部收束在一个单二进制内。
- **部署极简**：飞牛应用中心一键装 fpk（amd64 / arm64），或用 Docker、单二进制直接启动，无需 Redis、消息队列或外置数据库。
- **适合长期常驻**：Go + 纯 Go SQLite（`CGO_ENABLED=0`），内存与 CPU 占用低，专为 7×24 小时运行的 NAS 设计。

> 当前已发布版本 **2.8.3**（现行基线 2.8.0，2026-12-24 确立；上一基线 2.7.6 转历史只读），最新版本见 [Releases](https://github.com/yangzhenwei777/fnos-stickynote/releases)；每次发布前均完成 fnOS 真机、桌面绿色版与多端回归验证。

## 功能一览

| 模块 | 核心能力 |
|---|---|
| **高效写作** | 完整富文本排版、四档行距与编辑/预览一致、`Ctrl` 多选批量操作、`/` 斜杠命令、全局 `Ctrl+F`/`Ctrl+H` 查找替换、快捷键浮层、3 秒自动保存 |
| **表格与附件** | 8×10 表格选择器、表格整体宽度调节与单元格背景填充、悬停 `+` 增行列与合并拆分；无损动图、24 种通用附件与纯前端只读预览中心（PDF / Office / ZIP / 音视频 / 代码）、视频默认平铺倍速播放 |
| **大纲与导图** | 阅读与编辑全态大纲（预览态支持收起/展开）、一键生成大纲思维导图只读预览（4 种结构、全屏、节点调宽与云同步）、滚轮分流、笔记总大小徽标 |
| **目录与标签** | 三级嵌套文件夹（上限 100）、一级文件夹加粗、拖拽跨夹移动、笔记置顶折叠；全端独立标签（新建、自定义排序、跨端同步） |
| **中文检索** | SQLite FTS5 全文索引 + 短词模糊回退，支持 `tag:` / `folder:` / `sort:` / `since:` / `until:` 组合语法 |
| **安全与设备** | 单篇 AES-256-GCM 加密、文件夹访问锁、独立本地密码窗口锁定、个人中心「设备管理」（在线/离线监控、单设备退出、一键精准下线）、TOTP 两步验证、默认关闭公网 IPv6 |
| **历史与分享** | 保存前与 10 分钟自动快照、预览与一键恢复；公开分享链接（1/7/30 天、1040/1280px 宽屏切换、大纲与导图预览、高清大图预览、动态附件下载开关与「我的分享」管理） |
| **备份与管理** | WebDAV 定时 `.snbak` 加密备份、主密钥导出与可信整站恢复；配额与限额 10 卡重构、动态附件上限、注册开关、操作日志检索/清理与保留期限 |
| **多端互通** | 浏览器 / PWA / 移动端独立布局（悬浮新建 + 更多菜单 + 返回定位）、飞牛 App / FN Connect；Windows 不到 9 MB 轻量绿色版（离线 SQLite + 增量同步） |
| **导入导出** | 多选批量导入 MD / HTML / TXT（默认以文件名作标题，自动解包内嵌静/动图）；导出单篇 MD（图片内嵌）、批量 ZIP、清晰长图 PNG |

## 核心体验

### 写作与媒体：从随手记录到长文排版

- **排版一致且顺手**：覆盖标题、加粗、斜体、下划线、删除线、引用、等宽代码块、有序/无序列表与任务清单、8 款字体 / 12–32px 字号、四档行距（编辑 / 预览 / 分享 / 历史排版统一）、格式刷、文字与背景色（支持一键恢复默认/清除）、0–5 级缩进、链接、分割线及正文自绘右键菜单。
- **批量与效率**：按住 `Ctrl` 可多选不连续文本，批量修改格式、删除或拼接复制；段首输入 `/` 唤起完整斜杠命令菜单（无滚动条，近底自动上翻并随滚动定位）；工具栏按钮悬停即见快捷键，并附可自由拖拽的快捷键说明浮层。
- **更强的表格与通用附件**：可视化 8×10 网格插表，按列数智能分配默认宽度（2→35% / 3→50% / 4→75% / 5+→100%），支持表格整体宽度拖拽/右键调宽、单元格背景填充与清除、悬停 `+` 快捷增行列、合并拆分；支持 24 种常见文档、压缩包与音视频以单行紧凑胶囊插入并纯前端只读预览（PDF / Office / ZIP / 音视频 / 代码），视频附件默认平铺倍速播放。
- **动图与查找替换**：点击上传、粘贴、拖拽全面保留 GIF / 动态 WebP / APNG 动图帧（含分辨率防炸弹校验）；阅读态与编辑态统一接管 `Ctrl+F` / `Ctrl+H`（阅读态只读查找，编辑态支持正则与一键替换）。
- **无感保存**：停止输入 3 秒自动保存（串行队列 + 编辑修订防覆盖），也可 `Ctrl+S` 立即保存。阅读态与编辑态彻底分离，零改动切换不误置顶。

### 阅读与整理：清晰克制的层次感

- **全态大纲与思维导图只读预览**：标题与操作栏吸顶固定，正文与右侧 h1–h3 大纲独立滚动（预览态支持收起/展开，收起后「展开」按钮原地悬浮不占列宽；编辑栏搜索前新增「大纲」开关）；支持根据笔记大纲一键生成思维导图只读预览（逻辑结构图 / 思维导图 / 组织架构图 / 目录组织图 4 种结构、全屏预览、节点自由调宽与云同步记忆、分支/正文折叠、节点右键回跳原文）；标签栏右侧实时展示笔记总大小。
- **三级文件夹与防误折交互**：支持 1/2/3 级嵌套（上限 100）、独立排序与 PC 长按拖拽跨夹移动；一级文件夹与「我的笔记」加粗显示；折叠态点整行选中并自动展开，已展开态点整行仅选中不折叠（仅点左侧箭头收起）。
- **置顶与归属定位**：置顶笔记超过 5 条时默认收起并支持展开；「全部笔记」视图中选中任意笔记，左侧所属文件夹自动点亮归属蓝点（子夹折叠时透传到可见上级）。
- **全端标签体系**：支持无笔记的独立新建标签、右键四向自定义排序、移动端下拉筛选与管理弹窗，并在 Web 与 Windows 桌面端间增量同步。
- **回收站与附件**：删除进入回收站，可还原或永久删除（级联清理附件、版本历史与分享链接）；附件经魔数校验与生命周期状态机管理，删除后保留 24 小时恢复窗口。

### 安全与网络：默认更保守

- **多维安全与设备管理**：单篇笔记 AES-256-GCM 密文落库（PBKDF2 600,000 次迭代，每篇独立 salt/nonce）；文件夹访问锁为会话级可见性隔离；新增独立本地密码「窗口锁定」防暂离窥屏（刷新仍保持锁定，忘记密码内置二级确认一键退出重置）；个人中心新增「设备管理」（Web 与桌面双端查看所有已登录设备在线/离线状态、单设备退出登录不再误踢他端、支持单独或一键精准下线，离线设备首次连服立即切为离线未登录状态且不同步任何数据）。
- **默认关闭公网 IPv6 监听**：主监听收敛为 IPv4 `0.0.0.0:<port>` + 飞牛统一网关 `app.sock`，避免具备公网 IPv6 的 NAS 默认直接对外暴露端口。管理员如需开启，可在【系统配置 - 全部配置项】确认明确安全风险后实时热启停 `listen_ipv6`（`IPV6_V6ONLY=1`，无需重启）。
- **全链路纵深防御**：TOTP 两步验证与恢复码、安全问题找回、IP/用户名/账号三层防爆破（首管建立后默认关闭自助注册）、CAS 并发冲突提示（409）、bluemonday + DOMPurify 双端消毒、CSP、剥除外链图、列表纯文本摘要及 `token_version` 全局会话吊销。

> 安全边界：加密笔记的密码无法找回，也无法被管理员重置；文件夹访问锁是可见性访问锁，不对正文做二次加密，忘记密码需要管理员在服务端处置。请在开启前妥善保管口令。

### 历史、分享、导入导出与灾备

- **版本历史**：每次保存前同事务留存快照，后台每 10 分钟为有变更的笔记补去重快照，支持只读预览与一键恢复（恢复前先快照当前内容，可再撤销）；默认每篇 50 份 / 180 天 / 全库 2GB。
- **只读分享**：生成 1 / 7 / 30 天公开链接（`/share?t=...`），随时撤销，支持全局开关；token 仅创建时返回一次、库内只存 SHA-256 哈希，公开页附 `noindex` / `no-store`。加密笔记不支持历史与分享。
- **可预期的导入导出**：支持 `.md` / `.txt` / `.html` / `.htm` 导入，**默认统一以文档文件名（去扩展名）作为笔记标题**，不再被正文中的章节一级标题误覆盖；自动提取 Markdown / HTML 内嵌 Base64 静图与动图转存为本地附件，异常自动回滚。支持单篇 Markdown（图片 base64 内嵌）、批量 ZIP 与分窗清晰长图 PNG 导出。
- **WebDAV 加密备份**：定时 `.snbak` 全程 AES 加密归档、逐文件哈希与完整性校验；主密钥可导出另存，新机导入后即可挂载验证并在线整站恢复；管理员可按用户配置配额，并检索、手动清除操作日志或设定保留期限（默认 180 天）。

### 多端协同

- **浏览器 / PWA**：桌面与移动端独立编排，可添加到桌面/主屏独立运行；暗色模式自动适配（深色文字达 WCAG AAA 对比度），全站统一线性 SVG 加密锁图标，空白区屏蔽浏览器原生右键。
- **飞牛 fnOS**：原生 `.fpk` 安装包（提供 **x86/amd64 与 ARM64 双架构**），完美适配飞牛 App、FN Connect 与浏览器统一入口，支持两阶段孤儿清扫与升级自愈。
- **Windows 桌面轻量绿色版**：Wails 构建，压缩包不到 **8 MB**，解压即用、不写注册表；本地 SQLite 离线读写、事务 Outbox 与增量同步（含分代换库与四选一冲突中心）；DPAPI 凭据绑定、自签 HTTPS 证书风险提示与信任管理、原生文件框防闪退、原生多模态剪贴板（文本/位图/本地动图）、便携备份 `.snbak`、手动检查更新与 2FA 设备信息展示；默认复用系统 WebView2 并内置启动崩溃自愈安全渲染（另提供可选外挂 WebView2 156.0.4314.50 兼容包自动接管）。
- **Docker**：`davyang/sticky-note` 提供 `linux/amd64` 与 `linux/arm64` 双架构镜像。

## 界面预览

| 桌面端 · 阅读与大纲（多级目录 / 标签 / 归属蓝点） | 桌面端 · 大纲思维导图只读预览 |
|---|---|
| ![桌面端主界面](docs/images/pc-main.jpg) | ![大纲思维导图预览](docs/images/pc-mindmap.jpg) |
| **桌面端 · 暗色模式** | **桌面端 · 编辑器与 `/` 斜杠命令** |
| ![暗色模式](docs/images/pc-dark.jpg) | ![富文本编辑器](docs/images/pc-editor.jpg) |
| **桌面端 · 版本历史预览与恢复** | **免登录只读公开分享页（1040/1280px 宽屏 + 大纲导图）** |
| ![版本历史](docs/images/pc-history.jpg) | ![公开只读分享页](docs/images/pc-share.jpg) |

**移动端三视图（笔记列表 · 阅读视图 · 暗色主题）**

| 移动端 · 笔记列表（悬浮新建 + 更多菜单） | 移动端 · 阅读视图 | 移动端 · 暗色主题 |
|---|---|---|
| ![移动端列表](docs/images/m-list.jpg) | ![移动端阅读](docs/images/m-note.jpg) | ![移动端暗色](docs/images/m-dark.jpg) |

> 以上演示截图基于 **2.8.1** 与 **2.7.7** 实机演示数据采集（大纲思维导图、公开分享页与移动端列表已更新至 2.8.1 实景）。

## 快速开始

### 方式一：飞牛 fnOS（推荐）

1. 打开 [Releases](https://github.com/yangzhenwei777/fnos-stickynote/releases) 下载最新 `StickyNote-<日期>-<版本>.fpk`（提供 x86/amd64 与 ARM64 架构构建）。
2. 飞牛应用中心 → 手动安装 → 上传 fpk。
3. 按向导配置局域网直连端口（默认 `13389`；统一网关模式下飞牛 App / FN Connect 经本地 `app.sock` 转发）；JWT 密钥默认自动生成并持久化。
4. 安装完成后打开应用，注册第一个账号，自动成为管理员（首个管理员建立后默认关闭公开自助注册，家人账号可在管理后台手动创建或临时打开注册开关）。
5. 建议在设置中开启两步验证，并为敏感笔记设置独立密码。

### 方式二：Docker

```bash
docker run -d --name sticky-note \
  -p 13389:13389 \
  -v sticky-note-data:/app/data \
  -e TZ=Asia/Shanghai \
  --restart unless-stopped \
  davyang/sticky-note:2.8.3
```

仓库内也提供 `docker-compose.yaml`，可通过 `STICKY_NOTE_VERSION` 指定版本。

注意事项：

- 生产环境建议指定明确版本 tag（如 `2.8.3`，见 [Releases](https://github.com/yangzhenwei777/fnos-stickynote/releases)），快速体验可使用 `latest`；
- 数据全部在 `/app/data`（SQLite、附件、`.jwt_secret`），备份该目录即可；
- 容器内使用纯 TCP 直连模式，fnOS unix socket 网关模式仅适用于 fpk 部署；
- 升级时执行 `docker compose pull && docker compose up -d`，数据卷兼容。

### 方式三：直接运行二进制 / 从源码构建

前置：Go 1.26.12+、Node.js 22+；桌面端另需 Wails CLI v2.16.0 与 Windows 构建环境。

```bash
make build          # 构建当前平台单二进制到 release/<version>/sticky-note
./release/2.8.3/sticky-note
# 访问 http://localhost:13389（首个注册用户自动成为管理员）
```

其他常用构建目标：

```bash
make cross-compile  # Linux amd64/arm64、macOS amd64/arm64
make build-fpk      # fnOS fpk 包
```

桌面绿色版使用 `desktop/scripts/build-desktop.ps1` 构建。

### 方式四：Windows 桌面客户端

1. 从 [Releases](https://github.com/yangzhenwei777/fnos-stickynote/releases) 下载 `sticky-note-desktop-<版本>-windows-amd64.zip` 与对应 `SHA256SUMS`。
2. 解压到任意目录，运行 `sticky-note-desktop.exe`（无需安装器，不写注册表）。
3. 绿色版通过 `portable.mode` 将数据默认保存在 exe 同目录的 `sticky-note-data/`；默认复用系统 WebView2 运行时、解压秒开；如遇极端兼容环境，可从 Release 按需下载独立兼容包 `webview2-runtime-156.0.4314.50.tar.xz` 放于 exe 同目录自动接管。
4. 登录页可连接远端 NAS，也可进入离线工作区使用本地 SQLite；联网后自动增量同步。

### 环境变量

| 变量 | 默认值 | 说明 |
|---|---|---|
| `PORT` | `13389` | 服务端口 |
| `DATA_DIR` | `./data` | 数据目录；SQLite 数据库与主密钥由此派生 |
| `UPLOAD_DIR` | `$DATA_DIR/upload` | 附件存储目录 |
| `JWT_SECRET` | 随机生成 | JWT 签名密钥；未设置时自动生成并持久化到 `$DATA_DIR/.jwt_secret` |
| `COOKIE_SECURE` | 自动 | 强制 Cookie Secure 标志；默认跟随 HTTPS |

> 生产环境建议通过 fnOS 反向代理启用 HTTPS，并设置 `COOKIE_SECURE=true`。

## 安全与隐私

| 层面 | 措施 |
|---|---|
| 传输与暴露面 | 建议全站 HTTPS；`COOKIE_SECURE` 跟随 HTTPS；默认关闭公网 IPv6 端口监听（按需风险确认后热开启） |
| 认证 | bcrypt 密码哈希；JWT 双 token；TOTP 两步验证；恢复码；安全问题找回 |
| 会话 | JWT 绑定设备会话族 `sid`，支持单设备登出与设备管理精准实时下线；改密 / 重置 / 禁用经 `token_version` 全局全端吊销 |
| 内容 | 笔记级 AES-256-GCM；密文入库；服务端不保存笔记口令 |
| 输入 | 双端 XSS 白名单消毒；CSP；外链图片剥除；请求体分级上限（业务 100MB / 传输默认 120MB） |
| 访问 | 多用户数据隔离；文件夹访问锁全出口校验；分享链接有效期与撤销；公开页 `noindex` |
| 暴力破解 | IP / 用户名 / 账号三层限流，内存 + SQLite 持久化；首管建立后默认关闭自助注册 |
| 附件 | 魔数校验；UUID 重命名；图像分辨率防像素炸弹；生命周期状态机与删除宽限恢复 |
| 备份 | `.snbak` 全程加密；逐文件哈希；恢复前完整性自检；凭据加密存储 |
| 依赖 | 构建与 CI 钉版；govulncheck / npm audit 基线差分（2.8.3 live `npm audit` 0 漏洞，Go 双端各保留 2 条不可达公告基线）；SBOM 交付 |

项目已完成 4 轮第三方独立安全审计闭环，并对历史审计项建立了漏洞基线台账。安全设计遵循 Fail-Closed：非法状态、损坏备份、不可信附件一律拒绝，而不是放行。

## 技术架构

```mermaid
flowchart LR
  B[浏览器 / PWA] -->|HTTP :13389| S[Go 服务端]
  F[飞牛 App / FN Connect] -->|fnOS 网关 / app.sock| S
  D[Windows 桌面客户端] -->|本地 SQLite + 增量同步| S
  S --> DB[(SQLite WAL + FTS5)]
  S --> U[附件目录]
  S --> W[WebDAV 加密备份]
```

| 层 | 技术 |
|---|---|
| 后端 | Go 1.26.12、Gin 1.10.1、SQLite（modernc.org/sqlite，纯 Go，无 CGO）、单二进制 |
| 前端 | Vue 3.5、Vite 8.4.4（rolldown）、Element Plus 2.8、Tiptap 3.31、Pinia |
| 桌面 | Wails v2.16.0、本地 SQLite、系统 WebView2 + 启动崩溃哨兵（可选外挂 WebView2 156.0.4314.50 兼容包） |
| 打包 | fnpack 1.2.3、Docker 多架构（amd64 / arm64） |
| 测试 | Go test（含 `-race`）、Vitest、Playwright E2E、冒烟 / 迁移 / 边界脚本、VM 真机回归 |

### 项目结构

```text
├── server/              # Go 后端：认证、笔记、搜索、加密、备份、同步
├── web/                 # Vue 3 前端：编辑器、列表、阅读态、管理后台
├── desktop/             # Wails Windows 离线客户端
├── fnpack/              # fnOS fpk 模板与生命周期钩子
├── scripts/             # 构建、测试与质量门禁脚本
├── docs/                # 产品、接口、安全与运维文档
├── VERSION              # 版本号唯一事实源
└── Makefile             # 构建入口
```

## 质量保障

2.8.3 交付实测（2026-12-30）：

| 门禁 | 结果 |
|---|---|
| Go 单测 | 服务端 `18 / 18` 有测包（22 包全编）+ 桌面 `7 / 7` 包全绿（CI 含全量 `-race` 与覆盖率门禁）；`gofmt / vet 0` |
| 前端单元测试 | Vitest `690 / 690`（87 个文件）；`ESLint 0 · Stylelint 0` |
| 覆盖率矩阵 | 后端 `118 / 118 API` + 前端 `13 / 13 路由`（0 硬缺口，桌面 LocalTransport 51 路由） |
| 真机验收 | fnOS 服务端与桌面端经 `2.8.3-1`~`2.8.3-6` 逐轮预测试真机实测通过；双架构 FPK（`amd64` + `arm64`）与 Windows ~8.6 MB 轻量桌面版全项校验通过 |
| 桌面发布门禁 | 轻量绿色版 ~8.6 MB（`exe -version=2.8.3`）、系统 WebView2 + 崩溃哨兵 + 红线 29 零监听 + 空白屏 UIA 门禁全绿 |
| 依赖与安全 | Go 74 个模块 / npm 直接依赖 47 项；live `npm audit` 0 漏洞，Go 双端 `govulncheck` 基线各保留 2 条不可达公告（`GO-2026-5932` / `GO-2026-7038`） |

持续集成还会执行：双端 `go test -race`、21 包覆盖率门禁（服务端 15 包 + 桌面端 6 包）、巨型文件与覆盖率矩阵门禁（112 API + 13 路由 0 缺口）、ESLint & Stylelint 零告警、`govulncheck` / `npm audit` 基线差分、SBOM 门禁、Playwright E2E、`check_secrets` 凭据扫描、VERSION 与 fpk manifest 一致性校验、fpk 结构与版本字面量校验。

## 设计边界

为了让产品保持轻量、可维护，以下能力**明确不做**：

- 不做多人实时协作编辑；
- 不做实时同步（桌面端采用增量同步，冲突交由用户裁决）；
- 不做多租户 SaaS；
- 加密笔记不进入版本历史，也不能生成分享链接；
- 文件夹访问锁不是内容二次加密，忘记密码不提供应用内重置；
- 桌面端两步验证每次登录都需要输入动态码，不提供信任设备免码。

这些不是缺失，而是刻意的产品边界：把个人与家庭多用户笔记做得安全、简单、可长期运行。

## 常见问题

<details>
<summary><b>需要什么硬件和环境？</b></summary>

一台飞牛 fnOS NAS 即可，应用中心安装 fpk 就能用；也支持 Docker、Linux 二进制与 Windows 桌面客户端。默认端口 `13389`，无需公网服务器、无需订阅。
</details>

<details>
<summary><b>数据存在哪里，会被上传吗？</b></summary>

笔记、附件、账号全部存在你的 NAS 本地硬盘。应用没有遥测上报，也没有第三方云同步；只有你主动配置的 WebDAV 备份会把 AES 加密归档发送到你指定的网盘。
</details>

<details>
<summary><b>导入文档时，笔记标题是如何确定的？</b></summary>

默认统一采用文档的文件名（去除扩展名）作为笔记标题，避免正文中的章节标题覆盖文件名；文档内的所有各级标题与正文内容会完整保留。
</details>

<details>
<summary><b>为什么安装后默认不监听公网 IPv6 端口？</b></summary>

出于最小暴露面考虑，默认仅监听 IPv4（`0.0.0.0`）与飞牛统一网关 `app.sock`，防止具备公网 IPv6 的设备意外直接对外暴露端口。管理员如需 IPv6 直连，可在【系统配置 - 全部配置项】确认安全风险后实时开启 `listen_ipv6`。
</details>

<details>
<summary><b>全家多人使用会互相看到吗？为什么第二个成员打开注册页提示关闭注册？</b></summary>

不会互相看到。每个用户的数据完全隔离，第一个注册用户自动成为管理员。为避免公网暴露后被陌生人随意注册，系统在首个管理员建立后默认关闭自助注册；管理员登录后可在【系统配置】临时开启自助注册，或在【用户管理】直接为家人创建账号。管理员也看不到其他用户的加密笔记明文。
</details>

<details>
<summary><b>忘记笔记加密密码怎么办？文件夹访问锁有何区别？</b></summary>

单篇笔记加密的密码无法找回，服务端不保存明文和口令，管理员也无法解密。文件夹访问锁是会话级可见性隔离锁（不对正文做二次加密），登出或关闭应用即自动回锁；两者可叠加使用。
</details>

<details>
<summary><b>NAS 重装或更换设备后，WebDAV 备份能完整恢复吗？数据能带走吗？</b></summary>

可以。管理后台【系统备份】支持导出备份主密钥，在新机器装好兼容版本并导入主密钥后即可挂载原 WebDAV 目标一键恢复。日常也可随时导出单篇 Markdown（图片内嵌 base64）、批量 ZIP 或长图 PNG；桌面端支持 `.snbak` 便携备份。
</details>

<details>
<summary><b>Windows 桌面客户端支持哪些系统？如何信任自签 HTTPS 证书？</b></summary>

当前提供 Windows 10/11 amd64 轻量绿色版（不到 8 MB），默认复用系统 WebView2 并内置崩溃自愈渲染模式（可选外挂 WebView2 156 兼容包）。连接自签 HTTPS 的 NAS 时，客户端会先弹出证书详情与指纹确认框，信任后可在「账号与设备 → 受信任证书」随时查看或撤销。
</details>

## 文档

| 文档 | 内容 |
|---|---|
| [应用介绍](docs/app-introduction.md) | 功能概览、部署信息与首次使用 |
| [变更日志](CHANGELOG.md) | 逐版变更与修复记录 |
| [安全策略](SECURITY.md) | 漏洞报告渠道与安全策略 |
| [桌面端构建](desktop/README.md) | Windows 离线客户端构建说明 |
| [Docker 镜像](https://hub.docker.com/r/davyang/sticky-note) | 镜像标签、架构与拉取方式 |

## 参与贡献

欢迎提交 Issue 与 Pull Request。提交前请：

1. 先搜索是否已有相同 Issue；
2. 代码改动附带对应测试，并确保 `go test ./...`、`npm run test`、`npm run lint` 通过；
3. 安全漏洞不要公开开 Issue，请通过 GitHub Security Advisories 私下报告。

## License

本项目采用 **GNU Affero General Public License v3.0 or later（AGPL-3.0-or-later）**，详见 [LICENSE](LICENSE) 与 [NOTICE](NOTICE)。

> 历史说明：v2.6.3 及更早的已发布版本仍按 MIT 许可证提供；自授权变更提交起，`main` 分支及后续版本按 AGPL-3.0-or-later 授权。此前已分发的副本、镜像和安装包不受影响。

---

<div align="center">

**Sticky note** · 把笔记安放在自己的 NAS 上。

如果这个项目对你有帮助，欢迎点一个 Star。

</div>
