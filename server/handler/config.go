package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/gin-gonic/gin"
	"stickynote/logger"
	"stickynote/model"
)

var (
	ipv6ListenerApplierMu sync.RWMutex
	ipv6ListenerApplier   func(enabled bool) error
)

// SetIPv6ListenerApplier 注入 IPv6 TCP 监听热切换回调（由 cmd/server 启动期注册）。
// 开启失败时拒绝落库并返回明确错误，确保配置状态与实际监听状态一致。
func SetIPv6ListenerApplier(fn func(enabled bool) error) {
	ipv6ListenerApplierMu.Lock()
	defer ipv6ListenerApplierMu.Unlock()
	ipv6ListenerApplier = fn
}

func applyIPv6Listener(enabled bool) error {
	ipv6ListenerApplierMu.RLock()
	fn := ipv6ListenerApplier
	ipv6ListenerApplierMu.RUnlock()
	if fn == nil {
		return nil
	}
	return fn(enabled)
}

type updateConfigRequest struct {
	// Wave 4 (W4-P1)：指针化 *string，使 {"value": ""} 可正常清空 cors_origins，缺省字段仍 400。
	Value *string `json:"value" binding:"required"`
}

func ListConfigs(c *gin.Context) {
	configs, err := model.GetAllConfigs()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取配置列表失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"configs": configs})
}

func UpdateConfig(c *gin.Context) {
	key := c.Param("key")
	if !isConfigKeyAllowed(key) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不允许修改该配置项"})
		return
	}
	var req updateConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	val := *req.Value
	if val == "" && key != "cors_origins" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	// v21.68 P2-06：保存前校验配置值范围，避免管理后台写入无效状态
	if err := validateConfigValue(key, val); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if key == "listen_ipv6" {
		val = strings.TrimSpace(val)
		enabled := val == "true"
		if enabled {
			if err := applyIPv6Listener(true); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("开启 IPv6 监听失败：%v", err)})
				return
			}
			if err := model.SetConfig(key, val); err != nil {
				if rerr := applyIPv6Listener(false); rerr != nil {
					logger.Error("Rollback IPv6 listener after SetConfig failure failed: %v", rerr)
				}
				c.JSON(http.StatusInternalServerError, gin.H{"error": "更新配置失败"})
				return
			}
		} else {
			if err := model.SetConfig(key, val); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "更新配置失败"})
				return
			}
			if err := applyIPv6Listener(false); err != nil {
				logger.Error("Disable IPv6 listener failed after config saved: %v", err)
			}
		}
		logger.AuditEvent("config_update", c.GetString("username"), c.ClientIP(), "success", key+" = "+val)
		model.LogAdminAction(c.GetInt64("userID"), c.GetString("username"), "修改配置", key, "", c.ClientIP())
		c.JSON(http.StatusOK, gin.H{"message": "配置更新成功"})
		return
	}

	if err := model.SetConfig(key, val); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新配置失败"})
		return
	}
	if isHistoryConfigKey(key) {
		model.NotifyHistoryConfigChanged()
	}
	if key == "admin_log_retention_days" {
		model.NotifyAdminLogConfigChanged()
	}
	if key == "max_attachment_mb" {
		model.NotifyUploadConfigChanged()
	}

	logger.AuditEvent("config_update", c.GetString("username"), c.ClientIP(), "success", key+" = "+val)
	model.LogAdminAction(c.GetInt64("userID"), c.GetString("username"), "修改配置", key, "", c.ClientIP())
	c.JSON(http.StatusOK, gin.H{"message": "配置更新成功"})
}

func GetPublicConfig(c *gin.Context) {
	configs, err := model.GetPublicConfigs()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取配置失败"})
		return
	}
	// v21.107 P2-8：configs 表未落该键时补默认 0（永久保留），前端无需再猜
	if _, ok := configs["trash_retention_days"]; !ok {
		configs["trash_retention_days"] = "0"
	}
	c.JSON(http.StatusOK, configs)
}

