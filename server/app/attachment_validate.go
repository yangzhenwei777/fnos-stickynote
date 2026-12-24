package app

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"unicode"
)

// AllowedAttachmentExts 非图片通用附件扩展名 → 规范 MIME 严格白名单。
// 严禁收录 .svg/.html/.htm/.js/.mjs/.css/.exe/.bat/.cmd/.sh/.msi/.apk/.docm/.xlsm/.pptm 等高风险类型。
var AllowedAttachmentExts = map[string]string{
	// Docs
	".pdf":  "application/pdf",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":  "application/vnd.ms-excel",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".ppt":  "application/vnd.ms-powerpoint",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	// Text / Data
	".txt":  "text/plain; charset=utf-8",
	".md":   "text/markdown; charset=utf-8",
	".csv":  "text/csv; charset=utf-8",
	".json": "application/json; charset=utf-8",
	".xml":  "application/xml; charset=utf-8",
	".yaml": "application/yaml; charset=utf-8",
	".yml":  "application/yaml; charset=utf-8",
	".log":  "text/plain; charset=utf-8",
	// Archives
	".zip": "application/zip",
	".7z":  "application/x-7z-compressed",
	".rar": "application/vnd.rar",
	// Media
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".m4a":  "audio/mp4",
	".mp4":  "video/mp4",
	".mov":  "video/quicktime",
	".webm": "video/webm",
}

const attachmentSniffBytes = 8192

var (
	magicPDF   = []byte("%PDF-")
	magicOLE2  = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
	magicZIP1  = []byte{'P', 'K', 0x03, 0x04}
	magicZIP2  = []byte{'P', 'K', 0x05, 0x06}
	magicZIP3  = []byte{'P', 'K', 0x07, 0x08}
	magic7z    = []byte{0x37, 0x7A, 0xBC, 0xAF, 0x27, 0x1C}
	magicRAR   = []byte{'R', 'a', 'r', '!', 0x1A, 0x07}
	magicWebM  = []byte{0x1A, 0x45, 0xDF, 0xA3}
	magicID3   = []byte("ID3")
	magicELF   = []byte{0x7F, 'E', 'L', 'F'}
	magicMachO = [][]byte{
		{0xFE, 0xED, 0xFA, 0xCE},
		{0xFE, 0xED, 0xFA, 0xCF},
		{0xCE, 0xFA, 0xED, 0xFE},
		{0xCF, 0xFA, 0xED, 0xFE},
		{0xCA, 0xFE, 0xBA, 0xBE},
	}
	disallowedTextMagics = [][]byte{
		magicELF,
		magicPDF,
		magicOLE2,
		magicZIP1,
		magicZIP2,
		magic7z,
		magicRAR,
		magicWebM,
		{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A},
		{0xFF, 0xD8, 0xFF},
		[]byte("GIF87a"),
		[]byte("GIF89a"),
	}
)

// IsAllowedImageExt 判断扩展名是否在图片白名单内。
func IsAllowedImageExt(ext string) bool {
	_, ok := AllowedUploadExts[strings.ToLower(strings.TrimSpace(ext))]
	return ok
}

// IsAllowedAttachmentExt 判断扩展名是否在通用非图片附件白名单内。
func IsAllowedAttachmentExt(ext string) bool {
	_, ok := AllowedAttachmentExts[strings.ToLower(strings.TrimSpace(ext))]
	return ok
}

// IsAllowedUploadExt 判断扩展名是否在允许上传总白名单内（图片或通用附件）。
func IsAllowedUploadExt(ext string) bool {
	return IsAllowedImageExt(ext) || IsAllowedAttachmentExt(ext)
}

// CanonicalUploadMIME 返回受支持扩展名的规范 MIME 及是否为非图片附件。
func CanonicalUploadMIME(ext string) (mimeType string, isAttachment bool, ok bool) {
	e := strings.ToLower(strings.TrimSpace(ext))
	if m, exists := AllowedUploadExts[e]; exists {
		return m, false, true
	}
	if m, exists := AllowedAttachmentExts[e]; exists {
		return m, true, true
	}
	return "", false, false
}

// IsTextAttachmentExt 判断是否为文本/数据类附件。
func IsTextAttachmentExt(ext string) bool {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".txt", ".md", ".csv", ".json", ".xml", ".yaml", ".yml", ".log":
		return true
	}
	return false
}

// IsMediaAttachmentExt 判断是否为音视频类附件。
func IsMediaAttachmentExt(ext string) bool {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".mp3", ".wav", ".m4a", ".mp4", ".mov", ".webm":
		return true
	}
	return false
}

// IsVideoAttachmentExt 判断是否为视频类附件。
func IsVideoAttachmentExt(ext string) bool {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".mp4", ".mov", ".webm":
		return true
	}
	return false
}

// IsSandboxPreviewExt 判断 ?preview=1 响应是否必须强制 CSP sandbox（PDF 及文本/数据类）。
func IsSandboxPreviewExt(ext string) bool {
	e := strings.ToLower(strings.TrimSpace(ext))
	return e == ".pdf" || IsTextAttachmentExt(e)
}

