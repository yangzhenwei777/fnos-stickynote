package handler

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"stickynote/logger"
	"stickynote/model"
)

// GetAdminLogs 返回管理员操作日志（分页 + 可选筛选）。
func GetAdminLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	action := c.Query("action")
	username := c.Query("username")
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")

	logs, total, err := model.ListAdminLogs(page, pageSize, action, username, startDate, endDate)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询日志失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"logs":      logs,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// ClearAdminLogs 清除全部历史操作日志，并在清空后保留一条「清除日志」操作记录。
func ClearAdminLogs(c *gin.Context) {
	deleted, err := model.ClearAdminLogs()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "清除日志失败"})
		return
	}

	username := c.GetString("username")
	ip := c.ClientIP()
	logger.AuditEvent("admin_logs_clear", username, ip, "success", fmt.Sprintf("deleted=%d", deleted))
	model.LogAdminAction(c.GetInt64("userID"), username, "清除日志", "admin_logs", fmt.Sprintf("清除 %d 条记录", deleted), ip)

	c.JSON(http.StatusOK, gin.H{
		"message": "操作日志已清除",
		"deleted": deleted,
	})
}
