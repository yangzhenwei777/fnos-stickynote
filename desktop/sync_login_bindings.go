package main

// sync_login_bindings.go —— 桌面远端登录、TOTP 二次验证、会话恢复与状态查询绑定（TD-008 拆分，零行为变化）。

import (
	"errors"
	"log"
	"net/url"
	"path/filepath"
	"stickynote-desktop/localauth"
	"stickynote-desktop/synclocal"
	"stickynote/database"
	"strings"
	"time"
)

// autoBootstrapInFlight 报告「已有一条换代在途」（v21.212，取代 211 的
// triggerAutoBootstrapSync 同步等待）。
//
// 语义差别是关键：211 的版本会**等换代跑完**（实机66 秒），把等待搬到登录按钮上；
// 现在只**看一眼状态**（bootstrapMu 是否被占）就返回，恒为微秒级。
// 语义正当性：若已有换代在途，说明数据已经在下载途中 —— 那正是"已发起"，
// 无需再发起一条（bootstrapMu 的 TryLock 本就会拒绝第二条）。
func (l *LocalService) autoBootstrapInFlight() bool {
	if bootstrapMu.TryLock() {
		// 锁空闲：此刻无人换代。**必须立即释放** —— 否则这个"探测"
		// 会变成"占用"，反而把真正该跑的那条换代挡在门外。
		bootstrapMu.Unlock()
		return false
	}
	return true // 拿不到锁 = 已有人在换代 = 数据已在路上
}

// RemoteLogin 真实账号换 JWT → 即刻轮转一次（v21.90 一次一换）→ **落盘未消耗的末代票**
// → 挂载 worker（access 仅内存，§87）。
// 为什么先轮转再封存：登录返回的 R0 若不先花掉，"登录即用"与"跨进程重放"语义冲突——
// 登录会话本身持有 access（无需 R0），把 R0 落盘后一旦下个进程用它换票，服务端 family
// 重放防护会撤销整族（走查 4 实锤）。登录流程内立即花一次：拿到未消费的 R1 再封存，
// 冷启动 OpenSession→Refresh(R1) 恒为首次使用（ensureAccess 同规则滚动花+存）。
// v21.151（生产 Bug2）：2FA 账号的登录响应为 200 {totp_required, totp_token}（无 token）——
// 透出给前端走 RemoteLoginTOTP 第二步；此前该响应被静默当成功（空票），下游 401 被误报
// 「登录会话已失效（可能在别处登出或被吊销）」。
func (l *LocalService) RemoteLogin(baseURL, username, password string) (map[string]any, error) {
	// 先校验再触网：空值/畸形地址不该打到服务端（既污染对方的登录防爆破计数，
	// 也让用户等到 15s 超时才看到一句"失败"）。文案面向用户，可直接上屏。
	baseURL = strings.TrimSpace(baseURL)
	username = strings.TrimSpace(username)
	if baseURL == "" || username == "" || password == "" {
		return nil, errors.New("服务器地址、用户名、密码都要填")
	}
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("服务器地址要写成 http:// 或 https:// 开头，例如 http://192.168.31.100:13389")
	}
	if err := synclocal.EnsureTables(database.DB); err != nil {
		return nil, err
	}
	// v21.203：SignIn 也必须持 exchangeMu。审计定罪：此前只有 ensureAccess 持锁，
	// 而 SignIn 走的是同一条「一次一换 + 族重放吊销」的服务端契约 ——
	// 用户在调度轮正在换票时点登录，同一张封存票被花两次，第二次必 401 并吊销整族
	// （症状：登录看着成功，下一条同步就 AUTH_REVOKED，只能重登）。
	// v21.212：改用可取消锁（关机/换代期间不必排队干等）。
	if !lockExchange(appCtx()) {
		return nil, errors.New("正在退出登录，请稍后重试")
	}
	defer unlockExchange()
	var rot rotateState
	sess, err := localauth.SignInState(database.DB, baseURL, username, func() (string, string, error) {
		access, refresh, lerr := synclocal.Login(baseURL, username, password)
		if lerr != nil {
			return "", "", lerr
		}
		access, refresh, rot = rotateAfterLoginState(baseURL, access, refresh)
		return access, refresh, nil
	})
	if err != nil {
		// 2.7.3-1：自签/异常证书 → 透出结构化证书详情，交前端弹安全提示框确认后再决定是否信任
		var certErr *synclocal.CertVerifyError
		if errors.As(err, &certErr) {
			return map[string]any{"cert_untrusted": true, "cert_info": certErr.Info()}, nil
		}
		// v21.151：2FA 账号——透出临时票让前端收验证码走第二步（不得混入"吊销"误报）
		var totpErr *synclocal.TOTPRequiredError
		if errors.As(err, &totpErr) {
			return map[string]any{"totp_required": true, "totp_token": totpErr.Token}, nil
		}
		return nil, err
	}
	out, ferr := l.finishRemoteLogin(username, sess)
	if ferr != nil {
		return out, ferr
	}
	// 轮转三态透出（前端可据此提示"网络恢复后会自动重试"或"请重新登录"）。
	// ②（可能已消费）必须让用户知道，因为下一次 ensureAccess 换票会拿到 401。
	out["rotate_state"] = rot.String()
	if rot == rotateMaybeConsumed {
		out["rotate_warning"] = "登录成功，但网络中断导致令牌轮转结果未知；若稍后同步提示登录失效，请重新登录"
	}
	return out, nil
}

