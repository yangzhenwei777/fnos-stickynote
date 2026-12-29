package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	renderModeNormal   = "normal"
	renderModeSafeGPU  = "safe_gpu"
	renderModeSafeFull = "safe_full"

	startupGuardFile         = "startup-guard.json"
	startupFailureWindow     = 24 * time.Hour
	startupGuidanceThreshold = 3
)

// detectSystemWebView2Fn 允许单测注入系统 WebView2 版本探测。
var detectSystemWebView2Fn = detectSystemWebView2Version

type startupGuardState struct {
	InFlight            bool   `json:"in_flight"`
	ConsecutiveFailures int    `json:"consecutive_failures"`
	LastMode            string `json:"last_mode,omitempty"`
	PreferredMode       string `json:"preferred_mode,omitempty"`
	LastAttemptAt       string `json:"last_attempt_at,omitempty"`
	LastHealthyAt       string `json:"last_healthy_at,omitempty"`
}

// StartupRenderDecision 本次启动的 WebView2 渲染策略裁决。
type StartupRenderDecision struct {
	Mode                 string
	DisableGPU           bool
	DisableCodeIntegrity bool
	AutoEscalated        bool
	ForcedByFlag         bool
	ConsecutiveFailures  int
	ShowRecoveryGuidance bool
}

var (
	startupGuardMu     sync.Mutex
	startupHealthyOnce sync.Once
	activeRenderMode   = renderModeNormal
)

func isValidSafeRenderMode(mode string) bool {
	return mode == renderModeSafeGPU || mode == renderModeSafeFull
}

// parseRenderModeFlag 解析可选命令行渲染覆盖参数。
func parseRenderModeFlag(args []string) (mode string, reset bool) {
	for _, raw := range args {
		a := strings.ToLower(strings.TrimSpace(raw))
		switch a {
		case "--safe-mode", "-safe-mode":
			mode = renderModeSafeFull
		case "--disable-gpu", "-disable-gpu":
			if mode != renderModeSafeFull {
				mode = renderModeSafeGPU
			}
		case "--reset-safe-mode", "-reset-safe-mode", "--normal-mode", "-normal-mode":
			reset = true
		}
	}
	return mode, reset
}

func readStartupGuardState(profileDir string) startupGuardState {
	if profileDir == "" {
		return startupGuardState{}
	}
	b, err := os.ReadFile(filepath.Join(profileDir, startupGuardFile))
	if err != nil {
		return startupGuardState{}
	}
	var st startupGuardState
	if err := json.Unmarshal(b, &st); err != nil {
		return startupGuardState{}
	}
	return st
}

