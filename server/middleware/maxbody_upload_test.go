package middleware

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"stickynote/database"
	"stickynote/model"
)

// TestUploadBodyLimit 验证无 DB 时的环境变量回退、范围钳制 [16MB, 516MB] 与缓存失效。
func TestUploadBodyLimit(t *testing.T) {
	oldDB := database.DB
	database.DB = nil
	t.Cleanup(func() {
		database.DB = oldDB
		model.NotifyUploadConfigChanged()
	})

	cases := []struct {
		env  string
		want int64
	}{
		{"", 34 << 20},      // 未设置 → 默认 30MB + 4MB
		{"30", 34 << 20},    // 显式 30
		{"1", 16 << 20},     // 最小值 → 钳到 16MB 下限
		{"2", 16 << 20},     // 小阈值 → 钳到 16MB 下限
		{"100", 104 << 20},  // 放宽场景
		{"512", 516 << 20},  // 上限 512MB + 4MB
		{"1000", 516 << 20}, // 超上限 → 钳制到 516MB
		{"abc", 34 << 20},   // 非法值 → 回落默认 30
		{"0", 34 << 20},     // 0 视为无效 → 默认
		{"-5", 34 << 20},    // 负数视为无效 → 默认
	}
	for _, tc := range cases {
		t.Setenv("UPLOAD_MAX_MB", tc.env)
		model.NotifyUploadConfigChanged()
		if got := UploadBodyLimit(); got != tc.want {
			t.Errorf("UPLOAD_MAX_MB=%q 期望 %d, 得到 %d", tc.env, tc.want, got)
		}
	}
}

// TestUploadBodyLimitDynamicDBAndInvalidation 验证 DB 动态配置、5s 缓存、立即失效与逐请求评估。
func TestUploadBodyLimitDynamicDBAndInvalidation(t *testing.T) {
	t.Setenv("UPLOAD_MAX_MB", "")
	dbPath := filepath.Join(t.TempDir(), "upload_limit.db")
	if err := database.Init(dbPath, "99.0.0"); err != nil {
		t.Fatalf("db init: %v", err)
	}
	t.Cleanup(func() {
		database.Close()
		model.NotifyUploadConfigChanged()
	})

	model.NotifyUploadConfigChanged()
	if got := UploadBodyLimit(); got != 34<<20 {
		t.Fatalf("默认应 34MB, got %d", got)
	}

	// 修改 DB 为 50MB 并触发失效钩子 → 立即生效为 54MB
	if err := model.SetConfig("max_attachment_mb", "50"); err != nil {
		t.Fatal(err)
	}
	model.NotifyUploadConfigChanged()
	if got := UploadBodyLimit(); got != 54<<20 {
		t.Fatalf("更新为 50MB 后应 54MB, got %d", got)
	}

	// 修改 DB 为 200MB 但不触发失效 → 5s 缓存仍返回旧值 54MB
	if err := model.SetConfig("max_attachment_mb", "200"); err != nil {
		t.Fatal(err)
	}
	if got := UploadBodyLimit(); got != 54<<20 {
		t.Fatalf("缓存窗口内应维持 54MB, got %d", got)
	}

	// 触发失效钩子 → 立即读到 204MB
	model.NotifyUploadConfigChanged()
	if got := UploadBodyLimit(); got != 204<<20 {
		t.Fatalf("失效后应立即为 204MB, got %d", got)
	}

	// 越界值 900MB → 钳制到 516MB
	if err := model.SetConfig("max_attachment_mb", "900"); err != nil {
		t.Fatal(err)
	}
	model.NotifyUploadConfigChanged()
	if got := UploadBodyLimit(); got != 516<<20 {
		t.Fatalf("超上限应钳制到 516MB, got %d", got)
	}

	// 逐请求评估验证：同一路由实例在两次请求间动态修改 max_attachment_mb，
	// 第一次 16MB 上限拒绝 17MB body，调大到 30MB 后第二次请求放行 17MB body。
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/up", UploadBodySize(), func(c *gin.Context) {
		if _, err := io.Copy(io.Discard, c.Request.Body); err != nil {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.Status(http.StatusOK)
	})

	if err := model.SetConfig("max_attachment_mb", "1"); err != nil {
		t.Fatal(err)
	}
	model.NotifyUploadConfigChanged()

	payload := make([]byte, 17<<20)
	req1 := httptest.NewRequest(http.MethodPost, "/up", bytes.NewReader(payload))
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("1MB 配置（网关 16MB）下 17MB 请求应 413, got %d", w1.Code)
	}

	if err := model.SetConfig("max_attachment_mb", "30"); err != nil {
		t.Fatal(err)
	}
	model.NotifyUploadConfigChanged()

	req2 := httptest.NewRequest(http.MethodPost, "/up", bytes.NewReader(payload))
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("热调大到 30MB（网关 34MB）后同一路由 17MB 请求应 200, got %d", w2.Code)
	}
}
