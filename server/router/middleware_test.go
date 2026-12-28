package router

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestSetupNoDuplicateGinLogger —— v2.8.2-1 回归钉：
// router.Setup 已注册结构化 middleware.RequestLog()，不得同时挂载 gin.Logger() 导致每请求双倍日志。
func TestSetupNoDuplicateGinLogger(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var ginBuf bytes.Buffer
	origWriter := gin.DefaultWriter
	gin.DefaultWriter = &ginBuf
	t.Cleanup(func() { gin.DefaultWriter = origWriter })

	h := Setup("", "")
	abh, ok := h.(*appBaseHandler)
	if !ok || abh.engine == nil {
		t.Fatalf("Setup must return *appBaseHandler with non-nil engine, got %T", h)
	}
	for _, fn := range abh.engine.Handlers {
		name := runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()
		if strings.Contains(name, "gin.Logger") || strings.Contains(name, "LoggerWithConfig") {
			t.Fatalf("gin.Logger must not be registered alongside middleware.RequestLog, found %q", name)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if strings.Contains(ginBuf.String(), "[GIN]") {
		t.Fatalf("unexpected duplicate [GIN] request log written to gin.DefaultWriter: %q", ginBuf.String())
	}
}
