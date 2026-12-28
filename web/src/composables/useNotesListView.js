// useNotesListView —— NotesListView 的全部列表页逻辑（2026-11-03 巨型 Vue 拆分 刀6）。
// 抽取原则：零行为变化（script 体机械搬移自 2.3.2 基线），模板与 scoped 样式原样不动；
// 图标组件 / 展示子组件留在 NotesListView.vue（模板直接引用）。
// 历史修复点注释全部原样保留——改动前先读懂，别删。
import { ref, computed, onMounted, watch, nextTick } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessageBox, ElLoading } from 'element-plus'
import {
  getNotes, getNote, createNote, deleteNote, exportNote, exportAllNotes,
  batchDeleteNotes, batchExportNotes, pinNote, moveNoteToFolder, copyNoteToFolder,
  encryptNote, decryptNote
} from '@/api/note'
import { useFolderStore } from '@/stores/folder'
import { useFolderSecurityStore } from '@/stores/folderSecurity'
import { useTagStore } from '@/stores/tag'
import api from '@/api/request'
import { message } from '@/utils/message'
import { startNoteDragMouseDown, isNoteDragClickSuppressed } from '@/composables/useNoteDragMove'
import DOMPurify from 'dompurify'
import { buildSkippedParts, joinSkipped, buildDesktopExportMessage, buildWebExportAllMessage } from '@/utils/exportSummary'
import { importNoteFiles, importNotesNativeDesktop } from '@/composables/useNoteImport'
import { exportNotePoster } from '@/utils/notePoster'
import { IS_DESKTOP } from '@/api/local/transport'
import { exportNoteMD, exportNotesZip } from '@/api/local/desktopApi'

const NOTES_LIST_RESTORE_KEY = 'sn_notes_list_restore'
let pendingListSnapshot = null

export function clearNotesListSnapshot() {
  pendingListSnapshot = null
  try {
    sessionStorage.removeItem(NOTES_LIST_RESTORE_KEY)
  } catch { /* ignore */ }
}

function writeNotesListSnapshot(snap) {
  pendingListSnapshot = snap
  try {
    sessionStorage.setItem(NOTES_LIST_RESTORE_KEY, JSON.stringify(snap))
  } catch { /* ignore */ }
}

function consumeNotesListSnapshot(folderId, activeTag) {
  let snap = pendingListSnapshot
  if (!snap) {
    try {
      const raw = sessionStorage.getItem(NOTES_LIST_RESTORE_KEY)
      if (raw) snap = JSON.parse(raw)
    } catch { /* ignore */ }
  }
  clearNotesListSnapshot()
  if (!snap || typeof snap !== 'object' || !snap.noteId) return null
  if (snap.folderId !== folderId || (snap.activeTag || '') !== (activeTag || '')) return null
  return snap
}

function getListScrollContainer() {
  if (typeof document === 'undefined') return null
  return document.querySelector('.main-content')
}

