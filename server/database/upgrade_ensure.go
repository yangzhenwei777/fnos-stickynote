package database

import (
	"fmt"
	"strconv"
	"strings"

	"stickynote/logger"
)

// ensureFTS5 建立 FTS5 全文索引（v17）：
// 外部内容表 notes_fts（trigram 分词，索引 title + content_text）
// + INSERT/DELETE/UPDATE 三个同步触发器 + 存量数据 rebuild。
// trigram 对 ≥3 字查询可命中中文子串；<3 字由 model 层回退 LIKE。
func ensureFTS5() error {
	ftsHas, err := tableExists("notes_fts")
	if err != nil {
		return err
	}
	if ftsHas {
		// Wave 4 (W4-P1)：幂等升级既有库的 notes_fts_au 触发器，限定 OF title, content_text，
		// 避免软删/改文件夹/改 version 等元数据更新触发无谓的 FTS5 索引重建。
		var auSQL string
		if qerr := DB.QueryRow(`SELECT COALESCE(sql, '') FROM sqlite_master WHERE type='trigger' AND name='notes_fts_au'`).Scan(&auSQL); qerr == nil &&
			auSQL != "" && !strings.Contains(strings.ToUpper(auSQL), "OF TITLE, CONTENT_TEXT") {
			if _, derr := DB.Exec(`DROP TRIGGER IF EXISTS notes_fts_au`); derr == nil {
				if _, cerr := DB.Exec(`CREATE TRIGGER notes_fts_au AFTER UPDATE OF title, content_text ON notes BEGIN
					INSERT INTO notes_fts(notes_fts, rowid, title, content_text) VALUES('delete', old.id, old.title, old.content_text);
					INSERT INTO notes_fts(rowid, title, content_text) VALUES (new.id, new.title, new.content_text);
				END`); cerr != nil {
					logger.Error("upgrade notes_fts_au trigger failed: %v", cerr)
				} else {
					logger.Info("Schema: upgraded notes_fts_au trigger to OF title, content_text")
				}
			}
		}
		ensurePerfIndexes()
		return nil
	}

	if _, err := DB.Exec(`CREATE VIRTUAL TABLE notes_fts USING fts5(title, content_text, content='notes', content_rowid='id', tokenize='trigram')`); err != nil {
		return fmt.Errorf("failed to create notes_fts: %w", err)
	}

	triggers := []string{
		`CREATE TRIGGER notes_fts_ai AFTER INSERT ON notes BEGIN
			INSERT INTO notes_fts(rowid, title, content_text) VALUES (new.id, new.title, new.content_text);
		END`,
		`CREATE TRIGGER notes_fts_ad AFTER DELETE ON notes BEGIN
			INSERT INTO notes_fts(notes_fts, rowid, title, content_text) VALUES('delete', old.id, old.title, old.content_text);
		END`,
		`CREATE TRIGGER notes_fts_au AFTER UPDATE OF title, content_text ON notes BEGIN
			INSERT INTO notes_fts(notes_fts, rowid, title, content_text) VALUES('delete', old.id, old.title, old.content_text);
			INSERT INTO notes_fts(rowid, title, content_text) VALUES (new.id, new.title, new.content_text);
		END`,
	}
	for _, q := range triggers {
		if _, err := DB.Exec(q); err != nil {
			return fmt.Errorf("failed to create FTS5 trigger: %w", err)
		}
	}

	// 一次性索引存量数据（外部内容表 rebuild 会重读 notes 全表）
	if _, err := DB.Exec(`INSERT INTO notes_fts(notes_fts) VALUES('rebuild')`); err != nil {
		return fmt.Errorf("failed to rebuild notes_fts: %w", err)
	}
	ensurePerfIndexes()
	logger.Info("FTS5 full-text index initialized (trigram, external content)")
	return nil
}

// ensurePerfIndexes 幂等补齐大库高频查询复合索引（Wave 4 W4-P1）。
func ensurePerfIndexes() {
	stmts := []struct {
		table string
		sql   string
	}{
		{"notes", `CREATE INDEX IF NOT EXISTS idx_notes_user_del_folder_upd ON notes(user_id, deleted_at, folder_id, updated_at DESC)`},
		{"note_tags", `CREATE INDEX IF NOT EXISTS idx_note_tags_tag_note ON note_tags(tag, note_id)`},
		{"uploads", `CREATE INDEX IF NOT EXISTS idx_uploads_user_status_chg ON uploads(user_id, status, status_changed_at)`},
		{"sync_changes", `CREATE INDEX IF NOT EXISTS idx_sync_changes_user_seq ON sync_changes(user_id, change_seq)`},
	}
	for _, s := range stmts {
		if ok, err := tableExists(s.table); err == nil && ok {
			if _, err := DB.Exec(s.sql); err != nil {
				logger.Error("ensurePerfIndexes (%s) failed: %v", s.table, err)
			}
		}
	}
}