// RemoteLoginTOTP 两步验证第二步（v21.151）：临时票 + 动态码（或恢复码）换正式会话，
// 复用与 RemoteLogin 一致的「轮转 → 封存 → 挂工 → 首轮等待」链；密码不在本步出现。
// 服务端文案（验证码错误/验证已过期/防爆破锁定）经 friendlyHTTPError 原样透出给 UI。
func (l *LocalService) RemoteLoginTOTP(baseURL, username, totpToken, code string) (map[string]any, error) {
	baseURL = strings.TrimSpace(baseURL)
	username = strings.TrimSpace(username)
	totpToken = strings.TrimSpace(totpToken)
	code = strings.TrimSpace(code)
	if baseURL == "" || username == "" || totpToken == "" || code == "" {
		return nil, errors.New("两步验证参数不完整，请返回重新登录")
	}
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("服务器地址要写成 http:// 或 https:// 开头，例如 http://192.168.31.100:13389")
	}
	if err := synclocal.EnsureTables(database.DB); err != nil {
		return nil, err
	}
	// v21.203：与 RemoteLogin 同一把锁（同一族一次一换契约）；
	// v21.212：改用可取消锁。
	if !lockExchange(appCtx()) {
		return nil, errors.New("正在退出登录，请稍后重试")
	}
	defer unlockExchange()
	var rot rotateState
	sess, err := localauth.SignInState(database.DB, baseURL, username, func() (string, string, error) {
		access, refresh, verr := synclocal.VerifyTOTP(baseURL, totpToken, code)
		if verr != nil {
			return "", "", verr
		}
		access, refresh, rot = rotateAfterLoginState(baseURL, access, refresh)
		return access, refresh, nil
	})
	if err != nil {
		var certErr *synclocal.CertVerifyError
		if errors.As(err, &certErr) {
			return map[string]any{"cert_untrusted": true, "cert_info": certErr.Info()}, nil
		}
		return nil, err
	}
	// O8 体验优化：记录本机最近一次两步验证时间与设备名（零凭据，仅用于卡片展示，不翻案每次重登输码决策）。
	writeAuthMeta(l.dir, authMeta{
		LastTOTPVerifiedAt: time.Now().Format(time.RFC3339),
		LastTOTPUsername:   username,
		LastTOTPServerURL:  strings.TrimRight(baseURL, "/"),
		LastTOTPDeviceName: currentDeviceName(),
	})
	out, ferr := l.finishRemoteLogin(username, sess)
	if ferr != nil {
		return out, ferr
	}
	out["rotate_state"] = rot.String()
	if rot == rotateMaybeConsumed {
		out["rotate_warning"] = "登录成功，但网络中断导致令牌轮转结果未知；若稍后同步提示登录失效，请重新登录"
	}
	return out, nil
}