func writeStartupGuardState(profileDir string, st startupGuardState) error {
	if profileDir == "" {
		return nil
	}
	if err := os.MkdirAll(profileDir, 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	dst := filepath.Join(profileDir, startupGuardFile)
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

func renderDecisionForMode(mode string) StartupRenderDecision {
	switch mode {
	case renderModeSafeFull:
		return StartupRenderDecision{
			Mode:                 renderModeSafeFull,
			DisableGPU:           true,
			DisableCodeIntegrity: true,
		}
	case renderModeSafeGPU:
		return StartupRenderDecision{
			Mode:       renderModeSafeGPU,
			DisableGPU: true,
		}
	default:
		return StartupRenderDecision{
			Mode: renderModeNormal,
		}
	}
}

// beginStartupGuard 在 wails.Run 之前记录启动哨兵，并在检测到连续异常中断时自动降级渲染模式。
// 策略：
//   - 0 次失败：默认标准模式（若此前安全模式自愈成功则沿用 PreferredMode）；
//   - 第 1 次异常退出后：自动切 safe_gpu（WebviewGpuIsDisabled=true，缓解 GPU 驱动/虚拟化 kind 6 崩溃）；
//   - 第 2 次异常退出后：自动升 safe_full（+ WebviewDisableRendererCodeIntegrity=true，缓解杀软 DLL 注入崩溃）；
//   - 第 3 次及以上：继续 safe_full 并触发中文排障/外挂兼容内核包指引。
func beginStartupGuard(profileDir string, args []string, now time.Time) StartupRenderDecision {
	startupGuardMu.Lock()
	defer startupGuardMu.Unlock()

	st := readStartupGuardState(profileDir)
	flagMode, reset := parseRenderModeFlag(args)

	if reset {
		st.InFlight = false
		st.ConsecutiveFailures = 0
		st.PreferredMode = ""
	} else if st.InFlight {
		withinWindow := true
		if st.LastAttemptAt != "" {
			if prev, err := time.Parse(time.RFC3339, st.LastAttemptAt); err == nil {
				if now.Sub(prev) > startupFailureWindow || now.Sub(prev) < -time.Hour {
					withinWindow = false
				}
			}
		}
		if withinWindow {
			st.ConsecutiveFailures++
		} else {
			st.ConsecutiveFailures = 1
		}
	}

	mode := renderModeNormal
	autoEscalated := false
	forcedByFlag := false

	switch {
	case flagMode != "":
		mode = flagMode
		forcedByFlag = true
	case st.ConsecutiveFailures >= 2:
		mode = renderModeSafeFull
		autoEscalated = true
	case st.ConsecutiveFailures == 1:
		mode = renderModeSafeGPU
		autoEscalated = true
	case isValidSafeRenderMode(st.PreferredMode):
		mode = st.PreferredMode
	}

	dec := renderDecisionForMode(mode)
	dec.AutoEscalated = autoEscalated
	dec.ForcedByFlag = forcedByFlag
	dec.ConsecutiveFailures = st.ConsecutiveFailures
	dec.ShowRecoveryGuidance = st.ConsecutiveFailures >= startupGuidanceThreshold && !forcedByFlag

	st.InFlight = true
	st.LastMode = mode
	st.LastAttemptAt = now.Format(time.RFC3339)
	if err := writeStartupGuardState(profileDir, st); err != nil {
		log.Printf("[webview2] write startup guard failed (non-fatal): %v", err)
	}
	activeRenderMode = mode
	return dec
}

// markStartupHealthy 在前端成功挂载并回调 MarkUIMounted 时调用：清零异常计数并固定有效的安全模式。
func markStartupHealthy(profileDir string, now time.Time) startupGuardState {
	startupGuardMu.Lock()
	defer startupGuardMu.Unlock()

	st := readStartupGuardState(profileDir)
	if st.ConsecutiveFailures > 0 && isValidSafeRenderMode(st.LastMode) {
		st.PreferredMode = st.LastMode
	}
	st.InFlight = false
	st.ConsecutiveFailures = 0
	st.LastHealthyAt = now.Format(time.RFC3339)
	if err := writeStartupGuardState(profileDir, st); err != nil {
		log.Printf("[webview2] mark startup healthy failed (non-fatal): %v", err)
	}
	return st
}

// markStartupCleanExit 在正常关机路径（OnShutdown）清除 in_flight，避免用户刚打开即正常关闭被误判为闪退。
func markStartupCleanExit(profileDir string) {
	startupGuardMu.Lock()
	defer startupGuardMu.Unlock()

	st := readStartupGuardState(profileDir)
	if !st.InFlight {
		return
	}
	st.InFlight = false
	if err := writeStartupGuardState(profileDir, st); err != nil {
		log.Printf("[webview2] mark clean exit failed (non-fatal): %v", err)
	}
}

// resetStartupRenderMode 清除已固化的安全渲染模式，下次启动恢复标准渲染。
func resetStartupRenderMode(profileDir string) error {
	startupGuardMu.Lock()
	defer startupGuardMu.Unlock()

	st := readStartupGuardState(profileDir)
	st.PreferredMode = ""
	st.ConsecutiveFailures = 0
	st.InFlight = false
	return writeStartupGuardState(profileDir, st)
}

// MarkUIMounted 供前端在 Vue 根组件挂载完成后调用，确认本次 WebView2 渲染正常。
func (l *LocalService) MarkUIMounted() map[string]any {
	var st startupGuardState
	if l != nil {
		l.uiMounted.Store(true)
	}
	if l != nil && l.dir != "" {
		startupHealthyOnce.Do(func() {
			st = markStartupHealthy(l.dir, time.Now())
			log.Printf("[webview2] UI mounted healthy (mode=%s preferred=%s)", st.LastMode, st.PreferredMode)
		})
		st = readStartupGuardState(l.dir)
	}
	mode := st.LastMode
	if mode == "" {
		mode = activeRenderMode
	}
	return map[string]any{
		"ok":             true,
		"safe_mode":      mode,
		"preferred_mode": st.PreferredMode,
	}
}

// ResetRenderSafeMode 清除固化的安全渲染模式，下次启动恢复标准硬件加速渲染。
func (l *LocalService) ResetRenderSafeMode() error {
	if l == nil || l.dir == "" {
		return nil
	}
	if err := resetStartupRenderMode(l.dir); err != nil {
		return err
	}
	log.Printf("[webview2] preferred safe render mode cleared; next launch will use normal rendering")
	return nil
}
