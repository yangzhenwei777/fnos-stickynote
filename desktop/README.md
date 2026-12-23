# desktop/ · Windows 桌面客户端

Windows 离线客户端，基于 Wails v2 + Vue 3 + 本地 SQLite。桌面端通过 Wails Binding 调用本地服务，不启动 localhost HTTP 服务。

## 前置要求

- Go 1.26.12+
- Node.js 22+
- Wails CLI v2.16.0
- Windows 10/11

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@v2.16.0
```

## 开发构建

```powershell
# 1. 构建桌面版前端
cd web
npm ci
npm run build:desktop

# 2. 复制到 Wails 嵌入目录
robocopy dist-desktop ..\desktop\frontend\dist /MIR

# 3. 构建桌面程序
cd ..\desktop
go mod download
wails build -s -trimpath
```

产物位于 `desktop/build/bin/sticky-note-desktop.exe`。

## 发布构建

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File desktop/scripts/build-desktop.ps1
```

发布产物位于 `desktop/build/release/`，包含绿色版 zip 与 SHA256SUMS。

## WebView2 运行时（方案 A）

默认轻量绿色版（~7.9 MB）复用系统内置 WebView2 Evergreen，并内置启动崩溃哨兵自动降级安全渲染模式，不再要求随包捆绑 ~252 MB 固定内核。

如需构建可选的独立裁剪兼容内核包（`webview2-runtime-156.0.4314.50.tar.xz`，~183.6 MB）供极端环境外挂，可先通过 `desktop/scripts/fetch-webview2-runtime.ps1` 获取固定内核（放 `desktop/build/webview2-runtime/`，不入库），再执行：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File desktop/scripts/build-desktop.ps1 -PackRuntimeOnly
```

## 数据目录

桌面端本地数据默认位于：

```text
%LOCALAPPDATA%\StickyNote\
```

绿色版模式（exe 同目录存在 `portable.mode`）将数据保存在程序同目录 `sticky-note-data/`，删除程序与该目录即可清理无残留。