// restoreDeviceSession 冷启动设备会话恢复（main 启动尾调用）：导入旧 device_id 文件 +
// 解封存档案。非 Windows/换机 = 明确降级（日志可见，不静默）；不致命。
func (l *LocalService) restoreDeviceSession(profileDir string) error {
	// v21.152 自愈：代际切换后身份档案可能缺席（carry 未落/历史版本产物）→ 启动期从上一代找回。
	// 必须在 OpenSession 之前（否则会被判成"从未登录"直接回离线单机态）。
	healIdentityAcrossGenerations(profileDir)
	if _, err := localauth.ImportLegacyDeviceID(database.DB, profileDir); err != nil {
		return err
	}
	sess, refreshToken, err := localauth.OpenSession(database.DB)
	if err != nil && !errors.Is(err, localauth.ErrNoProfile) {
		// v21.146：DPAPI 解密偶尔瞬态失败（Windows 更新/用户上下文切换），重试一次
		time.Sleep(500 * time.Millisecond)
		sess, refreshToken, err = localauth.OpenSession(database.DB)
	}
	if errors.Is(err, localauth.ErrNoProfile) {
		return nil
	}
	if err != nil {
		log.Printf("[auth] device session not restored after retry (re-login required): %v", err)
		return nil
	}
	// v21.152（生产实锤）：封存 refresh 缺失（主动登出残留 / 已被服务端吊销）时**不挂空票 worker**。
	// 挂了只会让调度器每轮 ensureAccess 必失败（NO_REFRESH/AUTH_REVOKED）→ 退避 → 终态
	// 「自动同步已暂停，需要你处理」，把"该重新登录"误报成"需要人工处理故障"。
	// 不挂 = 干净的离线单机态；UI 经 AuthStatus.relogin_required 引导重登。
	if refreshToken == "" {
		log.Printf("[auth] profile present but no recoverable refresh (logged out / revoked): offline mode, re-login required")
		return nil
	}
	// 档案可开 = 设备会话成立：**启动即挂空票 worker**（走查实锤：若等首次 SyncNow 才挂，
	// 同次运行的本地编辑会因入队门 syncWorker==nil 漏账）。换票由 ensureAccess 惰性完成。
	mountWorker(sess, "", filepath.Join(profileDir, "uploads"))
	log.Printf("[auth] device session restored: device=%s server=%s", sess.DeviceID, sess.ServerURL)
	return nil
}

