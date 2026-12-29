package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	// CloseBehaviorMinimizeToTray 点击右上角关闭按钮后最小化到系统托盘（默认）。
	CloseBehaviorMinimizeToTray = "minimize_to_tray"
	// CloseBehaviorExit 点击右上角关闭按钮后直接退出应用。
	CloseBehaviorExit = "exit"

	desktopPrefsFile = "desktop_prefs.json"

	eventDesktopCloseRequested = "desktop:close-requested"
)

// DesktopPrefs 桌面端本机行为偏好（仅落本机档案目录，不写注册表、不同步服务端）。
type DesktopPrefs struct {
	CloseBehavior   string `json:"close_behavior"`
	ClosePromptSeen bool   `json:"close_prompt_seen"`
}

func defaultDesktopPrefs() DesktopPrefs {
	return DesktopPrefs{
		CloseBehavior:   CloseBehaviorMinimizeToTray,
		ClosePromptSeen: false,
	}
}

func normalizeCloseBehavior(raw string) (string, bool) {
	switch strings.TrimSpace(raw) {
	case CloseBehaviorMinimizeToTray:
		return CloseBehaviorMinimizeToTray, true
	case CloseBehaviorExit:
		return CloseBehaviorExit, true
	default:
		return "", false
	}
}

func readDesktopPrefsFile(profileDir string) DesktopPrefs {
	def := defaultDesktopPrefs()
	if profileDir == "" {
		return def
	}
	b, err := os.ReadFile(filepath.Join(profileDir, desktopPrefsFile))
	if err != nil {
		return def
	}
	var p DesktopPrefs
	if err := json.Unmarshal(b, &p); err != nil {
		return def
	}
	if norm, ok := normalizeCloseBehavior(p.CloseBehavior); ok {
		p.CloseBehavior = norm
	} else {
		p.CloseBehavior = def.CloseBehavior
	}
	return p
}

