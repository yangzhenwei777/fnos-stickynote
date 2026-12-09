package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStartupGuardEscalatesOnConsecutiveCrashesAndPinsSafeMode(t *testing.T) {
	dir := t.TempDir()
	t0 := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

	// 第 1 次冷启动：默认标准模式
	d1 := beginStartupGuard(dir, nil, t0)
	if d1.Mode != renderModeNormal || d1.DisableGPU || d1.DisableCodeIntegrity || d1.AutoEscalated {
		t.Fatalf("首次启动应为标准模式，实际: %+v", d1)
	}

	// 模拟第 1 次闪退（未调 markStartupHealthy / markStartupCleanExit）→ 第 2 次启动应自动降级 safe_gpu
	d2 := beginStartupGuard(dir, nil, t0.Add(20*time.Second))
	if d2.Mode != renderModeSafeGPU || !d2.DisableGPU || d2.DisableCodeIntegrity || !d2.AutoEscalated || d2.ConsecutiveFailures != 1 {
		t.Fatalf("第 1 次闪退后应切 safe_gpu，实际: %+v", d2)
	}
	if d2.ShowRecoveryGuidance {
		t.Fatal("第 1 次闪退后不应弹连续失败指引")
	}

	// 模拟第 2 次仍闪退 → 第 3 次启动自动升级 safe_full（GPU + CodeIntegrity 全关）
	d3 := beginStartupGuard(dir, nil, t0.Add(40*time.Second))
	if d3.Mode != renderModeSafeFull || !d3.DisableGPU || !d3.DisableCodeIntegrity || !d3.AutoEscalated || d3.ConsecutiveFailures != 2 {
		t.Fatalf("第 2 次闪退后应切 safe_full，实际: %+v", d3)
	}
	if d3.ShowRecoveryGuidance {
		t.Fatal("第 2 次闪退后不应弹连续失败指引")
	}

	// 模拟第 3 次仍闪退 → 第 4 次启动维持 safe_full 且触发中文排障指引
	d4 := beginStartupGuard(dir, nil, t0.Add(60*time.Second))
	if d4.Mode != renderModeSafeFull || !d4.ShowRecoveryGuidance || d4.ConsecutiveFailures != 3 {
		t.Fatalf("第 3 次闪退后应触发排障指引，实际: %+v", d4)
	}

	// 安全模式下 UI 成功挂载 → 清零失败计数并固化 preferred_mode=safe_full
	st := markStartupHealthy(dir, t0.Add(70*time.Second))
	if st.InFlight || st.ConsecutiveFailures != 0 || st.PreferredMode != renderModeSafeFull {
		t.Fatalf("安全模式健康挂载后应固化 preferred_mode，实际: %+v", st)
	}

	// 下次正常启动应直接沿用 safe_full，且不再标记为 autoEscalated 或弹指引
	d5 := beginStartupGuard(dir, nil, t0.Add(2*time.Minute))
	if d5.Mode != renderModeSafeFull || d5.AutoEscalated || d5.ShowRecoveryGuidance {
		t.Fatalf("固化后应平稳使用 safe_full，实际: %+v", d5)
	}

	// 用户点击恢复标准渲染 → 下次启动恢复 normal
	if err := resetStartupRenderMode(dir); err != nil {
		t.Fatalf("resetStartupRenderMode: %v", err)
	}
	d6 := beginStartupGuard(dir, nil, t0.Add(3*time.Minute))
	if d6.Mode != renderModeNormal || d6.DisableGPU || d6.DisableCodeIntegrity {
		t.Fatalf("重置后应恢复标准模式，实际: %+v", d6)
	}
}

func TestStartupGuardCleanShutdownDoesNotCountAsCrash(t *testing.T) {
	dir := t.TempDir()
	t0 := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

	_ = beginStartupGuard(dir, nil, t0)
	// 用户在 UI 尚未挂载完成前就正常关闭窗口 → OnShutdown 清除 in_flight
	markStartupCleanExit(dir)

	d2 := beginStartupGuard(dir, nil, t0.Add(5*time.Second))
	if d2.Mode != renderModeNormal || d2.ConsecutiveFailures != 0 {
		t.Fatalf("正常关机不应误判为闪退，实际: %+v", d2)
	}
}