// v20.8 管理员操作日志表
func ensureAdminLogsTable() error {
	has, err := tableExists("admin_logs")
	if err != nil {
		return err
	}
	if !has {
		_, err := DB.Exec(`CREATE TABLE admin_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			username TEXT NOT NULL DEFAULT '',
			action TEXT NOT NULL DEFAULT '',
			target TEXT NOT NULL DEFAULT '',
			detail TEXT NOT NULL DEFAULT '',
			ip TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP DEFAULT (datetime('now','localtime'))
		)`)
		if err != nil {
			return fmt.Errorf("failed to create admin_logs: %w", err)
		}
		if _, err := DB.Exec("CREATE INDEX idx_admin_logs_created ON admin_logs(created_at)"); err != nil {
			logger.Error("admin_logs index creation failed: %v", err) // v21.58 F-16：错误不再忽略
		}
		logger.Info("Schema: admin_logs table created")
	}
	return nil
}

// ensureLoginFailsTable 登录防爆破持久化表（v20.8 审计优化 P2）。
func ensureLoginFailsTable() error {
	has, err := tableExists("login_fails")
	if err != nil {
		return err
	}
	if !has {
		_, err := DB.Exec(`CREATE TABLE login_fails (
			key TEXT PRIMARY KEY,
			count INTEGER NOT NULL DEFAULT 0,
			window_start INTEGER NOT NULL DEFAULT 0,
			locked_until INTEGER NOT NULL DEFAULT 0
		)`)
		if err != nil {
			return fmt.Errorf("failed to create login_fails: %w", err)
		}
		logger.Info("Schema: login_fails table created")
	}
	return nil
}

// ensureUserTagsTable 用户标签目录与排序表（v2.7.3）：
// 支持独立新建空标签（is_explicit=1）与自定义排序（sort_order），
// 同时保留锁定文件夹隐私边界（仅存在于锁定未解锁文件夹的隐式标签 is_explicit=0 不泄漏）。
func ensureUserTagsTable() error {
	has, err := tableExists("user_tags")
	if err != nil {
		return err
	}
	if has {
		if _, err := DB.Exec(`CREATE INDEX IF NOT EXISTS idx_user_tags_user_sort ON user_tags(user_id, sort_order, id)`); err != nil {
			logger.Error("user_tags index creation failed: %v", err)
		}
		return nil
	}
	if _, err := DB.Exec(`CREATE TABLE user_tags (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		name TEXT NOT NULL,
		sort_order INTEGER NOT NULL DEFAULT 0,
		is_explicit INTEGER NOT NULL DEFAULT 0,
		created_at TIMESTAMP DEFAULT (datetime('now','localtime')),
		UNIQUE(user_id, name)
	)`); err != nil {
		return fmt.Errorf("failed to create user_tags: %w", err)
	}
	if _, err := DB.Exec(`CREATE INDEX IF NOT EXISTS idx_user_tags_user_sort ON user_tags(user_id, sort_order, id)`); err != nil {
		logger.Error("user_tags index creation failed: %v", err)
	}

	// 回填存量活跃笔记标签（按 user_id, tag 字典序，保持升级前展示顺序平滑过渡）。
	// 严格遵循连接池防死锁纪律：先读完并关闭 rows，再执行 INSERT。
	hasNoteTags, _ := tableExists("note_tags")
	hasNotes, _ := tableExists("notes")
	if hasNoteTags && hasNotes {
		rows, err := DB.Query(`SELECT DISTINCT n.user_id, nt.tag
			FROM note_tags nt
			JOIN notes n ON n.id = nt.note_id
			WHERE n.deleted_at IS NULL AND TRIM(nt.tag) != ''
			ORDER BY n.user_id ASC, nt.tag ASC`)
		if err != nil {
			return fmt.Errorf("backfill user_tags query: %w", err)
		}
		type tagSeed struct {
			userID int64
			name   string
		}
		var seeds []tagSeed
		for rows.Next() {
			var s tagSeed
			if serr := rows.Scan(&s.userID, &s.name); serr != nil {
				rows.Close()
				return fmt.Errorf("backfill user_tags scan: %w", serr)
			}
			s.name = strings.TrimSpace(s.name)
			if s.name != "" {
				seeds = append(seeds, s)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("backfill user_tags rows: %w", err)
		}
		orderByUser := make(map[int64]int)
		for _, s := range seeds {
			ord := orderByUser[s.userID]
			if _, ierr := DB.Exec(
				`INSERT OR IGNORE INTO user_tags (user_id, name, sort_order, is_explicit) VALUES (?, ?, ?, 0)`,
				s.userID, s.name, ord,
			); ierr != nil {
				return fmt.Errorf("backfill user_tags insert: %w", ierr)
			}
			orderByUser[s.userID] = ord + 1
		}
	}
	logger.Info("Schema: user_tags table created")
	return nil
}

// ensureUploadMetaColumns 幂等为 uploads 表补齐通用附件元数据列（零破坏性迁移，历史图片行兼容）。
func ensureUploadMetaColumns() error {
	cols := []struct {
		name string
		ddl  string
	}{
		{"original_name", "ALTER TABLE uploads ADD COLUMN original_name TEXT NOT NULL DEFAULT ''"},
		{"mime_type", "ALTER TABLE uploads ADD COLUMN mime_type TEXT NOT NULL DEFAULT ''"},
		{"ext", "ALTER TABLE uploads ADD COLUMN ext TEXT NOT NULL DEFAULT ''"},
		{"is_attachment", "ALTER TABLE uploads ADD COLUMN is_attachment INTEGER NOT NULL DEFAULT 0"},
	}
	for _, col := range cols {
		has, err := columnExists("uploads", col.name)
		if err != nil {
			return err
		}
		if !has {
			if _, err := DB.Exec(col.ddl); err != nil {
				return fmt.Errorf("failed to add uploads.%s: %w", col.name, err)
			}
			logger.Info("Schema patched: uploads.%s added", col.name)
		}
	}
	return nil
}

func tableExists(table string) (bool, error) {
	var count int
	err := DB.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&count)
	return count > 0, err
}

