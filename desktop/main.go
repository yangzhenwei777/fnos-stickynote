// Command sticky-note-desktop —— 离线客户端 Windows 壳（离线方案 v20-Project P0-A）。
//
// 链路（§12）：Vue → LocalTransport(axios adapter，后续切片) → Wails Binding → App Facade
// → 本地 SQLite。**无 localhost HTTP 监听**（§13，红线 29）。
//
// P0-A 接线切片覆盖面：CRUD/搜索（ListNotes.search）、Folder、Encrypt（与 handler 同语义的
// app 层实现）、Upload（bytes 进 /uploads 出 + 资源 overlay 直读）。同步不做（§123）。
//
// 复用纪律（§121）：database/model/app 经 go.mod `replace stickynote => ../server` 引用，
// 禁止复制源码。骨架期本地库跑服务端全量迁移——§96（Desktop 不跑 server-only migration）
// 的 core/client 分层收敛属 P0-B/P2 待办。
package main

import (
	"context"
	"embed"
	"fmt"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"stickynote-desktop/synclocal"
	"stickynote/app"
	"stickynote/database"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed all:frontend/dist
var assets embed.FS

// desktopSPAFallback 桌面资源服务器的 SPA 兜底（v21.141 修正）。
//
// ⚠️ 为什么是「302 跳到根路径」而**不是**「直接吐 index.html」：
// Wails v2 **只在请求路径以 `/` 或 `/index.html` 结尾时**才做 runtime 注入——
// 见 wails/v2 `pkg/assetserver/assetserver.go`：`isRuntimeInjectionMatch()` 判定后走
// `bodyRecorder` + `processIndexHTML()`，注入 `<script src="/wails/runtime.js">` 与 IPC 脚本，
// 而**那才是 `window.go` 绑定桥的唯一来源**。
//
// v21.140 的本类实现对一个未命中的深链接（如 `/login`、`/profile`）直接返回 index.html：
// 路径不满足注入条件 → 走进 `else { handler.ServeHTTP }` 分支 → 页面渲染正常但
// **`window.go` 不存在** → 所有绑定调用抛「桌面桥不可用」。
// 真机实测触发链：退出登录 → `request.js` 的 401 分支 `window.location.replace('/login')`
// 整页导航 → 登录页无桥 → **无法再登录**。这比原来的 404 更糟：404 至少看得出坏了。
//
// 现改为：把原路径经 query 交给前端还原（302 → `/?_spa=%2Flogin`）。根路径必然被注入，
// 前端启动时读 `_spa` 用 `history.replaceState` + `router.replace` 还原真实路由
// （客户端导航，不触发文档重载，桥保持有效）。带扩展名的缺失资源照旧 404。
type desktopSPAFallback struct{}

func (desktopSPAFallback) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// 非 GET/HEAD：资源服务器对非 GET 请求一律转交本 Handler，这里明确拒绝，
	// 不静默回 200（避免把"打错方法的请求"伪装成成功）。
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	// 带扩展名 = 静态资源引用缺失，必须 404；回 HTML 会让浏览器把 HTML 当 JS 执行（v21.24 同源教训）。
	if path.Ext(r.URL.Path) != "" {
		http.NotFound(w, r)
		return
	}
	target := "/"
	if p := r.URL.Path; p != "" && p != "/" {
		target = "/?_spa=" + url.QueryEscape(p)
	}
	http.Redirect(w, r, target, http.StatusFound)
}

// Version 桌面构建版本（批次 7 版本注入链）：构建脚本经
// -ldflags "-X main.Version=$(cat VERSION)" 注入；`sticky-note-desktop.exe -version`
// 回读（发布 gate 断言物）。禁止手改常量语义——dev 值仅出现在未注入的临时构建。
var Version = "0.0.0-dev"

// overlayFS 在嵌入前端之上叠加本地附件目录：请求路径尾段命中 uploads/<file> 时读磁盘，
// 其余透传给 embed。HTML 里 `/uploads/x.png` 桌面与 Web 完全同形（LocalTransport
// 未来只需处理 /api，不碰资源路径）。守卫：仅接受末段文件名，拒绝任何再嵌套。
type overlayFS struct {
	web       fs.FS
	uploadDir string
}

