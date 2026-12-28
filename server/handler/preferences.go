package handler

import (
	"encoding/json"
	"net/http"

	"stickynote/model"

	"github.com/gin-gonic/gin"
)

const maxPreferenceJSONBytes = 128 * 1024 // 128 KB

// GetUserPreference GET /api/user/preferences/:key
// 读取当前登录用户的跨端偏好设置（无记录时返回 value: null，不报错）。
func GetUserPreference(c *gin.Context) {
	userID := c.GetInt64("userID")
	key := c.Param("key")
	if !model.ValidatePreferenceKey(key) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的偏好键名"})
		return
	}
	raw, found, err := model.GetUserPreference(userID, key)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取偏好设置失败"})
		return
	}
	if !found || raw == "" {
		c.JSON(http.StatusOK, gin.H{"key": key, "value": nil})
		return
	}
	var val any
	if err := json.Unmarshal([]byte(raw), &val); err != nil {
		c.JSON(http.StatusOK, gin.H{"key": key, "value": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"key": key, "value": val})
}

// SetUserPreference PUT /api/user/preferences/:key
// 保存当前登录用户的跨端偏好设置（JSON 序列化后上限 128 KB）。
func SetUserPreference(c *gin.Context) {
	userID := c.GetInt64("userID")
	key := c.Param("key")
	if !model.ValidatePreferenceKey(key) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的偏好键名"})
		return
	}
	var req struct {
		Value any `json:"value"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
		return
	}
	encoded, err := json.Marshal(req.Value)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "偏好数据序列化失败"})
		return
	}
	if len(encoded) > maxPreferenceJSONBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "偏好数据超出大小限制"})
		return
	}
	if err := model.SetUserPreference(userID, key, string(encoded)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存偏好设置失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"key": key, "value": req.Value})
}