func columnExists(table, column string) (bool, error) {
	// v21.54 P2 审计加固：PRAGMA table_info 拼接加表名白名单（全部内部迁移固定表名），
	// 消除"理论上可注入"的拼接受面（此前审计记录为极低危，本版顺手闭环）。
	// v21.126 P3 修复：补齐 note_folders / refresh_sessions——两张表实际存在于
	// schema 但白名单未列，未来任何对它们加列的迁移会命中 fail-closed 报错。
	// 新表在 upgrade.go/upgrade_migrations.go 落地后必须同步登记到此白名单
	// （由 TestColumnExists_AllTablesWhitelisted 遍历 sqlite_master 断言防漏，
	// 见 server/database/upgrade_ensure_test.go）。
	allowedTables := map[string]bool{
		"notes": true, "users": true, "note_tags": true, "uploads": true,
		"configs": true, "login_fails": true, "admin_logs": true, "totp_recovery": true,
		"note_uploads": true, "pending_upload_cleanup": true,
		"note_folders": true, "refresh_sessions": true,
		// v1.0.167 系统备份功能新增表（须与 ensureBackupTables DDL 同步登记）
		"backup_targets": true, "backup_snapshots": true, "backup_placements": true,
		"backup_jobs": true, "restore_finalizations": true,
		// v1.0.175 R0/P0-D 离线同步表（与 ensureSyncMetaTable DDL 同步登记）
		"sync_meta": true, "sync_changes": true, "sync_operations": true,
		// 批次5 P5 Bootstrap 快照表（与 ensureSyncSnapshotTables DDL 同步登记）
		"sync_snapshots": true, "sync_snapshots_hold": true,
		// 2.5.0 版本历史表（与 ensureSchema/老库补丁 DDL 同步登记）
		"note_history": true,
		// 2.6.0 分享链接表（与 ensureSchema/老库补丁 DDL 同步登记）
		"note_shares": true,
		// 2.7.3 用户标签目录与排序表（与 ensureUserTagsTable DDL 同步登记）
		"user_tags": true,
		// 2.8.1 用户偏好配置表
		"user_preferences": true,
		// 2.8.1-10 设备会话管理表（与 ensureSchema DDL 同步登记）
		"user_sessions": true,
	}
	if !allowedTables[table] {
		return false, fmt.Errorf("invalid table for PRAGMA: %q", table)
	}
	rows, err := DB.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt interface{}
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// numericVersionSegment 取版本段开头的十进制数字；R1 等后缀不属于迁移序号。
func numericVersionSegment(s string) int {
	end := len(s)
	for i, r := range s {
		if r < '0' || r > '9' {
			end = i
			break
		}
	}
	if end == 0 {
		return 0
	}
	n, _ := strconv.Atoi(s[:end])
	return n
}

// compareVersions 比较 "X.Y.Z" 及带预发布后缀的版本号。
// 返回: -1 (a<b), 0 (a==b), 1 (a>b)。
// 预发布后缀不参与 schema 迁移序号比较，避免 2.6.5-R1 被误解析成 2.6.0。
func compareVersions(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")

	maxLen := len(pa)
	if len(pb) > maxLen {
		maxLen = len(pb)
	}

	for i := 0; i < maxLen; i++ {
		var va, vb int
		if i < len(pa) {
			va = numericVersionSegment(pa[i])
		}
		if i < len(pb) {
			vb = numericVersionSegment(pb[i])
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}
