package bootstrap

// carry.go —— Bootstrap 换代 Outbox 搬运、实体行迁入与设备身份继承校验（TD-011 拆分，零行为变化）。

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"stickynote-desktop/localauth"
	"stickynote/syncspec"
	"strings"
)

// carryOverOutbox §39/§90：旧代未推送 op 迁入新代并重定基。
// 返回 (搬运数, CONFLICT 数, FOLDER_ORDER 丢弃数)。幂等：op_id 已存在即跳过。
// ⚠ P5 绑定集成坐实的缺口修补：本地**未推送 CREATE** 的实体行不在服务端快照里，只搬 op
// 会"账在物失"（push 成功后 ACK 回写找不到行）——故 CREATE 引用的实体行若新代缺失，
// 按主键从旧代整行搬入（notes/note_folders 两表；附件由 mergeAttachments 已整体只增合并）。
func carryOverOutbox(oldDB, newDB *sql.DB) (carried, conflicts, dropped int, err error) {
	// ⭐ v21.203：**先一次性读全再逐条处理**（消除嵌套查询）。
	//
	// 定罪（审计 + 用户实机 2026-10-10 诊断包证据）：原实现在 `for rows.Next()`
	// 循环**内部**又发查询（`carryEntityRow` 对 oldDB 的 SELECT、对 newDB 的
	// SELECT/INSERT）。而 `OpenGenDB` 的 `MaxOpenConns(2)`（§93 纪律）：
	//   - `rows` 本身占住 oldDB 的**一条**连接不放；
	//   - 循环内对 oldDB 的 `carryEntityRow` SELECT 要**第二条** —— 池刚好 2 条，
	//     任何一侧再触发隐式取连接就会**自锁等待**（自己等自己释放的连接）。
	// 症状：换代期间诊断包 4 个 db.* 计数**全部 timeout**（业务连接被占满），
	// 且 carry 自身可能因拿不到连接而超时。
	//
	// 改法：一次 `Query` + 立即 `rows.Close()` + 收集到切片，再在**无游标占用**
	// 的状态下逐条处理。这样 oldDB/newDB 各自的取连接都是"用完即还"，
	// 与池大小无关。
	type outboxOp struct {
		opID, typ, sid, oper, status, payload string
		base                                  sql.NullInt64
	}
	var ops []outboxOp
	{
		rows, qerr := oldDB.Query(`SELECT op_id, entity_type, entity_sync_id, operation, base_version, payload, status
			FROM sync_outbox WHERE status IN ('PENDING','FAILED','CONFLICT')
			ORDER BY CASE WHEN entity_type = 'FOLDER' THEN 0 ELSE 1 END, rowid ASC`)
		if qerr != nil {
			if strings.Contains(qerr.Error(), "no such table") { // 旧代早于 outbox 基建（理论不可达）
				return 0, 0, 0, nil
			}
			return 0, 0, 0, qerr
		}
		for rows.Next() {
			var o outboxOp
			var sid sql.NullString
			if serr := rows.Scan(&o.opID, &o.typ, &sid, &o.oper, &o.base, &o.payload, &o.status); serr != nil {
				rows.Close()
				return 0, 0, 0, serr
			}
			o.sid = sid.String
			ops = append(ops, o)
		}
		rows.Close()
		if rerr := rows.Err(); rerr != nil {
			return 0, 0, 0, rerr
		}
	}

	for _, o := range ops {
		if o.typ == syncspec.EntityTypeFolderOrder || o.typ == syncspec.EntityTypeTagCatalog {
			dropped++
			continue
		}
		// base 全程 NullInt64：FOLDER_ORDER/规范 CREATE（§48 base=NULL）不再把搬运整链卡死
		// （批次 6 坐实的 batch-5 潜伏缺陷——NULL 扫进 int64 直接报错）。
		newBase := o.base
		if o.oper == "CREATE" {
			// 未推送实体行随 op 搬入（"账在物在"不变式；新代已有同 sync_id 则跳过）。
			if cerr := carryEntityRow(oldDB, newDB, o.typ, o.sid); cerr != nil {
				return carried, conflicts, dropped, cerr
			}
		} else { // UPDATE/DELETE/RESTORE：重定基到新代当前版本
			var v int64
			var q string
			switch o.typ {
			case syncspec.EntityTypeNote:
				q = `SELECT version FROM notes WHERE sync_id = ?`
			case syncspec.EntityTypeFolder:
				q = `SELECT version FROM note_folders WHERE sync_id = ?`
			}
			scanErr := newDB.QueryRow(q, o.sid).Scan(&v)
			if errors.Is(scanErr, sql.ErrNoRows) {
				newBase = sql.NullInt64{} // 标记 CONFLICT：新代无此实体，不猜
			} else if scanErr != nil {
				return carried, conflicts, dropped, scanErr
			} else {
				newBase = sql.NullInt64{Int64: v, Valid: true}
			}
		}
		// 直接落库（含 CONFLICT 判定；CREATE 的空 base 原样保留，push 面按 §48 处理）
		status := "PENDING"
		var baseVal any
		conflict := !newBase.Valid && o.oper != "CREATE"
		if conflict {
			status = "CONFLICT"
			baseVal = int64(0) // 冲突态统一落 0 基点（批 5 既有约定，消费端按 status 权威）
			conflicts++
		} else {
			if newBase.Valid {
				baseVal = newBase.Int64
			}
			carried++
		}
		if _, werr := newDB.Exec(`INSERT OR IGNORE INTO sync_outbox
			(op_id, entity_type, entity_sync_id, operation, base_version, payload, status, retry_count)
			VALUES (?,?,?,?,?,?,?,0)`, o.opID, o.typ, o.sid, o.oper, baseVal, o.payload, status); werr != nil {
			return carried, conflicts, dropped, werr
		}
	}
	return carried, conflicts, dropped, nil
}

