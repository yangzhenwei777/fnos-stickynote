package main

// webview_runtime.go —— 可选外挂 WebView2 兼容内核归档发现与解压探测（TD-009 拆分，零行为变化）。

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// findRuntimeArchive 在指定目录查找可选的外挂兼容内核归档：
// 优先精确匹配 webview2-runtime.tar.xz，其次匹配 webview2-runtime-*.tar.xz（按文件名降序取最新），
// 让用户从 Release 直接下载 webview2-runtime-<ver>.tar.xz 放进 exe 同目录即可免改名生效。
func findRuntimeArchive(dir string) string {
	if dir == "" {
		return ""
	}
	exact := filepath.Join(dir, "webview2-runtime.tar.xz")
	if fi, err := os.Stat(exact); err == nil && !fi.IsDir() && fi.Size() > 0 {
		return exact
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var matches []string
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "webview2-runtime-") && strings.HasSuffix(lower, ".tar.xz") {
			if fi, err := e.Info(); err == nil && fi.Size() > 0 {
				matches = append(matches, name)
			}
		}
	}
	if len(matches) == 0 {
		return ""
	}
	sort.Strings(matches)
	return filepath.Join(dir, matches[len(matches)-1])
}

// runtimeFirstRunPending：尚未解压外挂目录、但同目录存在兼容内核归档 → 即将发生首启解压（用于起窗前提示）。
func runtimeFirstRunPending(profileDir string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	exeDir := filepath.Dir(exe)
	if fixedWebview2DirAt(exeDir, profileDir) != "" {
		return false
	}
	return findRuntimeArchive(exeDir) != ""
}

func runtimeArchiveStamp(xzPath string) string {
	if xzPath == "" {
		return ""
	}
	fi, err := os.Stat(xzPath)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s:%d:%d", filepath.Base(xzPath), fi.Size(), fi.ModTime().Unix())
}

// ensureRuntimeExtracted 方案 A 运行时发现与可选外挂内核解压：
//  1. 默认轻量模式（无外挂目录、无兼容包归档）：直接使用系统 WebView2 Evergreen，Degraded=false；
//  2. 若同目录存在 webview2-runtime\ 或 webview2-runtime*.tar.xz：自动校验/原子解压并切换钉版；
//  3. 仅当用户主动放置了兼容包归档但解压/校验失败时，才置 Degraded=true 并回退系统内核。
func ensureRuntimeExtracted(profileDir string) RuntimeStatus {
	exe, err := os.Executable()
	if err != nil {
		return ensureRuntimeExtractedAt("", profileDir)
	}
	return ensureRuntimeExtractedAt(filepath.Dir(exe), profileDir)
}

func ensureRuntimeExtractedAt(exeDir, profileDir string) RuntimeStatus {
	sysVer := detectSystemWebView2Fn()
	st := RuntimeStatus{
		Source:        "system",
		Version:       sysVer,
		SystemVersion: sysVer,
	}
	if exeDir == "" {
		if d := fixedWebview2DirAt("", profileDir); d != "" {
			st.Pinned, st.Dir, st.Source = true, d, "pinned"
			st.Version = pinnedRuntimeVersion(d)
		}
		return st
	}
	// v2.8.2-1：启动期清扫历史异常中断残留的 .webview2-runtime.tmp-* / .old-* 目录，防 GB 级磁盘泄漏。
	cleanupStaleRuntimeTempDirs(exeDir)
	xzPath := findRuntimeArchive(exeDir)
	wantStamp := runtimeArchiveStamp(xzPath)
	rtDir := filepath.Join(exeDir, "webview2-runtime")

	if d := fixedWebview2DirAt(exeDir, profileDir); d != "" {
		// 若无压缩包，或已解压目录 stamp 与压缩包一致（或非 exe 同目录开发态），直接复用。
		if wantStamp == "" || !strings.EqualFold(filepath.Clean(d), filepath.Clean(rtDir)) {
			st.Pinned, st.Dir, st.Source = true, d, "pinned"
			st.Version = pinnedRuntimeVersion(d)
			return st
		}
		gotStamp, _ := os.ReadFile(filepath.Join(rtDir, ".runtime-stamp"))
		if strings.TrimSpace(string(gotStamp)) == wantStamp {
			st.Pinned, st.Dir, st.Source = true, d, "pinned"
			st.Version = pinnedRuntimeVersion(d)
			return st
		}
		log.Printf("[webview2] archive stamp changed (%s), refreshing pinned runtime…", filepath.Base(xzPath))
	}

	if wantStamp == "" {
		// 方案 A 默认形态：未携带外挂兼容包，正常使用系统 WebView2 Evergreen（非降级异常）。
		log.Printf("[webview2] using system WebView2 Evergreen runtime (version=%s)", sysVer)
		return st
	}
	log.Printf("[webview2] extracting external pinned runtime %s into staging dir (one-time, ~10s)…", filepath.Base(xzPath))
	t0 := time.Now()
	sysTar := filepath.Join(os.Getenv("SystemRoot"), "System32", "tar.exe")
	if _, err := os.Stat(sysTar); err != nil {
		st.Error = "system tar not found"
		st.Degraded = true
		log.Printf("[webview2] system tar not found, cannot extract runtime — falling back to system Evergreen")
		return st
	}

	// Wave 3 (W3-D7)：先解压到独立临时目录 → 校验核心文件 → 写 stamp → 原子切换，防断电留残缺目录。
	tmpParent := filepath.Join(exeDir, fmt.Sprintf(".webview2-runtime.tmp-%d", os.Getpid()))
	_ = os.RemoveAll(tmpParent)
	if err := os.MkdirAll(tmpParent, 0755); err != nil {
		st.Error = "mkdir staging failed: " + err.Error()
		st.Degraded = true
		return st
	}
	defer os.RemoveAll(tmpParent)

	out, err := exec.Command(sysTar, "-xf", xzPath, "-C", tmpParent).CombinedOutput()
	st.Elapsed = time.Since(t0).Round(time.Second).String()
	if err != nil {
		st.Error = fmt.Sprintf("extract failed: %v (%s)", err, strings.TrimSpace(string(out)))
		st.Degraded = true
		log.Printf("[webview2] runtime extraction failed: %s — falling back", st.Error)
		return st
	}
	stagedRt := filepath.Join(tmpParent, "webview2-runtime")
	for _, reqFile := range []string{"msedgewebview2.exe", "msedge.dll"} {
		if fi, serr := os.Stat(filepath.Join(stagedRt, reqFile)); serr != nil || fi.IsDir() {
			st.Error = "verification failed: " + reqFile + " missing after extract"
			st.Degraded = true
			log.Printf("[webview2] %s — falling back", st.Error)
			return st
		}
	}
	_ = os.WriteFile(filepath.Join(stagedRt, ".runtime-stamp"), []byte(wantStamp+"\n"), 0644)

	oldBackup := filepath.Join(exeDir, fmt.Sprintf(".webview2-runtime.old-%d", os.Getpid()))
	_ = os.RemoveAll(oldBackup)
	movedOld := false
	if _, serr := os.Stat(rtDir); serr == nil {
		if rerr := os.Rename(rtDir, oldBackup); rerr != nil {
			// 旧目录正被占用时保留原目录不破坏
			log.Printf("[webview2] existing runtime dir busy (%v), keeping existing runtime", rerr)
			st.Pinned, st.Dir, st.Source = true, rtDir, "pinned"
			st.Version = pinnedRuntimeVersion(rtDir)
			return st
		}
		movedOld = true
	}
	if rerr := os.Rename(stagedRt, rtDir); rerr != nil {
		if movedOld {
			_ = os.Rename(oldBackup, rtDir)
		}
		st.Error = "atomic swap runtime failed: " + rerr.Error()
		st.Degraded = true
		return st
	}
	if movedOld {
		_ = os.RemoveAll(oldBackup)
	}
	st.Pinned, st.Dir, st.Source, st.Extracted = true, rtDir, "pinned", true
	st.Version = pinnedRuntimeVersion(rtDir)
	log.Printf("[webview2] pinned runtime extracted & swapped atomically in %s", st.Elapsed)
	return st
}

