package main

// sync_bindings.go —— 桌面同步与设备会话绑定（P0-D → 批次 4 刀 2 · P3 LocalAuth）。
// 安全姿态（§87）：access token 只存内存；refresh/device_secret 经 DPAPI 封存落
// client_profile（localauth 包）；冷启动 restoreDeviceSession 恢复设备会话（不起 worker——
// access 必须换发，换票+挂工在刀 3 接入重验循环）。未登录（worker 未挂载）时所有本地变异
// 零入队，离线单机行为完全不变。红线 29：全程无监听端口。

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"stickynote-desktop/localauth"
	"stickynote-desktop/synclocal"
	"stickynote/app"
	"stickynote/database"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// syncWorker 在位 worker（v21.203：由裸指针改 atomic.Pointer）。
//
// 定罪（审计 + 项目纪律）：此前是包级 `var syncWorker *synclocal.Worker`，
// 有 3 处写（mountWorker / PortableImport 的 `= nil` / BootstrapNow 换库重挂）
// 与 40 处读，而**全程无同步**。写者是 UI goroutine（点登录 / 点导入），
// 读者是调度轮 goroutine（scheduledRound 每分钟跑）⇒ 标准 data race。
// 后果不是理论上的：`interface` 两字（type,data）在 32/64 位上是两个独立字，
// 撕裂时会把**别的对象的类型指针配到本对象的 data** ⇒ 运行期直接 crash，
// 且崩溃点与真正的原因相隔很远，几乎无法复现。
//
// 改法：atomic.Pointer 存/取，**保留 syncWorker 这个名字**（40 处调用点
// 不必改语义，只需把 `syncWorker` 换成两个访问器 workerPtr() / setWorker()）。
var syncWorkerPtr atomic.Pointer[synclocal.Worker]

// genEpoch 换代代数计数器（v21.165）：每次 bootstrap 换代成功 +1。
//
// 用途：前端 `installSyncRefreshPolling` 靠轮询 `SyncScheduleStatus` 感知
// 「该刷新数据了」，但它此前只看 `rounds`（后台同步轮次）——而**换代不产生轮次**
// ⇒ 首装登录时前端渲染的空列表永远不会被刷新（204 轮走查定罪的另一半根因：
// 库里已有服务端同步来的笔记，UI 却恒显「共 0 条笔记」直到重启）。
// 把它透出到同一响应里，前端零新增绑定即可感知换代完成。
var genEpoch atomic.Int64

// ⭐ v21.212：gen_epoch **跨进程持久化**（211 实机：「换代成功但 UI 仍空白」的根治）。
//
// 定罪（211 实机）：genEpoch 是**纯内存** atomic，进程重启即归零。
// 而 211 的登录路径把快照放在后台 goroutine 里跑 —— 用户等不到换代完成
// 就关窗/切走，重启后：
//
//	·库里**已有**换代结果（实测 g-000002 = 43 笔记 / 8 文件夹 / 258 changes）；
//	· genEpoch 又从 0 开始，**且前端渲染的"上次已知值"也是 0**
//	  ⇒ `gen_epoch > 上次值` 恒不成立 ⇒ 前端**永远不刷新**。
//
// 这就是「登录后空白 + 显示未登录」的真正机制：数据在，UI 不看。
//
// 修法：把代数落进**当代库**的 sync_state（换代时与新代一起持久化），
// 启动时读回 ⇒ 跨进程单调递增，前端那次"大于上次"的比较必然成立。
// 选sync_state 而非独立文件：它随代库原子切换（Activate 事务内），
// 不会出现"指针已换但代数没落"的窗口。
const genEpochStateKey = "gen_epoch"

// leftoverOldGen 换代后保留的旧代句柄（v21.217c：本进程内不关，防前端
// 绑定调用撞已关闭句柄）。gracefulShutdown / 测试 cleanup 统一关闭。
var leftoverOldGen atomic.Pointer[sql.DB]