func carryEntityRow(oldDB, newDB *sql.DB, typ, sid string) error {
	if sid == "" {
		return nil
	}
	var table, cols string
	switch typ {
	case syncspec.EntityTypeNote:
		table = "notes"
		cols = `user_id,title,content,content_text,tags,is_encrypted,encrypt_password_hash,
			encrypted_content,created_at,updated_at,deleted_at,version,folder_id,sync_id,trash_upload_bytes,is_pinned,pinned_at`
	case syncspec.EntityTypeFolder:
		table = "note_folders"
		cols = `user_id,parent_id,name,sort_order,created_at,sync_id,version,is_encrypted,encrypt_password_hash,encrypted_at`
	default:
		return nil
	}
	var exists int
	if err := newDB.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE sync_id=?`, sid).Scan(&exists); err != nil {
		return err
	}
	if exists > 0 {
		return nil
	}
	// 跨库无 ATTACH：SELECT 取值 → 参数化 INSERT 回写（两连接各自执行）。
	q := `SELECT ` + cols + ` FROM ` + table + ` WHERE sync_id=? AND user_id=1 LIMIT 1`
	row := oldDB.QueryRow(q, sid)
	ph := strings.TrimSuffix(strings.Repeat("?,", len(strings.Split(cols, ","))), ",")
	ins := `INSERT INTO ` + table + ` (` + cols + `) VALUES (` + ph + `)`
	var args []any
	switch typ {
	case syncspec.EntityTypeNote:
		// ⭐ v21.203：全部用 sql.Null* 承接。
		//
		// 定罪（测试抓出）：原实现对 title/content/content_text/tags/secret 等
		// 直接扫进 `string`/`int`。而这些列在真实库里**可以是 NULL**：
		//   - 加密便签的 content 为 NULL（内容在 encrypted_content）；
		//   - content_text 对纯密文便签为 NULL；
		//   - 老数据/外部导入的 tags 可能为 NULL；
		//   - is_encrypted 若是老行缺省值 0，但若列本身可空就是 NULL。
		// 任何一条命中即 `converting NULL to string is unsupported` ⇒
		// **整个 carryOverOutbox 失败** ⇒ 换代回滚 ⇒ 用户看到「笔记消失」。
		// 即：一条 NULL 的未推送笔记会让全部未推送笔记都保不住。
		var user sql.NullInt64
		var title, content, ct, tags sql.NullString
		var enc sql.NullInt64
		var eph, ec sql.NullString
		var ca, ua sql.NullTime
		var del sql.NullTime
		var ver sql.NullInt64
		var folder sql.NullInt64
		var sync sql.NullString
		var tub sql.NullInt64
		var isPin sql.NullInt64
		var pinAt sql.NullTime
		if err := row.Scan(&user, &title, &content, &ct, &tags, &enc, &eph, &ec, &ca, &ua, &del, &ver, &folder, &sync, &tub, &isPin, &pinAt); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil // 实体行已被本地清理：op 保留（push 后服务端幂等面处理）
			}
			return err
		}
		// Wave 3 (W3-D5)：按 folder_sync_id 重映射新代库 folder_id（旧库自增主键与新库不保证一致）。
		var mappedFolder sql.NullInt64
		if folder.Valid {
			var fsync string
			if err := oldDB.QueryRow(`SELECT COALESCE(sync_id, '') FROM note_folders WHERE id = ?`, folder.Int64).Scan(&fsync); err == nil && fsync != "" {
				var newFID int64
				if err := newDB.QueryRow(`SELECT id FROM note_folders WHERE sync_id = ? LIMIT 1`, fsync).Scan(&newFID); err == nil {
					mappedFolder = sql.NullInt64{Int64: newFID, Valid: true}
				}
			}
		}
		// 同步把可空值转回"可插入"的形态：NULL 原样传 nil（保留 NULL 语义），
		// 非 NULL 取值。时间列若为 NULL 用零值 Time 会被驱动拒绝，故传 nil。
		args = []any{nullInt(user), nullStr(title), nullStr(content), nullStr(ct), nullStr(tags),
			nullInt(enc), nullStr(eph), nullStr(ec), nullTime(ca), nullTime(ua), nullTime(del),
			nullInt(ver), nullInt(mappedFolder), nullStr(sync), nullInt(tub), nullInt(isPin), nullTime(pinAt)}
	case syncspec.EntityTypeFolder:
		var user sql.NullInt64
		var parent sql.NullInt64
		var name sql.NullString
		var sort sql.NullInt64
		var ca sql.NullString
		var sync sql.NullString
		var ver sql.NullInt64
		var isEnc sql.NullInt64
		var encHash sql.NullString
		var encAt sql.NullString
		if err := row.Scan(&user, &parent, &name, &sort, &ca, &sync, &ver, &isEnc, &encHash, &encAt); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		}
		// v2.7.1：按 parent_sync_id 重映射新代库 parent_id
		var mappedParent sql.NullInt64
		if parent.Valid && parent.Int64 > 0 {
			var psync string
			if err := oldDB.QueryRow(`SELECT COALESCE(sync_id, '') FROM note_folders WHERE id = ?`, parent.Int64).Scan(&psync); err == nil && psync != "" {
				var newPID int64
				if err := newDB.QueryRow(`SELECT id FROM note_folders WHERE sync_id = ? LIMIT 1`, psync).Scan(&newPID); err == nil {
					mappedParent = sql.NullInt64{Int64: newPID, Valid: true}
				}
			}
		}
		args = []any{nullInt(user), nullInt(mappedParent), nullStr(name), nullInt(sort), nullStr(ca), nullStr(sync), nullInt(ver),
			nullInt(isEnc), nullStr(encHash), nullStr(encAt)}
	}
	res, err := newDB.Exec(ins, args...)
	if err != nil {
		return fmt.Errorf("carry row %s %s: %w", table, sid, err)
	}
	if ra, _ := res.RowsAffected(); ra != 1 {
		return fmt.Errorf("carry row %s %s: rows affected %d", table, sid, ra)
	}
	// Wave 3 (W3-D5)：NOTE 搬入后同步搬运其 note_tags 与 note_uploads 关联行。
	if typ == syncspec.EntityTypeNote {
		if newNoteID, lerr := res.LastInsertId(); lerr == nil && newNoteID > 0 {
			var oldNoteID int64
			if oldDB.QueryRow(`SELECT id FROM notes WHERE sync_id = ? AND user_id = 1 LIMIT 1`, sid).Scan(&oldNoteID) == nil && oldNoteID > 0 {
				if trows, terr := oldDB.Query(`SELECT tag FROM note_tags WHERE note_id = ?`, oldNoteID); terr == nil {
					var tagList []string
					for trows.Next() {
						var tg string
						if trows.Scan(&tg) == nil && tg != "" {
							tagList = append(tagList, tg)
						}
					}
					trows.Close()
					for _, tg := range tagList {
						_, _ = newDB.Exec(`INSERT OR IGNORE INTO note_tags (note_id, tag) VALUES (?, ?)`, newNoteID, tg)
					}
				}
				if urows, uerr := oldDB.Query(`SELECT filename FROM note_uploads WHERE note_id = ?`, oldNoteID); uerr == nil {
					var fileList []string
					for urows.Next() {
						var fn string
						if urows.Scan(&fn) == nil && fn != "" {
							fileList = append(fileList, fn)
						}
					}
					urows.Close()
					for _, fn := range fileList {
						_, _ = newDB.Exec(`INSERT OR IGNORE INTO note_uploads (note_id, filename) VALUES (?, ?)`, newNoteID, fn)
					}
				}
			}
		}
	}
	return nil
}

// nullInt / nullStr / nullTime：把 sql.Null* 还原成"可插入参数"。
//
// 语义关键：**NULL 原样传 nil**，不替换成零值 —— 零值会静默改变数据语义
// （例如把 NULL 的 content 写成 ""，服务端会当成"内容被清空"）。
// 非 NULL 才取 Valid 的值。
func nullInt(n sql.NullInt64) any {
	if n.Valid {
		return n.Int64
	}
	return nil
}

func nullStr(n sql.NullString) any {
	if n.Valid {
		return n.String
	}
	return nil
}

func nullTime(n sql.NullTime) any {
	if n.Valid {
		return syncspec.FormatSQLiteUTC(n.Time)
	}
	return nil
}

func setAnchor(db *sql.DB, key string, val int64) error {
	_, err := db.Exec(`INSERT INTO sync_state(key,value) VALUES(?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, fmt.Sprint(val))
	return err
}

