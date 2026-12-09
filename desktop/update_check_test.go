package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2.6.8", "2.6.9", -1},
		{"2.6.9", "2.6.8", 1},
		{"2.6.8", "v2.6.8", 0},
		{"2.6.8-test2", "2.6.8", -1},
		{"2.6.8", "2.6.8-test2", 1},
		{"2.6.8-test1", "2.6.8-test2", -1},
		{"0.0.0-dev", "2.6.8", -1},
		{"2.10.0", "2.9.9", 1},
	}
	for _, tc := range cases {
		if got := compareSemver(tc.a, tc.b); got != tc.want {
			t.Errorf("compareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckForUpdates_HasUpdateAndSanitizesURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "StickyNote-Desktop/") {
			t.Errorf("unexpected User-Agent: %q", r.Header.Get("User-Agent"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     "v2.6.9",
			"name":         "Sticky note 2.6.9",
			"html_url":     "https://github.com/yangzhenwei777/fnos-stickynote/releases/tag/v2.6.9",
			"published_at": "2026-12-10T08:00:00Z",
			"body":         "## 更新内容\n- 桌面端瘦身\n- 启动崩溃保护",
		})
	}))
	defer srv.Close()

	oldURL, oldClient, oldVer := updateCheckAPIURL, updateHTTPClient, Version
	defer func() {
		updateCheckAPIURL, updateHTTPClient, Version = oldURL, oldClient, oldVer
	}()
	updateCheckAPIURL = srv.URL
	updateHTTPClient = srv.Client()
	Version = "2.6.8"

	ls := &LocalService{}
	res, err := ls.CheckForUpdates()
	if err != nil {
		t.Fatalf("CheckForUpdates failed: %v", err)
	}
	if !res.HasUpdate {
		t.Fatalf("expected HasUpdate=true, got %+v", res)
	}
	if res.CurrentVersion != "2.6.8" || res.LatestVersion != "2.6.9" {
		t.Fatalf("unexpected versions: %+v", res)
	}
	if res.ReleaseURL != "https://github.com/yangzhenwei777/fnos-stickynote/releases/tag/v2.6.9" {
		t.Fatalf("unexpected ReleaseURL: %q", res.ReleaseURL)
	}
}

func TestCheckForUpdates_UntrustedURLFallsBackAndUpToDate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v2.6.8",
			"html_url": "https://evil.example.com/phish",
		})
	}))
	defer srv.Close()

	oldURL, oldClient, oldVer := updateCheckAPIURL, updateHTTPClient, Version
	defer func() {
		updateCheckAPIURL, updateHTTPClient, Version = oldURL, oldClient, oldVer
	}()
	updateCheckAPIURL = srv.URL
	updateHTTPClient = srv.Client()
	Version = "2.6.8"

	res, err := (&LocalService{}).CheckForUpdates()
	if err != nil {
		t.Fatalf("CheckForUpdates failed: %v", err)
	}
	if res.HasUpdate {
		t.Fatalf("expected HasUpdate=false when versions match, got %+v", res)
	}
	if res.ReleaseURL != defaultGitHubReleasesPage {
		t.Fatalf("untrusted url must fall back to official releases page, got %q", res.ReleaseURL)
	}
}

func TestCheckForUpdates_RateLimitAndNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	oldURL, oldClient := updateCheckAPIURL, updateHTTPClient
	defer func() { updateCheckAPIURL, updateHTTPClient = oldURL, oldClient }()
	updateCheckAPIURL = srv.URL
	updateHTTPClient = srv.Client()

	_, err := (&LocalService{}).CheckForUpdates()
	if err == nil || !strings.Contains(err.Error(), "受限") {
		t.Fatalf("expected Chinese rate-limit error, got %v", err)
	}

	srv.Close()
	_, err = (&LocalService{}).CheckForUpdates()
	if err == nil || !strings.Contains(err.Error(), "无法访问 GitHub") {
		t.Fatalf("expected Chinese offline error, got %v", err)
	}
}

func TestValidateReleaseURL(t *testing.T) {
	if _, err := validateReleaseURL("https://github.com/yangzhenwei777/fnos-stickynote/releases/tag/v2.6.8"); err != nil {
		t.Fatalf("official url rejected: %v", err)
	}
	for _, bad := range []string{
		"http://github.com/yangzhenwei777/fnos-stickynote/releases",
		"javascript:alert(1)",
		"https://evil.example.com/yangzhenwei777/fnos-stickynote",
		"file:///C:/Windows/win.ini",
	} {
		if _, err := validateReleaseURL(bad); err == nil {
			t.Errorf("expected error for untrusted url %q", bad)
		}
	}
}

func TestAuthMetaRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if _, ok := readAuthMeta(dir); ok {
		t.Fatalf("empty dir must report ok=false")
	}
	want := authMeta{
		LastTOTPVerifiedAt: "2026-12-09T13:30:00+08:00",
		LastTOTPUsername:   "alice",
		LastTOTPServerURL:  "https://note.example.com",
		LastTOTPDeviceName: "WORKSTATION-01",
	}
	writeAuthMeta(dir, want)
	got, ok := readAuthMeta(dir)
	if !ok {
		t.Fatalf("expected ok=true after writeAuthMeta")
	}
	if got != want {
		t.Fatalf("round-trip mismatch: got=%+v want=%+v", got, want)
	}
}