// persistGenEpoch 把当前代数落进**新代**库（换代成功后调用）。
//
// ⚠ `sync_state` 属synclocal 层（由 synclocal.EnsureTables 建），而换代链路上
// 它**未必已就位**（首登首代可能还没跑过 EnsureTables）。故这里显式兜底建表——
// 否则持久化会静默失效（Exec 报no such table 被吞掉），D 项根治形同虚设。
func persistGenEpoch(db *sql.DB) {
	if db == nil {
		return
	}
	_, _ = db.Exec(`CREATE TABLE IF NOT EXISTS sync_state (
		key TEXT PRIMARY KEY, value TEXT NOT NULL)`)
	_, _ = db.Exec(`INSERT INTO sync_state(key,value) VALUES(?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, genEpochStateKey,
		strconv.FormatInt(genEpoch.Load(), 10))
}

// loadGenEpoch 从当代库读回代数（启动时调用）。
func loadGenEpoch(db *sql.DB) {
	if db == nil {
		return
	}
	var v string
	// 表不存在= 首次运行，保持 0（这是正常态，不是错误）。
	if err := db.QueryRow(`SELECT value FROM sync_state WHERE key=?`, genEpochStateKey).Scan(&v); err != nil {
		return
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
		genEpoch.Store(n)
	}
}

// workerPtr 读当前 worker（并发安全）。
func workerPtr() *synclocal.Worker { return syncWorkerPtr.Load() }

// setWorker 写当前 worker。**只有需要"确实置空"时才允许传 nil** ——
// 业务上的"降级"应调 clearWorkerToken（保留 worker，见 auth_lifecycle.go），
// 因为置 nil 会关闭 allowScheduledRound 的调度门。
func setWorker(w *synclocal.Worker) { syncWorkerPtr.Store(w) }

// ⭐ v21.212：换代窗口的等待预算（211 的分档已被实机证伪，收敛为单档 3s）。
//
// 211 曾按"摘 worker 指针能让在途轮自然收敛"分档（日常 30s / 首登 60s），
// 但 211 实机日志 `摘指针后在途轮仍未在 1m0s 内收尾` **证伪了该假设**
// （`w := workerPtr()` 早已取进局部变量，摘全局指针无效）。
// 真正让在途轮秒级返回的是**让路信号**（Scheduler.YieldInFlight），
// 它把"等外部网络往返跑完"降为"等一个分页循环边界"。
// 有了它3s 足够（毫秒级收敛 + 3s 纵深余量）。
const (
	// swapWaitBudget 换代等待在途轮退出的上限。
	//
	// ⭐ v21.218（212 实机深度核查定罪）：**超时即中止换代（fail-safe）**，
	// 首登待补数据态除外（见 bootstrapNowCtx 的 firstLoginPending 分支）。
	// v21.213/214 曾改成「超时也继续换代」（fail-open），已定罪回退：
	// 在途轮握着局部变量里的旧 worker，会直读即将被 Close 的旧库 ⇒
	// `sql: database is closed`，且该错误随日志关闭丢失、无法事后取证。
	// 中止只是**推迟**：下一轮 maybeAutoBootstrap 条件仍成立，会自动重试。
	swapWaitBudget = 3 * time.Second
	// firstLoginSwapBudget 首登档：首登换代的耗时由**快照下载**决定，
	// 与「等在途轮」无关，故不再需要更长预算（保留常量名以免调用点漂移）。
	firstLoginSwapBudget = swapWaitBudget
)

// detachWorkerForSwap 换代前置：把 worker 指针摘下，让在途同步轮自然撞空收敛。
//
// ⭐ v21.212 修正注释：摘指针**不能**让在途轮早退（211 已证伪）。
// 它在本处的真实作用是**挡住新轮**：`scheduledRound` 开头 `w := workerPtr()`
// 拿不到 worker 即 ErrScheduleNoWorker 返回；而**已在途**的那一轮由
// YieldInFlight 让路信号处理（见 bootstrapNowCtx 的三步序）。
//
// 摘指针是安全的：换代成功后必然重挂新 worker（见 bootstrapNowCtx 尾部），
// 失败路径则由 defer resumeScheduler 恢复调度门，且 worker 会在下次
// ensureAccess / mountWorker 时重建（冷启动恢复态本就允许空 worker 在位）。
//
// 返回 true = 确实摘下了一个在位 worker。
func detachWorkerForSwap() bool {
	if workerPtr() == nil {
		return false
	}
	setWorker(nil)
	return true
}

// firstLoginPending 判定是否处于「首登待补数据」态：本地既无笔记也无文件夹。
//
// 依据 210 实机读用户实例库：notes 0 行 + note_folders 0 行 + profile 有档，
// 即凭据已签发但数据一条没落地。此态下换代是**必需**动作而非可选优化，
// 因此不能因为等待预算耗尽就放弃（那正是「反复登录仍空白」的机制）。
func (l *LocalService) firstLoginPending() bool {
	var notes, folders int
	// 库句柄在换代窗口内可能正被切换，读失败一律按"非首登"保守处理，
	// 退化成日常档预算，不会因此放松「不强关旧库」的红线。
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM notes WHERE deleted_at IS NULL`).Scan(&notes); err != nil {
		return false
	}
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM note_folders`).Scan(&folders); err != nil {
		return false
	}
	return notes == 0 && folders == 0
}

// bootstrapMu BootstrapNow 单飞（v21.153 R-1 取证坐实）：三条入口可并发进入完整换代
// ——登录 goroutine（maybeAutoBootstrap）/ 调度轮（ErrResyncNeeded→auto-bootstrap，
// scheduler_wiring.go:142）/ 用户显式动作。并发 Run = 双代激活抢写 pointer + 互相
// Close 对方句柄 + carry 源库被对方关闭。TryLock 后到者立即得「重建中」语义返回
// （胜者完成后败者的触发理由通常已消失：数据已同步）。
var bootstrapMu sync.Mutex

// revalAtOf 读最近重验时刻（无档案/列空 → 零值=到期）。
func revalAtOf() time.Time {
	p, err := localauth.Load(database.DB)
	if err != nil {
		return time.Time{}
	}
	return p.LastRevalAt
}

// rotateAfterLogin 登录成功后立即轮转一次 refresh，把"未消耗的末代票"留作封存件（v21.90 一次一换）。
//
// ⭐ v21.203 三态语义（P0）：服务端 refresh 是**一次一换 + 族重放吊销**。轮转失败时
// 「能不能重试」完全取决于请求有没有真的到服务端：
//
//	① 请求未发出（DNS/拨号/TLS 失败）⇒ 服务端没看到这张票 ⇒ **可安全重试**。
//	   2026-10-10 实机正是这一类（TLS handshake timeout / Fake-IP 隧道不通）。
//	② 请求已发出但响应丢失（awaiting headers / while reading body 超时）⇒ 服务端
//	   **很可能已经消费了 R0 并签发了 R1** ⇒ 再花同一张 R0 = 族重放 ⇒ **整族被吊销**，
//	   用户直接掉线必须重登。此态**禁止重试**，只能按现票封存。
//	③ 服务端权威拒绝（401/403）⇒ 票已失效，重试无意义 ⇒ 直接用现票（或引导重登）。
//
// 旧实现把三种情况一律当"失败 → 封存现票"，②③ 是对的，① 是**不必要的失败**
// （网络恢复后仍要等用户重登），而更严重的是日志里只写"rotate failed"，
// 用户与排障者都无法判断这张票到底还在不在 family 里 —— 这正是 202 版
// 「post-login rotate failed 后重启却 device session restored」的困惑来源。
//
// 返回 (access, refresh, 状态枚举)，状态供调用方决定是否提示重试。
type rotateState int

const (
	rotateDone          rotateState = iota // 轮转成功
	rotateNotSent                          // ① 请求未发出 → 可重试
	rotateMaybeConsumed                    // ② 响应丢失，服务端可能已消费 → 禁重试
	rotateRejected                         // ③ 服务端权威拒绝
)

func (s rotateState) String() string {
	switch s {
	case rotateDone:
		return "done"
	case rotateNotSent:
		return "not_sent"
	case rotateMaybeConsumed:
		return "maybe_consumed"
	default:
		return "rejected"
	}
}

// retryable ① 才是可重试的。
func (s rotateState) retryable() bool { return s == rotateNotSent }

func rotateAfterLogin(baseURL, access, refresh string) (string, string) {
	a, r, _ := rotateAfterLoginState(baseURL, access, refresh)
	return a, r
}

// rotateAfterLoginState 是带状态判定的实现（三态）。返回的 access/refresh 恒可直接使用。
//
// v21.169（用户实机：反复开关桌面后掉登录、笔记消失）：本函数会**消费一张 refresh 票**
// （L128 synclocal.Refresh），而服务端 refresh 是「一次一换 + 族重放吊销」——
// 同一张封存票被花第二次即吊销整族，桌面落地成 AUTH_REVOKED + 未登录 + 笔记不可见。
//
// ⚠ 锁契约（v21.212：语义锁不可重入，改动前务必读）：**调用方必须已持换票锁**。
// 三个登录入口（SignIn / RemoteLoginTOTP）与 ensureAccess 都已持这把锁，
// 本函数**故意不再自己加锁**（否则 Go 的非可重入 Mutex 会自死锁，wails build 与 CI 全红）。
// 防「后续新增调用点漏持锁」改用文档契约 + 下方 rotateAfterLogin 包装器在测试中钉住；
// 真正的兜底是 v21.169 给 ensureAccess 的 AUTH_REVOKED 降级（不再丢封存票、直接引导重登）。
func rotateAfterLoginState(baseURL, access, refresh string) (string, string, rotateState) {
	if refresh == "" {
		return access, refresh, rotateNotSent // 无票可轮转（不该发生，防御性）
	}
	access2, refresh2, rerr := synclocal.Refresh(baseURL, refresh)
	if rerr == nil && refresh2 != "" {
		if access2 != "" {
			access = access2
		}
		return access, refresh2, rotateDone
	}
	st := classifyRotateError(rerr)
	if st == rotateNotSent {
		log.Printf("[auth] post-login rotate: request never reached server (retryable), sealing login refresh: %v", rerr)
	} else if st == rotateMaybeConsumed {
		// 这条日志是 202 版排障最大的盲点：必须写清"这张票可能已被消费，
		// 不要再重试"，否则下一次排障还会把网络抖动误判成"服务端问题"。
		log.Printf("[auth] post-login rotate: response lost, server MAY have consumed the token "+
			"(DO NOT retry with the same token; a retry would trip family-replay revocation): %v", rerr)
	} else {
		log.Printf("[auth] post-login rotate: rejected by server (token invalid), sealing login refresh: %v", rerr)
	}
	// 三态一律回退现票：access 在内存可用；refresh 封存件保持登录时那张。
	return access, refresh, st
}

// classifyRotateError 把轮转错误归入三态。
//
// ⚠ v21.203 实现要点：**不能只依赖 ErrNetworkUnreachable 哨兵**。那条路径只有
// `Client.do` 内部走过 `netErrHint` 时才成立；而 `Rotate` 链路上还有裸的
// `fmt.Errorf("sync transport: %w", err)` 包装与非网络来源的错误文本。
// 首版实现因此把「TLS handshake timeout」「dial tcp: connection refused」全判成
// maybe_consumed（=禁止重试的保守侧）—— 功能上不致命（保守侧永不出错），
// 但让 ① 类（明明可安全重试）也背上"必须重登"的语义，判定精度不达标。
//
// 现在分三步判，**顺序即优先级**：
//
//	① 服务端权威拒绝（401/403）→ rejected；
//	② 响应阶段标记（awaiting headers / while reading body / EOF / connection reset）
//	   ⇒ 请求已到服务端，可能已消费 → maybe_consumed；
//	③ 连接阶段标记（TLS handshake / no such host / connection refused / dial tcp /
//	   代理 CONNECT 失败）⇒ 请求根本没写出 → not_sent（可安全重试）；
//	④ 兜底：一律 maybe_consumed（保守侧 —— 宁可提示重登，也不做一次注定
//	   触发族重放的重试）。
func classifyRotateError(err error) rotateState {
	if err == nil {
		return rotateNotSent
	}
	if errors.Is(err, synclocal.ErrAuthRevoked) || errors.Is(err, synclocal.ErrBadCredentials) {
		return rotateRejected
	}
	lower := strings.ToLower(err.Error())
	// ① 响应阶段：请求已发出，服务端可能已消费。
	if strings.Contains(lower, "awaiting headers") || strings.Contains(lower, "while reading body") ||
		strings.Contains(lower, "eof") || strings.Contains(lower, "connection reset") ||
		strings.Contains(lower, "connection aborted") {
		return rotateMaybeConsumed
	}
	// ② 连接阶段：请求未发出。
	if errors.Is(err, synclocal.ErrNetworkUnreachable) || errors.Is(err, synclocal.ErrCertVerify) ||
		strings.Contains(lower, "tls handshake") || strings.Contains(lower, "no such host") ||
		strings.Contains(lower, "connection refused") || strings.Contains(lower, "dial tcp") ||
		strings.Contains(lower, "proxyconnect") || strings.Contains(lower, "no route to host") ||
		strings.Contains(lower, "network is unreachable") {
		return rotateNotSent
	}
	return rotateMaybeConsumed
}

// finishRemoteLogin 登录成功后的公共链（v21.151 抽自 RemoteLogin 原实现，两条登录路径共用）：
// 挂工（正规入口 mountWorker，带 wakeScheduler）→ state 探测 → 有界等待首轮 → 自动 bootstrap 探测。
//
// ⭐ v21.203 语义收口（P0，2026-10-10 用户实机定罪）：**登录成败由 SignIn 判定，不由
// State 探测判定**。
//
// 定罪链：用户在另一台电脑（本机代理 关闭）点登录 → SignIn 成功（档案写盘、封存 refresh
// 落库、access 在内存）→ mountWorker 挂上带票 worker → State() 因网络/代理超时失败
// → v21.202 的回滚逻辑 `return nil, err` ⇒ **UI 报"登录失败"**，而实际登录已成功。
// 用户重启后又看到 `device session restored`，说明档案确实在 —— 这就是
// 「登录成功却被报失败」的机制，也是 202 版仍未解决的那个症状。
//
// 正确口径（三态，缺一不可）：
//
//	① State 成功            → 正常登录，透出 epoch/seq；
//	② State **网络类**失败  → **仍是登录成功**。凭据已由服务端签发并落盘，网络问题
//	  是"同步链路"问题，不是"认证"问题。返回成功 + network_warning，让 UI 提示
//	  "已登录，但暂时连不上服务器，数据会在网络恢复后同步"。此时**保留 worker**
//	  （它带票，联网后立刻能同步）；卸工反而会关掉调度门（allowScheduledRound 要求
//	  syncWorker != nil），把「网络抖动」升级成「必须重登」。
//	③ State **401/403**（ErrAuthRevoked）→ 服务端权威否认凭据 → 才算登录失败并降级。
func (l *LocalService) finishRemoteLogin(username string, sess *localauth.Session) (map[string]any, error) {
	device := sess.DeviceID
	access := sess.AccessToken

	// 挂工走**正规入口 mountWorker**：它带票挂工后会 `wakeScheduler()`，于是"登录成功"立刻
	// 接一轮同步。此前这里直接 `synclocal.NewWorker(...)`，绕过了那一步 → 登录只做了一次
	// state 探测，数据要等调度器下一个空闲周期（Idle=5min）才来，用户看到的是
	// "登录成功但同步不完整"（v21.140 修）。
	before := schedulerRounds()
	l.sessionKicked = false
	mountWorker(sess, access, l.uploadDir)
	l.deviceID = device
	// PIN 熔断只在**用户确实完成认证**时复位。v21.202 曾把它挂在 State() 成功路径上，
	// 但 State 是网络探测 —— 网络失败不该让用户的 PIN 失败计数继续累加（那是另一类锁定）。
	// 这里挂在「凭据已签发」这一事实点上，即 SignIn 返回成功之后，与网络无关。
	localauth.ResetUnlockFailures()

	// ⭐ v21.177（216 实机：刚登录「账号与设备」即显示「距上次联网重验已超期」）：
	// 登录 = 用户亲历的联网重验（与 RevalidateNow 同语义），必须写入重验时刻。
	// 此前登录不写 last_revalidate_at ⇒ 零值=恒到期 ⇒ 刚登录也提示"超期"，误导用户重登。
	if terr := localauth.TouchRevalidate(database.DB, time.Now()); terr != nil {
		log.Printf("[auth] touch revalidate after login: %v", terr)
	}

	// 登录结果基线：无论后续探测如何，凭据已签发并落盘 ⇒ 登录成功。
	out := map[string]any{
		"device_id": device, "username": username, "server_url": sess.ServerURL,
		"logged_in": true, "state_probed": false,
	}
	st, err := workerPtr().State()
	switch {
	case err == nil:
		out["state_probed"] = true
		out["server_epoch"] = st.ServerEpoch
		out["current_change_seq"] = st.CurrentChangeSeq
		clearNetworkFailure() // 探测通 ⇒ 之前的网络横幅已过期
	case errors.Is(err, synclocal.ErrAuthRevoked):
		// 唯一的真失败：服务端权威否认本次凭据。此时才降级（卸工、不清封存件 ——
		// 与 demoteToRelogin 同一口径：封存票是服务端权威，本地不清）。
		recordNetworkFailure(err)
		l.demoteToRelogin("登录后首次 state 探测被服务端拒绝: " + err.Error())
		log.Printf("[auth] login rejected by server (worker unmounted, sealed kept): %v", err)
		return nil, err
	default:
		// 网络类 / 其他传输层失败：**登录仍然成功**（凭据已签发）。保留带票 worker，
		// 记网络失败让 UI 横幅可见，让用户知道"登录好了、只是网络不通"。
		recordNetworkFailure(err)
		out["network_warning"] = err.Error()
		log.Printf("[auth] login succeeded but state probe failed (network); worker kept: %v", err)
	}
	// 登录即等首轮同步（v21.140，用户要求）：有界等待，超时不算失败——后台继续跑，
	// 只把"仍在同步中"如实透出，避免把登录请求变成无限阻塞。
	firstDone, firstNote := waitFirstRound(before, FirstSyncWait)
	out["first_sync_done"] = firstDone
	out["first_sync_note"] = firstNote
	// E4-5（2026-09-23 真机实锤·条件修正）：首登增量 pull 拉不到 changes 窗口外的历史实体
	//（服务端旧文件夹的 CREATE 事件已被保留窗口清理 → 本地 folders=0 永不补齐）。
	// 触发条件 = **folders 为空** 且 本轮会话未自动 bootstrap 过（sync_state 标记防重复）——
	// 不能要求 notes 也为空：notes 往往先拉到，原条件永不满足（第一版缺陷）。
	// Bootstrap 快照覆盖 notes/folders，未推送改动经 carryOverOutbox 保留重排，安全。
	//
	// ⚠⚠ v21.212 **回滚 211 的同步等待**（211 实机证伪）：
	// 211 把裸 `go` 改成"同步等待自动快照跑完"，想消除"登录成功但数据还在路上"的竞态。
	// 实测**适得其反**：快照要下载完整库（211 实机换代耗时 66s），
	// 而这段等待被**整段搬到登录按钮上** ⇒ 用户看到「转圈 60+ 秒才进主页面」
	// （日志 `摘指针后在途轮仍未在 1m0s 内收尾`）。更糟的是前端
	// `q()` 的 `setTimeout(X,500)` 跳转在 await 之后，登录迟迟不返回 ⇒
	// **界面停在登录前渲染的空状态**，用户据此认定"登录后空白 + 显示未登录"
	//（211 实机：换代其实成功，g-000002 有 43 笔记 / 8 文件夹 / 258 changes）。
	//
	// 现在的正确拆解是**三件事解耦**，而不是"登录必须等数据满"：
	//  ① 登录返回**立即**（凭据已签发即成功，不等任何网络往返）；
	//  ② 快照**异步发起**（回 `go`），但**确保真的发起了**——若 bootstrapMu
	//     已被占（另一条换代在途），说明数据已在路上，不是缺陷；
	//  ③ UI 必定刷新换代结果 —— 由 D 项「gen_epoch 跨进程持久化」保证。
	if l.firstLoginPending() {
		// 仅确认"是否已在路上"，不等完成。
		if started := l.autoBootstrapInFlight(); started {
			out["auto_bootstrap_started"] = true
		} else {
			go l.maybeAutoBootstrap()
			out["auto_bootstrap_started"] = true
		}
	} else {
		go l.maybeAutoBootstrap()
	}
	return out, nil
}

// SyncStatus 数据中心同步区块（§82 子集）。
func (l *LocalService) SyncStatus() (map[string]any, error) {
	if err := synclocal.EnsureTables(database.DB); err != nil {
		return nil, err
	}
	st, err := synclocal.Status(database.DB)
	if err != nil {
		return nil, err
	}
	// ⭐ v21.218（212 实机深度核查定罪）：此处原注释写「与 AuthStatus 同口径」，
	// 实现却只判内存票（workerHasToken）—— **注释与实现矛盾，是漏改残留**。
	// 后者**重启后必为 false**（access token 只存内存，重启归零），于是同一进程内
	// 两个绑定对「是否已登录」给出相反答案：账号卡片读 AuthStatus 显示已连接，
	// 数据中心读 SyncStatus 显示未登录 ⇒ 212 实机「偶尔显示已登录、笔记仍未同步」。
	//
	// 修正为与 AuthStatus 同口径：online || recoverable。
	online := workerHasToken(workerPtr())
	recoverable := false
	if p, lerr := localauth.Load(database.DB); lerr == nil {
		if _, _, oerr := localauth.OpenSession(database.DB); oerr == nil {
			recoverable = len(p.RefreshSealed) > 0
		}
	}
	st["online"] = online
	st["session_recoverable"] = recoverable
	st["logged_in"] = online || recoverable
	st["relogin_required"] = !online && !recoverable
	return st, nil
}

// localSyncShouldTrack 区分“纯离线单机”与“已绑定远端但 worker 暂时摘下”。
// 换代期间 worker 可能为 nil，只要档案仍有可恢复凭据，本地编辑仍必须记账。
func localSyncShouldTrack() bool {
	if workerPtr() != nil {
		return true
	}
	p, err := localauth.Load(database.GetDB())
	return err == nil && len(p.RefreshSealed) > 0
}

// newLocalSyncHooks 在 App Facade 的本地事务内写入 Outbox。
// 任一 hook 失败都会回滚对应业务写，不再沿用提交后仅记日志的过渡语义。
func newLocalSyncHooks() *app.LocalSyncHooks {
	return &app.LocalSyncHooks{
		Note: func(tx *sql.Tx, noteID int64, operation string) error {
			if !localSyncShouldTrack() {
				return nil
			}
			return synclocal.EnqueueNoteOpTx(tx, noteID, operation)
		},
		Folder: func(tx *sql.Tx, folderID int64, operation string) error {
			if !localSyncShouldTrack() {
				return nil
			}
			return synclocal.EnqueueFolderOpTx(tx, folderID, operation)
		},
		FolderDelete: func(tx *sql.Tx, syncID, name string, version int64) error {
			if !localSyncShouldTrack() {
				return nil
			}
			return synclocal.EnqueueFolderDeleteOpTx(tx, synclocal.FolderRef{SyncID: syncID, Name: name, Version: version})
		},
		FolderOrder: func(tx *sql.Tx) error {
			if !localSyncShouldTrack() {
				return nil
			}
			return synclocal.EnqueueFolderOrderOpTx(tx)
		},
		FolderOrderScoped: func(tx *sql.Tx, parentID *int64) error {
			if !localSyncShouldTrack() {
				return nil
			}
			return synclocal.EnqueueFolderOrderOpScopedTx(tx, parentID)
		},
		TagCatalog: func(tx *sql.Tx, userID int64) error {
			if !localSyncShouldTrack() {
				return nil
			}
			return synclocal.EnqueueTagCatalogOpTx(tx, userID)
		},
	}
}

// AttachmentStatus 数据中心可见性（P1 批次3）：待下载/待修复计数 + 上传账本待传数。
func (l *LocalService) AttachmentStatus() (map[string]any, error) {
	return dbReadGuard(func() (map[string]any, error) {
		pending, errored, err := synclocal.PendingAttachmentStats(database.DB)
		if err != nil {
			return nil, err
		}
		var toUpload int
		if qerr := database.DB.QueryRow(`SELECT COUNT(*) FROM sync_attachment_journal WHERE status='LOCAL'`).Scan(&toUpload); qerr != nil {
			toUpload = 0
		}
		return map[string]any{"pending_download": pending, "errored": errored, "pending_upload": toUpload}, nil
	})
}

// RepairAttachments 篡改/缺件修复入口（T-09 人工触发面）：重校验 OK 行、坏件重排
// 下载队列并即刻跑一轮同步。返回重排队数。
func (l *LocalService) RepairAttachments() (int, error) {
	requeued, err := synclocal.ReverifyAttachments(database.DB, l.uploadDir)
	if err != nil {
		return requeued, err
	}
	if workerPtr() != nil {
		if _, rerr := workerPtr().RunOnce(context.Background()); rerr != nil {
			return requeued, rerr
		}
	}
	return requeued, nil
}