// CarryOverOutbox 是 carryOverOutbox 的导出面（批次 6 portable 导入复用同一实现，禁双源）：
// 把旧库 PENDING/FAILED/CONFLICT op 迁入新库并重定基（§39/§90/§148；含"账在物在"
// CREATE 实体行搬入与 FOLDER_ORDER 丢弃），返回 (搬运数, CONFLICT 数, FOLDER_ORDER 丢弃数)。
func CarryOverOutbox(oldDB, newDB *sql.DB) (carried, conflicts, dropped int, err error) {
	return carryOverOutbox(oldDB, newDB)
}

// verifyIdentityCarried 换代身份自检（v21.153 R-1/W4 收口）：旧代确有身份行时，
// 新代必须验证 client_profile 在位；缺失则幂等重试一次 carry，仍缺失 → fail-closed
// （Run 失败、新代不接管；重启由 healIdentityAcrossGenerations 兜底修复）。
// 旧代无身份行/不可读 = 无可迁移，不判定失败（离线单机换代属正常路径）。
func verifyIdentityCarried(oldDB, newDB *sql.DB) error {
	countID := func(db *sql.DB) (int, error) {
		var n int
		qerr := db.QueryRow(`SELECT COUNT(*) FROM client_profile WHERE id=1`).Scan(&n)
		return n, qerr
	}
	oldN, oerr := countID(oldDB)
	if oerr != nil || oldN == 0 {
		return nil // 旧代无身份（含表缺失/旧代不可读）：无可迁移，交由调用链其他纪律
	}
	n, verr := countID(newDB)
	if verr != nil {
		return fmt.Errorf("carry verify: %w", verr)
	}
	if n == 0 {
		if rerr := CarryClientIdentity(oldDB, newDB); rerr != nil {
			return fmt.Errorf("carry retry: %w", rerr)
		}
		n, verr = countID(newDB)
		if verr != nil {
			return fmt.Errorf("carry verify: %w", verr)
		}
		if n == 0 {
			return errors.New("carry verify: client_profile missing after carry+retry")
		}
	}
	log.Printf("[bootstrap] identity carried & verified into new generation")
	return nil
}

