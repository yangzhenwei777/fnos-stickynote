package database

import (
	"database/sql"
	"fmt"
	"html"
	"stickynote/logger"
)

type upgrade struct {
	version string
	fn      func(tx *sql.Tx) error
}

// upgrades 按版本号升序排列，新增版本追加在末尾
var upgrades = []upgrade{
	{"1.0.0", upgrade_v1_0_0},
	// {"1.2.0", upgrade_v1_2_0},
	// {"1.3.0", nil},  // fn 为 nil 表示空升级，仅记录版本
}

func runUpgrades(appVersion string) error {
	appVersion = normalizeVersion(appVersion)

	// 建表
	if _, err := DB.Exec(`
		CREATE TABLE IF NOT EXISTS upgrade_records (
			version TEXT PRIMARY KEY,
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)
	`); err != nil {
		return fmt.Errorf("failed to create upgrade_records table: %w", err)
	}

	// 读取当前 DB 版本（v2.8.2-1：使用语义版本 compareVersions，避免 SQL TEXT MAX 出现 "1.0.9" > "1.0.10"）
	dbVersion, err := maxAppliedUpgradeVersion(DB)
	if err != nil {
		return fmt.Errorf("failed to read current db version: %w", err)
	}
	if dbVersion == "" {
		dbVersion = "0.0.0"
	}

	// 防降级：DB 版本不能高于二进制版本
	if compareVersions(dbVersion, appVersion) > 0 {
		return fmt.Errorf("database version (%s) is newer than binary version (%s), cannot downgrade", dbVersion, appVersion)
	}

	if dbVersion == appVersion {
		logger.Info("Version %s, no upgrade needed", appVersion)
	} else {

		logger.Info("Upgrading from %s to %s", dbVersion, appVersion)

		// 按顺序执行升级脚本
		for _, u := range upgrades {
			if compareVersions(u.version, dbVersion) <= 0 {
				continue // 已执行过
			}
			if compareVersions(u.version, appVersion) > 0 {
				continue // 超出当前二进制版本
			}

			tx, err := DB.Begin()
			if err != nil {
				return fmt.Errorf("failed to begin transaction for upgrade %s: %w", u.version, err)
			}

			if u.fn != nil {
				if err := u.fn(tx); err != nil {
					tx.Rollback()
					return fmt.Errorf("upgrade %s failed: %w", u.version, err)
				}
			}

			if _, err := tx.Exec("INSERT INTO upgrade_records (version) VALUES (?)", u.version); err != nil {
				tx.Rollback()
				return fmt.Errorf("failed to record upgrade %s: %w", u.version, err)
			}

			if err := tx.Commit(); err != nil {
				return fmt.Errorf("failed to commit upgrade %s: %w", u.version, err)
			}

			logger.Info("Upgrade to %s applied", u.version)
		}
	}

	// 版本无关的幂等 schema 补丁：每次启动都执行，对新老库均生效。
	// 放在版本迁移之后——全新数据库的表由上方迁移刚建好，
	// 补丁（content_text 列、FTS5 索引等）可在首次启动一次到位。
	if err := ensureSchema(); err != nil {
		return fmt.Errorf("failed to ensure schema: %w", err)
	}
	if err := ensureAdminLogsTable(); err != nil {
		return fmt.Errorf("failed to ensure admin_logs: %w", err)
	}
	if err := ensureLoginFailsTable(); err != nil {
		return fmt.Errorf("failed to ensure login_fails: %w", err)
	}

	return nil
}

