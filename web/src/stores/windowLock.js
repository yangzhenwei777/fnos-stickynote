// windowLock.js — v2.8.1 窗口锁定状态仓库（Web + PC 桌面端通用，独立锁定密码存本地，防 F5 绕过）
import { defineStore } from 'pinia'
import { ref } from 'vue'

export const WINDOW_LOCK_HASH_KEY = 'sn_window_lock_hash'
export const WINDOW_LOCK_ACTIVE_KEY = 'sn_window_lock_active'
export const WINDOW_LOCK_MIN_LEN = 4
const MAX_FAILED_BEFORE_COOLDOWN = 5
const COOLDOWN_MS = 15000

// 轻量纯 JS SHA-256（兼容非 HTTPS 局域网环境如 http://192.168.x.x:13389，crypto.subtle 不可用时兜底）
const SHA256_K = new Uint32Array([
  0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
  0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
  0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
  0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
  0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
  0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
  0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
  0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2
])

function sha256Bytes(bytes) {
  const l = bytes.length
  const bitLen = l * 8
  const paddedLen = Math.ceil((l + 9) / 64) * 64
  const buf = new Uint8Array(paddedLen)
  buf.set(bytes)
  buf[l] = 0x80
  const view = new DataView(buf.buffer)
  view.setUint32(paddedLen - 8, Math.floor(bitLen / 0x100000000), false)
  view.setUint32(paddedLen - 4, bitLen >>> 0, false)

  let h0 = 0x6a09e667
  let h1 = 0xbb67ae85
  let h2 = 0x3c6ef372
  let h3 = 0xa54ff53a
  let h4 = 0x510e527f
  let h5 = 0x9b05688c
  let h6 = 0x1f83d9ab
  let h7 = 0x5be0cd19
  const w = new Uint32Array(64)

  for (let offset = 0; offset < paddedLen; offset += 64) {
    for (let i = 0; i < 16; i++) w[i] = view.getUint32(offset + i * 4, false)
    for (let i = 16; i < 64; i++) {
      const s0 = ((w[i - 15] >>> 7) | (w[i - 15] << 25)) ^ ((w[i - 15] >>> 18) | (w[i - 15] << 14)) ^ (w[i - 15] >>> 3)
      const s1 = ((w[i - 2] >>> 17) | (w[i - 2] << 15)) ^ ((w[i - 2] >>> 19) | (w[i - 2] << 13)) ^ (w[i - 2] >>> 10)
      w[i] = (w[i - 16] + s0 + w[i - 7] + s1) >>> 0
    }
    let a = h0, b = h1, c = h2, d = h3, e = h4, f = h5, g = h6, h = h7
    for (let i = 0; i < 64; i++) {
      const S1 = ((e >>> 6) | (e << 26)) ^ ((e >>> 11) | (e << 21)) ^ ((e >>> 25) | (e << 7))
      const ch = (e & f) ^ (~e & g)
      const t1 = (h + S1 + ch + SHA256_K[i] + w[i]) >>> 0
      const S0 = ((a >>> 2) | (a << 30)) ^ ((a >>> 13) | (a << 19)) ^ ((a >>> 22) | (a << 10))
      const maj = (a & b) ^ (a & c) ^ (b & c)
      const t2 = (S0 + maj) >>> 0
      h = g; g = f; f = e; e = (d + t1) >>> 0
      d = c; c = b; b = a; a = (t1 + t2) >>> 0
    }
    h0 = (h0 + a) >>> 0; h1 = (h1 + b) >>> 0; h2 = (h2 + c) >>> 0; h3 = (h3 + d) >>> 0
    h4 = (h4 + e) >>> 0; h5 = (h5 + f) >>> 0; h6 = (h6 + g) >>> 0; h7 = (h7 + h) >>> 0
  }

  const out = new Uint8Array(32)
  const outView = new DataView(out.buffer)
  ;[h0, h1, h2, h3, h4, h5, h6, h7].forEach((val, idx) => outView.setUint32(idx * 4, val, false))
  return out
}

function bytesToHex(bytes) {
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
}

function generateSaltHex() {
  const arr = new Uint8Array(16)
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(arr)
  } else {
    for (let i = 0; i < arr.length; i++) arr[i] = Math.floor(Math.random() * 256)
  }
  return bytesToHex(arr)
}

export async function deriveLockHash(password, saltHex, alg = 'auto') {
  const enc = new TextEncoder()
  const useSubtle = alg === 'pbkdf2' || (alg === 'auto' && typeof crypto !== 'undefined' && Boolean(crypto.subtle))
  if (useSubtle && typeof crypto !== 'undefined' && crypto.subtle) {
    const baseKey = await crypto.subtle.importKey('raw', enc.encode(password), 'PBKDF2', false, ['deriveBits'])
    const bits = await crypto.subtle.deriveBits(
      { name: 'PBKDF2', salt: enc.encode(saltHex), iterations: 60000, hash: 'SHA-256' },
      baseKey,
      256
    )
    return { alg: 'pbkdf2', hash: bytesToHex(new Uint8Array(bits)) }
  }
  // 局域网非 HTTPS 兜底：加盐多轮 SHA-256
  let data = enc.encode(`${saltHex}:${password}`)
  for (let i = 0; i < 1000; i++) {
    data = sha256Bytes(data)
  }
  return { alg: 'sha256-iter', hash: bytesToHex(data) }
}

