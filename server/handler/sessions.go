package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"stickynote/logger"
	"stickynote/model"
)

type clientMeta struct {
	ClientType string
	DeviceID   string
	DeviceName string
	Platform   string
	UserAgent  string
}

func truncateMeta(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > maxLen {
		return string(r[:maxLen])
	}
	return s
}

// parseClientMeta 从请求头与 User-Agent 解析设备展示信息。
// 桌面端通过 X-Client-Type: desktop、X-Device-ID、X-Device-Name 显式上报；
// Web 端从 User-Agent 解析操作系统与浏览器。
func parseClientMeta(c *gin.Context) clientMeta {
	ua := truncateMeta(c.GetHeader("User-Agent"), 240)
	clientType := strings.ToLower(strings.TrimSpace(c.GetHeader("X-Client-Type")))
	deviceID := truncateMeta(c.GetHeader("X-Device-ID"), 80)
	deviceName := truncateMeta(c.GetHeader("X-Device-Name"), 80)
	platform := truncateMeta(c.GetHeader("X-Client-Platform"), 60)

	if clientType != "desktop" {
		clientType = "web"
	}

	if clientType == "desktop" {
		if platform == "" {
			platform = "Windows 桌面端"
		}
		if deviceName == "" {
			deviceName = "桌面客户端"
		}
		return clientMeta{
			ClientType: "desktop",
			DeviceID:   deviceID,
			DeviceName: deviceName,
			Platform:   platform,
			UserAgent:  ua,
		}
	}

	osName := detectOSFromUA(ua)
	browserName := detectBrowserFromUA(ua)
	if platform == "" {
		if osName != "" && browserName != "" {
			platform = osName + " · " + browserName
		} else if browserName != "" {
			platform = browserName
		} else if osName != "" {
			platform = osName
		} else {
			platform = "Web 浏览器"
		}
	}
	if deviceName == "" {
		deviceName = platform
	}
	return clientMeta{
		ClientType: "web",
		DeviceID:   deviceID,
		DeviceName: deviceName,
		Platform:   platform,
		UserAgent:  ua,
	}
}

func detectOSFromUA(ua string) string {
	lower := strings.ToLower(ua)
	switch {
	case strings.Contains(lower, "iphone") || strings.Contains(lower, "ipad") || strings.Contains(lower, "ipod"):
		return "iOS"
	case strings.Contains(lower, "harmonyos"):
		return "HarmonyOS"
	case strings.Contains(lower, "android"):
		return "Android"
	case strings.Contains(lower, "windows"):
		return "Windows"
	case strings.Contains(lower, "mac os x") || strings.Contains(lower, "macintosh"):
		return "macOS"
	case strings.Contains(lower, "linux"):
		return "Linux"
	default:
		return ""
	}
}

func detectBrowserFromUA(ua string) string {
	lower := strings.ToLower(ua)
	switch {
	case strings.Contains(lower, "edg/") || strings.Contains(lower, "edga/") || strings.Contains(lower, "edgios/"):
		return "Edge"
	case strings.Contains(lower, "opr/") || strings.Contains(lower, "opera"):
		return "Opera"
	case strings.Contains(lower, "firefox/") || strings.Contains(lower, "fxios/"):
		return "Firefox"
	case strings.Contains(lower, "micromessenger"):
		return "微信内置浏览器"
	case strings.Contains(lower, "chrome/") || strings.Contains(lower, "crios/"):
		return "Chrome"
	case strings.Contains(lower, "safari/"):
		return "Safari"
	default:
		return ""
	}
}

// SessionCheck 轻量会话存活探测（供前端/桌面端保活及在线状态刷新）。
// 通过 RequireAuth 中间件即说明当前设备未被下线，中间件内已节流更新 last_active_at。
func SessionCheck(c *gin.Context) {
	sid, _ := c.Get("sessionID")
	c.JSON(http.StatusOK, gin.H{
		"active":     true,
		"session_id": sid,
	})
}

// ListSessions 返回当前用户所有已登录（活跃未过期、未吊销）的设备列表。
func ListSessions(c *gin.Context) {
	userID := c.GetInt64("userID")
	currentSID, _ := c.Get("sessionID")
	sidStr, _ := currentSID.(string)

	list, err := model.ListActiveUserSessions(userID, sidStr)
	if err != nil {
		logger.Error("ListSessions: user %d: %v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取已登录设备失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"sessions":           list,
		"current_session_id": sidStr,
		"online_window_sec":  int(model.SessionOnlineWindow.Seconds()),
	})
}

// RevokeSession 下线指定设备（同时吊销该设备的 Access Token 与 Refresh Token）。
func RevokeSession(c *gin.Context) {
	userID := c.GetInt64("userID")
	username := c.GetString("username")
	currentSID, _ := c.Get("sessionID")
	sidStr, _ := currentSID.(string)
	targetFamilyID := strings.TrimSpace(c.Param("family_id"))
	if targetFamilyID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "设备会话标识不能为空"})
		return
	}

	revoked, err := model.RevokeUserSession(userID, targetFamilyID, "kicked")
	if err != nil {
		logger.Error("RevokeSession: user %d family %s: %v", userID, targetFamilyID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "下线设备失败"})
		return
	}
	if !revoked {
		c.JSON(http.StatusNotFound, gin.H{"error": "设备会话不存在或已下线"})
		return
	}

	isSelf := sidStr != "" && targetFamilyID == sidStr
	if isSelf {
		clearAuthCookies(c)
	}
	logger.AuditEvent("session_revoke", username, c.ClientIP(), "success", "family="+targetFamilyID)
	c.JSON(http.StatusOK, gin.H{
		"message":   "设备已下线",
		"revoked":   true,
		"is_self":   isSelf,
		"family_id": targetFamilyID,
	})
}

// RevokeOtherSessions 一键下线除当前设备外的所有其他已登录设备。
func RevokeOtherSessions(c *gin.Context) {
	userID := c.GetInt64("userID")
	username := c.GetString("username")
	currentSID, _ := c.Get("sessionID")
	sidStr, _ := currentSID.(string)
	if sidStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "当前会话不支持此操作，请重新登录后重试"})
		return
	}

	count, err := model.RevokeOtherUserSessions(userID, sidStr, "kicked_others")
	if err != nil {
		logger.Error("RevokeOtherSessions: user %d: %v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "下线其他设备失败"})
		return
	}
	logger.AuditEvent("session_revoke_others", username, c.ClientIP(), "success", "keep="+sidStr)
	c.JSON(http.StatusOK, gin.H{
		"message": "已下线其他设备",
		"count":   count,
	})
}