// isConfigKeyAllowed 检查配置 key 是否在白名单内（v20.7）。
// v21.68 P2-05：移除 allow_external_images（外链图片功能已废弃，产品方向为永久关闭）。
func isConfigKeyAllowed(key string) bool {
	allowed := map[string]bool{
		"cors_origins":             true,
		"max_notes_per_user":       true,
		"max_storage_mb_per_user":  true,
		"max_attachment_mb":        true, // 单文件附件/图片大小上限（MB，1~512，默认 30）
		"max_note_content_kb":      true,
		"trash_retention_days":     true,
		"allow_register":           true, // 注册开关（v20.8 曾误写 register_enabled 幽灵键导致开关失效）
		"share_enabled":            true, // 分享链接总开关（true/false，默认 true）
		"site_title":               true, // 应用标题；本就是 /public-config 下发的展示型配置，无敏感面
		"history_max_per_note":     true, // 每篇历史保留份数（0=停止生成新历史）
		"history_retention_days":   true, // 历史保留天数
		"history_max_total_mb":     true, // 历史全库总容量上限（MB）
		"admin_log_retention_days": true, // 操作日志保存期限（天，0=永久保留）
		"listen_ipv6":              true, // 公网 IPv6 端口监听开关（true/false，默认 false）
	}
	return allowed[key]
}

func isHistoryConfigKey(key string) bool {
	switch key {
	case "history_max_per_note", "history_retention_days", "history_max_total_mb":
		return true
	}
	return false
}

// validateConfigValue 校验可编辑配置的值范围（v21.68 P2-06）。
func validateConfigValue(key, value string) error {
	v := strings.TrimSpace(value)
	switch key {
	case "max_notes_per_user":
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 1000000 {
			return fmt.Errorf("max_notes_per_user 必须是 0~1000000 的整数（0=不限）")
		}
	case "max_storage_mb_per_user":
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 1048576 {
			return fmt.Errorf("max_storage_mb_per_user 必须是 0~1048576 的整数（0=不限）")
		}
	case "max_attachment_mb":
		n, err := strconv.Atoi(v)
		if err != nil || n < model.MinUploadMaxMB || n > model.MaxUploadMaxMB {
			return fmt.Errorf("max_attachment_mb 必须是 %d~%d 的整数（MB）", model.MinUploadMaxMB, model.MaxUploadMaxMB)
		}
	case "max_note_content_kb":
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 102400 {
			return fmt.Errorf("max_note_content_kb 必须是 0~102400 的整数（0=不限）")
		}
	case "trash_retention_days":
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 36500 {
			return fmt.Errorf("trash_retention_days 必须是 0~36500 的整数（0=永久保留）")
		}
	case "allow_register":
		if v != "true" && v != "false" {
			return fmt.Errorf("allow_register 必须是 true 或 false")
		}
	case "share_enabled":
		if v != "true" && v != "false" {
			return fmt.Errorf("share_enabled 必须是 true 或 false")
		}
	case "listen_ipv6":
		if v != "true" && v != "false" {
			return fmt.Errorf("listen_ipv6 必须是 true 或 false")
		}
	case "history_max_per_note":
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 1000 {
			return fmt.Errorf("history_max_per_note 必须是 0~1000 的整数（0=停止生成新历史）")
		}
	case "history_retention_days":
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 3650 {
			return fmt.Errorf("history_retention_days 必须是 1~3650 的整数")
		}
	case "history_max_total_mb":
		n, err := strconv.Atoi(v)
		if err != nil || n < 64 || n > 102400 {
			return fmt.Errorf("history_max_total_mb 必须是 64~102400 的整数")
		}
	case "admin_log_retention_days":
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 3650 {
			return fmt.Errorf("admin_log_retention_days 必须是 0~3650 的整数（0=永久保留）")
		}
	case "site_title":
		// F-6：应用标题校验。空标题会让页头/登录页标题塌陷；超长破坏布局；
		// 控制字符可能造成 DOM 注入或显示异常——均 fail-closed 拒绝。
		if n := len([]rune(v)); n == 0 || n > 50 {
			return fmt.Errorf("应用标题长度必须为 1~50 个字符")
		}
		for _, r := range v {
			if unicode.IsControl(r) {
				return fmt.Errorf("应用标题不能包含控制字符")
			}
		}
	}
	return nil
}