// cleanupStaleRuntimeTempDirs 清扫异常中断（如强杀进程/断电）遗留的 .webview2-runtime.tmp-* / .old-* 目录。
// 跳过当前进程 PID 与正在被占用的目录（best-effort），防开发或生产环境重复累积数 GB 残骸。
func cleanupStaleRuntimeTempDirs(exeDir string) {
	entries, err := os.ReadDir(exeDir)
	if err != nil {
		return
	}
	curSuffix := fmt.Sprintf("-%d", os.Getpid())
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, ".webview2-runtime.tmp-") && !strings.HasPrefix(name, ".webview2-runtime.old-") {
			continue
		}
		if strings.HasSuffix(name, curSuffix) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(exeDir, name))
	}
}

// pinnedRuntimeVersion 从钉版目录的 <version>.manifest 文件名取版本号（取不到返回空）。
//
// ⚠️ v21.198 修正（用户实机实证）：原判定 `strings.Count(n, ".") == 2` **永不匹配**
// 真实文件名 `133.0.3065.92.manifest`——它有 **4 个点**（3 个版本分隔 + 1 个后缀）。
// 于是 runtime-status.json 的 `version` 恒为空、诊断包 summary 的
// `runtime.version=` 也空 ⇒ 排障时看不出钉版内核到底是哪个版本。
// 现按「剥掉 .manifest 后像四段版本号」判定，并保留原判定作兼容兜底。
func pinnedRuntimeVersion(dir string) string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var fallback string
	for _, e := range ents {
		n := e.Name()
		if !strings.HasSuffix(n, ".manifest") {
			continue
		}
		v := strings.TrimSuffix(n, ".manifest")
		if looksLikeWebView2Version(v) {
			return v
		}
		if fallback == "" && strings.Count(n, ".") == 2 {
			fallback = v // 旧形状兜底（如 `<major>.<minor>.manifest`）
		}
	}
	return fallback
}

// looksLikeWebView2Version 判定 `a.b.c.d`（非空、无前导零段）四段版本号。
func looksLikeWebView2Version(v string) bool {
	parts := strings.Split(v, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if p == "" || (len(p) > 1 && p[0] == '0') {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}

// fixedWebview2Dir 钉版 runtime 发现：优先 exe 同目录，其次 profileDir（开发态）。
// 目录须直接含 msedgewebview2.exe（Fixed Version 解包形状）。
func fixedWebview2Dir(profileDir string) string {
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	return fixedWebview2DirAt(exeDir, profileDir)
}

func fixedWebview2DirAt(exeDir, profileDir string) string {
	var candidates []string
	if exeDir != "" {
		candidates = append(candidates, exeDir)
	}
	if profileDir != "" {
		candidates = append(candidates, profileDir)
	}
	for _, base := range candidates {
		dir := filepath.Join(base, "webview2-runtime")
		if st, err := os.Stat(filepath.Join(dir, "msedgewebview2.exe")); err == nil && !st.IsDir() {
			log.Printf("[webview2] using pinned fixed version runtime: %s", dir)
			return dir
		}
	}
	return ""
}