func upgrade_v1_0_0(tx *sql.Tx) error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			security_question TEXT DEFAULT '',
			security_answer_hash TEXT DEFAULT '',
			role TEXT NOT NULL DEFAULT 'user',
			token_version INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS notes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		title TEXT NOT NULL DEFAULT 'Untitled',
		content TEXT NOT NULL DEFAULT '',
		content_text TEXT NOT NULL DEFAULT '',
		tags TEXT DEFAULT '',
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		deleted_at DATETIME DEFAULT NULL,
		folder_id INTEGER DEFAULT NULL,
		is_pinned INTEGER NOT NULL DEFAULT 0,
		pinned_at DATETIME DEFAULT NULL,
		FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
	)`,
		`CREATE INDEX IF NOT EXISTS idx_notes_user_id ON notes(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_notes_updated_at ON notes(updated_at)`,
		`CREATE INDEX IF NOT EXISTS idx_notes_user_pin ON notes(user_id, deleted_at, is_pinned DESC, pinned_at DESC)`,
		// v21.86 文件夹：自定义文件夹表；"我的笔记"为虚拟默认（notes.folder_id IS NULL）
		// v2.7.1：新增 parent_id 支持最多 3 级文件夹，唯一索引改按同级唯一
		`CREATE TABLE IF NOT EXISTS note_folders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		parent_id INTEGER DEFAULT NULL,
		name TEXT NOT NULL,
		sort_order INTEGER NOT NULL DEFAULT 0,
		is_encrypted INTEGER NOT NULL DEFAULT 0,
		encrypt_password_hash TEXT NOT NULL DEFAULT '',
		encrypted_at DATETIME DEFAULT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
	)`,
		`CREATE INDEX IF NOT EXISTS idx_note_folders_user_id ON note_folders(user_id)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_note_folders_user_parent_name ON note_folders(user_id, COALESCE(parent_id, 0), name)`,
		`CREATE INDEX IF NOT EXISTS idx_note_folders_user_parent_sort ON note_folders(user_id, COALESCE(parent_id, 0), sort_order ASC, id ASC)`,
		`CREATE INDEX IF NOT EXISTS idx_note_folders_user_locked ON note_folders(user_id, is_encrypted)`,
		// 2.5.0 版本历史：非加密笔记的快照（操作历史 + 自动快照，hash 去重）
		`CREATE TABLE IF NOT EXISTS note_history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			note_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			title TEXT NOT NULL DEFAULT '',
			content TEXT NOT NULL DEFAULT '',
			tags TEXT NOT NULL DEFAULT '',
			content_hash TEXT NOT NULL,
			size_bytes INTEGER NOT NULL DEFAULT 0,
			source TEXT NOT NULL DEFAULT 'user',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_note_history_note ON note_history(note_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_note_history_user ON note_history(user_id)`,
		// 2.6.0 分享链接（2.7.8-4 增量补齐 token 与 allow_attachment_download 支持个人中心【我的分享】与实时附件下载开关）
		`CREATE TABLE IF NOT EXISTS note_shares (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			note_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			token_hash TEXT NOT NULL UNIQUE,
			token TEXT NOT NULL DEFAULT '',
			allow_attachment_download INTEGER NOT NULL DEFAULT 0,
			expires_at DATETIME NOT NULL,
			revoked_at DATETIME DEFAULT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			last_access_at DATETIME DEFAULT NULL,
			access_count INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_note_shares_note ON note_shares(note_id)`,
		`CREATE INDEX IF NOT EXISTS idx_note_shares_user ON note_shares(user_id)`,
		`CREATE TABLE IF NOT EXISTS configs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			key TEXT NOT NULL UNIQUE,
			value TEXT NOT NULL DEFAULT '',
			description TEXT NOT NULL DEFAULT '',
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS uploads (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			filename TEXT NOT NULL UNIQUE,
			user_id INTEGER NOT NULL,
			size INTEGER NOT NULL DEFAULT 0,
			sha256 TEXT NOT NULL DEFAULT '',
			original_name TEXT NOT NULL DEFAULT '',
			mime_type TEXT NOT NULL DEFAULT '',
			ext TEXT NOT NULL DEFAULT '',
			is_attachment INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_uploads_user_id ON uploads(user_id)`,
		// v21.97（用户反馈 B1）：site_title 默认值「便签」→「Sticky note」（应用改名）。
		// INSERT OR IGNORE 仅影响全新安装（键已存在则跳过）；存量库的 site_title 保持用户
		// 既有值不变（含用户已自行修改的标题）。
		// v21.133 M-04（审计 Grok-M-04 / GPT）：allow_register 种子由 'true' 改为 'false'——
		// 新装实例默认不开放自助注册。仅影响全新安装（存量库保持用户既有值）。首管注册不受影响：
		// 注册处理仅在 CountUsers()>0 时校验此开关，故首个管理员（count==0）总能注册；之后局域网
		// 自助注册默认关闭，管理员可在【配额与限额/系统配置】中重新开启。
		`INSERT OR IGNORE INTO configs (key, value, description) VALUES
			('allow_register', 'false', '允许新用户注册（新装默认关闭；首个管理员注册不受此开关限制）'),
			('site_title', 'Sticky note', '应用标题'),
			('max_notes_per_user', '1000', '每用户最大笔记数'),
			('cors_origins', '', 'CORS 跨域白名单（逗号分隔；* 全放行；空=仅同源）'),
			('max_storage_mb_per_user', '1024', '每用户上传存储总配额（MB，0=不限）'),
			('max_note_content_kb', '0', '用户每条笔记的大小上限（KB），超出将无法保存。0=不限制'),
			('trash_retention_days', '0', '回收站自动清理天数（0=永久保留）'),
			('share_enabled', 'true', '允许创建分享链接（公开只读）'),
			('listen_ipv6', 'false', '公网 IPv6 端口监听（默认关闭，仅监听 IPv4；开启后服务 TCP 端口将同时监听 IPv6，若设备具备公网 IPv6 且无防火墙拦截，服务将直接暴露于公网，存在未授权访问、流量明文窃听与暴力破解风险）')`,
	}

	for _, q := range queries {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

func normalizeVersion(v string) string {
	if len(v) > 0 && (v[0] == 'v' || v[0] == 'V') {
		return v[1:]
	}
	return v
}

// backfillUnescapeNoteTitles 对全部笔记标题做 HTML 实体反解（到不动点），
// 覆盖 notes 表全部行（含软删除/回收站/加密笔记——标题均为明文存储）。
// 幂等：反解到不动点后再次执行结果不变；失败返回 error 供下次启动重试。
func backfillUnescapeNoteTitles() error {
	rows, err := DB.Query("SELECT id, title FROM notes WHERE title LIKE '%&%'")
	if err != nil {
		return fmt.Errorf("scan note titles: %w", err)
	}
	type fix struct {
		id    int64
		title string
	}
	var fixes []fix
	for rows.Next() {
		var id int64
		var title string
		if err := rows.Scan(&id, &title); err != nil {
			rows.Close()
			return fmt.Errorf("scan note title row: %w", err)
		}
		un := unescapeToFixpoint(title)
		if un != title {
			fixes = append(fixes, fix{id: id, title: un})
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate note titles: %w", err)
	}
	rows.Close()
	for _, f := range fixes {
		if _, err := DB.Exec("UPDATE notes SET title = ? WHERE id = ?", f.title, f.id); err != nil {
			return fmt.Errorf("update note %d title: %w", f.id, err)
		}
	}
	if len(fixes) > 0 {
		logger.Info("note title entities backfill: %d titles restored", len(fixes))
	}
	return nil
}

// unescapeToFixpoint 反复 html.UnescapeString 直到结果不再变化（上限 16 轮防御）。
// "&amp;amp;"（保存两次的 "Q&A"）→ "&amp;" → "&"；不含实体的字符串原样返回。
func unescapeToFixpoint(s string) string {
	for i := 0; i < 16; i++ {
		un := html.UnescapeString(s)
		if un == s {
			return s
		}
		s = un
	}
	return s
}

// maxAppliedUpgradeVersion 按语义版本 compareVersions 返回 upgrade_records 中最大版本号，
// 替代 SQL TEXT 字典序 MAX(version)（防止 "1.0.9" > "1.0.10" 或 "2.9.0" > "2.10.0"）。
func maxAppliedUpgradeVersion(db *sql.DB) (string, error) {
	rows, err := db.Query("SELECT version FROM upgrade_records")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	maxVer := ""
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return "", err
		}
		v = normalizeVersion(v)
		if maxVer == "" || compareVersions(v, maxVer) > 0 {
			maxVer = v
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return maxVer, nil
}

// backfillContentText 把存量笔记的 content 转为纯文本回填 content_text。
