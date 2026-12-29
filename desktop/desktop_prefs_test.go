package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopPrefsDefaultsAndPersistence(t *testing.T) {
	dir := t.TempDir()
	ls := &LocalService{dir: dir}
	ls.initDesktopPrefs()

	got := ls.GetDesktopPrefs()
	if got.CloseBehavior != CloseBehaviorMinimizeToTray || got.ClosePromptSeen {
		t.Fatalf("unexpected default prefs: %+v", got)
	}

	updated, err := ls.SetDesktopPrefs(CloseBehaviorExit, true)
	if err != nil {
		t.Fatalf("SetDesktopPrefs exit: %v", err)
	}
	if updated.CloseBehavior != CloseBehaviorExit || !updated.ClosePromptSeen {
		t.Fatalf("unexpected updated prefs: %+v", updated)
	}

	// 新实例重读磁盘必须持久化一致（绿色版目录自包含，零注册表）
	ls2 := &LocalService{dir: dir}
	ls2.initDesktopPrefs()
	reloaded := ls2.GetDesktopPrefs()
	if reloaded != updated {
		t.Fatalf("reloaded prefs mismatch: got %+v want %+v", reloaded, updated)
	}

	// 非法枚举必须拒绝且不破坏原配置
	if _, err := ls2.SetDesktopPrefs("invalid_mode", true); err == nil {
		t.Fatal("expected error for invalid close_behavior")
	}
	if cur := ls2.GetDesktopPrefs(); cur != updated {
		t.Fatalf("prefs mutated after invalid call: %+v", cur)
	}
}

func TestDesktopPrefsCorruptFileFallsBackToDefaults(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, desktopPrefsFile), []byte("{corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	p := readDesktopPrefsFile(dir)
	if p.CloseBehavior != CloseBehaviorMinimizeToTray || p.ClosePromptSeen {
		t.Fatalf("corrupt json should fallback to default, got %+v", p)
	}

	if err := os.WriteFile(filepath.Join(dir, desktopPrefsFile), []byte(`{"close_behavior":"unknown","close_prompt_seen":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	p2 := readDesktopPrefsFile(dir)
	if p2.CloseBehavior != CloseBehaviorMinimizeToTray || !p2.ClosePromptSeen {
		t.Fatalf("unknown close_behavior should normalize to default, got %+v", p2)
	}
}

func TestDecideCloseActionMatrix(t *testing.T) {
	cases := []struct {
		name               string
		prefs              DesktopPrefs
		uiMounted          bool
		allowQuit          bool
		automationNoDialog bool
		want               closeDecision
	}{
		{
			name:               "fresh_first_close_prompts",
			prefs:              DesktopPrefs{CloseBehavior: CloseBehaviorMinimizeToTray, ClosePromptSeen: false},
			uiMounted:          true,
			allowQuit:          false,
			automationNoDialog: false,
			want:               closeDecisionPrompt,
		},
		{
			name:               "remembered_minimize_hides_to_tray",
			prefs:              DesktopPrefs{CloseBehavior: CloseBehaviorMinimizeToTray, ClosePromptSeen: true},
			uiMounted:          true,
			allowQuit:          false,
			automationNoDialog: false,
			want:               closeDecisionMinimizeToTray,
		},
		{
			name:               "remembered_exit_quits_directly",
			prefs:              DesktopPrefs{CloseBehavior: CloseBehaviorExit, ClosePromptSeen: true},
			uiMounted:          true,
			allowQuit:          false,
			automationNoDialog: false,
			want:               closeDecisionExit,
		},
		{
			name:               "allow_quit_from_tray_or_os_shutdown_always_exits",
			prefs:              DesktopPrefs{CloseBehavior: CloseBehaviorMinimizeToTray, ClosePromptSeen: true},
			uiMounted:          true,
			allowQuit:          true,
			automationNoDialog: false,
			want:               closeDecisionExit,
		},
		{
			name:               "unmounted_ui_never_traps_window",
			prefs:              DesktopPrefs{CloseBehavior: CloseBehaviorMinimizeToTray, ClosePromptSeen: false},
			uiMounted:          false,
			allowQuit:          false,
			automationNoDialog: false,
			want:               closeDecisionExit,
		},
		{
			name:               "automation_sandbox_never_blocks_close",
			prefs:              DesktopPrefs{CloseBehavior: CloseBehaviorMinimizeToTray, ClosePromptSeen: false},
			uiMounted:          true,
			allowQuit:          false,
			automationNoDialog: true,
			want:               closeDecisionExit,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := decideCloseAction(tc.prefs, tc.uiMounted, tc.allowQuit, tc.automationNoDialog)
			if got != tc.want {
				t.Fatalf("decideCloseAction() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestConfirmCloseActionRememberAndOnce(t *testing.T) {
	dir := t.TempDir()
	ls := &LocalService{dir: dir}
	ls.initDesktopPrefs()

	// 1. 不记住选择：不写入 close_prompt_seen
	if err := ls.ConfirmCloseAction(CloseBehaviorMinimizeToTray, false); err != nil {
		t.Fatalf("ConfirmCloseAction remember=false: %v", err)
	}
	if p := ls.GetDesktopPrefs(); p.ClosePromptSeen {
		t.Fatalf("remember=false should keep ClosePromptSeen=false, got %+v", p)
	}

	// 2. 记住选择（最小化到托盘）：写入磁盘
	if err := ls.ConfirmCloseAction(CloseBehaviorMinimizeToTray, true); err != nil {
		t.Fatalf("ConfirmCloseAction remember=true: %v", err)
	}
	if p := ls.GetDesktopPrefs(); p.CloseBehavior != CloseBehaviorMinimizeToTray || !p.ClosePromptSeen {
		t.Fatalf("remember=true should persist minimize_to_tray, got %+v", p)
	}

	// 3. 选择退出且记住：标记 allowQuit 且持久化 exit
	if err := ls.ConfirmCloseAction(CloseBehaviorExit, true); err != nil {
		t.Fatalf("ConfirmCloseAction exit: %v", err)
	}
	if !ls.allowQuit.Load() {
		t.Fatal("ConfirmCloseAction(exit) must set allowQuit=true")
	}
	if p := ls.GetDesktopPrefs(); p.CloseBehavior != CloseBehaviorExit || !p.ClosePromptSeen {
		t.Fatalf("exit choice should persist, got %+v", p)
	}

	// 4. 非法动作拒绝
	if err := ls.ConfirmCloseAction("bogus", true); err == nil {
		t.Fatal("expected error for invalid action")
	}
}