function readStoredHash() {
  try {
    const raw = localStorage.getItem(WINDOW_LOCK_HASH_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw)
    if (parsed && typeof parsed.salt === 'string' && typeof parsed.hash === 'string') {
      return parsed
    }
  } catch { /* ignore */ }
  return null
}

function readLockedActive() {
  try {
    return localStorage.getItem(WINDOW_LOCK_ACTIVE_KEY) === '1'
  } catch {
    return false
  }
}

export const useWindowLockStore = defineStore('windowLock', () => {
  const initialRecord = readStoredHash()
  const hasPassword = ref(Boolean(initialRecord))
  const isLocked = ref(Boolean(initialRecord) && readLockedActive())
  const setupDialogVisible = ref(false)
  const failedAttempts = ref(0)
  const cooldownUntil = ref(0)

  function syncFromStorage() {
    const rec = readStoredHash()
    hasPassword.value = Boolean(rec)
    isLocked.value = Boolean(rec) && readLockedActive()
  }

  function lockNow() {
    if (!readStoredHash()) {
      setupDialogVisible.value = true
      return false
    }
    hasPassword.value = true
    isLocked.value = true
    try {
      localStorage.setItem(WINDOW_LOCK_ACTIVE_KEY, '1')
    } catch { /* ignore */ }
    return true
  }

  function requestLock() {
    syncFromStorage()
    if (!hasPassword.value) {
      setupDialogVisible.value = true
      return false
    }
    return lockNow()
  }

  async function setPassword(newPassword, lockImmediately = false) {
    const pwd = String(newPassword || '')
    if (pwd.length < WINDOW_LOCK_MIN_LEN) {
      throw new Error(`锁定密码至少需要 ${WINDOW_LOCK_MIN_LEN} 位`)
    }
    const salt = generateSaltHex()
    const { alg, hash } = await deriveLockHash(pwd, salt, 'auto')
    const record = { salt, hash, alg }
    localStorage.setItem(WINDOW_LOCK_HASH_KEY, JSON.stringify(record))
    hasPassword.value = true
    setupDialogVisible.value = false
    failedAttempts.value = 0
    cooldownUntil.value = 0
    if (lockImmediately) {
      lockNow()
    }
    return true
  }

  async function verifyPassword(inputPassword) {
    const rec = readStoredHash()
    if (!rec) return false
    const { hash } = await deriveLockHash(String(inputPassword || ''), rec.salt, rec.alg || 'sha256-iter')
    return hash === rec.hash
  }

  async function unlockWithPassword(inputPassword) {
    const now = Date.now()
    if (cooldownUntil.value > now) {
      const waitSec = Math.ceil((cooldownUntil.value - now) / 1000)
      return { ok: false, error: `密码错误次数过多，请 ${waitSec} 秒后再试` }
    }
    const matched = await verifyPassword(inputPassword)
    if (!matched) {
      failedAttempts.value += 1
      if (failedAttempts.value >= MAX_FAILED_BEFORE_COOLDOWN) {
        cooldownUntil.value = Date.now() + COOLDOWN_MS
        failedAttempts.value = 0
        return { ok: false, error: '密码错误次数过多，请 15 秒后再试' }
      }
      return { ok: false, error: '锁定密码错误，请重试' }
    }
    failedAttempts.value = 0
    cooldownUntil.value = 0
    isLocked.value = false
    try {
      localStorage.removeItem(WINDOW_LOCK_ACTIVE_KEY)
    } catch { /* ignore */ }
    return { ok: true }
  }

  async function changePassword(oldPassword, newPassword) {
    const ok = await verifyPassword(oldPassword)
    if (!ok) throw new Error('原锁定密码不正确')
    await setPassword(newPassword, false)
    return true
  }

  async function removePassword(oldPassword) {
    const ok = await verifyPassword(oldPassword)
    if (!ok) throw new Error('当前锁定密码不正确')
    clearAll()
    return true
  }

  function clearLockState() {
    isLocked.value = false
    failedAttempts.value = 0
    cooldownUntil.value = 0
    try {
      localStorage.removeItem(WINDOW_LOCK_ACTIVE_KEY)
    } catch { /* ignore */ }
  }

  function clearAll() {
    clearLockState()
    hasPassword.value = false
    setupDialogVisible.value = false
    try {
      localStorage.removeItem(WINDOW_LOCK_HASH_KEY)
    } catch { /* ignore */ }
  }

  return {
    hasPassword,
    isLocked,
    setupDialogVisible,
    failedAttempts,
    cooldownUntil,
    syncFromStorage,
    requestLock,
    lockNow,
    setPassword,
    verifyPassword,
    unlockWithPassword,
    changePassword,
    removePassword,
    clearLockState,
    clearAll
  }
})