func TestStartupGuardCLIFlagsOverride(t *testing.T) {
	dir := t.TempDir()
	t0 := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

	dGPU := beginStartupGuard(dir, []string{"sticky-note-desktop.exe", "--disable-gpu"}, t0)
	if dGPU.Mode != renderModeSafeGPU || !dGPU.DisableGPU || dGPU.DisableCodeIntegrity || !dGPU.ForcedByFlag {
		t.Fatalf("--disable-gpu 应启用 safe_gpu，实际: %+v", dGPU)
	}
	markStartupCleanExit(dir)

	dFull := beginStartupGuard(dir, []string{"sticky-note-desktop.exe", "--safe-mode"}, t0.Add(time.Minute))
	if dFull.Mode != renderModeSafeFull || !dFull.DisableGPU || !dFull.DisableCodeIntegrity || !dFull.ForcedByFlag {
		t.Fatalf("--safe-mode 应启用 safe_full，实际: %+v", dFull)
	}
	markStartupCleanExit(dir)

	// 验证 --reset-safe-mode 即使在崩溃后也能清回标准模式
	_ = beginStartupGuard(dir, nil, t0.Add(2*time.Minute)) // 留 in_flight=true
	dReset := beginStartupGuard(dir, []string{"sticky-note-desktop.exe", "--reset-safe-mode"}, t0.Add(3*time.Minute))
	if dReset.Mode != renderModeNormal || dReset.ConsecutiveFailures != 0 {
		t.Fatalf("--reset-safe-mode 应重置为标准模式，实际: %+v", dReset)
	}
}

func TestEnsureRuntimeExtractedPlanADefaultSystemIsNotDegraded(t *testing.T) {
	origDetect := detectSystemWebView2Fn
	detectSystemWebView2Fn = func() string { return "158.0.4370.61" }
	defer func() { detectSystemWebView2Fn = origDetect }()

	exeDir := t.TempDir()
	profileDir := t.TempDir()

	st := ensureRuntimeExtractedAt(exeDir, profileDir)
	if st.Pinned || st.Degraded || st.Source != "system" || st.Version != "158.0.4370.61" || st.Error != "" {
		t.Fatalf("方案 A 默认无外挂包时应正常走系统 Evergreen（非降级），实际: %+v", st)
	}
}

func TestFindRuntimeArchiveSupportsExactAndVersionedNames(t *testing.T) {
	dir := t.TempDir()
	if got := findRuntimeArchive(dir); got != "" {
		t.Fatalf("空目录应返回空，got=%q", got)
	}

	v1 := filepath.Join(dir, "webview2-runtime-155.0.0.1.tar.xz")
	v2 := filepath.Join(dir, "webview2-runtime-156.0.4314.50.tar.xz")
	if err := os.WriteFile(v1, []byte("stub1"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v2, []byte("stub2"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := findRuntimeArchive(dir); got != v2 {
		t.Fatalf("应匹配最新带版本号归档 %q，实际 %q", v2, got)
	}

	// 精确文件名 webview2-runtime.tar.xz 优先级最高
	exact := filepath.Join(dir, "webview2-runtime.tar.xz")
	if err := os.WriteFile(exact, []byte("exact"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := findRuntimeArchive(dir); got != exact {
		t.Fatalf("精确文件名应优先，期望 %q，实际 %q", exact, got)
	}
}

func TestEnsureRuntimeExtractedCorruptExternalArchiveMarksDegraded(t *testing.T) {
	origDetect := detectSystemWebView2Fn
	detectSystemWebView2Fn = func() string { return "158.0.4370.61" }
	defer func() { detectSystemWebView2Fn = origDetect }()

	exeDir := t.TempDir()
	profileDir := t.TempDir()
	badArchive := filepath.Join(exeDir, "webview2-runtime-156.0.4314.50.tar.xz")
	if err := os.WriteFile(badArchive, []byte("not-a-valid-tar-xz"), 0600); err != nil {
		t.Fatal(err)
	}

	st := ensureRuntimeExtractedAt(exeDir, profileDir)
	if !st.Degraded || st.Pinned || st.Source != "system" || st.Error == "" {
		t.Fatalf("外挂归档损坏时应标记 Degraded 并回退系统内核，实际: %+v", st)
	}
}

func TestEnsureRuntimeExtractedUsesExistingPinnedDir(t *testing.T) {
	origDetect := detectSystemWebView2Fn
	detectSystemWebView2Fn = func() string { return "158.0.4370.61" }
	defer func() { detectSystemWebView2Fn = origDetect }()

	exeDir := t.TempDir()
	profileDir := t.TempDir()
	rtDir := filepath.Join(exeDir, "webview2-runtime")
	if err := os.MkdirAll(rtDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rtDir, "msedgewebview2.exe"), []byte("exe"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rtDir, "156.0.4314.50.manifest"), []byte("m"), 0644); err != nil {
		t.Fatal(err)
	}

	st := ensureRuntimeExtractedAt(exeDir, profileDir)
	if !st.Pinned || st.Degraded || st.Source != "pinned" || st.Version != "156.0.4314.50" || st.Dir != rtDir {
		t.Fatalf("存在外挂目录时应启用钉版，实际: %+v", st)
	}
}