// AuthStatus 会话/档案可见性（数据中心 & 锁屏 UI 消费面）。
//
// ⭐ v21.220（213 实机定罪·降级不抛错）：**本绑定不得因内部读表失败而抛错**。
//
// 定罪：原实现首个 `EnsureTables` 失败即 `return nil, err`。而 Wails 绑定返回 error 时
// 前端 Promise **reject** ⇒ `refresh()` 进 catch ⇒ `st` 停在 `{}`
// ⇒ 账号卡片显示「未登录：处于离线单机状态」。
// 213 实机首屏恰逢换代窗口（DB 句柄切换中）⇒ 就是这么撞上的。
//
// 「读不到状态」与「用户未登录」是两件完全不同的事：
//
//	· 前者 = 我还不知道（必须重试，且 UI 不该断言"未登录"）；
//	· 后者 = 我确认了，确实没登录。
//
// 抛错把前者变成了后者的**反向误报** —— 用户据此反复重登，
// 而每次重登又制造新的换代窗口 ⇒ 恶性循环（213 实机即此）。
//
// 故改为：**永远返回结构完整的 map**，把失败信息放进 `status_error` 字段。
// 前端凭 `status_degraded` 显示「正在重新读取」而不是「未登录」。
func (l *LocalService) AuthStatus() (map[string]any, error) {
	if err := synclocal.EnsureTables(database.DB); err != nil {
		log.Printf("[auth] AuthStatus degraded: EnsureTables failed: %v", err)
		online := workerHasToken(workerPtr())
		return map[string]any{
			"status_degraded":  true,
			"status_error":     err.Error(),
			"profile":          false,
			"online":           online,
			"accounting":       workerPtr() != nil,
			"logged_in":        online,
			"relogin_required": false,
			// ⚠ session_recoverable **刻意留 false**：此刻读不到封存件，
			//   断言"可恢复"是猜测。前端见 degraded 会持续重试。
		}, nil
	}
	st, err := synclocal.Status(database.DB)
	if err != nil {
		// 同上：Status 失败（换代窗口 DB 句柄切换中 = sql: database is closed）
		// 同样降级返回而非抛错，否则前端又会把"读不到"误报成"未登录"。
		log.Printf("[auth] AuthStatus degraded: Status failed: %v", err)
		online := workerHasToken(workerPtr())
		return map[string]any{
			"status_degraded":  true,
			"status_error":     err.Error(),
			"profile":          false,
			"online":           online,
			"accounting":       workerPtr() != nil,
			"logged_in":        online,
			"relogin_required": false,
		}, nil
	}
	// E4-6（2026-09-23 真机实锤）：logged_in 语义修正——**账号已绑定（封存档案可开且
	// server_url 在位）即"已登录"**，无论 access 在内存（在线态）还是需惰性换票（恢复态）。
	// 此前判定 = workerHasToken（内存票）→ 重启/换代后 worker 空票 → 同步明明正常
	//（ensureAccess 惰性换票）UI 却显示"未登录"，用户被误导反复重登（六轮反馈的钉子）。
	// v21.152 再收窄（生产实锤）：**可恢复还要求封存 refresh 在位**——只看 server_url 会造出
	// "僵尸已登录"（卡片显示已连接，但每一条同步路径都失败 NO_REFRESH/AUTH_REVOKED）。
	// online 单列：实时推送能力（有票）；前端据此区分「已连接」与「恢复中」。
	online := workerHasToken(workerPtr())
	st["online"] = online
	st["accounting"] = workerPtr() != nil
	st["session_restored"] = l.sessionRestored
	st["session_kicked"] = l.sessionKicked
	st["pin_enrolled"] = localauth.PINEnrolled(database.DB)
	st["revalidate_due"] = shouldRevalidate(revalAtOf(), time.Now())
	st["device_name"] = currentDeviceName()
	if meta, ok := readAuthMeta(l.dir); ok {
		st["last_totp_verified_at"] = meta.LastTOTPVerifiedAt
		st["last_totp_device_name"] = meta.LastTOTPDeviceName
		st["last_totp_username"] = meta.LastTOTPUsername
		st["last_totp_server_url"] = meta.LastTOTPServerURL
	}
	p, err := localauth.Load(database.DB)
	switch {
	case errors.Is(err, localauth.ErrNoProfile):
		st["profile"] = false
		st["device_id"] = l.deviceID
		st["logged_in"] = online       // 无档案（从未登录）：内存票不应存在，防御性兜底
		st["relogin_required"] = false // 没登录过 ≠ 需要重登
		// R-1 诊断（v21.153）：worker 在位而当代库读不到档案 = 异常组合
		//（正常离线单机是「worker nil + 无档案」）；命中即留痕，供换库窗口取证。
		if workerPtr() != nil {
			log.Printf("[auth] AuthStatus anomaly: worker mounted but client_profile missing in current DB")
		}
	case err != nil:
		// ⚠ v21.203：本分支实际只覆盖 **SQL 层错误**（表缺失 / 库 locked / 句柄已关）。
		//
		// 定罪（审计）：`localauth.Load` **不做 DPAPI 解封** —— 它只把
		// `refresh_sealed` / `secret_sealed` 当原始字节读出来。真正的"档案在本机
		// 打不开"（换机 / 篡改 / 瞬态 DPAPI 故障）发生在 `OpenSession` 里，而它的
		// 探针位于下面的 `default` 分支（`profile_openable`）。所以 202 轮写在
		// 这一分支的"DPAPI 不可解时回填 server_url"修复**永远不触发**：该分支既不
		// 发生 DPAPI 失败，真发生时又读不动列。
		//
		// 现状保留：仍然尽力回填（server_url 是明文列，与 DPAPI 无关），读不出就
		// 算了 —— 那说明连 SQL 都不通，回填无意义。
		st["profile"] = true
		st["profile_openable"] = false
		st["profile_error"] = err.Error()
		st["logged_in"] = online
		st["relogin_required"] = !online
		var rawURL string
		if qerr := database.DB.QueryRow(
			`SELECT server_url FROM client_profile WHERE id=1`).Scan(&rawURL); qerr == nil && rawURL != "" {
			st["server_url"] = rawURL
			st["server_url_recovered"] = true // UI 可据此提示"档案本机打不开，请重新登录"
			if rec, ok := synclocal.LookupTrustedCert(rawURL); ok {
				st["trusted_cert"] = rec
			}
		}
	default:
		st["profile"] = true
		st["device_id"] = p.DeviceID
		st["server_url"] = p.ServerURL
		st["username"] = p.Username
		if rec, ok := synclocal.LookupTrustedCert(p.ServerURL); ok {
			st["trusted_cert"] = rec
		}
		if !p.LastLoginAt.IsZero() {
			st["last_login_at"] = p.LastLoginAt.Format("2006-01-02T15:04:05Z07:00")
		}
		if !p.LastRevalAt.IsZero() {
			st["last_revalidate_at"] = p.LastRevalAt.Format("2006-01-02T15:04:05Z07:00")
		}
		// 可开性探针：档案行在 ≠ 封存档位在本机可解（换机/篡改只有 OpenSession 能证伪）。
		//
		// ⭐ v21.203：**这里才是「档案本机打不开」的真实分支**。本分支 Load 成功
		// ⇒ p.ServerURL 已是权威明文值（上面已回填）⇒ 用户看到的是**真实地址**
		// 而不是 placeholder；额外置 `server_url_recovered` 让前端能区分
		//「档案在但本机打不开」与「正常已登录」，从而给出"重新登录"而不是"重填地址"。
		openable := true
		if _, _, oerr := localauth.OpenSession(database.DB); oerr != nil {
			openable = false
			st["profile_openable"] = false
			st["profile_error"] = oerr.Error()
			if p.ServerURL != "" {
				st["server_url_recovered"] = true
			}
		} else {
			st["profile_openable"] = true
		}
		// 可恢复 = 档案可开 且 封存 refresh 在位（空=主动登出残留或已被吊销）。
		recoverable := openable && len(p.RefreshSealed) > 0
		st["session_recoverable"] = recoverable
		st["logged_in"] = online || recoverable
		st["relogin_required"] = !online && !recoverable

		// ⭐ v21.218（212 实机深度核查）：**直接下发前端可写入的 user 展示对象**。
		//
		// 此前前端恢复展示态必须走 `/auth/login` → LocalLogin() 桩绑定，而这条路有三重
		// 静默失败（桥未就绪即跳过对账 / catch{} 吞错 / 已对账标志永不复位），导致 Go 侧
		// 明明 logged_in=true 而 UI 恒显未登录、整个进程永不自愈。
		// 改为：Go 把权威展示态随 AuthStatus 一起下发，前端**零网络、零桥二次调用**即可
		// 写入本地 user，从根上消除「恢复展示态」这条链路上的失败点。
		//
		// role 恒为 user：桌面端本地库只有 provision 出来的占位账号（users 表仅
		// username=local 一行），真实权限判定在服务端，此处只驱动前端菜单展示。
		if st["logged_in"] == true {
			st["session_user"] = map[string]any{
				"id":       1,
				"username": p.Username,
				"role":     "user",
				"status":   "active",
			}
		}
	}
	return st, nil
}