function findNoteCardEl(noteId) {
  if (typeof document === 'undefined' || !noteId) return null
  const escaped = typeof CSS !== 'undefined' && typeof CSS.escape === 'function'
    ? CSS.escape(String(noteId))
    : String(noteId).replace(/"/g, '\\"')
  return document.querySelector(`.note-card[data-note-id="${escaped}"]`)
}

function waitNextFrame() {
  return new Promise((resolve) => {
    if (typeof requestAnimationFrame === 'function') {
      requestAnimationFrame(() => resolve())
    } else {
      resolve()
    }
  })
}

export function useNotesListView() {

// 渲染搜索高亮片段（FTS5 snippet 返回的带 <mark> 标签 HTML）。只允许 mark 标签防 XSS。
function sanitizeHighlight(html) {
  return DOMPurify.sanitize(html, { ALLOWED_TAGS: ['mark'] })
}

const router = useRouter()

// v21.89 文件夹：与 AppSidebar/MainLayout 共享同一 store；标题旁下拉切换，
// 列表内容跟随 activeFolderId 过滤（后端 folder_id 参数 v21.86 已支持）。
const folderStore = useFolderStore()
const folderSecurity = useFolderSecurityStore()
const tagStore = useTagStore()
const activeTag = computed(() => tagStore.activeTag || '')
const allTags = computed(() => tagStore.tags || [])
const nlFolderLabel = computed(() => {
  if (folderStore.activeFolderId === 'all') return '全部笔记'
  if (typeof folderStore.activeFolderId === 'number') {
    return folderStore.folderBreadcrumb(folderStore.activeFolderId) || folderStore.activeFolder?.name || '我的笔记'
  }
  return folderStore.activeFolder?.name || '我的笔记'
})
// v2.7.3-1：最左侧标题跟随当前筛选标签（与文件夹筛选互斥，展示为「[标签图标] 标签名」）
const nlHeaderTitle = computed(() => activeTag.value || nlFolderLabel.value)

let skipNextTagWatch = false

function clearActiveTagForFolderSwitch() {
  if (tagStore.activeTag) {
    skipNextTagWatch = true
    tagStore.clearActiveTag()
  }
}

function handleFolderChange(cmd) {
  // v21.96 需求：拦截「新建文件夹」命令，弹出名称输入对话框
  if (cmd === '__new_folder__') {
    openNewFolderDialog(null)
    return
  }
  // v21.108 P2-10：拦截「管理文件夹」命令
  if (cmd === '__manage_folders__') {
    manageFoldersVisible.value = true
    return
  }
  // v2.3.0：锁定文件夹先验密，取消不切换
  if (typeof cmd === 'number') {
    const f = folderStore.folders.find(x => x.id === cmd)
    if (f && folderStore.isFolderLocked(f)) {
      folderSecurity.openUnlock(f, () => {
        clearActiveTagForFolderSwitch()
        folderStore.selectFolder(cmd)
        currentPage.value = 1
        loadNotes()
        loadTags()
      })
      return
    }
  }
  clearActiveTagForFolderSwitch()
  folderStore.selectFolder(cmd)
  currentPage.value = 1
  loadNotes()
}

// v2.7.3-1：移动端/列表页标签筛选；v2.7.3-2：拦截「新建标签」「管理标签」命令
const newTagDialogVisible = ref(false)
const manageTagsVisible = ref(false)

function handleTagChange(cmd) {
  if (cmd === '__new_tag__') {
    newTagDialogVisible.value = true
    return
  }
  if (cmd === '__manage_tags__') {
    manageTagsVisible.value = true
    return
  }
  const prev = tagStore.activeTag || ''
  skipNextTagWatch = true
  if (cmd === '__clear_tag__' || cmd === prev) {
    tagStore.clearActiveTag()
  } else if (typeof cmd === 'string' && cmd.trim()) {
    tagStore.selectTag(cmd.trim())
  }
  if ((tagStore.activeTag || '') === prev) {
    skipNextTagWatch = false
    return
  }
  currentPage.value = 1
  loadNotes()
}

// v21.108 P2-10：移动端文件夹管理（重命名/删除复用 folderStore 既有方法，删除非空有后端 409 保护）
const manageFoldersVisible = ref(false)

async function renameFolder(f) {
  let val
  try {
    const r = await ElMessageBox.prompt('请输入新的文件夹名称', '重命名文件夹', {
      inputValue: f.name,
      inputValidator: v => (v && v.trim() ? true : '名称不能为空'),
      confirmButtonText: '确定',
      cancelButtonText: '取消'
    })
    val = (r.value || '').trim()
  } catch { return }
  if (val && val !== f.name) await folderStore.renameFolderById(f.id, val)
}

async function removeFolderConfirm(f) {
  const pathLabel = folderStore.folderBreadcrumb(f.id) || f.name
  const ok = await message.confirm(
    `确定删除文件夹「${pathLabel}」吗？文件夹内还有笔记或子文件夹时无法删除。`,
    { title: '删除文件夹', confirmButtonText: '删除', cancelButtonText: '取消', type: 'warning', danger: true }
  )
  if (!ok) return
  const res = await folderStore.removeFolder(f.id)
  if (res.ok) {
    message.success('文件夹已删除')
    await loadNotes()
  } else if (res.notEmpty) {
    message.error('文件夹内还有笔记或子文件夹，请先移出或删除后再删除文件夹')
  } else if (res.locked) {
    message.error('文件夹已加密，请先解锁后再删除')
  }
}

// v21.96 + v2.7.1 需求：移动端新建 1/2/3 级文件夹
const newFolderDialogVisible = ref(false)
const newFolderName = ref('')
const newFolderParent = ref(null)
const newFolderLoading = ref(false)
const isMobile = ref(window.innerWidth <= 768)

function openNewFolderDialog(parent = null) {
  if (parent && folderStore.isFolderLocked(parent)) {
    folderSecurity.openUnlock(parent, () => openNewFolderDialog(parent))
    return
  }
  newFolderParent.value = parent || null
  newFolderName.value = ''
  newFolderDialogVisible.value = true
}

async function submitNewFolder() {
  const name = newFolderName.value.trim()
  if (!name) {
    message.warning('请输入文件夹名称')
    return
  }
  newFolderLoading.value = true
  try {
    const parentId = newFolderParent.value?.id ?? null
    const created = parentId
      ? await folderStore.createNewFolder(name, parentId)
      : await folderStore.createNewFolder(name)
    if (!created) return // store 内已提示错误
    message.success('文件夹创建成功')
    newFolderDialogVisible.value = false
    newFolderParent.value = null
    // 创建成功后自动切换到新文件夹并刷新列表
    clearActiveTagForFolderSwitch()
    folderStore.selectFolder(created.id)
    currentPage.value = 1
    loadNotes()
  } finally {
    newFolderLoading.value = false
  }
}

const notes = ref([])
const loading = ref(false)
// v21.107 P2-3 列表错误态与 P2-12 新建防重点
const listError = ref('')
const creating = ref(false)
const searchQuery = ref('')
const sortBy = ref('updated_at')
const currentPage = ref(1)
const pageSize = ref(24)
// 1.0.218：「全部」模式（前端分批拉全）。安全上限防超大库把 DOM 拖垮，超出明示。
const ALL_NOTES_CAP = 1000
const allMode = ref(false)
const total = ref(0)
const fileInput = ref(null)

// v20.7 批量操作
const batchMode = ref(false)
const selectedIds = ref(new Set())
const batchExporting = ref(false)

let searchTimer = null

// v18.8: 短关键词提示（1-2 字走后端 LIKE 模糊匹配而非 FTS5 全文索引）
const showShortQueryHint = computed(() => {
  const q = searchQuery.value.trim()
  return q.length > 0 && q.length < 3
})

async function restoreListScrollPosition(snap) {
  if (!snap) return
  await nextTick()
  await waitNextFrame()
  const container = getListScrollContainer()
  if (!container) return
  const newIdx = notes.value.findIndex(n => String(n.id) === String(snap.noteId))
  const cardEl = findNoteCardEl(snap.noteId)

  if (cardEl && newIdx >= 0 && newIdx !== snap.noteIndex) {
    // 选项 B：编辑保存导致笔记排序位置变化时，自动定位到该笔记的新位置
    if (typeof cardEl.scrollIntoView === 'function') {
      cardEl.scrollIntoView({ block: 'center', behavior: 'instant' })
    }
    return
  }

  container.scrollTop = Math.max(0, Number(snap.scrollTop) || 0)

  if (cardEl && typeof cardEl.getBoundingClientRect === 'function' && typeof container.getBoundingClientRect === 'function') {
    const cRect = container.getBoundingClientRect()
    const elRect = cardEl.getBoundingClientRect()
    const outOfView = elRect.bottom < cRect.top + 8 || elRect.top > cRect.bottom - 8
    if (outOfView && typeof cardEl.scrollIntoView === 'function') {
      cardEl.scrollIntoView({ block: 'center', behavior: 'instant' })
    }
  }
}

onMounted(async () => {
  await folderStore.loadFolders()
  const snap = consumeNotesListSnapshot(folderStore.activeFolderId, activeTag.value)
  if (snap) {
    searchQuery.value = snap.searchQuery || ''
    sortBy.value = snap.sortBy || 'updated_at'
    allMode.value = Boolean(snap.allMode)
    currentPage.value = Math.max(1, Number(snap.page) || 1)
    await loadNotes()
    if (!allMode.value && currentPage.value > 1 && !notes.value.some(n => String(n.id) === String(snap.noteId))) {
      currentPage.value = 1
      await loadNotes()
    }
    await restoreListScrollPosition(snap)
  } else {
    loadNotes()
  }
  loadTags()
})

// v21.89：其他入口（如 AppSidebar 文件夹树）切换文件夹时列表同步刷新
watch(() => folderStore.activeFolderId, () => {
  currentPage.value = 1
  loadNotes()
})

// v2.7.3-1：外部入口（如 PC 侧栏或顶栏 LOGO）变更选中标签时同步刷新列表
watch(() => tagStore.activeTag, () => {
  if (skipNextTagWatch) {
    skipNextTagWatch = false
    return
  }
  currentPage.value = 1
  loadNotes()
})

// v2.7.3-1：标签重命名/删除后同步刷新列表
watch(() => tagStore.tagRefreshTick, () => {
  loadNotes()
})

// v2.3.0：文件夹加密/解密/解锁后刷新列表与标签
watch(() => folderStore.notesRefreshTick, () => {
  loadNotes()
  loadTags()
})

// baseListParams 列表公共过滤参数（页码/页大小由调用方按模式追加）。
function baseListParams() {
  const params = { sort_by: sortBy.value }
  if (searchQuery.value) params.q = searchQuery.value
  // v2.7.3-1：标签筛选与文件夹筛选互斥（对齐 PC 端 2.7.2 全库可见笔记口径）
  if (activeTag.value) {
    params.tag = activeTag.value
  } else if (folderStore.listParam) {
    params.folder_id = folderStore.listParam
  }
  return params
}

async function loadNotes() {
  if (allMode.value) return loadAllNotes()
  loading.value = true
  try {
    const { data } = await getNotes({ ...baseListParams(), page: currentPage.value, page_size: pageSize.value })
    notes.value = data.notes
    total.value = data.total || notes.value.length
    listError.value = ''
  } catch (e) {
    // v21.107 P2-3/P1-6：记录错误态并透传后端具体文案（不再伪装成空列表）
    listError.value = e?.response?.data?.error || '加载笔记失败'
    message.errorOnce(listError.value)
  } finally {
    loading.value = false
  }
}

// loadAllNotes 「全部」模式：服务端 page_size 上限 100，按 100/页逐页累积到 total；
// 达到安全上限 ALL_NOTES_CAP 即停并明示（防超大库一次性渲染卡顿）。
async function loadAllNotes() {
  loading.value = true
  try {
    const params = baseListParams()
    const acc = []
    let pageNo = 1
    let declared = 0
    while (true) {
      const { data } = await getNotes({ ...params, page: pageNo, page_size: 100 })
      const batch = data.notes || []
      declared = data.total || declared
      acc.push(...batch)
      if (batch.length === 0 || acc.length >= declared || acc.length >= ALL_NOTES_CAP) break
      pageNo++
    }
    total.value = declared || acc.length
    notes.value = acc.slice(0, ALL_NOTES_CAP)
    if ((declared || 0) > ALL_NOTES_CAP) {
      message.warning(`笔记较多，已显示前 ${ALL_NOTES_CAP} 条，其余请改用分页浏览`)
    }
    listError.value = ''
  } catch (e) {
    listError.value = e?.response?.data?.error || '加载笔记失败'
    message.errorOnce(listError.value)
  } finally {
    loading.value = false
  }
}

// onPageChange 分页窗点击某页。
function onPageChange(p) {
  if (p === currentPage.value) return
  currentPage.value = p
  loadNotes()
}

// onToggleAll 「全部 ⇄ 分页」切换（分页模式回到第 1 页，简单可预期）。
function onToggleAll(next) {
  allMode.value = Boolean(next)
  currentPage.value = 1
  loadNotes()
}

async function loadTags() {
  try {
    await tagStore.loadTags()
  } catch {}
}

function debouncedSearch() {
  clearTimeout(searchTimer)
  currentPage.value = 1
  searchTimer = setTimeout(() => loadNotes(), 300)
}

async function createNewNote() {
  if (creating.value) return // v21.107 P2-12：防双击重复创建
  creating.value = true
  try {
    // v21.89 / v2.7.3-1：新建笔记归属当前选中文件夹；处于标签筛选态时与 PC 端 2.7.2 一致落默认「我的笔记」且不预填标签
    const fid = activeTag.value ? undefined : folderStore.listParam
    const payload = { title: '新笔记', content: '<p></p>', tags: '' }
    if (fid && fid !== 'default') payload.folder_id = Number(fid)
    const { data } = await createNote(payload)
    message.success('创建成功')
    // v21.107 P1-11：edit=1 直达编辑态——与 PC 端「新建即编辑」对齐（此前移动端还要再点一次编辑）
    router.push({ path: '/', query: { note_id: data.id, edit: '1' } })
  } catch (e) {
    message.errorOnce(e.response?.data?.error || '创建笔记失败') // v21.107 P1-6 透传配额等具体文案
  } finally {
    creating.value = false
  }
}

async function applyListImportResult(result) {
  if (!result || result.cancelled || !result.imported?.length) return
  if (result.imported.length === 1 && (!result.failed || result.failed.length === 0)) {
    router.push({ path: '/', query: { note_id: result.imported[0].id } })
    return
  }
  await Promise.all([
    loadNotes(),
    loadTags(),
    folderStore.loadFolders()
  ])
}

async function triggerImport() {
  if (!IS_DESKTOP) {
    fileInput.value?.click()
    return
  }
  const result = await importNotesNativeDesktop(activeTag.value ? undefined : folderStore.listParam)
  await applyListImportResult(result)
}

async function handleImportFile(e) {
  const files = Array.from(e?.target?.files || []).filter(Boolean)
  try {
    if (!files.length) return
    // 批量导入复用共用底层（单篇成功保持原跳转；多篇或部分失败留在列表统一刷新一次）。
    const result = await importNoteFiles(files, activeTag.value ? undefined : folderStore.listParam)
    await applyListImportResult(result)
  } finally {
    if (fileInput.value) fileInput.value.value = ''
  }
}

function openNote(note) {
  const container = getListScrollContainer()
  writeNotesListSnapshot({
    noteId: String(note.id),
    scrollTop: Math.max(0, Math.round(container?.scrollTop || 0)),
    page: currentPage.value,
    allMode: allMode.value,
    searchQuery: searchQuery.value,
    sortBy: sortBy.value,
    folderId: folderStore.activeFolderId,
    activeTag: activeTag.value,
    noteIndex: notes.value.findIndex(n => String(n.id) === String(note.id))
  })
  router.push({ path: '/', query: { note_id: note.id } })
}

async function deleteNoteItem(note) {
  try {
    await deleteNote(note.id)
    message.success('删除成功')
    await loadNotes()
    await loadTags()
    folderStore.loadFolders() // v21.107 P2-17：与主页/回收站删除入口统一刷新文件夹计数
  } catch (e) {
    message.errorOnce(e.response?.data?.error || '删除失败') // v21.107 P1-6 透传
  }
}

// ---- 导出（v17）----
const exportingAll = ref(false)

// 触发浏览器下载：优先取 Content-Disposition 里的 filename*（中文文件名），取不到用兜底名
function saveBlob(resp, fallbackName) {
  const dispo = resp.headers?.['content-disposition'] || ''
  let filename = fallbackName
  const m = dispo.match(/filename\*=UTF-8''([^;]+)/i)
  if (m) {
    try { filename = decodeURIComponent(m[1]) } catch {}
  }
  const blob = resp.data instanceof Blob ? resp.data : new Blob([resp.data])
  const blobUrl = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = blobUrl
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(blobUrl)
}

async function exportSingle(note) {
  try {
    let pwd = ''
    if (note.is_encrypted) {
      // v21.107 P1-5：加密笔记导出后端仅接受 POST+密码——此前列表入口走 GET 必失败
      // 且只报笼统「导出失败」；补密码输入直达（与预览页「下载」入口行为一致）。
      try {
        const r = await ElMessageBox.prompt('这是加密笔记，请输入加密密码后导出', '导出加密笔记', {
          inputType: 'password',
          confirmButtonText: '导出',
          cancelButtonText: '取消'
        })
        pwd = r.value || ''
      } catch {
        return // 用户取消
      }
    }
    if (IS_DESKTOP) {
      // v2.2.2 R6：桌面壳内 /notes/:id/export 未接线（LocalTransport 501），直走 Go 绑定
      const md = await exportNoteMD(note.id, pwd)
      saveBlob(
        { headers: {}, data: new Blob([md], { type: 'text/markdown;charset=utf-8' }) },
        `${note.title || '笔记'}.md`
      )
      message.success('导出成功')
      return
    }
    const resp = note.is_encrypted
      ? await api.post('/notes/' + note.id + '/export', { password: pwd }, { responseType: 'blob' })
      : await exportNote(note.id)
    saveBlob(resp, `${note.title || '笔记'}.md`)
    message.success('导出成功')
  } catch (e) {
    // v21.107 P1-5：密码错（403）给出可行动原因（responseType=blob 时 data 为 Blob，按状态码判断）
    if (e.response?.status === 403) message.error('密码错误，无法导出')
    else message.errorOnce(e.response?.data?.error || e.message || '导出失败')
  }
}

async function exportAll() {
  if (exportingAll.value) return
  exportingAll.value = true
  try {
    if (IS_DESKTOP) {
      // v2.2.2 R6：原生另存为，Go 侧直接落盘 zip（避免浏览器静默下载不可达）
      const r = await exportNotesZip([], true)
      if (r?.cancelled) return
      // 开发纪律 A-15.2：桌面读 body（folders_skipped），Web 读 header，文案共用 exportSummary
      message.success(buildDesktopExportMessage({
        exported: r?.exported,
        skipped: r?.skipped,
        foldersSkipped: r?.folders_skipped,
        savedPath: r?.path
      }))
      return
    }
    const resp = await exportAllNotes()
    saveBlob(resp, 'Sticky-note-导出.zip')
    message.success(buildWebExportAllMessage({
      encryptedSkipped: resp.headers?.['x-encrypted-skipped'],
      folderSkipped: resp.headers?.['x-folder-skipped']
    }))
  } catch (e) {
    message.errorOnce(e.response?.data?.error || e?.message || '导出失败')
  } finally {
    exportingAll.value = false
  }
}

// ---- v20.7 批量操作 ----

function toggleBatchMode() {
  batchMode.value = !batchMode.value
  selectedIds.value = new Set()
}

function toggleSelect(id) {
  const s = new Set(selectedIds.value)
  if (s.has(id)) { s.delete(id) } else { s.add(id) }
  selectedIds.value = s
}

function selectAll() {
  if (selectedIds.value.size === notes.value.length) {
    selectedIds.value = new Set()
  } else {
    selectedIds.value = new Set(notes.value.map(n => n.id))
  }
}

async function batchDelete() {
  if (selectedIds.value.size === 0) return
  const confirmed = await message.confirm(
    `确定要删除 ${selectedIds.value.size} 篇笔记吗？删除后可在回收站中查看与恢复。`,
    { title: '批量删除', confirmButtonText: '删除', cancelButtonText: '取消', type: 'warning', danger: true, customClass: 'msgbox-no-icon' }
  )
  if (!confirmed) return
  try {
    const ids = [...selectedIds.value]
    const { data } = await batchDeleteNotes(ids)
    // v21.107 P2-18：部分失败明示（后端已返回 deleted/total，此前只显示成功条数用户无感）
    const deleted = typeof data.deleted === 'number' ? data.deleted : ids.length
    if (deleted < ids.length) {
      message.warning(`已删除 ${deleted} 篇，${ids.length - deleted} 篇删除失败（可能已被删除），请刷新后重试`)
    } else {
      message.success(data.message || `已删除 ${ids.length} 篇笔记`)
    }
    selectedIds.value = new Set()
    batchMode.value = false
    await loadNotes()
    await loadTags()
    folderStore.loadFolders() // v21.107 P2-17：统一刷新文件夹计数
  } catch (e) {
    message.errorOnce(e.response?.data?.error || '批量删除失败')
  }
}

async function batchExport() {
  if (selectedIds.value.size === 0 || batchExporting.value) return
  batchExporting.value = true
  try {
    const ids = [...selectedIds.value]
    if (IS_DESKTOP) {
      // v2.2.2 R6：原生另存为，Go 侧直接落盘 zip
      const r = await exportNotesZip(ids, false)
      if (r?.cancelled) return
      message.success(buildDesktopExportMessage({
        exported: r?.exported,
        skipped: r?.skipped,
        foldersSkipped: r?.folders_skipped,
        savedPath: r?.path
      }))
      selectedIds.value = new Set()
      batchMode.value = false
      return
    }
    const resp = await batchExportNotes(ids)
    saveBlob(resp, 'Sticky-note-批量导出.zip')
    // v21.58 F-12 / v2.3.0：按后端 header 提示实际导出数量与跳过项（文案与桌面共用）
    const parts = buildSkippedParts(resp.headers?.['x-encrypted-skipped'], resp.headers?.['x-folder-skipped'])
    if (parts.length) {
      const exported = Number(resp.headers?.['x-exported-count'] || ids.length - Number(resp.headers?.['x-encrypted-skipped'] || 0))
      message.success(`已导出 ${exported} 篇笔记，${joinSkipped(parts)}`)
    } else {
      message.success(`已导出 ${ids.length} 篇笔记`)
    }
    selectedIds.value = new Set()
    batchMode.value = false
  } catch (e) {
    message.error(e.response?.data?.error || e.message || '批量导出失败')
  } finally {
    batchExporting.value = false
  }
}

// ---- v2.7.1 移动端长按 Action Sheet + PC 右键菜单 + 置顶/移动/复制/加密/历史/分享 ----
const cardMenu = ref({ visible: false, mode: 'sheet', x: 0, y: 0, note: null })
let longPressTimer = null
let longPressStart = { x: 0, y: 0 }
let suppressNextClick = false

function clearLongPressTimer() {
  if (longPressTimer) {
    clearTimeout(longPressTimer)
    longPressTimer = null
  }
}

function onCardTouchStart(ev, note) {
  if (batchMode.value) return
  const t = ev.touches?.[0]
  if (!t) return
  longPressStart = { x: t.clientX, y: t.clientY }
  clearLongPressTimer()
  longPressTimer = setTimeout(() => {
    longPressTimer = null
    suppressNextClick = true
    cardMenu.value = { visible: true, mode: 'sheet', x: 0, y: 0, note }
  }, 500)
}

function onCardTouchMove(ev) {
  if (!longPressTimer) return
  const t = ev.touches?.[0]
  if (!t) return
  if (Math.hypot(t.clientX - longPressStart.x, t.clientY - longPressStart.y) > 8) {
    clearLongPressTimer()
  }
}

function onCardTouchEnd() {
  clearLongPressTimer()
}

function onCardContextMenu(ev, note) {
  if (batchMode.value) return
  cardMenu.value = { visible: true, mode: 'context', x: ev.clientX, y: ev.clientY, note }
}

function onCardMouseDown(ev, note) {
  startNoteDragMouseDown(ev, note, {
    disabled: isMobile.value || batchMode.value,
    onDrop: handleDragMoveCard
  })
}

async function handleDragMoveCard(note, folderId) {
  if (!note) return
  if (folderId !== null && folderId !== undefined) {
    const target = folderStore.folders.find(x => x.id === folderId)
    if (target && folderStore.isFolderLocked(target)) {
      folderSecurity.openUnlock(target, () => {
        handleDragMoveCard(note, folderId)
      })
      return
    }
  }
  try {
    await moveNoteToFolder(note.id, folderId)
    message.success('笔记移动成功')
    await loadNotes()
    folderStore.loadFolders()
    tagStore.loadTags()
  } catch (e) {
    message.error(e?.response?.data?.error || '移动失败')
  }
}

function onCardClick(note) {
  if (isNoteDragClickSuppressed()) return
  if (suppressNextClick) {
    suppressNextClick = false
    return
  }
  if (batchMode.value) toggleSelect(note.id)
  else openNote(note)
}

function closeCardMenu() {
  cardMenu.value = { visible: false, mode: 'sheet', x: 0, y: 0, note: null }
}

function isLastPinnedCard(idx) {
  return !!(notes.value[idx]?.is_pinned && idx < notes.value.length - 1 && !notes.value[idx + 1]?.is_pinned)
}

const listPickerVisible = ref(false)
const listPickerTitle = ref('')
const listPickerLoading = ref(false)
const listPickerNote = ref(null)
let listPickerMode = 'move'

const listHistoryVisible = ref(false)
const listHistoryNote = ref(null)
const listShareVisible = ref(false)
const listShareNote = ref(null)

const listPwdVisible = ref(false)
const listPwdMode = ref('encrypt') // encrypt | decrypt
const listPwdTitle = ref('')
const listPwdInput = ref('')
const listPwdConfirm = ref('')
const listPwdLoading = ref(false)
const listPwdNote = ref(null)

async function handleCardMenuCommand(cmd, note) {
  if (!note) return
  if (cmd === 'pin') {
    try {
      const { data } = await pinNote(note.id, !note.is_pinned)
      message.success(data?.is_pinned ? '已置顶' : '已取消置顶')
      await loadNotes()
    } catch (e) {
      message.error(e?.response?.data?.error || '更新置顶状态失败')
    }
    return
  }
  if (cmd === 'move' || cmd === 'copy') {
    listPickerMode = cmd
    listPickerTitle.value = cmd === 'move' ? '移动到' : '复制到'
    listPickerNote.value = note
    listPickerVisible.value = true
    return
  }
  if (cmd === 'delete') {
    const ok = await message.confirm(`确定删除笔记「${note.title || '无标题'}」吗？`, {
      title: '删除笔记', confirmButtonText: '删除', cancelButtonText: '取消', type: 'warning', danger: true
    })
    if (ok) await deleteNoteItem(note)
    return
  }
  if (cmd === 'download') {
    await exportSingle(note)
    return
  }
  if (cmd === 'history') {
    listHistoryNote.value = note
    listHistoryVisible.value = true
    return
  }
  if (cmd === 'share') {
    listShareNote.value = note
    listShareVisible.value = true
    return
  }
  if (cmd === 'encrypt' || cmd === 'decrypt') {
    listPwdNote.value = note
    listPwdMode.value = cmd
    listPwdTitle.value = cmd === 'encrypt' ? '加密笔记' : '解密笔记'
    listPwdInput.value = ''
    listPwdConfirm.value = ''
    listPwdVisible.value = true
    return
  }
  if (cmd === 'export-image') {
    const ld = ElLoading.service({ lock: true, text: '正在生成长图…', background: 'rgba(0,0,0,0.35)' })
    try {
      const { data: full } = await getNote(note.id)
      if (!full?.content) {
        message.warning('笔记内容为空，无需导出')
        return
      }
      const r = await exportNotePoster(full)
      message.success(`长图已导出：${r.filename}`)
    } catch {
      message.error('导出长图失败，请重试')
    } finally {
      ld.close()
    }
  }
}

async function handleListFolderPick(folderId) {
  const note = listPickerNote.value
  if (!note) return
  if (folderId !== null && folderId !== undefined) {
    const target = folderStore.folders.find(x => x.id === folderId)
    if (target && folderStore.isFolderLocked(target)) {
      folderSecurity.openUnlock(target, () => {
        listPickerVisible.value = false
        handleListFolderPick(folderId)
      })
      return
    }
  }
  listPickerLoading.value = true
  try {
    if (listPickerMode === 'move') {
      await moveNoteToFolder(note.id, folderId)
      message.success('移动成功')
    } else {
      await copyNoteToFolder(note.id, folderId)
      message.success('复制成功')
    }
    listPickerVisible.value = false
    await loadNotes()
    folderStore.loadFolders()
  } catch (e) {
    message.error(e?.response?.data?.error || '操作失败')
  } finally {
    listPickerLoading.value = false
  }
}

async function handleListPwdSubmit() {
  const note = listPwdNote.value
  if (!note) return
  const pwd = listPwdInput.value
  if (!pwd) {
    message.warning('请输入密码')
    return
  }
  if (listPwdMode.value === 'encrypt' && pwd !== listPwdConfirm.value) {
    message.warning('两次输入的密码不一致')
    return
  }
  listPwdLoading.value = true
  try {
    if (listPwdMode.value === 'encrypt') {
      await encryptNote(note.id, pwd, listPwdConfirm.value)
      message.success('加密成功')
    } else {
      await decryptNote(note.id, pwd)
      message.success('解密成功')
    }
    listPwdVisible.value = false
    await loadNotes()
  } catch (e) {
    message.error(e?.response?.data?.error || '操作失败')
  } finally {
    listPwdLoading.value = false
  }
}

  return {
    activeTag, allMode, allTags, batchDelete, batchExport, batchExporting, batchMode, createNewNote, creating, currentPage, debouncedSearch, deleteNoteItem, exportAll, exportSingle, exportingAll, fileInput, folderSecurity, folderStore, handleFolderChange, handleTagChange, triggerImport, handleImportFile, isMobile, listError, loadNotes, loading, manageFoldersVisible, newFolderDialogVisible, newFolderLoading, newFolderName, newFolderParent, openNewFolderDialog, nlFolderLabel, nlHeaderTitle, notes, onPageChange, onToggleAll, openNote, pageSize, removeFolderConfirm, renameFolder, sanitizeHighlight, searchQuery, selectAll, selectedIds, showShortQueryHint, sortBy, submitNewFolder, toggleBatchMode, toggleSelect, total,
    cardMenu, onCardMouseDown, onCardTouchStart, onCardTouchMove, onCardTouchEnd, onCardContextMenu, onCardClick, closeCardMenu, handleCardMenuCommand, isLastPinnedCard,
    listPickerVisible, listPickerTitle, listPickerLoading, listPickerNote, handleListFolderPick,
    listHistoryVisible, listHistoryNote, listShareVisible, listShareNote,
    listPwdVisible, listPwdMode, listPwdTitle, listPwdInput, listPwdConfirm, listPwdLoading, handleListPwdSubmit,
    newTagDialogVisible, manageTagsVisible
  }
}
