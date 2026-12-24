package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestGzipMiddlewareProtocolCompliance(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Gzip(gzip.DefaultCompression))

	largeJSON := `{"data":"` + strings.Repeat("stickynote-", 120) + `"}`
	r.GET("/api/text", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json; charset=utf-8", []byte(largeJSON))
	})
	r.HEAD("/api/text", func(c *gin.Context) {
		c.Header("Content-Type", "application/json; charset=utf-8")
		c.Header("Content-Length", "1320")
		c.Status(http.StatusOK)
	})
	r.GET("/uploads/video.mp4", func(c *gin.Context) {
		c.Header("Content-Range", "bytes 0-9/100")
		c.Data(http.StatusPartialContent, "video/mp4", []byte("0123456789"))
	})

	// 1. GET text/json with Accept-Encoding: gzip -> compressed & decodable + Vary
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/text", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
	if w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip, got %q", w.Header().Get("Content-Encoding"))
	}
	if !strings.Contains(w.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("missing Vary: %q", w.Header().Get("Vary"))
	}
	gr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	raw, err := io.ReadAll(gr)
	_ = gr.Close()
	if err != nil || string(raw) != largeJSON {
		t.Fatalf("decoded mismatch err=%v len=%d", err, len(raw))
	}

	// 2. HEAD must NOT gzip or corrupt Content-Length to -1
	wHead := httptest.NewRecorder()
	reqHead := httptest.NewRequest(http.MethodHead, "/api/text", nil)
	reqHead.Header.Set("Accept-Encoding", "gzip")
	r.ServeHTTP(wHead, reqHead)
	if wHead.Header().Get("Content-Encoding") != "" {
		t.Fatalf("HEAD should not be gzipped: %q", wHead.Header().Get("Content-Encoding"))
	}
	if wHead.Header().Get("Content-Length") != "1320" {
		t.Fatalf("HEAD Content-Length corrupted: %q", wHead.Header().Get("Content-Length"))
	}
	if !strings.Contains(wHead.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("HEAD missing Vary")
	}

	// 3. Range / 206 binary media must bypass gzip
	wRange := httptest.NewRecorder()
	reqRange := httptest.NewRequest(http.MethodGet, "/uploads/video.mp4", nil)
	reqRange.Header.Set("Accept-Encoding", "gzip")
	reqRange.Header.Set("Range", "bytes=0-9")
	r.ServeHTTP(wRange, reqRange)
	if wRange.Code != http.StatusPartialContent || wRange.Header().Get("Content-Encoding") != "" {
		t.Fatalf("Range response altered: code=%d ce=%q", wRange.Code, wRange.Header().Get("Content-Encoding"))
	}
}
