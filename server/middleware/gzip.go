package middleware

import (
	"compress/gzip"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

const minGzipBytes = 512

var gzipExcludedPaths = []string{
	"/api/backup/download",
	"/api/sync/snapshot/",
	"/api/sync/payload/",
}

var gzipBinaryExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".ico": true, ".snbak": true,
	".zip": true, ".gz": true, ".tar": true, ".7z": true, ".rar": true,
	".pdf": true, ".docx": true, ".xlsx": true, ".pptx": true,
	".mp3": true, ".mp4": true, ".mov": true, ".webm": true, ".m4a": true, ".wav": true, ".ogg": true, ".flac": true, ".aac": true,
	".woff": true, ".woff2": true, ".ttf": true, ".otf": true, ".eot": true,
}

// Gzip 仅压缩 GET 的文本/JSON/JS/CSS/HTML/SVG 等响应：
//   - HEAD 不进入压缩分支，杜绝流式压缩器写出非法 Content-Length: -1；
//   - Range / 206 / 304 / 204 / 已带 Content-Encoding 的响应原样透传；
//   - 非排除的 GET/HEAD 响应统一写入 Vary: Accept-Encoding。
func Gzip(level int) gin.HandlerFunc {
	return func(c *gin.Context) {
		method := c.Request.Method
		reqPath := c.Request.URL.Path
		excluded := isGzipExcludedPath(reqPath) || isGzipBinaryPath(reqPath)
		if (method == http.MethodGet || method == http.MethodHead) && !excluded {
			addVaryAcceptEncoding(c.Writer.Header())
		}
		if method != http.MethodGet || excluded || c.Request.Header.Get("Range") != "" || !acceptsGzip(c.Request.Header.Get("Accept-Encoding")) {
			c.Next()
			return
		}
		gw := &gzipResponseWriter{
			ResponseWriter: c.Writer,
			level:          level,
			header:         c.Writer.Header(),
		}
		c.Writer = gw
		defer func() {
			if gw.gz != nil {
				_ = gw.gz.Close()
			}
			c.Writer = gw.ResponseWriter
		}()
		c.Next()
	}
}

type gzipResponseWriter struct {
	gin.ResponseWriter
	level       int
	header      http.Header
	gz          *gzip.Writer
	decided     bool
	compressing bool
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	w.ResponseWriter.WriteHeader(code)
}

func (w *gzipResponseWriter) WriteHeaderNow() {
	if w.ResponseWriter.Written() {
		return
	}
	w.decide(0)
	w.ResponseWriter.WriteHeaderNow()
}

func (w *gzipResponseWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if !w.decided {
		w.decide(len(p))
	}
	if w.compressing {
		return w.gz.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

func (w *gzipResponseWriter) WriteString(s string) (int, error) {
	if len(s) == 0 {
		return 0, nil
	}
	return w.Write([]byte(s))
}

func (w *gzipResponseWriter) Flush() {
	if w.gz != nil {
		_ = w.gz.Flush()
	}
	w.ResponseWriter.Flush()
}

func (w *gzipResponseWriter) decide(firstChunkLen int) {
	if w.decided {
		return
	}
	w.decided = true

	status := w.ResponseWriter.Status()
	if status == 0 {
		status = http.StatusOK
	}
	if status < 200 || status == http.StatusNoContent || status == http.StatusNotModified || status == http.StatusPartialContent {
		return
	}
	if w.header.Get("Content-Encoding") != "" || w.header.Get("Content-Range") != "" {
		return
	}
	if cl := strings.TrimSpace(w.header.Get("Content-Length")); cl != "" {
		if n, err := strconv.Atoi(cl); err == nil && n < minGzipBytes {
			return
		}
	} else if firstChunkLen > 0 && firstChunkLen < minGzipBytes {
		// 仅对已知小体量跳过；若无 Content-Length 且首包即达阈值则压缩
		return
	}

	ct := w.header.Get("Content-Type")
	if !isCompressibleContentType(ct) {
		return
	}

	gz, err := gzip.NewWriterLevel(w.ResponseWriter, w.level)
	if err != nil {
		return
	}
	w.header.Del("Content-Length")
	w.header.Set("Content-Encoding", "gzip")
	addVaryAcceptEncoding(w.header)
	w.gz = gz
	w.compressing = true
}

func isGzipExcludedPath(p string) bool {
	for _, prefix := range gzipExcludedPaths {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

func isGzipBinaryPath(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	return gzipBinaryExts[ext]
}

func acceptsGzip(ae string) bool {
	for _, part := range strings.Split(ae, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		segs := strings.Split(part, ";")
		enc := strings.ToLower(strings.TrimSpace(segs[0]))
		if enc != "gzip" && enc != "*" {
			continue
		}
		q := 1.0
		for _, param := range segs[1:] {
			kv := strings.SplitN(strings.TrimSpace(param), "=", 2)
			if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "q") {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(kv[1]), 64); err == nil {
					q = parsed
				}
			}
		}
		if q > 0 {
			return true
		}
	}
	return false
}

func addVaryAcceptEncoding(h http.Header) {
	for _, v := range h.Values("Vary") {
		for _, item := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(item), "Accept-Encoding") {
				return
			}
		}
	}
	h.Add("Vary", "Accept-Encoding")
}

func isCompressibleContentType(ct string) bool {
	if ct == "" {
		return false
	}
	mediaType := strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	if strings.HasPrefix(mediaType, "text/") {
		return true
	}
	switch mediaType {
	case "application/json",
		"application/javascript",
		"application/x-javascript",
		"application/xml",
		"application/xhtml+xml",
		"application/wasm",
		"image/svg+xml":
		return true
	}
	return strings.HasSuffix(mediaType, "+json") || strings.HasSuffix(mediaType, "+xml")
}