// SanitizeOriginalFilename 清洗上传原始文件名：仅保留 basename、剥离控制字符并限制 255 rune。
func SanitizeOriginalFilename(name, fallback string) string {
	s := strings.TrimSpace(name)
	// 兼容 Windows 客户端上传路径分隔符
	if idx := strings.LastIndexAny(s, `/\`); idx >= 0 {
		s = s[idx+1:]
	}
	s = filepath.Base(s)
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || unicode.IsControl(r) {
			return -1
		}
		if r == '/' || r == '\\' {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if s == "" || s == "." || s == ".." {
		return fallback
	}
	runes := []rune(s)
	if len(runes) > 255 {
		ext := filepath.Ext(s)
		extRunes := []rune(ext)
		if len(extRunes) > 0 && len(extRunes) < 20 {
			s = string(runes[:255-len(extRunes)]) + ext
		} else {
			s = string(runes[:255])
		}
	}
	return s
}

// ValidateAttachmentBytes 校验内存中非图片通用附件字节的扩展名与内容头/magic。
func ValidateAttachmentBytes(ext string, data []byte) (string, error) {
	return ValidateAttachmentStream(ext, bytes.NewReader(data))
}

// ValidateAttachmentStream 校验非图片通用附件流的扩展名与内容头/magic。
func ValidateAttachmentStream(ext string, r io.Reader) (string, error) {
	e := strings.ToLower(strings.TrimSpace(ext))
	wantMIME, ok := AllowedAttachmentExts[e]
	if !ok {
		return "", ErrFileTypeRejected
	}
	head := make([]byte, attachmentSniffBytes)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", ErrFileTypeRejected
	}
	if n == 0 {
		return "", ErrFileTypeRejected
	}
	sample := head[:n]

	switch e {
	case ".pdf":
		if !bytes.HasPrefix(sample, magicPDF) {
			return "", ErrFileTypeRejected
		}
	case ".doc", ".xls", ".ppt":
		if !bytes.HasPrefix(sample, magicOLE2) {
			return "", ErrFileTypeRejected
		}
	case ".docx", ".xlsx", ".pptx", ".zip":
		if !isZIPHeader(sample) {
			return "", ErrFileTypeRejected
		}
	case ".7z":
		if !bytes.HasPrefix(sample, magic7z) {
			return "", ErrFileTypeRejected
		}
	case ".rar":
		if !bytes.HasPrefix(sample, magicRAR) {
			return "", ErrFileTypeRejected
		}
	case ".wav":
		if len(sample) < 12 || string(sample[0:4]) != "RIFF" || string(sample[8:12]) != "WAVE" {
			return "", ErrFileTypeRejected
		}
	case ".mp3":
		if !isMP3Header(sample) {
			return "", ErrFileTypeRejected
		}
	case ".mp4", ".m4a":
		if !isISOBMFFHeader(sample) {
			return "", ErrFileTypeRejected
		}
	case ".mov":
		if !isQuickTimeHeader(sample) {
			return "", ErrFileTypeRejected
		}
	case ".webm":
		if !bytes.HasPrefix(sample, magicWebM) {
			return "", ErrFileTypeRejected
		}
	case ".txt", ".md", ".csv", ".json", ".xml", ".yaml", ".yml", ".log":
		if !isSafeTextSample(sample) {
			return "", ErrFileTypeRejected
		}
	default:
		return "", ErrFileTypeRejected
	}
	return wantMIME, nil
}

// ValidateUploadBytes 统一校验图片或通用附件字节，返回 (规范 MIME, 是否非图片附件, error)。
func ValidateUploadBytes(ext string, data []byte) (mimeType string, isAttachment bool, err error) {
	return ValidateUploadStream(ext, bytes.NewReader(data))
}

// ValidateUploadStream 统一校验图片或通用附件流，返回 (规范 MIME, 是否非图片附件, error)。
func ValidateUploadStream(ext string, r io.Reader) (mimeType string, isAttachment bool, err error) {
	e := strings.ToLower(strings.TrimSpace(ext))
	if IsAllowedImageExt(e) {
		m, verr := ValidateImageStream(e, r)
		return m, false, verr
	}
	if IsAllowedAttachmentExt(e) {
		m, verr := ValidateAttachmentStream(e, r)
		return m, true, verr
	}
	return "", false, ErrFileTypeRejected
}

func isZIPHeader(b []byte) bool {
	return bytes.HasPrefix(b, magicZIP1) || bytes.HasPrefix(b, magicZIP2) || bytes.HasPrefix(b, magicZIP3)
}

func isMP3Header(b []byte) bool {
	if bytes.HasPrefix(b, magicID3) {
		return true
	}
	// MPEG audio frame sync: 11 个 1 位 + version != 01(reserved) + layer != 00(reserved)
	if len(b) >= 2 && b[0] == 0xFF && (b[1]&0xE0) == 0xE0 && (b[1]&0x18) != 0x08 && (b[1]&0x06) != 0x00 {
		return true
	}
	return false
}

func isISOBMFFHeader(b []byte) bool {
	return len(b) >= 12 && string(b[4:8]) == "ftyp"
}

func isQuickTimeHeader(b []byte) bool {
	if len(b) < 8 {
		return false
	}
	switch string(b[4:8]) {
	case "ftyp", "moov", "mdat", "wide", "free", "skip", "pnot":
		return true
	}
	return false
}

func isSafeTextSample(sample []byte) bool {
	if len(sample) == 0 {
		return false
	}
	// 禁止 NUL 字节（拦截 PE/MZ、UTF-16 二进制或任意二进制伪装文本）
	if bytes.IndexByte(sample, 0x00) >= 0 {
		return false
	}
	for _, m := range disallowedTextMagics {
		if bytes.HasPrefix(sample, m) {
			return false
		}
	}
	for _, m := range magicMachO {
		if bytes.HasPrefix(sample, m) {
			return false
		}
	}
	// 拒绝包含明显二进制控制字符的伪装文件（允许 \t \n \v \f \r 与日志常见的 ESC 0x1b）
	for _, c := range sample {
		if c < 0x09 || (c > 0x0d && c < 0x20 && c != 0x1b) {
			return false
		}
	}
	return true
}
