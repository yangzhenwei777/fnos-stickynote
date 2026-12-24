import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import {
  getFolders, createFolder, renameFolder, moveFolder, deleteFolder,
  encryptFolder, decryptFolder, unlockFolder
} from '@/api/folder'
import { message } from '@/utils/message'
import { IS_DESKTOP } from '@/api/local/transport'
import { listFolderUnlockStatus } from '@/api/local/desktopApi'
import { saveGrant, removeGrant, clearGrants, grantedFolderIds } from '@/utils/folderGrants'

/**
 * useFolderStore — v21.86 文件夹全局状态；v2.3.0 增加访问锁。
 * activeFolderId 取值：'all'（全部笔记）| 'default'（我的笔记）| <number>（自定义文件夹 id）。
 * 列表页读 listParam 即可得到后端 folder_id 查询参数（'all' 时为 undefined 不传）。
 */
export const useFolderStore = defineStore('folder', () => {
  const folders = ref([]) // [{id, name, sort_order, note_count, is_default, is_encrypted, created_at}]
  const activeFolderId = ref('all')
  const loaded = ref(false)
  // 本会话已解锁的文件夹 id（Web 由 sessionStorage 令牌支撑；桌面由 Go 进程内存支撑）
  // Web 端同步初始化，保证首屏 loadFolders 前解锁态已就绪；桌面端异步回填（Go 是权威）。
  const unlockedFolderIds = ref(IS_DESKTOP ? [] : grantedFolderIds())
  // 锁定/解锁后通知列表与笔记视图刷新
  const notesRefreshTick = ref(0)
  // 锁定事件：{ folderId, tick }，NotesView 据此关闭正在查看的笔记
  const lockSignal = ref(null)
  // 2.6.7：当前选中笔记的归属文件夹提示（'default' | number | null）。
  // 由 useNotesView 在选中/取消笔记时写入，AppSidebar 据此在对应文件夹行显示蓝点。
  const noteFolderHint = ref(null)
  // 2.7.1：多级文件夹展开态持久化（已锁定且未解锁的父文件夹在渲染期强制禁止展开）
  function loadExpandedIds() {
    try {
      const raw = localStorage.getItem('expanded_folder_ids')
      const arr = raw ? JSON.parse(raw) : []
      return Array.isArray(arr) ? arr.map(Number).filter(n => n > 0) : []
    } catch {
      return []
    }
  }
  const expandedFolderIds = ref(loadExpandedIds())
  function persistExpanded() {
    try {
      localStorage.setItem('expanded_folder_ids', JSON.stringify(expandedFolderIds.value))
    } catch { /* ignore */ }
  }

  const defaultFolder = computed(() => folders.value.find(f => f.is_default) || null)
  const customFolders = computed(() => folders.value.filter(f => !f.is_default))

  const folderMap = computed(() => {
    const m = new Map()
    for (const f of customFolders.value) {
      if (f.id != null) m.set(f.id, f)
    }
    return m
  })

  function folderBreadcrumb(id) {
    if (id === 'default' || id === null || id === undefined) return '我的笔记'
    const parts = []
    let cur = folderMap.value.get(Number(id))
    const seen = new Set()
    while (cur && !seen.has(cur.id)) {
      seen.add(cur.id)
      parts.unshift(cur.name)
      cur = cur.parent_id ? folderMap.value.get(cur.parent_id) : null
    }
    return parts.join(' / ') || ''
  }

  // 2.7.1：组装 1/2/3 级树形文件夹，每级内部按 sort_order/id 升序并附带 depth/breadcrumb/siblingIndex
  const folderTree = computed(() => {
    const childrenByParent = new Map()
    for (const f of customFolders.value) {
      const pKey = f.parent_id && folderMap.value.has(f.parent_id) ? f.parent_id : 0
      if (!childrenByParent.has(pKey)) childrenByParent.set(pKey, [])
      childrenByParent.get(pKey).push(f)
    }
    for (const list of childrenByParent.values()) {
      list.sort((a, b) => (a.sort_order ?? 0) - (b.sort_order ?? 0) || (a.id - b.id))
    }
    const build = (parentKey, depth, prefixParts, seen) => {
      const list = childrenByParent.get(parentKey) || []
      return list.map((f, idx) => {
        if (seen.has(f.id)) return null
        const nextSeen = new Set(seen)
        nextSeen.add(f.id)
        const parts = [...prefixParts, f.name]
        const children = depth < 3 ? build(f.id, depth + 1, parts, nextSeen) : []
        return {
          ...f,
          depth,
          breadcrumb: parts.join(' / '),
          siblingIndex: idx,
          siblingCount: list.length,
          children
        }
      }).filter(Boolean)
    }
    return build(0, 1, [], new Set())
  })

  // 深度优先扁平化树列表（供 FolderPickerDialog / 移动端下拉与管理弹窗按层级缩进渲染）
  const flattenedTreeFolders = computed(() => {
    const out = []
    const walk = (nodes) => {
      for (const n of nodes) {
        out.push(n)
        if (n.children && n.children.length) walk(n.children)
      }
    }
    walk(folderTree.value)
    return out
  })

  function isFolderExpanded(id) {
    const f = folderMap.value.get(Number(id))
    if (!f) return false
    // 未解锁的锁定父文件夹强制不允许展开子文件夹
    if (isFolderLocked(f)) return false
    return expandedFolderIds.value.includes(f.id)
  }

  function expandFolder(id) {
    const numId = Number(id)
    if (!numId || expandedFolderIds.value.includes(numId)) return
    expandedFolderIds.value = [...expandedFolderIds.value, numId]
    persistExpanded()
  }

  function collapseFolder(id) {
    const numId = Number(id)
    if (!expandedFolderIds.value.includes(numId)) return
    expandedFolderIds.value = expandedFolderIds.value.filter(v => v !== numId)
    persistExpanded()
  }

  function toggleFolderExpand(id) {
    const f = folderMap.value.get(Number(id))
    if (!f || isFolderLocked(f)) return false
    if (expandedFolderIds.value.includes(f.id)) {
      collapseFolder(f.id)
      return false
    }
    expandFolder(f.id)
    return true
  }

  // 折叠态蓝点穿透：选中子夹笔记时，若其祖先文件夹处于折叠态，在最外层可见折叠祖先上亮起蓝点
  const effectiveHintFolderId = computed(() => {
    const hint = noteFolderHint.value
    if (hint === null || hint === undefined) return null
    if (hint === 'default') return 'default'
    const chain = []
    let cur = folderMap.value.get(Number(hint))
    const seen = new Set()
    while (cur && !seen.has(cur.id)) {
      seen.add(cur.id)
      chain.unshift(cur)
      cur = cur.parent_id ? folderMap.value.get(cur.parent_id) : null
    }
    if (!chain.length) return null
    for (let i = 0; i < chain.length - 1; i++) {
      const anc = chain[i]
      if (!isFolderExpanded(anc.id)) return anc.id
    }
    return chain[chain.length - 1].id
  })

  // 当前选中文件夹对象（'all' 时为 null）
  const activeFolder = computed(() => {
    if (activeFolderId.value === 'all') return null
    if (activeFolderId.value === 'default') return defaultFolder.value
    return folders.value.find(f => f.id === activeFolderId.value) || null
  })

  // ListNotes 的 folder_id 查询参数：'all' → 不传；'default' → 'default'；数字 → 字符串 id
  const listParam = computed(() => {
    const v = activeFolderId.value
    if (v === 'all') return undefined
    return String(v)
  })

  function isFolderLocked(f) {
    if (!f || !f.is_encrypted) return false
    return !unlockedFolderIds.value.includes(f.id)
  }

  function bumpNotesRefresh() {
    notesRefreshTick.value++
  }

  function markUnlocked(id) {
    if (!unlockedFolderIds.value.includes(id)) {
      unlockedFolderIds.value = [...unlockedFolderIds.value, id]
    }
  }

  function forgetUnlocked(id) {
    unlockedFolderIds.value = unlockedFolderIds.value.filter(v => v !== id)
    removeGrant(id)
  }

  async function restoreUnlocks() {
    if (IS_DESKTOP) {
      try {
        const ids = await listFolderUnlockStatus()
        unlockedFolderIds.value = Array.isArray(ids) ? ids.map(Number).filter(n => n > 0) : []
      } catch {
        unlockedFolderIds.value = []
      }
      return
    }
    unlockedFolderIds.value = grantedFolderIds()
  }

  function clearFolderUnlocks() {
    unlockedFolderIds.value = []
    clearGrants()
  }

  let loadInFlight = null
  let loadSeq = 0

  async function loadFolders(options = {}) {
    const force = options === true || options?.force === true
    if (loadInFlight && !force) return loadInFlight
    const seq = ++loadSeq
    const task = (async () => {
      try {
        const { data } = await getFolders()
        if (seq === loadSeq) {
          folders.value = data.folders || []
          loaded.value = true
        }
      } catch {
        if (seq === loadSeq) message.error('加载文件夹失败')
      }
      // 当前选中的文件夹若已锁定且本会话未解锁，回退到「全部笔记」，避免停在不可见视图
      const active = activeFolder.value
      if (active && isFolderLocked(active)) {
        activeFolderId.value = 'all'
        bumpNotesRefresh()
      }
      return folders.value
    })()
    loadInFlight = task
    try {
      return await task
    } finally {
      if (loadInFlight === task) loadInFlight = null
    }
  }

  async function createNewFolder(name, parentId = null) {
    try {
      const { data } = await createFolder(name, parentId)
      folders.value.push(data)
      if (parentId) expandFolder(parentId)
      return data
    } catch (e) {
      message.error(e.response?.data?.error || '创建文件夹失败')
      return null
    }
  }

  async function renameFolderById(id, name) {
    try {
      await renameFolder(id, name)
      const f = folders.value.find(f => f.id === id)
      if (f) f.name = name.trim()
      return true
    } catch (e) {
      message.error(e.response?.data?.error || '重命名失败')
      return false
    }
  }

  async function moveFolderTo(id, position) {
    try {
      await moveFolder(id, position)
      // 乐观更新失败也无妨：重拉一次保证顺序与后端一致
      await loadFolders()
      return true
    } catch (e) {
      message.error(e.response?.data?.error || '移动失败')
      return false
    }
  }

  /**
   * 删除文件夹。返回：
   * - { ok: true } 删除成功
   * - { ok: false, notEmpty: true } 文件夹内还有笔记（后端 409 FOLDER_NOT_EMPTY）
   * - { ok: false } 其他错误（已提示）
   */
  async function removeFolder(id) {
    try {
      await deleteFolder(id)
      folders.value = folders.value.filter(f => f.id !== id)
      // 删除的是当前选中文件夹 → 回退到全部笔记
      if (activeFolderId.value === id) activeFolderId.value = 'all'
      forgetUnlocked(id)
      return { ok: true }
    } catch (e) {
      if (e.response?.status === 409 && e.response?.data?.code === 'FOLDER_NOT_EMPTY') {
        return { ok: false, notEmpty: true }
      }
      if (e.response?.status === 423 && e.response?.data?.code === 'FOLDER_LOCKED') {
        return { ok: false, locked: true }
      }
      message.error(e.response?.data?.error || '删除文件夹失败')
      return { ok: false }
    }
  }

  // v2.3.0 文件夹访问锁：加密（设置密码并锁定）
  async function encryptFolderById(id, password, confirmPassword) {
    const { data } = await encryptFolder(id, password, confirmPassword)
    forgetUnlocked(id)
    collapseFolder(id)
    const wasActive = activeFolderId.value === id
    await loadFolders()
    if (wasActive) {
      activeFolderId.value = 'all'
    }
    lockSignal.value = { folderId: id, tick: Date.now() }
    bumpNotesRefresh()
    return data
  }

  // v2.3.0：永久解密（移除文件夹密码）
  async function decryptFolderById(id, password) {
    const { data } = await decryptFolder(id, password)
    forgetUnlocked(id)
    await loadFolders()
    bumpNotesRefresh()
    return data
  }

  // v2.3.0：本会话解锁（密码校验通过后写入 grant / 桌面内存）
  async function unlockFolderById(id, password) {
    const { data } = await unlockFolder(id, password)
    if (data?.unlock_token) saveGrant(id, data.unlock_token)
    markUnlocked(id)
    // 解锁后计数与锁定态可能变化，刷新一次文件夹列表
    await loadFolders()
    // v2.7.1：解锁父夹后默认自动展开其下属子文件夹
    if (customFolders.value.some(x => x.parent_id === id)) {
      expandFolder(id)
    }
    bumpNotesRefresh()
    return data
  }

  // 2.6.7：写入/清除「选中笔记归属文件夹」提示（null = 无选中笔记）
  function setNoteFolderHint(value) {
    noteFolderHint.value = value ?? null
  }

  function selectFolder(key) {
    activeFolderId.value = key
  }

  // v21.88 「回到我的笔记页面」信号：移动端 LOGO 点击时自增，
  // NotesView watch 它关闭当前打开的笔记（含切换前保存），回到列表态。
  const homeTick = ref(0)
  function goHomeTick() {
    homeTick.value++
  }

  return {
    folders, activeFolderId, activeFolder, listParam, loaded, homeTick,
    defaultFolder, customFolders, folderMap, folderTree, flattenedTreeFolders,
    expandedFolderIds, isFolderExpanded, expandFolder, collapseFolder, toggleFolderExpand,
    folderBreadcrumb, effectiveHintFolderId,
    unlockedFolderIds, notesRefreshTick, lockSignal, noteFolderHint,
    isFolderLocked, restoreUnlocks, clearFolderUnlocks,
    loadFolders, createNewFolder, renameFolderById, moveFolderTo, removeFolder,
    encryptFolderById, decryptFolderById, unlockFolderById,
    bumpNotesRefresh, selectFolder, goHomeTick, setNoteFolderHint
  }
})