// carryClientIdentity E4-C：旧代 client_profile 单例行迁入新代（幂等：新代已有身份行则跳过）。
// 新代来自服务端快照，无 desktop 专属表——先 EnsureTables 建表再复制整行
// （device_id/server_url/username/登录时刻/refresh_sealed/secret_sealed/pin_verifier）。
// CarryClientIdentity 导出面（v21.152 启动自愈路径复用同一实现，禁双源）：
// 把旧代 client_profile 单例行迁入目标库（幂等：目标已有身份行则跳过；旧代无表静默跳过）。
func CarryClientIdentity(oldDB, newDB *sql.DB) error {
	if err := localauth.EnsureTables(newDB); err != nil {
		return err
	}
	var n int
	if err := newDB.QueryRow(`SELECT COUNT(*) FROM client_profile`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil // 新代已有身份行（幂等），不覆盖
	}
	rows, err := oldDB.Query(`SELECT device_id, server_url, username, created_at, last_login_at,
		last_revalidate_at, refresh_sealed, secret_sealed, pin_verifier
		FROM client_profile WHERE id = 1`)
	if err != nil {
		// 旧代无此表（更老版本/测试场景）= 无身份可迁，静默跳过。
		if strings.Contains(err.Error(), "no such table") {
			return nil
		}
		return err
	}
	defer rows.Close()
	var deviceID, serverURL, username, createdAt, lastLoginAt, lastRevalidateAt string
	var refreshSealed, secretSealed []byte
	var pinVerifier *string
	found := false
	for rows.Next() {
		if err := rows.Scan(&deviceID, &serverURL, &username, &createdAt, &lastLoginAt,
			&lastRevalidateAt, &refreshSealed, &secretSealed, &pinVerifier); err != nil {
			return err
		}
		found = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	if !found {
		return nil // 旧代从未登录：无可迁移身份
	}
	_, err = newDB.Exec(`INSERT INTO client_profile (id, device_id, server_url, username, created_at,
		last_login_at, last_revalidate_at, refresh_sealed, secret_sealed, pin_verifier)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		deviceID, serverURL, username, createdAt, lastLoginAt, lastRevalidateAt,
		refreshSealed, secretSealed, pinVerifier)
	return err
}
