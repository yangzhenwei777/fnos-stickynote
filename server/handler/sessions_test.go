package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"stickynote/auth"
	"stickynote/middleware"
	"stickynote/model"
)

func setupSessionTestRouter(t *testing.T) (*gin.Engine, *model.User) {
	t.Helper()
	cleanup := setupNoteDB(t)
	t.Cleanup(cleanup)
	resetGuard(t)
	auth.Init("test-session-secret-0123456789abcdef")

	user, err := model.RegisterUser("devmgr_user", "secret123", "", "")
	if err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}

	r := gin.New()
	r.POST("/api/auth/login", Login)
	r.POST("/api/auth/refresh", Refresh)
	g := r.Group("/api", middleware.RequireAuth())
	g.POST("/auth/logout", Logout)
	g.GET("/auth/session-check", SessionCheck)
	g.GET("/auth/sessions", ListSessions)
	g.DELETE("/auth/sessions/:family_id", RevokeSession)
	g.POST("/auth/sessions/revoke-others", RevokeOtherSessions)
	return r, user
}

func doLogin(t *testing.T, r *gin.Engine, headers map[string]string) (access, refresh string) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"username": "devmgr_user",
		"password": "secret123",
		"remember": true,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("login failed: status=%d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode login resp: %v", err)
	}
	return resp.AccessToken, resp.RefreshToken
}

func TestSingleDeviceLogoutDoesNotKickOtherDevices(t *testing.T) {
	r, _ := setupSessionTestRouter(t)

	webAccess, webRefresh := doLogin(t, r, map[string]string{
		"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/130.0.0.0 Safari/537.36",
	})
	deskAccess, deskRefresh := doLogin(t, r, map[string]string{
		"X-Client-Type":     "desktop",
		"X-Client-Platform": "Windows 桌面端",
		"X-Device-Name":     "OFFICE-PC",
		"X-Device-ID":       "dev-office-01",
	})

	// Web 端退出登录
	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer "+webAccess)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("web logout status=%d body=%s", w.Code, w.Body.String())
	}

	// Web 端 Access Token 立即 401 SESSION_REVOKED
	chkWeb := httptest.NewRequest(http.MethodGet, "/api/auth/session-check", nil)
	chkWeb.Header.Set("Authorization", "Bearer "+webAccess)
	wWeb := httptest.NewRecorder()
	r.ServeHTTP(wWeb, chkWeb)
	if wWeb.Code != http.StatusUnauthorized {
		t.Fatalf("expected web access revoked 401, got %d", wWeb.Code)
	}
	var errResp map[string]any
	_ = json.Unmarshal(wWeb.Body.Bytes(), &errResp)
	if errResp["code"] != "SESSION_REVOKED" {
		t.Fatalf("expected SESSION_REVOKED, got %v", errResp)
	}

	// Web 端 Refresh Token 也不可再续期
	refBody, _ := json.Marshal(map[string]string{"refresh_token": webRefresh})
	refWeb := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", bytes.NewReader(refBody))
	refWeb.Header.Set("Content-Type", "application/json")
	wRefWeb := httptest.NewRecorder()
	r.ServeHTTP(wRefWeb, refWeb)
	if wRefWeb.Code != http.StatusUnauthorized {
		t.Fatalf("expected web refresh revoked 401, got %d", wRefWeb.Code)
	}

	// 桌面端 Access Token 与 Refresh Token 依然有效
	chkDesk := httptest.NewRequest(http.MethodGet, "/api/auth/session-check", nil)
	chkDesk.Header.Set("Authorization", "Bearer "+deskAccess)
	wDesk := httptest.NewRecorder()
	r.ServeHTTP(wDesk, chkDesk)
	if wDesk.Code != http.StatusOK {
		t.Fatalf("expected desktop access still valid 200, got %d body=%s", wDesk.Code, wDesk.Body.String())
	}

	refDeskBody, _ := json.Marshal(map[string]string{"refresh_token": deskRefresh})
	refDesk := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", bytes.NewReader(refDeskBody))
	refDesk.Header.Set("Content-Type", "application/json")
	wRefDesk := httptest.NewRecorder()
	r.ServeHTTP(wRefDesk, refDesk)
	if wRefDesk.Code != http.StatusOK {
		t.Fatalf("expected desktop refresh still valid 200, got %d body=%s", wRefDesk.Code, wRefDesk.Body.String())
	}
}

