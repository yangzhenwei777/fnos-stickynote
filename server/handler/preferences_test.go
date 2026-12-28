package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestUserPreferencesGetAndSet(t *testing.T) {
	cleanup := setupNoteDB(t)
	defer cleanup()

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("userID", int64(1))
		c.Next()
	})
	r.GET("/api/user/preferences/:key", GetUserPreference)
	r.PUT("/api/user/preferences/:key", SetUserPreference)

	// 1. 首次读取返回 value: null
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/user/preferences/mindmap_node_widths", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET initial status=%d body=%s", w.Code, w.Body.String())
	}
	var res map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res["value"] != nil {
		t.Fatalf("expected nil value, got %#v", res["value"])
	}

	// 2. 写入思维导图节点宽度偏好
	payload := `{"value":{"sync-uuid-1":{"root":320,"h-0":420}}}`
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/user/preferences/mindmap_node_widths", bytes.NewBufferString(payload))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT status=%d body=%s", w.Code, w.Body.String())
	}

	// 3. 再次读取命中同一份跨端偏好
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/user/preferences/mindmap_node_widths", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET after PUT status=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"sync-uuid-1"`) || !strings.Contains(w.Body.String(), `420`) {
		t.Fatalf("unexpected preference body: %s", w.Body.String())
	}

	// 4. 非法键名被 400 拒绝
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/user/preferences/bad$key!", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid key, got %d", w.Code)
	}
}
