package model

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"stickynote/database"
)

const (
	DefaultUploadMaxMB = 30
	MinUploadMaxMB     = 1
	MaxUploadMaxMB     = 512
)

var (
	uploadConfigListenersMu sync.RWMutex
	uploadConfigListeners   []func()
)

// RegisterUploadConfigListener 注册上传大小上限配置变更回调（用于中间件缓存失效，避免包循环依赖）。
func RegisterUploadConfigListener(fn func()) {
	if fn == nil {
		return
	}
	uploadConfigListenersMu.Lock()
	uploadConfigListeners = append(uploadConfigListeners, fn)
	uploadConfigListenersMu.Unlock()
}

// NotifyUploadConfigChanged 通知所有监听方：max_attachment_mb 配置已变更。
func NotifyUploadConfigChanged() {
	uploadConfigListenersMu.RLock()
	fns := make([]func(), len(uploadConfigListeners))
	copy(fns, uploadConfigListeners)
	uploadConfigListenersMu.RUnlock()
	for _, fn := range fns {
		fn()
	}
}

// GetUploadMaxMB 读取单文件上传大小上限（MB，范围 1~512，默认 30）。
// 优先读取 configs.max_attachment_mb；DB 未初始化或键未落库时回退 UPLOAD_MAX_MB 环境变量；
// 超出上限按 512 钳制，非正数或非法值回落默认 30。
func GetUploadMaxMB() int {
	if raw, err := GetConfig("max_attachment_mb"); err == nil {
		if n, perr := strconv.Atoi(strings.TrimSpace(raw)); perr == nil && n >= MinUploadMaxMB {
			if n > MaxUploadMaxMB {
				return MaxUploadMaxMB
			}
			return n
		}
		return DefaultUploadMaxMB
	}
	if raw := strings.TrimSpace(os.Getenv("UPLOAD_MAX_MB")); raw != "" {
		if n, perr := strconv.Atoi(raw); perr == nil && n >= MinUploadMaxMB {
			if n > MaxUploadMaxMB {
				return MaxUploadMaxMB
			}
			return n
		}
	}
	return DefaultUploadMaxMB
}

// ErrDBUnavailable 表示数据库尚未初始化（启动早期 / 单元测试环境）。
var ErrDBUnavailable = errors.New("database not initialized")

type Config struct {
	ID          int64     `json:"id"`
	Key         string    `json:"key"`
	Value       string    `json:"value"`
	Description string    `json:"description"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func GetConfig(key string) (string, error) {
	// 防御：DB 未初始化时返回错误而不是 nil 解引用 panic。
	// 触发场景：启动早期请求、以及只装配中间件不建库的单元测试
	//（v2.1.2 CORS 单测就撞上了这个空指针）。
	if database.DB == nil {
		return "", ErrDBUnavailable
	}
	var value string
	err := database.DB.QueryRow("SELECT value FROM configs WHERE key = ?", key).Scan(&value)
	return value, err
}

// internalConfigKeys 为「系统内部标记」幂等旗标（一次性迁移的完工标记）。
// DB 行必须保留（防迁移每次启动重跑），但无管理语义：列表接口不下发（2.6.4），
// 修改链路本就被 handler 白名单拦截。
var internalConfigKeys = map[string]bool{
	"uploads_backfilled":       true,
	"note_uploads_backfilled":  true,
	"note_uploads_fk_added":    true,
	"title_entities_unescaped": true,
	"orphan_snapshots_purged":  true,
}

// IsInternalConfigKey 判断 key 是否为系统内部标记旗标。
func IsInternalConfigKey(key string) bool {
	return internalConfigKeys[key]
}

func GetAllConfigs() ([]Config, error) {
	rows, err := database.DB.Query("SELECT id, key, value, description, updated_at FROM configs ORDER BY key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var configs []Config
	for rows.Next() {
		var c Config
		if err := rows.Scan(&c.ID, &c.Key, &c.Value, &c.Description, &c.UpdatedAt); err != nil {
			return nil, err
		}
		if internalConfigKeys[c.Key] {
			continue
		}
		configs = append(configs, c)
	}
	return configs, nil
}

func SetConfig(key, value string) error {
	_, err := database.DB.Exec(
		"INSERT INTO configs (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP",
		key, value,
	)
	return err
}

func GetPublicConfigs() (map[string]string, error) {
	// v21.107 P2-8：trash_retention_days 入公开集——回收站保留期是普通用户
	// 也应看到的展示型配置（此前仅 /configs 管理员可查，普通用户恒显示「永久保留」与实际策略不符）
	rows, err := database.DB.Query("SELECT key, value FROM configs WHERE key IN ('allow_register', 'site_title', 'trash_retention_days')")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		result[k] = v
	}
	return result, nil
}
