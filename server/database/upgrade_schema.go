package database

// upgrade_schema.go —— 每次启动执行的幂等 schema 补齐与存量迁移（TD-010 拆分，零行为变化）。

import (
	"fmt"

	"stickynote/logger"
)

// ensureSchema 每次启动执行的幂等 schema 检查：
// 补充版本迁移覆盖不到的列（应用版本固定时版本迁移不会再次触发）。
// 各表独立判存：全新数据库首次启动时表刚由版本迁移建好，补丁照常生效。
func ensureSchema() error {
	// users.token_version：refresh token 全局吊销所需的版本号列
	usersHas, err := tableExists("users")
	if err != nil {
		return err
	}
	if usersHas {
		has, err := columnExists("users", "token_version")
		if err != nil {
			return err
		}
		if !has {
			if _, err := DB.Exec("ALTER TABLE users ADD COLUMN token_version INTEGER NOT NULL DEFAULT 0"); err != nil {
				return fmt.Errorf("failed to add users.token_version: %w", err)
			}
			logger.Info("Schema patched: users.token_version added")
		}

		// users.refresh_jti（v21.93 P1）：当前有效 refresh token 的 jti，
		// 用于一次性轮转的重放检测。存量库默认为空串 = 尚未轮转过，
		// Refresh 时接受旧票并登记新 jti（不强制已登录用户重新登录）。
		hasJTI, err := columnExists("users", "refresh_jti")
		if err != nil {
			return err
		}
		if !hasJTI {
			if _, err := DB.Exec("ALTER TABLE users ADD COLUMN refresh_jti TEXT NOT NULL DEFAULT ''"); err != nil {
				return fmt.Errorf("failed to add users.refresh_jti: %w", err)
			}
			logger.Info("Schema patched: users.refresh_jti added")
		}
	}

	// refresh_sessions（v21.94 P3-7 多设备）：多设备 refresh 一次性轮转的会话表。
	// 一次登录 = 一个 family；轮转在 family 内延续；重放（已吊销 jti 再现）撤销整个 family；
	// 登出/改密/重置批量撤销该用户全部活跃会话。users.refresh_jti 列保留兼容回滚。
	// 幂等：CREATE TABLE IF NOT EXISTS + 索引同语句创建。
	if _, err := DB.Exec(`CREATE TABLE IF NOT EXISTS refresh_sessions (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id      INTEGER NOT NULL,
		family_id    TEXT    NOT NULL,
		jti          TEXT    NOT NULL UNIQUE,
		device_name  TEXT    NOT NULL DEFAULT '',
		created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		expires_at   INTEGER NOT NULL,
		revoked_at   INTEGER DEFAULT NULL,
		last_used_at INTEGER DEFAULT NULL
	)`); err != nil {
		return fmt.Errorf("failed to create refresh_sessions: %w", err)
	}
	if _, err := DB.Exec("CREATE INDEX IF NOT EXISTS idx_refresh_sessions_user ON refresh_sessions(user_id)"); err != nil {
		return fmt.Errorf("failed to create refresh_sessions user index: %w", err)
	}
	if _, err := DB.Exec("CREATE INDEX IF NOT EXISTS idx_refresh_sessions_family ON refresh_sessions(family_id)"); err != nil {
		return fmt.Errorf("failed to create refresh_sessions family index: %w", err)
	}

	// user_sessions（v2.8.1-10 设备管理）：按登录会话族（family_id）追踪已登录设备，
	// 支持在线/离线状态展示、单设备登出与精准踢下线（Access + Refresh 同步实时失效）。
	if _, err := DB.Exec(`CREATE TABLE IF NOT EXISTS user_sessions (
		family_id      TEXT    PRIMARY KEY,
		user_id        INTEGER NOT NULL,
		device_id      TEXT    NOT NULL DEFAULT '',
		device_name    TEXT    NOT NULL DEFAULT '',
		client_type    TEXT    NOT NULL DEFAULT 'web',
		platform       TEXT    NOT NULL DEFAULT '',
		user_agent     TEXT    NOT NULL DEFAULT '',
		ip_address     TEXT    NOT NULL DEFAULT '',
		created_at     INTEGER NOT NULL,
		last_active_at INTEGER NOT NULL,
		expires_at     INTEGER NOT NULL,
		revoked_at     INTEGER DEFAULT NULL,
		revoked_reason TEXT    NOT NULL DEFAULT ''
	)`); err != nil {
		return fmt.Errorf("failed to create user_sessions: %w", err)
	}
	if _, err := DB.Exec("CREATE INDEX IF NOT EXISTS idx_user_sessions_user ON user_sessions(user_id, revoked_at, expires_at)"); err != nil {
		return fmt.Errorf("failed to create user_sessions user index: %w", err)
	}

	// configs.cors_origins（v18）：CORS 跨域白名单配置键，默认空（仅同源）。
	// 老库升级时幂等补入，管理后台通用配置页即可调整。
	// v18.7 同路补入：存储配额 / 内容上限 / 图片外链开关。
	configsHas, err := tableExists("configs")
	if err != nil {
		return err
	}
	if configsHas {
		if _, err := DB.Exec(`INSERT OR IGNORE INTO configs (key, value, description) VALUES ('cors_origins', '', 'CORS 跨域白名单（逗号分隔；* 全放行；空=仅同源）')`); err != nil {
			return fmt.Errorf("failed to ensure configs.cors_origins: %w", err)
		}
		if _, err := DB.Exec(`INSERT OR IGNORE INTO configs (key, value, description) VALUES
			('max_storage_mb_per_user', '1024', '每用户上传存储总配额（MB，0=不限）'),
			('max_note_content_kb', '0', '用户每条笔记的大小上限（KB），超出将无法保存。0=不限制')`); err != nil {
			return fmt.Errorf("failed to ensure v18.7 config keys: %w", err)
		}
		if _, err := DB.Exec(`INSERT OR IGNORE INTO configs (key, value, description) VALUES
			('trash_retention_days', '0', '回收站自动清理天数（0=永久保留）')`); err != nil {
			return fmt.Errorf("failed to ensure trash_retention_days config: %w", err)
		}
	}

	// uploads 表（v18.5）：上传文件归属跟踪，删用户时按表物理清理文件。
	// 与 upgrade_v1_0_0 的 DDL 双路同步（踩坑 #29：两路必须一致）。
	if uploadsHas, err := tableExists("uploads"); err != nil {
		return err
	} else if !uploadsHas {
		if _, err := DB.Exec(`CREATE TABLE IF NOT EXISTS uploads (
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
		)`); err != nil {
			return fmt.Errorf("failed to create uploads table: %w", err)
		}
		if _, err := DB.Exec(`CREATE INDEX IF NOT EXISTS idx_uploads_user_id ON uploads(user_id)`); err != nil {
			return fmt.Errorf("failed to create uploads index: %w", err)
		}
		logger.Info("Schema patched: uploads table created")
	}

	// notes 相关补丁（deleted_at / content_text / FTS5）
	notesHas, err := tableExists("notes")
	if err != nil {
		return err
	}
	if !notesHas {
		return nil
	}

	// notes.deleted_at：软删除（回收站）标记，NULL 表示正常笔记
	if has, err := columnExists("notes", "deleted_at"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE notes ADD COLUMN deleted_at DATETIME DEFAULT NULL"); err != nil {
			return fmt.Errorf("failed to add notes.deleted_at: %w", err)
		}
		logger.Info("Schema patched: notes.deleted_at added")
	}

	// notes.content_text（v17）：剥标签后的纯文本，供 FTS5 索引与导出使用
	if has, err := columnExists("notes", "content_text"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE notes ADD COLUMN content_text TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("failed to add notes.content_text: %w", err)
		}
		logger.Info("Schema patched: notes.content_text added")
	}

	// 回填存量行 content_text（老库升级后该列为空串）
	if err := backfillContentText(); err != nil {
		return fmt.Errorf("failed to backfill notes.content_text: %w", err)
	}

	// FTS5 全文索引基础设施（v17）。初始化失败不阻断启动：
	// 降级 FTS5Enabled=false，搜索回退 LIKE。
	if err := ensureFTS5(); err != nil {
		FTS5Enabled = false
		logger.Error("FTS5 init failed, search falls back to LIKE: %v", err)
	}

	// v20.0 笔记加密：is_encrypted / encrypt_password_hash / encrypted_content
	if has, err := columnExists("notes", "is_encrypted"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE notes ADD COLUMN is_encrypted INTEGER NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("failed to add notes.is_encrypted: %w", err)
		}
		logger.Info("Schema patched: notes.is_encrypted added")
	}
	if has, err := columnExists("notes", "encrypt_password_hash"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE notes ADD COLUMN encrypt_password_hash TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("failed to add notes.encrypt_password_hash: %w", err)
		}
		logger.Info("Schema patched: notes.encrypt_password_hash added")
	}
	if has, err := columnExists("notes", "encrypted_content"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE notes ADD COLUMN encrypted_content TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("failed to add notes.encrypted_content: %w", err)
		}
		logger.Info("Schema patched: notes.encrypted_content added")
	}

	// P3-14: 回收站统计优化 — trash_upload_bytes 缓存
	if has, err := columnExists("notes", "trash_upload_bytes"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE notes ADD COLUMN trash_upload_bytes INTEGER NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("failed to add notes.trash_upload_bytes: %w", err)
		}
		logger.Info("Schema patched: notes.trash_upload_bytes added")
	}

	// v21.72 P2-08：并发编辑乐观锁 version 列（每次更新 +1，更新时 WHERE version 匹配实现 CAS）
	if has, err := columnExists("notes", "version"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE notes ADD COLUMN version INTEGER NOT NULL DEFAULT 1"); err != nil {
			return fmt.Errorf("failed to add notes.version: %w", err)
		}
		logger.Info("Schema patched: notes.version added")
	}

	// v21.86 文件夹（老库幂等补丁，与 upgrade_v1_0_0 DDL 双路同步——踩坑 #29）：
	// ① note_folders 表：自定义文件夹
	foldersHas, err := tableExists("note_folders")
	if err != nil {
		return err
	}
	if !foldersHas {
		if _, err := DB.Exec(`CREATE TABLE IF NOT EXISTS note_folders (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			parent_id INTEGER DEFAULT NULL,
			name TEXT NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`); err != nil {
			return fmt.Errorf("failed to create note_folders table: %w", err)
		}
		logger.Info("Schema patched: note_folders table created")
	}
	if _, err := DB.Exec("CREATE INDEX IF NOT EXISTS idx_note_folders_user_id ON note_folders(user_id)"); err != nil {
		return fmt.Errorf("failed to create note_folders user index: %w", err)
	}
	// v2.7.1 二级/三级文件夹：补 parent_id 列，并将唯一索引从全局 (user_id, name) 迁移为同级唯一
	if has, err := columnExists("note_folders", "parent_id"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE note_folders ADD COLUMN parent_id INTEGER DEFAULT NULL"); err != nil {
			return fmt.Errorf("failed to add note_folders.parent_id: %w", err)
		}
		logger.Info("Schema patched: note_folders.parent_id added")
	}
	if _, err := DB.Exec("DROP INDEX IF EXISTS idx_note_folders_user_name"); err != nil {
		return fmt.Errorf("failed to drop legacy note_folders name unique index: %w", err)
	}
	if _, err := DB.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_note_folders_user_parent_name ON note_folders(user_id, COALESCE(parent_id, 0), name)"); err != nil {
		return fmt.Errorf("failed to create note_folders parent-scoped name unique index: %w", err)
	}
	if _, err := DB.Exec("CREATE INDEX IF NOT EXISTS idx_note_folders_user_parent_sort ON note_folders(user_id, COALESCE(parent_id, 0), sort_order ASC, id ASC)"); err != nil {
		return fmt.Errorf("failed to create note_folders parent sort index: %w", err)
	}

	// v2.7.1 笔记置顶（老库幂等补列；新库 DDL 已含）
	if has, err := columnExists("notes", "is_pinned"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE notes ADD COLUMN is_pinned INTEGER NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("failed to add notes.is_pinned: %w", err)
		}
		logger.Info("Schema patched: notes.is_pinned added")
	}
	if has, err := columnExists("notes", "pinned_at"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE notes ADD COLUMN pinned_at DATETIME DEFAULT NULL"); err != nil {
			return fmt.Errorf("failed to add notes.pinned_at: %w", err)
		}
		logger.Info("Schema patched: notes.pinned_at added")
	}
	if _, err := DB.Exec("CREATE INDEX IF NOT EXISTS idx_notes_user_pin ON notes(user_id, deleted_at, is_pinned DESC, pinned_at DESC)"); err != nil {
		return fmt.Errorf("failed to create notes pin index: %w", err)
	}

	// v2.3.0 文件夹访问锁（老库幂等补列；新库 DDL 已含）
	if has, err := columnExists("note_folders", "is_encrypted"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE note_folders ADD COLUMN is_encrypted INTEGER NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("failed to add note_folders.is_encrypted: %w", err)
		}
		logger.Info("Schema patched: note_folders.is_encrypted added")
	}
	if has, err := columnExists("note_folders", "encrypt_password_hash"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE note_folders ADD COLUMN encrypt_password_hash TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("failed to add note_folders.encrypt_password_hash: %w", err)
		}
		logger.Info("Schema patched: note_folders.encrypt_password_hash added")
	}
	if has, err := columnExists("note_folders", "encrypted_at"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE note_folders ADD COLUMN encrypted_at DATETIME DEFAULT NULL"); err != nil {
			return fmt.Errorf("failed to add note_folders.encrypted_at: %w", err)
		}
		logger.Info("Schema patched: note_folders.encrypted_at added")
	}
	if _, err := DB.Exec("CREATE INDEX IF NOT EXISTS idx_note_folders_user_locked ON note_folders(user_id, is_encrypted)"); err != nil {
		return fmt.Errorf("failed to create note_folders lock index: %w", err)
	}

	// 2.5.0 版本历史（老库幂等补丁，与 ensureSchema DDL 双路同步）：note_history 表 + 索引
	if has, err := tableExists("note_history"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec(`CREATE TABLE IF NOT EXISTS note_history (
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
		)`); err != nil {
			return fmt.Errorf("failed to create note_history table: %w", err)
		}
		logger.Info("Schema patched: note_history table created")
	}
	if _, err := DB.Exec("CREATE INDEX IF NOT EXISTS idx_note_history_note ON note_history(note_id, created_at DESC)"); err != nil {
		return fmt.Errorf("failed to create note_history note index: %w", err)
	}
	if _, err := DB.Exec("CREATE INDEX IF NOT EXISTS idx_note_history_user ON note_history(user_id)"); err != nil {
		return fmt.Errorf("failed to create note_history user index: %w", err)
	}

	// 2.6.0 分享链接（老库幂等补丁，与 ensureSchema DDL 双路同步）：note_shares 表 + 索引
	if has, err := tableExists("note_shares"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec(`CREATE TABLE IF NOT EXISTS note_shares (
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
		)`); err != nil {
			return fmt.Errorf("failed to create note_shares table: %w", err)
		}
		logger.Info("Schema patched: note_shares table created")
	}
	if has, err := columnExists("note_shares", "token"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE note_shares ADD COLUMN token TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("failed to add note_shares.token: %w", err)
		}
		logger.Info("Schema patched: note_shares.token added")
	}
	if has, err := columnExists("note_shares", "allow_attachment_download"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE note_shares ADD COLUMN allow_attachment_download INTEGER NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("failed to add note_shares.allow_attachment_download: %w", err)
		}
		logger.Info("Schema patched: note_shares.allow_attachment_download added")
	}
	if _, err := DB.Exec("CREATE INDEX IF NOT EXISTS idx_note_shares_note ON note_shares(note_id)"); err != nil {
		return fmt.Errorf("failed to create note_shares note index: %w", err)
	}
	if _, err := DB.Exec("CREATE INDEX IF NOT EXISTS idx_note_shares_user ON note_shares(user_id)"); err != nil {
		return fmt.Errorf("failed to create note_shares user index: %w", err)
	}

	// ② notes.folder_id 列：NULL = 默认"我的笔记"（老笔记自动归入默认，无需回填）
	if has, err := columnExists("notes", "folder_id"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE notes ADD COLUMN folder_id INTEGER DEFAULT NULL"); err != nil {
			return fmt.Errorf("failed to add notes.folder_id: %w", err)
		}
		logger.Info("Schema patched: notes.folder_id added")
	}

	// P3-11: 标签关联表 — 替代逗号字符串
	if tagsHas, err := tableExists("note_tags"); err != nil {
		return err
	} else if !tagsHas {
		if _, err := DB.Exec(`CREATE TABLE IF NOT EXISTS note_tags (
			note_id INTEGER NOT NULL,
			tag TEXT NOT NULL,
			PRIMARY KEY (note_id, tag),
			FOREIGN KEY (note_id) REFERENCES notes(id) ON DELETE CASCADE
		)`); err != nil {
			return fmt.Errorf("failed to create note_tags: %w", err)
		}
		// 迁移存量数据
		// 注意：json_each() 表值函数自身含 id 列（元素序号），
		// 与 notes.id 冲突会导致 "ambiguous column name: id"，
		// 故 SELECT 必须显式限定为 notes.id。
		if _, err := DB.Exec(`INSERT OR IGNORE INTO note_tags (note_id, tag)
			SELECT notes.id, TRIM(value)
			FROM notes, json_each('["' || REPLACE(tags, ',', '","') || '"]')
			WHERE notes.tags != ''`); err != nil {
			logger.Error("note_tags migration: %v", err)
		}
		logger.Info("Schema patched: note_tags table created with existing data migrated")
	}

	// v21.58 F-02: 笔记附件关系表——替代「扫描 notes.content 提取附件」，
	// 加密笔记（Content 为空）也能通过此表追踪附件生命周期。
	nuHas, err := tableExists("note_uploads")
	if err != nil {
		return err
	}
	if !nuHas {
		if _, err := DB.Exec(`CREATE TABLE IF NOT EXISTS note_uploads (
			note_id INTEGER NOT NULL,
			filename TEXT NOT NULL,
			PRIMARY KEY (note_id, filename),
			FOREIGN KEY (note_id) REFERENCES notes(id) ON DELETE CASCADE,
			FOREIGN KEY (filename) REFERENCES uploads(filename) ON DELETE CASCADE
		)`); err != nil {
			return fmt.Errorf("failed to create note_uploads: %w", err)
		}
		if _, err := DB.Exec(`CREATE INDEX IF NOT EXISTS idx_note_uploads_filename ON note_uploads(filename)`); err != nil {
			return fmt.Errorf("failed to create note_uploads index: %w", err)
		}
		logger.Info("Schema patched: note_uploads table created")
	}

	// v21.68 P1-02：note_uploads 回填改为独立旗标控制的可重试迁移。
	// 此前只在建表时执行一次，中途失败即永久部分迁移；现改为每次启动
	// 检查旗标，未完成则重跑（INSERT OR IGNORE 幂等，可断点续跑）。
	var nuFlag string
	if err := DB.QueryRow("SELECT value FROM configs WHERE key = 'note_uploads_backfilled'").Scan(&nuFlag); err != nil || nuFlag != "true" {
		if berr := backfillNoteUploads(); berr != nil {
			logger.Error("note_uploads backfill incomplete, will retry next start: %v", berr)
		} else {
			if _, err := DB.Exec("INSERT INTO configs (key, value, description) VALUES ('note_uploads_backfilled', 'true', ?) ON CONFLICT(key) DO UPDATE SET value = 'true'", ConfigDescription("note_uploads_backfilled")); err != nil {
				return err
			}
			logger.Info("note_uploads backfill completed")
		}
	}

	// v21.71 P2-02：老库 note_uploads 补 FK 到 uploads(filename)——重建表（SQLite 不支持 ALTER 加 FK）。
	// 必须先回填完成（保证新插入关系校验归属），再补 FK；旗标控制只执行一次。
	if nuHas {
		var fkFlag string
		if err := DB.QueryRow("SELECT value FROM configs WHERE key = 'note_uploads_fk_added'").Scan(&fkFlag); err != nil || fkFlag != "true" {
			if err := addNoteUploadsFK(); err != nil {
				logger.Error("note_uploads add FK failed, will retry next start: %v", err)
			} else {
				logger.Info("note_uploads FK to uploads added")
			}
		}
	}

	// v20.2 TOTP 两步验证
	if has, err := columnExists("users", "totp_secret"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE users ADD COLUMN totp_secret TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("failed to add users.totp_secret: %w", err)
		}
		logger.Info("Schema patched: users.totp_secret added")
	}
	if has, err := columnExists("users", "totp_enabled"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE users ADD COLUMN totp_enabled INTEGER NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("failed to add users.totp_enabled: %w", err)
		}
		logger.Info("Schema patched: users.totp_enabled added")
	}
	if has, err := tableExists("totp_recovery"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec(`CREATE TABLE IF NOT EXISTS totp_recovery (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			code_hash TEXT NOT NULL,
			used INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`); err != nil {
			return fmt.Errorf("failed to create totp_recovery: %w", err)
		}
		logger.Info("Schema patched: totp_recovery table created")
	}
	// v20.4: 用户状态字段（active/disabled）
	if has, err := columnExists("users", "status"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE users ADD COLUMN status TEXT NOT NULL DEFAULT 'active'"); err != nil {
			return fmt.Errorf("failed to add users.status: %w", err)
		}
		logger.Info("Schema patched: users.status added")
	}
	// v21.66 P1-3：uploads 附件生命周期状态机字段（staged/attached/orphan）
	if has, err := columnExists("uploads", "status"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE uploads ADD COLUMN status TEXT NOT NULL DEFAULT 'staged'"); err != nil {
			return fmt.Errorf("failed to add uploads.status: %w", err)
		}
		// v21.67 P1-02：首次引入 status 时回填——把被 note_uploads 引用的历史文件标记 attached，
		// 否则它们会停留在 DEFAULT 'staged'，被 staged GC 误删。
		if _, err := DB.Exec("UPDATE uploads SET status = 'attached' WHERE filename IN (SELECT filename FROM note_uploads)"); err != nil {
			logger.Error("backfill uploads attached status failed: %v", err)
		}
		logger.Info("Schema patched: uploads.status added + attached backfilled")
	}
	if has, err := columnExists("uploads", "status_changed_at"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE uploads ADD COLUMN status_changed_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP"); err != nil {
			return fmt.Errorf("failed to add uploads.status_changed_at: %w", err)
		}
		logger.Info("Schema patched: uploads.status_changed_at added")
	}
	// P1 批次3（ADR-003 R1）：附件完整性校验位 sha256（'' = 未回填，由回填任务/即时补算收敛）。
	if has, err := columnExists("uploads", "sha256"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE uploads ADD COLUMN sha256 TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("failed to add uploads.sha256: %w", err)
		}
		logger.Info("Schema patched: uploads.sha256 added")
	}
	// 通用附件元数据列（original_name / mime_type / ext / is_attachment）幂等补齐。
	if err := ensureUploadMetaColumns(); err != nil {
		return fmt.Errorf("failed to ensure upload meta columns: %w", err)
	}
	// v21.66 P2：唯一管理员 DB 不变量（应用层已检查，DB 层兜底防并发竞态创建第二个管理员）。
	// 若存量数据已存在多个管理员，索引创建失败仅记录日志，不阻断启动（数据现状优先）。
	if _, err := DB.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_users_single_admin ON users(role) WHERE role = 'admin'"); err != nil {
		logger.Error("create single-admin unique index failed (may already have multiple admins): %v", err)
	} else {
		logger.Info("Schema patched: single-admin unique index ensured")
	}
	// v21.67 P1-03：删除用户时物理文件删除失败的待清理队列（不依赖 users 外键，用户已删）
	if _, err := DB.Exec(`CREATE TABLE IF NOT EXISTS pending_upload_cleanup (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		filename TEXT NOT NULL UNIQUE,
		user_id INTEGER NOT NULL DEFAULT 0,
		retry_count INTEGER NOT NULL DEFAULT 0,
		last_attempt_at DATETIME DEFAULT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		return fmt.Errorf("failed to create pending_upload_cleanup: %w", err)
	}
	// v21.68 P2-03：为既有表补齐 user_id / retry_count / last_attempt_at 列
	if has, err := columnExists("pending_upload_cleanup", "user_id"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE pending_upload_cleanup ADD COLUMN user_id INTEGER NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("failed to add pending_upload_cleanup.user_id: %w", err)
		}
	}
	if has, err := columnExists("pending_upload_cleanup", "retry_count"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE pending_upload_cleanup ADD COLUMN retry_count INTEGER NOT NULL DEFAULT 0"); err != nil {
			return fmt.Errorf("failed to add pending_upload_cleanup.retry_count: %w", err)
		}
	}
	if has, err := columnExists("pending_upload_cleanup", "last_attempt_at"); err != nil {
		return err
	} else if !has {
		if _, err := DB.Exec("ALTER TABLE pending_upload_cleanup ADD COLUMN last_attempt_at DATETIME DEFAULT NULL"); err != nil {
			return fmt.Errorf("failed to add pending_upload_cleanup.last_attempt_at: %w", err)
		}
	}

	// v21.105 P0-1：存量标题实体回溯清洗（一次性，旗标控制可重试）。
	// v21.79~v21.104 期间标题入库前被 html.EscapeString 转义，且前端把已转义
	// 标题原样回传导致每次保存追加一层转义（"Q&A"→"Q&amp;A"→"Q&amp;amp;A"…）。
	// 本迁移把每条标题反复反解到不动点，恢复其最早原文；此后新存路径不再转义。
	// 注意：v21.105 之前用户刻意输入的实体文本（如真想显示 "&amp;amp;"）会被
	// 一并反解，属可接受的极小概率取舍（详见交付说明 v21.105）。
	var titleFlag string
	if err := DB.QueryRow("SELECT value FROM configs WHERE key = 'title_entities_unescaped'").Scan(&titleFlag); err != nil || titleFlag != "true" {
		if berr := backfillUnescapeNoteTitles(); berr != nil {
			logger.Error("title entities backfill incomplete, will retry next start: %v", berr)
		} else {
			if _, err := DB.Exec("INSERT INTO configs (key, value, description) VALUES ('title_entities_unescaped', 'true', ?) ON CONFLICT(key) DO UPDATE SET value = 'true'", ConfigDescription("title_entities_unescaped")); err != nil {
				return err
			}
			logger.Info("note title entities backfill completed")
		}
	}
	// v1.0.167 系统备份功能：备份目标/快照/副本/任务/恢复终结 五表（幂等，新表名须同步
	// 登记到 columnExists 白名单）。DDL 见 upgrade_backup.go。
	if err := ensureBackupTables(); err != nil {
		return fmt.Errorf("failed to ensure backup tables: %w", err)
	}
	// v1.0.175 R0：sync_meta 单例表（server_epoch/current_change_seq/protocol_version）。
	// 幂等建表 + seed epoch=1，新老库一次到位；DDL 见 upgrade_sync.go。
	if err := ensureSyncMetaTable(); err != nil {
		return fmt.Errorf("failed to ensure sync_meta: %w", err)
	}
	// 批次 5 P5：Bootstrap 快照账本 + 附件 Hold 两表（§73/§75）。
	if err := ensureSyncSnapshotTables(); err != nil {
		return fmt.Errorf("failed to ensure sync_snapshots: %w", err)
	}
	// v2.7.3 用户标签目录与排序表（独立新建空标签 + 自定义排序 + 跨端同步）。
	if err := ensureUserTagsTable(); err != nil {
		return fmt.Errorf("failed to ensure user_tags: %w", err)
	}
	// v2.8.1-8 用户跨端偏好设置表（如思维导图节点宽度，不修改笔记正文与 updated_at）。
	if err := ensureUserPreferencesTable(); err != nil {
		return fmt.Errorf("failed to ensure user_preferences: %w", err)
	}

	// 配置文案治理：旧键改名/死键删除、历史配置补入、存量描述刷新。
	// 放在函数末尾，确保本函数内后续补入的迁移旗标也能被刷新到标准文案。
	if configsHas {
		if err := migrateLegacyConfigs(); err != nil {
			return fmt.Errorf("failed to migrate legacy configs: %w", err)
		}
		if err := ensureHistoryConfigs(); err != nil {
			return fmt.Errorf("failed to ensure history configs: %w", err)
		}
		if err := ensureAdminLogConfig(); err != nil {
			return fmt.Errorf("failed to ensure admin log config: %w", err)
		}
		if err := ensureNetworkConfigs(); err != nil {
			return fmt.Errorf("failed to ensure network configs: %w", err)
		}
		if err := ensureAttachmentConfig(); err != nil {
			return fmt.Errorf("failed to ensure attachment config: %w", err)
		}
		if err := refreshConfigDescriptions(); err != nil {
			return fmt.Errorf("failed to refresh config descriptions: %w", err)
		}
	}
	return nil
}

// ensureUserPreferencesTable v2.8.1-8 幂等建表：存储用户级跨端轻量偏好（JSON 字符串）。
func ensureUserPreferencesTable() error {
	_, err := DB.Exec(`CREATE TABLE IF NOT EXISTS user_preferences (
		user_id INTEGER NOT NULL,
		pref_key TEXT NOT NULL,
		pref_value TEXT NOT NULL DEFAULT '',
		updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (user_id, pref_key)
	)`)
	return err
}