const uploadsMarker = "uploads/"

func (o overlayFS) Open(name string) (fs.File, error) {
	if i := strings.LastIndex(name, uploadsMarker); i >= 0 {
		base := name[i+len(uploadsMarker):]
		if base != "" && base == filepath.Base(base) && !strings.ContainsAny(base, `/\`) {
			full := filepath.Join(o.uploadDir, base)
			info, err := os.Lstat(full)
			if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return nil, fs.ErrNotExist
			}
			return os.Open(full)
		}
		return nil, fs.ErrNotExist
	}
	return o.web.Open(name)
}

// UploadResult binding 多值返回走结构体 DTO（wails 生成 TS class 更干净）。
type UploadResult struct {
	Filename     string `json:"filename"`
	URL          string `json:"url"`
	OriginalName string `json:"original_name,omitempty"`
	Size         int64  `json:"size,omitempty"`
	MimeType     string `json:"mime_type,omitempty"`
	Ext          string `json:"ext,omitempty"`
	IsAttachment bool   `json:"is_attachment"`
}

// LocalService Wails 绑定面：方法签名即 JS 侧 API（Go 元数据自动生成 TS，勿手改 d.ts）。
type LocalService struct {
	ctx             context.Context
	dir             string // 档案根（v21.196：诊断包/runtime 状态标记按此定位）
	notes           *app.NoteService
	folders         *app.FolderService
	uploader        *app.UploadService
	uploadDir       string // 回收站物理删除的孤儿附件清理用（local_extras.go）
	userID          int64  // P0-A 单用户开发档；P3 LocalAuth（DPAPI 设备会话）后注入
	deviceID        string // 批次 4 刀 2：client_profile 设备号（登录/恢复两路共写）
	sessionRestored bool   // 冷启动设备会话恢复成功（AuthStatus 可见性）
	sessionKicked   bool   // v2.8.1-10：服务端已明确下线本设备（SESSION_REVOKED）
	unlockedSecret  []byte // 刀 3：PIN 解锁得到的 device_secret（仅内存）

	prefsMu   sync.Mutex
	prefs     DesktopPrefs
	uiMounted atomic.Bool
	allowQuit atomic.Bool
	trayMu    sync.Mutex
	tray      *trayController
	stopWake  func()
}

func NewLocalService(profileDir string) *LocalService {
	up := filepath.Join(profileDir, "uploads")
	ls := &LocalService{
		dir:       profileDir,
		notes:     app.NewNoteService(100000),
		folders:   app.NewFolderService(),
		uploader:  app.NewUploadService(up),
		uploadDir: up,
		userID:    1,
	}
	lsInstance = ls // 刀 3：mountWorker 等包级路径回写会话态用
	ls.initDesktopPrefs()
	// 2.7.3-1：加载本机档案目录内跨代保留的受信任自签证书指纹表（优先于 restoreDeviceSession）
	if err := synclocal.InitTrustedCertStore(profileDir); err != nil {
		log.Printf("[tls] load trusted certs failed: %v", err)
	}
	ls.notes.LocalHooks = newLocalSyncHooks()
	ls.folders.LocalHooks = ls.notes.LocalHooks
	// v2.3.0：远端把文件夹锁定后，本进程的解锁授权立即作废（fail-closed）。
	synclocal.FolderLockChangedHook = func(folderID int64, encrypted bool) {
		if encrypted {
			ls.forgetFolderUnlock(folderID)
		}
	}
	return ls
}

// lsInstance 最近构造的服务门面（本进程恒定单实例；测试经 NewLocalService 自动登记）。
var lsInstance *LocalService

func (l *LocalService) Startup(ctx context.Context) {
	l.ctx = ctx
	l.startTrayAndWake()
	// 后台同步调度器随壳启动（批次8-Alt 刀3）。是否真跑由 Allow 门决定：未持票/离线单机态
	// 一律零副作用，所以"启动即挂调度器"不等于"启动即联网"。
	startScheduler(l)
}

// localDataDir §80 骨架子集：profiles/<profile>/ 下一切；开发档与生产隔离。
// portableRoot 便携（绿色）版数据根：exe 同目录存在 `portable.mode` 标记时启用。
// 用户需求（2026-09-23）：绿色版全部数据落在 exe 同目录 `<exeDir>\sticky-note-data\`，
// 删除该目录（连同 exe）后本机不留任何笔记/凭据残留，防数据泄露。
// 标记文件由 build-desktop.ps1 打进便携 zip；安装版（NSIS）不带标记 → 走 LOCALAPPDATA，
// 行为完全不变。返回空串 = 非便携模式。
func portableRoot() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	if _, serr := os.Stat(filepath.Join(dir, "portable.mode")); serr != nil {
		return ""
	}
	return filepath.Join(dir, "sticky-note-data")
}

// cleanupStrayWebViewData 便携模式：清理 %APPDATA%\<exeBase> 下的 WebView2 壳数据。
// 背景（2026-09-23 实测）：Wails 的 WebviewUserDataPath 已把主体数据（Default/localStorage）
// 重定向到便携目录，但 WebView2 loader 层仍会在默认路径留下 BrowserMetrics/Crashpad
// ——崩溃转储可能含页面内容，违背绿色版「删除即无残留」语义。
// 策略：启动与退出各清一次（运行期间可能被重建；正常退出后终态干净；异常退出由下次启动兜底）。
func cleanupStrayWebViewData() {
	if portableRoot() == "" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	appdata := os.Getenv("APPDATA")
	if appdata == "" {
		return
	}
	stray := filepath.Join(appdata, filepath.Base(exe))
	if _, serr := os.Stat(stray); serr != nil {
		return
	}
	if rerr := os.RemoveAll(stray); rerr != nil {
		log.Printf("[portable] clean stray webview data failed: %v", rerr)
		return
	}
	log.Printf("[portable] cleaned stray webview data: %s", stray)
}

func localDataDir() string {
	// E2E 走查/多实例隔离口：工装传 STICKYNOTE_PROFILE_DIR 指向沙箱档案。
	// ⚠️ 不得用重定向 LOCALAPPDATA 来隔离——实测会令 WebView2 渲染进程
	// kind 4/6 失败循环直至主进程退出（2026-09-22 L0 与 09-23 复现）。
	if p := os.Getenv("STICKYNOTE_PROFILE_DIR"); p != "" {
		return p
	}
	// 便携模式优先：数据随 exe 走（删除即无残留）。
	if root := portableRoot(); root != "" {
		return filepath.Join(root, "profile")
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".localappdata-fallback")
	}
	return filepath.Join(base, "StickyNoteDev", "profiles", "localdev")
}

// ensureLocalUser 本地单用户行：仅满足 FK（§98，不作离线认证权威）。
func ensureLocalUser() error {
	_, err := database.DB.Exec(
		`INSERT OR IGNORE INTO users (id, username, password_hash, role) VALUES (1, 'local', '!', 'user')`)
	return err
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-version" { // 发布 gate 断言面（不起窗）
		fmt.Println(Version)
		return
	}
	dir := localDataDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		log.Fatalf("mkdir local data: %v", err)
	}
	// v21.169 单实例互斥（用户实机：反复开关后掉登录、笔记消失）。
	// 两个进程并存时各自换票 —— 而服务端 refresh 是「一次一换 + 族重放吊销」，
	// 进程内的 exchangeMu 拦不住跨进程并发，必然有一方花掉另一方在用的封存票 ⇒ 整族吊销。
	// 按档案目录命名（绿色版与安装版数据目录不同，本就该并存，互不误伤）。
	if release, ok := acquireSingleInstance(dir); ok {
		defer release()
	} else {
		log.Printf("[single-instance] 已有实例在运行，唤醒现有窗口并退出本进程（避免并发换票触发族重放吊销）")
		signalExistingInstance(dir)
		return
	}
	// v21.196 O1：GUI 程序无控制台，日志只进stdout → 用户侧完全拿不到。
	// 落<档案>\logs\app-YYYY-MM-DD.log（保留 7 天），失败仅降级不阻断启动。
	// v21.198：新增落盘自检返回值——文件被创建但始终 0 字节（写入被 stdout 失效吞掉）
	// 的场景必须让它**在启动日志与诊断包summary 里可见**，不能静默。
	if closeLog, logSt, err := setupFileLogging(dir); err != nil {
		log.Printf("[log] file logging unavailable (stdout only): %v", err)
	} else {
		defer closeLog()
		if !logSt.Enabled {
			log.Printf("[log] ⚠ 文件日志已建立但落盘自检失败：size=%d err=%s", logSt.Size, logSt.Err)
		}
	}
	// 便携模式：启动即清理上次运行残留的 WebView2 壳数据（%APPDATA%\<exeBase>）。
	cleanupStrayWebViewData()
	// 批次 4 刀 1：本地库经 localstore 启动链接管（Recover→指针→OpenGenDB，首装自动
	// provision 首代并原子落盘；旧骨架库一次性快照迁移）。fail-closed：失败不起窗。
	//
	// v21.158 · N3 修法①（用户 2026-10-09 拍板）：损坏一律 fail-closed **不改**（不自动回落
	// lkg、不删任何数据），但**必须告诉用户发生了什么、接下来做什么**——此前只有一行
	// log.Fatalf 落到文件日志，GUI 用户侧表现为「双击没反应」，无从处置。
	// ⚠️ 为什么文案指向**日志文件**而非一键诊断包：ExportDiagnostics() 是 Wails 绑定，
	// 必须起窗才可调用，而损坏场景恰恰起不了窗 ⇒ 唯一可及的证据面是 logs/app-*.log
	//（本行的 setupFileLogging 已在 boot 之前就绪，见上）。
	gen, err := bootLocalstore(dir)
	if err != nil {
		log.Printf("[localstore] boot failed (fail-closed, data intact): %v", err)
		notifyNative(mbIconWarning, "Sticky note 本地库无法打开",
			"程序已停止启动，以避免在不完整的数据状态下继续运行。\n"+
				"你的数据没有被删除，也不会被自动清理。\n\n"+
				"建议按顺序尝试：\n"+
				"1. 升级到最新版本，覆盖安装后再试（多数情况可解决）；\n"+
				"2. 仍然失败 → 把日志文件发给技术支持：\n"+
				"   "+filepath.Join(dir, "logs")+"\\app-*.log\n"+
				"3. 请勿重装系统、请勿删除数据目录、请勿用外部工具改库文件。\n\n"+
				"技术信息："+err.Error())
		log.Fatalf("localstore boot: %v", err)
	}
	log.Printf("localstore active generation %s (profile=%s)", gen, dir)
	defer database.GetDB().Close() // 捕获时点句柄经锁读；启动后本进程不再换库

	// ⭐ v21.177：DB 连接池饱和看门狗——216 连接池死锁定案的观测面：
	// 同类「静默瘫痪」若再出现，必须可见（日志）+ 可取证（goroutine 转储落 logs/）。
	startDBWatchdog(dir)

	ls := NewLocalService(dir)
	if err := ls.restoreDeviceSession(dir); err != nil {
		log.Printf("[auth] device session restore probe failed (non-fatal): %v", err)
	}
	// E4-5：会话恢复路径同样触发 folders 空档的自动快照（此前只挂 RemoteLogin，
	// 「双击直接进已登录会话」的场景永远不触发 → 文件夹永不落地，真机实锤）。
	go ls.maybeAutoBootstrap()

	// ⭐⭐ v21.222（215 实机 + 用户直接质疑「为什么不能打开后立即联网」）：
	// **启动即换票**，不等调度器第一轮。
	//
	// 215 实机：每次重启都出现「恢复中」，且**点【立即重试】也无效**，日志显示
	//	`[shutdown] 换票仍在途（>16s），放弃等待` —— 说明换票锁被长时间持有，
	//	连用户手动触发的 SyncNow 都要排队等锁（它同样走 ensureAccess 抢锁）。
	// 用户网络一直正常（内网实测 /api/auth/refresh **3ms** 返回 401），
	// 所以「恢复中」**不是网络问题，是没人去触发换票**。
	//
	// 为什么之前没人触发：
	//   · `restoreDeviceSession` 只**挂空票 worker**（access 只在内存，重启必空）；
	//   · 换票由 `ensureAccess` 惰性完成，而它只在
	//     「调度器第一轮 / 用户手动 SyncNow / BootstrapNow / RevalidateNow」时才被调；
	//   · 调度器第一轮还要等 `FirstDelay`，且若上一轮把退避/熔断计数带进来会更晚。
	// ⇒ 表现为「明明有凭据、网络也好，却一直显示恢复中」。
	//
	// 修法：**启动完成前主动换一次票**（独立 goroutine，不阻塞起窗）。
	// 网络类失败照旧保留封存票（不丢凭据），下一轮调度器会再试；
	// 成功则 `workerHasToken` 立即为真，UI 直接显示「已连接」。
	//
	// ⚠ 为什么放 goroutine 而不是同步调用：换票最长 15s（+弱网重试），
	//   同步调用会把起窗拖到十几秒，用户看到的是「点了没反应」。
	go func() {
		if ok, err := ls.ensureAccessOnStartup(); err != nil {
			log.Printf("[auth] 启动换票未成功（保留本机凭据，将由后台重试）: %v", err)
		} else if ok {
			log.Printf("[auth] 启动换票成功，已连接服务器")
		}
	}()

	// 方案 A（轻量化绿色版）：默认直接使用系统 WebView2 Evergreen（免随包携带 250MB 内核），
	// 同时保留同目录外挂兼容包能力（webview2-runtime\ 或 webview2-runtime*.tar.xz 存在时自动启用）。
	if runtimeFirstRunPending(dir) {
		notifyNative(mbIconInformation, "Sticky note 首次启动",
			"检测到程序目录存在独立兼容运行组件包（WebView2），首次启动需要解压（约 10 秒）。\n"+
				"点击「确定」继续，解压完成后自动进入主界面。")
	}
	st := ensureRuntimeExtracted(dir)
	sysVer := detectSystemWebView2Fn()
	if st.SystemVersion == "" {
		st.SystemVersion = sysVer
	}
	renderDec := beginStartupGuard(dir, os.Args, time.Now())
	st.SafeMode = renderDec.Mode
	st.SafeModeAuto = renderDec.AutoEscalated
	st.CrashCount = renderDec.ConsecutiveFailures
	writeRuntimeStatus(dir, st)

	if renderDec.Mode != renderModeNormal {
		log.Printf("[webview2] startup render mode=%s (auto=%v flag=%v failures=%d disable_gpu=%v disable_rci=%v)",
			renderDec.Mode, renderDec.AutoEscalated, renderDec.ForcedByFlag, renderDec.ConsecutiveFailures,
			renderDec.DisableGPU, renderDec.DisableCodeIntegrity)
	}
	if st.Degraded {
		log.Printf("[webview2] external runtime pack failed, falling back to system Evergreen (%s): %s", sysVer, st.Error)
		notifyNative(mbIconWarning, "Sticky note 兼容运行组件解压失败",
			"程序目录中的独立兼容运行组件（WebView2）解压或校验失败，本次已回退到系统浏览器内核。\n"+
				"建议：重新下载完整的 webview2-runtime-*.tar.xz 兼容包替换后重试，或直接删除该压缩包以使用系统内核。\n"+
				"技术信息："+st.Error)
	}
	if !st.Pinned && sysVer == "" {
		log.Printf("[webview2] no pinned runtime and system WebView2 not detected in registry/ProgramFiles")
		notifyNative(mbIconWarning, "Sticky note 缺少 WebView2 运行环境",
			"未在本机检测到 Microsoft Edge WebView2 运行时，界面可能无法打开。\n\n"+
				"请任选以下一种方式解决：\n"+
				"1. 安装微软官方 Microsoft Edge WebView2 Runtime（Evergreen）后重新打开；\n"+
				"2. 从项目发布页下载独立「兼容内核包（webview2-runtime-*.tar.xz）」，放到本程序同目录后重新打开。")
	}
	if renderDec.ShowRecoveryGuidance {
		log.Printf("[webview2] consecutive startup failures=%d, showing recovery guidance", renderDec.ConsecutiveFailures)
		notifyNative(mbIconWarning, "Sticky note 已自动启用安全渲染模式",
			"检测到程序连续多次在界面启动阶段异常退出，已自动关闭硬件加速并启用安全渲染模式。\n\n"+
				"若界面仍空白或闪退，建议按顺序排查：\n"+
				"1. 在 Windows「设置 → 应用」中找到 Microsoft Edge WebView2 Runtime 执行「修复」或更新；\n"+
				"2. 从项目发布页下载独立「兼容内核包（webview2-runtime-*.tar.xz）」放到本程序同目录，重新打开即可自动切换内置兼容内核；\n"+
				"3. 如需反馈排查，请附上日志："+filepath.Join(dir, "logs")+"\\app-*.log")
	}

	if err := wails.Run(&options.App{
		Title:  "Sticky note",
		Width:  1200,
		Height: 800,
		Windows: func() *windows.Options {
			browserPath := ""
			if st.Pinned {
				browserPath = st.Dir
			}
			o := &windows.Options{
				// 方案 A：仅当用户主动外挂 webview2-runtime\ 或 webview2-runtime*.tar.xz 时启用钉版；
				// 默认空串走系统 Evergreen，配合启动崩溃哨兵在异常时自动降级安全渲染模式。
				WebviewBrowserPath:                  browserPath,
				WebviewGpuIsDisabled:                renderDec.DisableGPU,
				WebviewDisableRendererCodeIntegrity: renderDec.DisableCodeIntegrity,
			}
			// 便携模式：WebView2 用户数据同样落 exe 同目录（否则 %APPDATA% 残留
			// EBWebView 会留下登录态/缓存，违背"删除即无残留"的绿色版语义）。
			if root := portableRoot(); root != "" {
				o.WebviewUserDataPath = filepath.Join(root, "webview2")
			}
			return o
		}(),
		AssetServer: &assetserver.Options{
			Assets:     overlayFS{web: assets, uploadDir: filepath.Join(dir, "uploads")},
			Handler:    desktopSPAFallback{},
			Middleware: desktopUploadAssetMiddleware(filepath.Join(dir, "uploads")),
		},
		OnStartup:     ls.Startup,
		OnBeforeClose: ls.BeforeClose,
		OnShutdown: func(context.Context) {
			ls.stopTrayAndWake()
			// 正常关机清除启动哨兵 in_flight，避免用户刚打开即正常关闭被误判为崩溃。
			markStartupCleanExit(dir)
			// v21.203：关机收口必须走 gracefulShutdown（先取消 → 再停调度器），
			// 详见 shutdown.go 顶部的定罪。旧写法只调 stopScheduler()，
			// 放弃等待后调度/换代 goroutine 仍在跑，而 DB 与日志随后就被关掉
			// ⇒ "database is closed" 报错 + **故障证据丢失**。
			gracefulShutdown()
			// 换代链（BootstrapNow）不受调度器管辖：给它一个有界收尾窗口，
			// 让「后置步骤 + SealCommitted」跑完，避免每次正常关机都白等一次换代
			// （详见 shutdown.go 的 awaitInFlightGrace）。
			if !awaitInFlightGrace() {
				log.Printf("[shutdown] 换代在关机窗口内未收尾，交由 SEALED 崩溃态兜底（安全回退，不丢数据）")
			}
			// 便携模式：退出前清 WebView2 壳数据 —— 保证"删 exe + 数据目录后无残留"的终态。
			cleanupStrayWebViewData()
		},
		Bind: []any{ls},
	}); err != nil {
		log.Fatalf("wails run: %v", err)
	}
}