func TestListAndRevokeDeviceSessions(t *testing.T) {
	r, _ := setupSessionTestRouter(t)

	webAccess, _ := doLogin(t, r, map[string]string{
		"User-Agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Safari/605.1.15",
	})
	deskAccess, deskRefresh := doLogin(t, r, map[string]string{
		"X-Client-Type":     "desktop",
		"X-Client-Platform": "Windows 桌面端",
		"X-Device-Name":     "HOME-DESKTOP",
		"X-Device-ID":       "dev-home-02",
	})

	// 查询设备列表
	listReq := httptest.NewRequest(http.MethodGet, "/api/auth/sessions", nil)
	listReq.Header.Set("Authorization", "Bearer "+webAccess)
	wList := httptest.NewRecorder()
	r.ServeHTTP(wList, listReq)
	if wList.Code != http.StatusOK {
		t.Fatalf("list sessions status=%d body=%s", wList.Code, wList.Body.String())
	}
	var listResp struct {
		Sessions []model.UserSession `json:"sessions"`
	}
	if err := json.Unmarshal(wList.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode sessions: %v", err)
	}
	if len(listResp.Sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(listResp.Sessions))
	}

	var desktopFamily string
	for _, s := range listResp.Sessions {
		if s.ClientType == "desktop" && s.DeviceName == "HOME-DESKTOP" {
			desktopFamily = s.FamilyID
		}
	}
	if desktopFamily == "" {
		t.Fatalf("desktop session not found in list: %+v", listResp.Sessions)
	}

	// 从 Web 端下线桌面端
	delReq := httptest.NewRequest(http.MethodDelete, "/api/auth/sessions/"+desktopFamily, nil)
	delReq.Header.Set("Authorization", "Bearer "+webAccess)
	wDel := httptest.NewRecorder()
	r.ServeHTTP(wDel, delReq)
	if wDel.Code != http.StatusOK {
		t.Fatalf("revoke desktop status=%d body=%s", wDel.Code, wDel.Body.String())
	}

	// 被下线的桌面端 Access Token 立即 401 SESSION_REVOKED
	chkDesk := httptest.NewRequest(http.MethodGet, "/api/auth/session-check", nil)
	chkDesk.Header.Set("Authorization", "Bearer "+deskAccess)
	wDesk := httptest.NewRecorder()
	r.ServeHTTP(wDesk, chkDesk)
	if wDesk.Code != http.StatusUnauthorized {
		t.Fatalf("expected kicked desktop access 401, got %d", wDesk.Code)
	}

	// 离线桌面端首次连服 refresh 立即 401 SESSION_REVOKED（绝不同步）
	refDeskBody, _ := json.Marshal(map[string]string{"refresh_token": deskRefresh})
	refDesk := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", bytes.NewReader(refDeskBody))
	refDesk.Header.Set("Content-Type", "application/json")
	wRefDesk := httptest.NewRecorder()
	r.ServeHTTP(wRefDesk, refDesk)
	if wRefDesk.Code != http.StatusUnauthorized {
		t.Fatalf("expected kicked desktop refresh 401, got %d", wRefDesk.Code)
	}
	var errResp map[string]any
	_ = json.Unmarshal(wRefDesk.Body.Bytes(), &errResp)
	if errResp["code"] != "SESSION_REVOKED" {
		t.Fatalf("expected SESSION_REVOKED on refresh, got %v", errResp)
	}

	// Web 端自身仍然有效
	chkWeb := httptest.NewRequest(http.MethodGet, "/api/auth/session-check", nil)
	chkWeb.Header.Set("Authorization", "Bearer "+webAccess)
	wWeb := httptest.NewRecorder()
	r.ServeHTTP(wWeb, chkWeb)
	if wWeb.Code != http.StatusOK {
		t.Fatalf("expected web still valid 200, got %d", wWeb.Code)
	}
}

func TestRevokeOtherSessions(t *testing.T) {
	r, _ := setupSessionTestRouter(t)

	keepAccess, _ := doLogin(t, r, map[string]string{
		"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/130.0.0.0 Safari/537.36",
	})
	otherAccess1, _ := doLogin(t, r, map[string]string{
		"X-Client-Type": "desktop",
		"X-Device-Name": "PC-1",
	})
	otherAccess2, _ := doLogin(t, r, map[string]string{
		"User-Agent": "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Safari/604.1",
	})

	req := httptest.NewRequest(http.MethodPost, "/api/auth/sessions/revoke-others", nil)
	req.Header.Set("Authorization", "Bearer "+keepAccess)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("revoke others status=%d body=%s", w.Code, w.Body.String())
	}

	// 当前设备仍有效
	chkKeep := httptest.NewRequest(http.MethodGet, "/api/auth/session-check", nil)
	chkKeep.Header.Set("Authorization", "Bearer "+keepAccess)
	wKeep := httptest.NewRecorder()
	r.ServeHTTP(wKeep, chkKeep)
	if wKeep.Code != http.StatusOK {
		t.Fatalf("expected keepAccess still valid 200, got %d", wKeep.Code)
	}

	// 其他两台设备均已下线
	for _, tok := range []string{otherAccess1, otherAccess2} {
		chk := httptest.NewRequest(http.MethodGet, "/api/auth/session-check", nil)
		chk.Header.Set("Authorization", "Bearer "+tok)
		wr := httptest.NewRecorder()
		r.ServeHTTP(wr, chk)
		if wr.Code != http.StatusUnauthorized {
			t.Fatalf("expected other device revoked 401, got %d", wr.Code)
		}
	}
}