func writeDesktopPrefsFile(profileDir string, prefs DesktopPrefs) error {
	if profileDir == "" {
		return nil
	}
	if err := os.MkdirAll(profileDir, 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	dst := filepath.Join(profileDir, desktopPrefsFile)
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// isAutomationNoDialog 自动化/沙箱运行态（同 notifyNative 门禁口径）：
// 不挂载系统托盘，也不在关闭窗口时拦截退出，避免阻塞 UIA 门禁与构建脚本。
func isAutomationNoDialog() bool {
	return os.Getenv("STICKYNOTE_NO_DIALOG") == "1" || os.Getenv("STICKYNOTE_PROFILE_DIR") != ""
}

type closeDecision int

const (
	closeDecisionExit closeDecision = iota
	closeDecisionMinimizeToTray
	closeDecisionPrompt
)

// decideCloseAction 纯函数决策：给定当前偏好与运行态，返回点右上角关闭按钮后的动作。
func decideCloseAction(prefs DesktopPrefs, uiMounted, allowQuit, automationNoDialog bool) closeDecision {
	if allowQuit || !uiMounted || automationNoDialog {
		return closeDecisionExit
	}
	if !prefs.ClosePromptSeen {
		return closeDecisionPrompt
	}
	if prefs.CloseBehavior == CloseBehaviorMinimizeToTray {
		return closeDecisionMinimizeToTray
	}
	return closeDecisionExit
}

func (l *LocalService) initDesktopPrefs() {
	p := readDesktopPrefsFile(l.dir)
	l.prefsMu.Lock()
	l.prefs = p
	l.prefsMu.Unlock()
}

// GetDesktopPrefs 读取当前桌面端本机偏好（供「个人设置 → 桌面设置」与首次关闭确认框使用）。
func (l *LocalService) GetDesktopPrefs() DesktopPrefs {
	l.prefsMu.Lock()
	defer l.prefsMu.Unlock()
	if l.prefs.CloseBehavior == "" {
		l.prefs = readDesktopPrefsFile(l.dir)
	}
	return l.prefs
}

// SetDesktopPrefs 保存桌面端本机偏好（写入 <profileDir>/desktop_prefs.json）。
func (l *LocalService) SetDesktopPrefs(closeBehavior string, closePromptSeen bool) (DesktopPrefs, error) {
	norm, ok := normalizeCloseBehavior(closeBehavior)
	if !ok {
		return DesktopPrefs{}, errors.New("无效的关闭窗口行为选项")
	}
	next := DesktopPrefs{
		CloseBehavior:   norm,
		ClosePromptSeen: closePromptSeen,
	}
	l.prefsMu.Lock()
	defer l.prefsMu.Unlock()
	if err := writeDesktopPrefsFile(l.dir, next); err != nil {
		return DesktopPrefs{}, err
	}
	l.prefs = next
	log.Printf("[prefs] desktop prefs saved: close_behavior=%s close_prompt_seen=%v", next.CloseBehavior, next.ClosePromptSeen)
	return next, nil
}

// ConfirmCloseAction 响应首次关闭窗口确认框的选择：可选持久化偏好并立即执行最小化到托盘或退出。
func (l *LocalService) ConfirmCloseAction(action string, remember bool) error {
	norm, ok := normalizeCloseBehavior(action)
	if !ok {
		return errors.New("无效的关闭窗口动作")
	}
	if remember {
		if _, err := l.SetDesktopPrefs(norm, true); err != nil {
			return err
		}
	}
	switch norm {
	case CloseBehaviorMinimizeToTray:
		l.hideMainWindow()
	case CloseBehaviorExit:
		l.RequestQuit()
	}
	return nil
}

// BeforeClose Wails 窗口关闭前拦截钩子：按用户本机偏好执行首次询问、最小化到托盘或直接退出。
func (l *LocalService) BeforeClose(ctx context.Context) bool {
	prefs := l.GetDesktopPrefs()
	dec := decideCloseAction(prefs, l.uiMounted.Load(), l.allowQuit.Load(), isAutomationNoDialog())
	switch dec {
	case closeDecisionPrompt:
		if ctx != nil {
			wailsruntime.EventsEmit(ctx, eventDesktopCloseRequested, prefs)
		}
		return true
	case closeDecisionMinimizeToTray:
		l.hideMainWindow()
		return true
	default:
		return false
	}
}

func (l *LocalService) hideMainWindow() {
	if l.ctx != nil {
		wailsruntime.WindowHide(l.ctx)
	}
}

// ShowMainWindow 从托盘或单实例唤醒信号恢复主窗口到前台，并唤醒一次同步检查。
func (l *LocalService) ShowMainWindow() {
	if l.ctx == nil {
		return
	}
	wailsruntime.WindowUnminimise(l.ctx)
	wailsruntime.WindowShow(l.ctx)
	bringProcessMainWindowToFront(l.trayWindowHandle())
	go func() {
		_ = l.NotifyResume()
	}()
}

// RequestQuit 放行关闭拦截并触发标准 Wails 退出链（走 OnShutdown → gracefulShutdown）。
func (l *LocalService) RequestQuit() {
	l.allowQuit.Store(true)
	if l.ctx != nil {
		wailsruntime.Quit(l.ctx)
	}
}

// markSystemShutdown 收到 Windows 关机/注销信号时立即放行拦截，避免阻塞系统关机。
func (l *LocalService) markSystemShutdown() {
	l.allowQuit.Store(true)
}

func (l *LocalService) trayCanSync() bool {
	st, err := l.AuthStatus()
	if err != nil || st == nil {
		return false
	}
	if loggedIn, ok := st["logged_in"].(bool); ok && loggedIn {
		return true
	}
	if accounting, ok := st["accounting"].(bool); ok && accounting {
		return true
	}
	return false
}

func (l *LocalService) trayTriggerSync() {
	if !l.trayCanSync() {
		return
	}
	if _, err := l.SyncNow(); err != nil {
		log.Printf("[tray] manual sync failed: %v", err)
	}
}

func (l *LocalService) startTrayAndWake() {
	if !isAutomationNoDialog() {
		tc, err := startSystemTray(trayCallbacks{
			onOpen:           l.ShowMainWindow,
			onSync:           l.trayTriggerSync,
			canSync:          l.trayCanSync,
			onQuit:           l.RequestQuit,
			onSystemShutdown: l.markSystemShutdown,
		})
		if err != nil {
			log.Printf("[tray] start system tray failed (non-fatal): %v", err)
		} else {
			l.trayMu.Lock()
			l.tray = tc
			l.trayMu.Unlock()
		}
	}
	if l.dir != "" {
		stopWake := startSingleInstanceWakeListener(l.dir, l.ShowMainWindow)
		l.trayMu.Lock()
		l.stopWake = stopWake
		l.trayMu.Unlock()
	}
}

func (l *LocalService) stopTrayAndWake() {
	l.trayMu.Lock()
	tc := l.tray
	l.tray = nil
	stopWake := l.stopWake
	l.stopWake = nil
	l.trayMu.Unlock()

	if stopWake != nil {
		stopWake()
	}
	if tc != nil {
		tc.Stop()
	}
}

func (l *LocalService) trayWindowHandle() uintptr {
	l.trayMu.Lock()
	tc := l.tray
	l.trayMu.Unlock()
	if tc == nil {
		return 0
	}
	return tc.HWND()
}
