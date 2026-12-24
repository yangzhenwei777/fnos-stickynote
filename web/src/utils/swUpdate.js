const UPDATE_CHECK_INTERVAL = 30 * 60 * 1000
let lastCheck = 0
let editorDirty = false

/** 编辑区持有未保存内容时调用，阻止自动重载打断编辑。 */
export function setEditorDirty(value) {
  editorDirty = !!value
}

export function isEditorDirty() {
  return editorDirty
}

/** 仅在无未保存内容且焦点不在编辑/输入控件时允许自动重载。 */
export function canReloadForUpdate() {
  if (editorDirty) return false
  const active = typeof document !== 'undefined' ? document.activeElement : null
  if (!active) return true
  if (active.isContentEditable) return false
  const tag = active.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return false
  return !active.closest?.('.ProseMirror')
}

function reloadIfSafe() {
  if (!canReloadForUpdate()) return false
  window.location.reload()
  return true
}

/**
 * 注册等待型 PWA Service Worker（仅 Web 生产环境）：
 * - 新版进入 waiting 态，不抢跑接管导致正在编辑的页面丢失内容；
 * - 30 分钟节流检查更新；
 * - 动态 chunk 失效时仅在安全状态下重载。
 */
export function registerAppServiceWorker() {
  if (typeof window === 'undefined') return

  window.addEventListener('vite:preloadError', (event) => {
    if (reloadIfSafe()) event.preventDefault()
  })

  if (!('serviceWorker' in navigator) || !import.meta.env.PROD) return

  const register = async () => {
    try {
      const reg = await navigator.serviceWorker.register('./sw.js', {
        scope: './',
        updateViaCache: 'none'
      })
      lastCheck = Date.now()
      reg.addEventListener('updatefound', () => {
        const installing = reg.installing
        if (!installing) return
        installing.addEventListener('statechange', () => {
          if (installing.state === 'installed' && navigator.serviceWorker.controller) {
            // 保持等待态，用户下次自然刷新或重开页面时无缝切换新版本
          }
        })
      })
    } catch { /* SW 注册失败不影响主应用运行 */ }
  }

  if (document.readyState === 'complete') register()
  else window.addEventListener('load', register, { once: true })

  const checkForUpdate = () => {
    const now = Date.now()
    if (now - lastCheck < UPDATE_CHECK_INTERVAL) return
    lastCheck = now
    navigator.serviceWorker.getRegistration?.().then((reg) => reg?.update?.()).catch(() => {})
  }

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') checkForUpdate()
  })
}
