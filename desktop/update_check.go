package main

// O7 桌面端「检查更新」（仅手动点击触发，绝不静默联网、绝不自动下载）。
// 探测源：GitHub 公开仓最新正式 Release（不依赖 NAS 登录态；纯内网无公网时给出清晰中文提示）。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	defaultGitHubLatestReleaseAPI = "https://api.github.com/repos/yangzhenwei777/fnos-stickynote/releases/latest"
	defaultGitHubReleasesPage     = "https://github.com/yangzhenwei777/fnos-stickynote/releases"
	allowedReleaseURLPrefix       = "https://github.com/yangzhenwei777/fnos-stickynote"
	updateCheckTimeout            = 10 * time.Second
	updateCheckMaxBodyBytes       = 256 * 1024
)

// updateCheckAPIURL 与 updateHTTPClient 允许单测注入 httptest 桩服务。
var (
	updateCheckAPIURL = defaultGitHubLatestReleaseAPI
	updateHTTPClient  = &http.Client{Timeout: updateCheckTimeout}
)

// UpdateCheckResult 桌面端检查更新结果 DTO。
type UpdateCheckResult struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	HasUpdate      bool   `json:"has_update"`
	ReleaseName    string `json:"release_name,omitempty"`
	PublishedAt    string `json:"published_at,omitempty"`
	ReleaseURL     string `json:"release_url"`
	Summary        string `json:"summary,omitempty"`
	CheckedAt      string `json:"checked_at"`
}

type githubLatestRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Body        string `json:"body"`
}

// CheckForUpdates 手动探测 GitHub 公开仓最新 Release，与当前桌面端版本比对。
// 不依赖 NAS 登录态；不自动下载安装包，仅返回版本号与官方下载页链接。
func (l *LocalService) CheckForUpdates() (*UpdateCheckResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, updateCheckAPIURL, nil)
	if err != nil {
		return nil, fmt.Errorf("构造更新探测请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "StickyNote-Desktop/"+strings.TrimSpace(Version))

	resp, err := updateHTTPClient.Do(req)
	if err != nil {
		return nil, errors.New("无法访问 GitHub 检查更新（请检查网络或代理；纯内网环境暂不支持在线检查）")
	}
	defer resp.Body.Close()

	body, rerr := io.ReadAll(io.LimitReader(resp.Body, updateCheckMaxBodyBytes))
	if rerr != nil {
		return nil, errors.New("读取 GitHub 更新响应失败，请稍后重试")
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, errors.New("GitHub 接口访问受限（请求过于频繁），请稍后再试或直接访问 Releases 页面")
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.New("尚未在 GitHub 公开仓找到正式发布版本")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("GitHub 返回异常状态码（HTTP %d），请稍后重试", resp.StatusCode)
	}

	var rel githubLatestRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return nil, errors.New("解析 GitHub 发布信息失败，请稍后重试")
	}
	latest := normalizeSemver(rel.TagName)
	if latest == "" {
		return nil, errors.New("GitHub 发布信息缺少版本号")
	}

	current := normalizeSemver(Version)
	releaseURL := sanitizeReleaseURL(rel.HTMLURL)
	return &UpdateCheckResult{
		CurrentVersion: current,
		LatestVersion:  latest,
		HasUpdate:      compareSemver(current, latest) < 0,
		ReleaseName:    strings.TrimSpace(rel.Name),
		PublishedAt:    strings.TrimSpace(rel.PublishedAt),
		ReleaseURL:     releaseURL,
		Summary:        summarizeReleaseBody(rel.Body, 240),
		CheckedAt:      time.Now().Format(time.RFC3339),
	}, nil
}

// OpenReleasePage 用系统默认浏览器打开官方 Releases 页面（严格白名单校验，防任意 URL 跳转）。
func (l *LocalService) OpenReleasePage(rawURL string) error {
	target, err := validateReleaseURL(rawURL)
	if err != nil {
		return err
	}
	if l.ctx != nil {
		wailsruntime.BrowserOpenURL(l.ctx, target)
	}
	return nil
}

func sanitizeReleaseURL(raw string) string {
	if u, err := validateReleaseURL(raw); err == nil {
		return u
	}
	return defaultGitHubReleasesPage
}

func validateReleaseURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return defaultGitHubReleasesPage, nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") {
		return "", errors.New("仅允许打开官方 GitHub 发布页链接")
	}
	if !strings.HasPrefix(s, allowedReleaseURLPrefix) {
		return "", errors.New("仅允许打开 Sticky note 官方仓库链接")
	}
	return s, nil
}

func normalizeSemver(v string) string {
	s := strings.TrimSpace(v)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	return s
}

type parsedSemver struct {
	nums [3]int
	pre  string
	ok   bool
}

func parseSemver(v string) parsedSemver {
	s := normalizeSemver(v)
	if s == "" {
		return parsedSemver{}
	}
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	core := s
	pre := ""
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		core = s[:idx]
		pre = s[idx+1:]
	}
	parts := strings.Split(core, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return parsedSemver{}
	}
	var out parsedSemver
	for i := 0; i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return parsedSemver{}
		}
		out.nums[i] = n
	}
	out.pre = pre
	out.ok = true
	return out
}

// compareSemver 语义化版本比对：a < b 返回 -1，a == b 返回 0，a > b 返回 1。
// 遵循 SemVer 规则：同主次修版本下，预发布版（带 -suffix）低于正式版（无 suffix）。
func compareSemver(a, b string) int {
	pa, pb := parseSemver(a), parseSemver(b)
	if !pa.ok || !pb.ok {
		na, nb := normalizeSemver(a), normalizeSemver(b)
		if na == nb {
			return 0
		}
		if na < nb {
			return -1
		}
		return 1
	}
	for i := 0; i < 3; i++ {
		if pa.nums[i] < pb.nums[i] {
			return -1
		}
		if pa.nums[i] > pb.nums[i] {
			return 1
		}
	}
	if pa.pre == pb.pre {
		return 0
	}
	if pa.pre == "" {
		return 1 // 正式版 > 预发布版
	}
	if pb.pre == "" {
		return -1 // 预发布版 < 正式版
	}
	if pa.pre < pb.pre {
		return -1
	}
	return 1
}

func summarizeReleaseBody(body string, maxRunes int) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	var kept []string
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		kept = append(kept, t)
		if len(kept) >= 4 {
			break
		}
	}
	joined := strings.Join(kept, "；")
	runes := []rune(joined)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "…"
	}
	return joined
}
