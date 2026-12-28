// useNotesView —— NotesView 的全部视图编排逻辑（2026-11-03 巨型 Vue 拆分 刀4）。
// 抽取原则：零行为变化（setup 体机械搬移），模板与外置样式 notes-view.css 不动；
// 图标组件 / 展示子组件 / formatDate 留在 NotesView.vue（模板直接引用）。
// 历史修复点注释全部原样保留——改动前先读懂，别删。

import { ref, computed, onMounted, onUnmounted, watch, nextTick } from 'vue'
import { useRouter, useRoute, onBeforeRouteLeave } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import { exportNotePoster } from '@/utils/notePoster'
import { sanitizeNoteHtml, sanitizeHighlight } from '@/utils/sanitize'
import { installAutoContrast } from '@/utils/autoContrast'
import { useNotes } from '@/composables/useNotes'
import { useNoteSearch } from '@/composables/useNoteSearch'
import { useNoteEncrypt } from '@/composables/useNoteEncrypt'
import { useAutoSave } from '@/composables/useAutoSave'
import { useNoteImport, importNotesNativeDesktop } from '@/composables/useNoteImport'
import { extractNoteOutline, shouldBlockOutlineWheel } from '@/composables/useNoteOutline'
import { hasMindmapOutline } from '@/utils/mindmapTree'
import { useFolderStore } from '@/stores/folder'
import { useFolderSecurityStore } from '@/stores/folderSecurity'
import { useTagStore } from '@/stores/tag'
import { stripHtml, splitTags, toggleTaskItemInHtml, insertNoteRespectingPin } from '@/utils/note'
import { resolveNoteFolderHint } from '@/utils/noteFolderHint'
import { message } from '@/utils/message'
import { startNoteDragMouseDown, isNoteDragClickSuppressed } from '@/composables/useNoteDragMove'
// v21.220：代码块复制按钮（预览态按需动态加载，避免把 @tiptap/core + ProseMirror 拖进首屏主包）
let codeCopyModulePromise = null
function loadCodeCopyModule() {
  if (!codeCopyModulePromise) codeCopyModulePromise = import('@/components/editor/codeBlockCopy')
  return codeCopyModulePromise
}
import { setEditorDirty } from '@/utils/swUpdate'
import { getNote, moveNoteToFolder, copyNoteToFolder, pinNote } from '@/api/note'
import { installSyncRefreshPolling } from '@/api/local/desktopApi'
import { IS_DESKTOP } from '@/api/local/transport'

export function useNotesView() {
const router = useRouter()
const route = useRoute()

// v21.86 文件夹状态（左侧菜单栏 AppSidebar 共享；v21.89 起移动端入口已迁 /notes-list，
// 主页不再需要 mobileFolderLabel/handleMobileFolder）
const folderStore = useFolderStore()
const folderSecurity = useFolderSecurityStore()
const tagStore = useTagStore()
const customFolders = computed(() => folderStore.customFolders)
// v2.7.2：选中左侧标签时按全库可见笔记筛选（不受文件夹筛选限制）
const listFolderParam = computed(() => (tagStore.activeTag ? undefined : folderStore.listParam))

// ---- UI 状态 ----
const currentNote = ref(null)
const currentTagInput = ref([])
const editMode = ref(false)
const previewMode = ref(false)
const isMobile = ref(false)
const sidebarOpen = ref(false)
const sidebarCollapsed = ref(false)
const imageViewerVisible = ref(false)
const imageViewerList = ref([])
const imageViewerIndex = ref(0)
// v21.104（方案 C）：URL 带 note_id 时首帧即进入加载态，避免挂载后短暂渲染「欢迎回来」空态。
// 目标笔记与列表/文件夹/标签并行加载 + 骨架屏兜底，PC/移动端共用。
const openingNote = ref(!!route.query.note_id)
// v21.85：编辑器组件引用——内容防抖回流后，保存/切换/预览等关键路径
// 需要经 flushContent() 立即取最新 HTML（见 TiptapEditor.vue v21.85 注释）
const editorRef = ref(null)

function checkMobile() { isMobile.value = window.innerWidth <= 768 }
// v21.179：图片查看器打开入口（查看态 + 编辑内预览共用）——从点击位置反查
// 当前容器内全部图片（文档序）→ 以点击那张为起点打开查看器（可 ←→ / 缩略图切换）
function openImageViewer(e) {
  const img = e.target.closest('img')
  if (!img || !img.src) return
  const container = e.currentTarget
  const imgs = Array.from(container.querySelectorAll('img')).filter(i => i.src)
  const idx = imgs.indexOf(img)
  if (idx < 0) return
  imageViewerList.value = imgs.map(i => i.src)
  imageViewerIndex.value = idx
  imageViewerVisible.value = true
}

// ---- v21.113：预览/阅读态任务清单勾选 ----
// 预览为 v-html 静态渲染（无编辑器实例），勾选走 DOMParser 补丁：按文档序定位
// 第 N 个 taskItem → 翻转 data-checked/checked → 回写 content → markDirty 走
// 既有自动保存链路（防抖/加密密码注入/409 冲突处理全复用，不另起炉灶）。
function onPreviewCheckboxToggle(e) {
  const input = e.target
  if (!input || input.type !== 'checkbox' || !currentNote.value) return
  const item = input.closest('li[data-type="taskItem"]')
  if (!item || !e.currentTarget.contains(item)) return
  const items = e.currentTarget.querySelectorAll('ul[data-type="taskList"] li[data-type="taskItem"]')
  const idx = Array.prototype.indexOf.call(items, item)
  if (idx < 0) return
  const checked = !!input.checked
  const next = toggleTaskItemInHtml(currentNote.value.content, idx, checked)
  if (next === null) {
    // 补丁失败（内容与 DOM 不同步等）：回滚 UI，避免视觉与存储不一致
    input.checked = !checked
    return
  }
  currentNote.value.content = next
  markDirty()
}

// v21.86：笔记列表侧栏宽度（拖动分割线调整，localStorage 持久化）
const noteSidebarWidth = ref(parseInt(localStorage.getItem('note_sidebar_width'), 10) || 320)
function persistNoteSidebarWidth() {
  localStorage.setItem('note_sidebar_width', String(noteSidebarWidth.value))
}

// ---- composables ----
const { notes, recentNotes, loading, listError, loadingMore, total, pinnedTotal, hasMore, loadMoreNotes, loadNotes: _loadNotes, loadTags, createNewNote: _create, selectNote: _select, openNoteFromQuery, removeNote: _remove, applySavedToLists, syncNoteInList } = useNotes(currentNote, currentTagInput)

// ---- v2.7.2 置顶区折叠：>5 条时默认收起（仅展示前 5 条），每次手动展开 ----
const PINNED_COLLAPSE_LIMIT = 5
const pinnedExpanded = ref(false)
const loadedPinnedCount = computed(() => notes.value.filter(n => n?.is_pinned).length)
const effectivePinnedTotal = computed(() => Math.max(pinnedTotal.value, loadedPinnedCount.value))
const showPinnedToggle = computed(() => effectivePinnedTotal.value > PINNED_COLLAPSE_LIMIT)
const displayedNotes = computed(() => {
  if (!showPinnedToggle.value || pinnedExpanded.value) return notes.value
  const pinned = []
  const unpinned = []
  for (const n of notes.value) {
    if (n?.is_pinned) {
      if (pinned.length < PINNED_COLLAPSE_LIMIT) pinned.push(n)
    } else {
      unpinned.push(n)
    }
  }
  return [...pinned, ...unpinned]
})

async function fillViewportIfNeeded(maxAutoLoads = 3) {
  await nextTick()
  const el = noteListRef.value
  if (!el || el.clientHeight <= 0) return
  for (let i = 0; i < maxAutoLoads; i++) {
    if (!hasMore.value || loading.value || loadingMore.value) break
    if (el.scrollHeight > el.clientHeight + 60) break
    const loaded = await loadMoreNotes()
    if (!loaded) break
    await nextTick()
  }
}

async function loadNotes(q = searchQuery.value, tag = tagStore.activeTag, folderParam = listFolderParam.value, options = {}) {
  if (!options.keepPinnedExpanded) {
    pinnedExpanded.value = false
  }
  await _loadNotes(q, tag, folderParam)
  await fillViewportIfNeeded()
}

async function togglePinnedExpanded() {
  if (pinnedExpanded.value) {
    pinnedExpanded.value = false
    await fillViewportIfNeeded()
    return
  }
  pinnedExpanded.value = true
  for (let i = 0; i < 10; i++) {
    if (loadedPinnedCount.value >= effectivePinnedTotal.value || !hasMore.value) break
    const loaded = await loadMoreNotes()
    if (!loaded) break
  }
}

// ---- 滚动触底续载（2026-10-15 用户需求：默认 20 条 + 触底加载后 20 条）----
// 触底判定留 60px 提前量；重入/无更多/首页在途的闸门都在 loadMoreNotes 内部。
const noteListRef = ref(null)
function onListScroll() {
  const el = noteListRef.value
  if (!el) return
  if (el.scrollTop + el.clientHeight < el.scrollHeight - 60) return
  loadMoreNotes()
}

const { searchQuery, activeTag, allTags, showShortQueryHint, debouncedSearch } = useNoteSearch((q) => loadNotes(q, tagStore.activeTag, listFolderParam.value))

const isDirty = ref(false)
// v21.46：useNoteEncrypt 提前声明——useAutoSave 需以回调注入加密密码
// （箭头函数延迟求值，但先声明 encryptPassword 避免 TDZ 与 ESLint 未定义告警）
const { encryptUnlocked, encryptPassword, pwdDialogVisible, pwdDialogMode, pwdDialogTitle, pwdPlaceholder, pwdInput, pwdConfirm, pwdLoading, showEncryptDialog, showPasswordDialog, handlePwdSubmit: _pwdSubmit, downloadNote, resetOnNoteChange } = useNoteEncrypt(currentNote, syncNoteInList, () => exportNoteAsImage())

// v21.85：保存前强制同步编辑器防抖窗口内的最新内容（回调注入模式同 v21.46 getEncryptPassword）
const ensureFreshContent = () => {
  if (editorRef.value && typeof editorRef.value.flushContent === 'function') {
    return editorRef.value.flushContent()
  }
  return null
}

const { saveStatus, markDirty, saveNote, saveBeforeSwitch, checkDraft, clearDraft, clearSaveState, saveConflict, syncBaselineContent, resetBaseline, handleKeydown, handleBeforeUnload, cleanupTimers } = useAutoSave(currentNote, currentTagInput, isDirty, applySavedToLists, () => encryptPassword.value, ensureFreshContent)

const { fileInput, handleImportFile: _import } = useNoteImport()

// ---- 笔记正文消毒 hook 已迁至 @/utils/sanitize（幂等注册）----

const sanitizedContent = computed(() => sanitizeNoteHtml(currentNote.value?.content))

// 编辑内预览（v21.52 P7 审计修复）：此前 v-html="currentNote.content" 直接渲染
// 未经 DOMPurify 的编辑中内容（与 IndexedDB 草稿同源），恶意 HTML 有 DOM XSS 风险。
// 统一走与正常查看一致的 sanitizer。
const previewSanitizedContent = computed(() => sanitizedContent.value)

// 2.4.0 阅读态大纲：仅从已消毒 HTML 提取标题，点击按索引滚动到对应 h1~h3。
// 2.8.1-6 编辑态亦支持右侧大纲展示与跳转，显隐由编辑栏大纲按钮控制并记忆偏好。
const EDIT_OUTLINE_STORAGE_KEY = 'sn_edit_outline_open'
function readStoredEditOutlineOpen() {
  try {
    return localStorage.getItem(EDIT_OUTLINE_STORAGE_KEY) === '1'
  } catch {
    return false
  }
}
const editOutlineOpen = ref(readStoredEditOutlineOpen())
function toggleEditOutline() {
  editOutlineOpen.value = !editOutlineOpen.value
  try {
    localStorage.setItem(EDIT_OUTLINE_STORAGE_KEY, editOutlineOpen.value ? '1' : '0')
  } catch { /* ignore */ }
}

const noteOutline = computed(() => extractNoteOutline(sanitizedContent.value))

function scrollToOutlineHeading(index) {
  if (editMode.value && !previewMode.value) {
    editorRef.value?.scrollToHeading?.(index, 'h1, h2, h3', false)
    return
  }
  const root = editMode.value && previewMode.value ? notePreviewContentRef.value : viewContentRef.value
  if (!root) return
  const headings = root.querySelectorAll('h1, h2, h3')
  const target = headings[index]
  if (target) target.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

// 2.8.1 思维导图节点右键/定位跳转到文档对应标题（支持 h1~h6，根节点 -1 回到顶部，并短暂高亮提示）
function scrollToMindmapHeading(index) {
  if (editMode.value && !previewMode.value) {
    editorRef.value?.scrollToHeading?.(index, 'h1, h2, h3, h4, h5, h6', true)
    return
  }
  const root = editMode.value && previewMode.value ? notePreviewContentRef.value : viewContentRef.value
  if (!root) return
  if (typeof index !== 'number' || index < 0) {
    root.scrollTo({ top: 0, behavior: 'smooth' })
    return
  }
  const headings = root.querySelectorAll('h1, h2, h3, h4, h5, h6')
  const target = headings[index]
  if (!target) return
  target.scrollIntoView({ behavior: 'smooth', block: 'start' })
  target.classList.remove('sn-heading-jump-flash')
  void target.offsetWidth
  target.classList.add('sn-heading-jump-flash')
  setTimeout(() => target.classList.remove('sn-heading-jump-flash'), 1600)
}

// 2.6.3 阅读态双滚动：大纲滚动条滚动时显示，停止 3 秒后隐藏。
const outlineScrolling = ref(false)
let outlineScrollTimer = null

function onOutlineScroll() {
  outlineScrolling.value = true
  if (outlineScrollTimer) clearTimeout(outlineScrollTimer)
  outlineScrollTimer = setTimeout(() => {
    outlineScrolling.value = false
    outlineScrollTimer = null
  }, 3000)
}

function onOutlineWheel(e) {
  const el = e.currentTarget
  if (!el) return
  if (shouldBlockOutlineWheel(e.deltaY, el.scrollTop, el.clientHeight, el.scrollHeight)) {
    e.preventDefault()
  }
}

// v21.220：预览态代码块复制按钮——查看态（.view-content）与编辑内预览（.note-preview-content）
// 都是 v-html 静态渲染（无编辑器实例），内容每次变更后重挂（attachCodeCopyButtons 幂等去重）。
// 编辑态对应实现在 TiptapEditor 内 CodeBlockCopy 扩展（widget decoration），两态同款按钮同款交互。
const viewContentRef = ref(null)
const notePreviewContentRef = ref(null)

// ---- v2.7.5-2 阅读态 / 预览态页内查找 + 全局 Ctrl+F / Ctrl+H 接管 ----
const viewSearchOpen = ref(false)
const viewSearchBarRef = ref(null)
const viewSearchTargetEl = computed(() => {
  if (editMode.value && previewMode.value) return notePreviewContentRef.value
  if (!editMode.value) return viewContentRef.value
  return null
})
function closeViewSearch() {
  viewSearchOpen.value = false
}
function handleGlobalFindKeydown(e) {
  const mod = e.ctrlKey || e.metaKey
  if (!mod || e.altKey) return
  const k = (e.key || '').toLowerCase()
  if (k !== 'f' && k !== 'h') return
  if (!currentNote.value || isEncryptedLocked.value) return
  if (pwdDialogVisible.value || historyDialogVisible.value || shareDialogVisible.value || tagDialogVisible.value) return
  e.preventDefault()
  e.stopPropagation()
  if (editMode.value && !previewMode.value) {
    editorRef.value?.openSearchBar?.(k === 'h')
    return
  }
  viewSearchOpen.value = true
  nextTick(() => viewSearchBarRef.value?.focusInput?.())
}

// ---- 2.5.0 版本历史 ----
const historyDialogVisible = ref(false)
const mindmapDialogVisible = ref(false)
function openMindmapDialog() {
  if (!currentNote.value || isEncryptedLocked.value) return
  if (editMode.value && !previewMode.value) ensureFreshContent()
  if (!hasMindmapOutline(sanitizedContent.value)) {
    message.info('当前笔记暂无大纲标题', '添加标题（H1–H3）后即可生成思维导图')
    return
  }
  mindmapDialogVisible.value = true
}
// ---- 2.6.0 分享链接 ----
const shareDialogVisible = ref(false)

function onHistoryRestored(note) {
  if (!note || !currentNote.value) return
  currentNote.value = { ...currentNote.value, ...note }
  currentTagInput.value = splitTags(note.tags)
  applySavedToLists(note.id, note.title, note.content, note.tags, note.version, note.updated_at)
  resetBaseline()
  isDirty.value = false
  clearSaveState()
  tagStore.loadTags()
}

function attachPreviewCodeCopy() {
  nextTick(async () => {
    const viewEl = viewContentRef.value
    const previewEl = notePreviewContentRef.value
    if (!viewEl && !previewEl) return
    const { attachCodeCopyButtons } = await loadCodeCopyModule()
    attachCodeCopyButtons(viewEl)
    attachCodeCopyButtons(previewEl)
  })
}

watch(isDirty, (dirty) => {
  setEditorDirty(!!dirty)
}, { immediate: true })

watch([sanitizedContent, previewSanitizedContent], attachPreviewCodeCopy)

// 列表预览：FTS 搜索命中时渲染 <mark> 高亮片段（P2-2），否则用纯文本摘要
// v21.85：按 id+updated_at 记忆化——stripHtml 是全文 DOMParser 解析，
// 保存后列表重排重渲染时不再对每个可见项重复解析（内容变更必经保存，
// 保存必更新 updated_at，缓存键天然失效）
const previewCache = new Map()
function noteHighlight(note) {
  if (!note?.highlight) return ''
  const key = note.id + '|' + (note.updated_at || '') + '|H:' + note.highlight
  const hit = previewCache.get(key)
  if (hit !== undefined) return hit
  const html = sanitizeHighlight(note.highlight)
  if (previewCache.size >= 300) previewCache.clear()
  previewCache.set(key, html)
  return html
}

function notePreviewText(note) {
  if (!note) return ''
  const key = note.id + '|' + (note.updated_at || '') + '|P'
  const hit = previewCache.get(key)
  if (hit !== undefined) return hit
  const text = stripHtml(note.content)
  if (previewCache.size >= 300) previewCache.clear()
  previewCache.set(key, text)
  return text
}

// ---- 业务方法（组合 composables）----
// v21.86：当前选中文件夹为自定义文件夹时，新建笔记归属该文件夹；
// 'all'（全部笔记）与 'default'（我的笔记）均落默认文件夹
const createFolderParam = computed(() => {
  if (tagStore.activeTag) return null
  const v = folderStore.activeFolderId
  return typeof v === 'number' ? v : null
})

async function createNewNote() {
  // v21.106 P1-4：新建前保护正在编辑的笔记——此前直接覆盖 currentNote，
  // 未保存内容丢失；加密笔记无本地草稿即永久丢失。
  ensureFreshContent()
  if (isDirty.value && currentNote.value) {
    const saved = await saveBeforeSwitch(currentNote.value)
    if (!saved) return
  }
  // v21.107 P2-5：创建失败（_create 返回 null）直接返回——此前失败也会把
  // 当前预览中的笔记误切进编辑态
  const created = await _create(createFolderParam.value)
  if (!created) return
  resetBaseline(currentNote.value)
  isDirty.value = false
  editMode.value = true
  previewMode.value = false
  sidebarOpen.value = false
  clearSaveState()
}

function finishBatchImport(imported, { insertIntoList = false } = {}) {
  if (!Array.isArray(imported) || !imported.length) return
  if (insertIntoList) {
    const seen = new Set(notes.value.map(n => n?.id))
    for (const note of imported) {
      if (!note || seen.has(note.id)) continue
      insertNoteRespectingPin(notes.value, note)
      seen.add(note.id)
    }
    const newest = imported[imported.length - 1]
    currentNote.value = { ...newest }
    currentTagInput.value = splitTags(newest.tags)
  }
  total.value = Math.max(total.value + imported.length, notes.value.length)
  resetBaseline(currentNote.value)
  isDirty.value = false
  editMode.value = false
  sidebarOpen.value = false
  clearSaveState()
  folderStore.loadFolders()
  tagStore.loadTags().then((tags) => { allTags.value = [...tags] })
}

async function triggerImport() {
  if (!IS_DESKTOP) {
    fileInput.value?.click()
    return
  }
  // v2.7.3-2：桌面端改走 Wails 原生文件对话框，彻底规避 WebView2 <input type="file"> 关闭后 MoveFocus 闪退
  ensureFreshContent()
  if (isDirty.value && currentNote.value) {
    const saved = await saveBeforeSwitch(currentNote.value)
    if (!saved) return
  }
  const result = await importNotesNativeDesktop(tagStore.activeTag ? undefined : folderStore.listParam)
  if (!result || result.cancelled || !result.imported?.length) return
  finishBatchImport(result.imported, { insertIntoList: true })
}

async function handleImportFile(e) {
  // v21.106 P1-4：导入前同样先保存当前编辑内容（失败/放弃则中止导入并还原 file input）
  ensureFreshContent()
  if (isDirty.value && currentNote.value) {
    const saved = await saveBeforeSwitch(currentNote.value)
    if (!saved) {
      e.target.value = ''
      return
    }
  }
  // 导入失败（imported 为空）不得切换编辑态——此前无条件置 editMode=false，
  // 会把用户从编辑中的笔记踢出去；至少成功 1 篇才收口。
  //
  // ⭐ v21.213（211b 实机：导入的笔记一律落到「我的笔记」）：传入当前所在文件夹
  // `folderStore.listParam`（'all' 时为 undefined，正是「不指定文件夹」语义）。
  // 桌面端经 FormData 的 folder_id 落到 Go 侧；标签筛选态与桌面/列表页一致不指定文件夹（落默认「我的笔记」）。
  const result = await _import(e, notes, currentNote, currentTagInput, tagStore.activeTag ? undefined : folderStore.listParam)
  if (!result || !result.imported?.length) return
  finishBatchImport(result.imported)
}

async function selectNote(note) {
  if (isNoteDragClickSuppressed()) return
  // v21.85：先强制同步编辑器防抖窗口内的内容——刚输入就切换笔记时
  // isDirty 才能正确置位，切换前保存不漏最后几个字
  ensureFreshContent()
  if (isDirty.value && currentNote.value) {
    // v21.106 P1-1：saveBeforeSwitch 内部已按失败分类给出明确提示与「放弃/留下」选择，
    // 此处只负责阻止切换，不再叠加笼统的「请检查网络」文案
    const saved = await saveBeforeSwitch(currentNote.value)
    if (!saved) return
  }
  await _select(note)
  resetBaseline(currentNote.value)
  isDirty.value = false
  editMode.value = false
  if (isMobile.value) sidebarOpen.value = false
  clearSaveState()
  await checkDraft(note)
  maybeAutoPromptDecrypt()
}

function maybeAutoPromptDecrypt() {
  if (currentNote.value?.is_encrypted && !encryptUnlocked.value && !pwdDialogVisible.value) {
    showPasswordDialog('view')
  }
}

function handlePwdDialogCancel() {
  if (pwdDialogMode.value === 'view' && isEncryptedLocked.value && isMobile.value) {
    if (window.history.length > 1) {
      router.back()
    } else {
      router.replace('/notes-list')
    }
  }
}

function enterEditMode() { editMode.value = true; previewMode.value = false }

// ---- v2.7.2 Joplin 风格独立标签弹窗 ----
const tagDialogVisible = ref(false)
const tagSaving = ref(false)
const isEncryptedLocked = computed(() => !!(currentNote.value?.is_encrypted && !encryptUnlocked.value))

function openTagDialog() {
  if (!currentNote.value || isEncryptedLocked.value) return
  if (!tagStore.loaded) tagStore.loadTags()
  tagDialogVisible.value = true
}

async function handleTagDialogConfirm(nextTags) {
  if (!currentNote.value || isEncryptedLocked.value) {
    tagDialogVisible.value = false
    return
  }
  const normalized = Array.from(new Set((nextTags || []).map(t => String(t || '').trim()).filter(Boolean)))
  const nextCsv = normalized.join(', ')
  const prevCsv = currentTagInput.value.join(', ')
  if (nextCsv === prevCsv) {
    tagDialogVisible.value = false
    return
  }
  tagSaving.value = true
  try {
    currentTagInput.value = normalized
    currentNote.value.tags = nextCsv
    markDirty()
    await saveNote(false)
    await tagStore.loadTags()
    allTags.value = [...tagStore.tags]
    if (tagStore.activeTag && !normalized.includes(tagStore.activeTag)) {
      await loadNotes(searchQuery.value, tagStore.activeTag, listFolderParam.value)
    }
    tagDialogVisible.value = false
  } finally {
    tagSaving.value = false
  }
}

// v21.85：切预览前同步防抖窗口内容（编辑器随即被 v-if 卸载；
// 编辑器 onDestroy 亦会兜底 flush，此处保证预览读到的必然是最新内容）
function togglePreview() {
  if (!previewMode.value) ensureFreshContent()
  previewMode.value = !previewMode.value
}

async function quickEditNote(note) {
  await selectNote(note)
  editMode.value = true
  if (isMobile.value) sidebarOpen.value = false
}

async function removeNote() {
  if (!currentNote.value) return
  const noteId = currentNote.value.id
  const ok = await _remove(noteId)
  if (ok) {
    await clearDraft(noteId)
    await loadNotes(searchQuery.value, tagStore.activeTag, listFolderParam.value)
    await tagStore.loadTags()
    allTags.value = [...tagStore.tags]
    // v21.86：删除笔记影响文件夹计数（回收站不占 active 计数）
    folderStore.loadFolders()
    // v21.107 P2-4：删除当前笔记后清掉 URL 残留的 note_id（否则刷新重报错一次）
    if (route.query.note_id) {
      const q = { ...route.query }
      delete q.note_id
      delete q.edit
      router.replace({ query: q })
    }
  }
}

// 预览标题行【更多】下拉命令分发：加密/解密 → 置顶/取消置顶 → 移动到 → 复制到 → 历史版本 → 删除 → 下载 → 导出长图 → 分享链接
function handleViewAction(cmd) {
  if (cmd === 'encrypt') showEncryptDialog()
  else if (cmd === 'decrypt') showPasswordDialog('decrypt')
  else if (cmd === 'pin') togglePinNote(currentNote.value)
  else if (cmd === 'move' || cmd === 'copy') openFolderPicker(cmd)
  else if (cmd === 'history') historyDialogVisible.value = true
  else if (cmd === 'mindmap') openMindmapDialog()
  else if (cmd === 'share') shareDialogVisible.value = true
  else if (cmd === 'delete') confirmRemoveNote()
  else if (cmd === 'download') {
    // 加密且未解锁时，下载前需先验证密码（与旧版行为一致）
    if (currentNote.value?.is_encrypted && !encryptUnlocked.value) showPasswordDialog('download')
    else downloadNote()
  } else if (cmd === 'export-image') {
    // v2.2.2 导出长图：前端渲染需明文在内存，加密未解锁先走口令验证（image 分支解锁后回跳本函数）
    if (currentNote.value?.is_encrypted && !encryptUnlocked.value) showPasswordDialog('image')
    else exportNoteAsImage()
  }
}

// ---- v2.7.1 笔记置顶/取消置顶 ----
async function togglePinNote(target = currentNote.value) {
  if (!target) return
  const nextPinned = !target.is_pinned
  try {
    const { data } = await pinNote(target.id, nextPinned)
    const isPinned = !!data?.is_pinned
    const pinnedAt = data?.pinned_at ?? null
    const newVersion = data?.version
    if (currentNote.value && currentNote.value.id === target.id) {
      currentNote.value = {
        ...currentNote.value,
        is_pinned: isPinned,
        pinned_at: pinnedAt,
        ...(Number.isFinite(newVersion) ? { version: newVersion } : {})
      }
    }
    message.success(isPinned ? '已置顶' : '已取消置顶')
    await loadNotes(searchQuery.value, tagStore.activeTag, listFolderParam.value, { keepPinnedExpanded: true })
  } catch (e) {
    message.error(e?.response?.data?.error || '更新置顶状态失败')
  }
}

// ---- v2.7.1-2 PC 端笔记列表右键 & 预览页三个点统一菜单 ----
const noteCtx = ref({ visible: false, x: 0, y: 0, align: 'left', source: 'context', triggerEl: null, note: null })
const noteCtxUnlocked = computed(() => !!(
  noteCtx.value.note &&
  currentNote.value &&
  noteCtx.value.note.id === currentNote.value.id &&
  encryptUnlocked.value
))

function openNoteContextMenu(ev, note) {
  noteCtx.value = {
    visible: true,
    x: ev.clientX,
    y: ev.clientY,
    align: 'left',
    source: 'context',
    triggerEl: null,
    note
  }
}

function toggleViewMoreMenu(ev) {
  if (!currentNote.value) return
  if (noteCtx.value.visible && noteCtx.value.source === 'more') {
    closeNoteContextMenu()
    return
  }
  const btn = ev.currentTarget
  const rect = btn.getBoundingClientRect()
  noteCtx.value = {
    visible: true,
    x: rect.right,
    y: rect.bottom + 6,
    align: 'right',
    source: 'more',
    triggerEl: btn,
    note: currentNote.value
  }
}

function closeNoteContextMenu() {
  noteCtx.value = { visible: false, x: 0, y: 0, align: 'left', source: 'context', triggerEl: null, note: null }
}

async function handleNoteContextCommand(cmd, note) {
  if (!note) return
  if (cmd === 'pin') {
    await togglePinNote(note)
    return
  }
  if (!currentNote.value || currentNote.value.id !== note.id) {
    await selectNote(note)
    if (!currentNote.value || currentNote.value.id !== note.id) return
  }
  handleViewAction(cmd)
}

function isLastPinnedIndex(idx) {
  return !!(displayedNotes.value[idx]?.is_pinned && idx < displayedNotes.value.length - 1 && !displayedNotes.value[idx + 1]?.is_pinned)
}

function isPinnedToggleAfterIndex(idx) {
  if (!showPinnedToggle.value) return false
  const list = displayedNotes.value
  if (!list[idx]?.is_pinned) return false
  return idx === list.length - 1 || !list[idx + 1]?.is_pinned
}

// ---- v2.7.2 PC 端笔记长按拖拽跨文件夹移动 ----
function onNoteItemMouseDown(ev, note) {
  startNoteDragMouseDown(ev, note, {
    disabled: isMobile.value,
    onDrop: handleDragMoveNote
  })
}

async function handleDragMoveNote(note, folderId) {
  if (!note) return
  if (folderId !== null && folderId !== undefined) {
    const target = folderStore.folders.find(x => x.id === folderId)
    if (target && folderStore.isFolderLocked(target)) {
      folderSecurity.openUnlock(target, () => {
        handleDragMoveNote(note, folderId)
      })
      return
    }
  }
  if (currentNote.value?.id === note.id && isDirty.value) {
    ensureFreshContent()
    const saved = await saveBeforeSwitch(currentNote.value)
    if (!saved) return
  }
  try {
    const resp = await moveNoteToFolder(note.id, folderId)
    message.success('笔记移动成功')
    if (currentNote.value && currentNote.value.id === note.id) {
      const newVersion = resp?.data?.version
      currentNote.value = {
        ...currentNote.value,
        folder_id: folderId,
        ...(Number.isFinite(newVersion) ? { version: newVersion } : {})
      }
    }
    const cur = folderStore.activeFolderId
    if (!tagStore.activeTag && cur !== 'all') {
      const movedAway = cur === 'default' ? folderId !== null : cur !== folderId
      if (movedAway && currentNote.value?.id === note.id) currentNote.value = null
    }
    await loadNotes(searchQuery.value, tagStore.activeTag, listFolderParam.value)
    folderStore.loadFolders()
    tagStore.loadTags()
  } catch (e) {
    message.error(e?.response?.data?.error || '移动失败')
  }
}

const activeFolderBreadcrumb = computed(() => {
  if (tagStore.activeTag) return `标签：${tagStore.activeTag}`
  if (typeof folderStore.activeFolderId !== 'number') return ''
  const path = folderStore.folderBreadcrumb(folderStore.activeFolderId)
  return path && path.includes(' / ') ? path : ''
})

// ---- v2.2.2 导出为长图 ----
// 纯前端渲染（离屏海报 → SnapDOM → PNG），不落盘、不占配额、不进备份

/**
 * 采集预览态实测宽度（v2.2.2 R3）：表格每列宽 / 每张图宽 / 正文容器宽。
 * 用途：海报固定 800px 宽，需按「预览 → 海报」的宽度比例等比投影，
 * 否则未拖过的表格列（只有 min-width，靠剩余空间撑开）在海报里会塌成竖排单字，
 * 图片也会因相对占比变化而显得变大（用户 R2 fpk 实测反馈）。
 * 匹配口径：两处容器内的表格/图片均来自同一份消毒后内容，文档顺序一一对应。
 * @returns {{contentWidth:number, tables:number[][], images:number[]}|null}
 */
function collectPreviewMetrics() {
  const el = viewContentRef.value
  if (!el || !el.clientWidth) return null
  // 注意：tables/images 数组**按文档顺序保留占位**（量测不到写 null），
  // 与海报容器一一对应；此处不可 filter 掉无效项，否则索引错位会把宽度套到别的表上。
  const tables = Array.from(el.querySelectorAll('table'))
    .map((t) => {
      const row = t.querySelector('tr')
      if (!row) return null
      const w = Array.from(row.children).map((c) => c.getBoundingClientRect().width)
      return w.length && w.every((n) => n > 0) ? w : null
    })
  const images = Array.from(el.querySelectorAll('img')).map((i) => i.getBoundingClientRect().width)
  return { contentWidth: el.clientWidth, tables, images }
}

async function exportNoteAsImage() {
  if (!currentNote.value?.content) {
    message.warning('笔记内容为空，无需导出')
    return
  }
  const loading = ElLoading.service({
    lock: true,
    text: '正在生成长图，长笔记可能需要几秒…',
    background: 'rgba(0, 0, 0, 0.35)'
  })
  try {
    // 确保预览 DOM 已按最新内容渲染后再量测（加密笔记口令解锁后内容刚注入）
    await nextTick()
    const previewMetrics = collectPreviewMetrics()
    const r = await exportNotePoster(currentNote.value, { previewMetrics })
    if (r.sizeMB > 20) message.success(`长图已导出（${r.sizeMB} MB，文件较大）`)
    else message.success(`长图已导出：${r.filename}`)
    // 捕获警告（如分窗降级、图片占位）仅记控制台，不产出半截图口径由失败分支兜底
    if (r.warnings.length) console.warn('[notePoster] capture warnings:', r.warnings)
  } catch (e) {
    console.error('[notePoster] export failed:', e)
    const msg = String(e?.message || '')
    message.error(
      msg.includes('CompressionStream')
        ? '当前浏览器内核较旧，不支持长图分窗编码，请升级浏览器后重试'
        : '导出长图失败，请重试'
    )
  } finally {
    loading.close()
  }
}

// ---- v21.87 移动到/复制到 ----
const folderPickerVisible = ref(false)
const folderPickerTitle = ref('')
const folderPickerLoading = ref(false)
let folderPickMode = 'move' // move | copy

function openFolderPicker(mode) {
  folderPickMode = mode
  folderPickerTitle.value = mode === 'move' ? '移动到' : '复制到'
  folderPickerVisible.value = true
}

async function handleFolderPick(folderId) {
  if (!currentNote.value) return
  // v2.3.0：目标是锁定文件夹时先解锁，取消则不移动/复制
  if (folderId !== null && folderId !== undefined) {
    const target = folderStore.folders.find(x => x.id === folderId)
    if (target && folderStore.isFolderLocked(target)) {
      folderSecurity.openUnlock(target, () => {
        folderPickerVisible.value = false
        handleFolderPick(folderId)
      })
      return
    }
  }
  const id = currentNote.value.id
  folderPickerLoading.value = true
  try {
    if (folderPickMode === 'move') {
      // P2 批次1（§57）：移动推进服务端 version——同步响应中的新 version，
      // 避免持有该笔记编辑态时下次保存用旧基点误报 409
      const resp = await moveNoteToFolder(id, folderId)
      message.success('移动成功')
      // v21.107 P1-7：同步当前笔记归属——此前不更新，再次打开「移动到/复制到」
      // 弹框默认勾选的还是旧文件夹，movedAway 判断也基于过期值
      if (currentNote.value && currentNote.value.id === id) {
        const newVersion = resp?.data?.version
        currentNote.value = {
          ...currentNote.value,
          folder_id: folderId,
          ...(Number.isFinite(newVersion) ? { version: newVersion } : {})
        }
      }
      // 笔记被移出当前文件夹视图 → 清除当前选中（回到欢迎页）
      const cur = folderStore.activeFolderId
      if (cur !== 'all') {
        const movedAway = cur === 'default' ? folderId !== null : cur !== folderId
        if (movedAway) currentNote.value = null
      }
    } else {
      await copyNoteToFolder(id, folderId)
      message.success('复制成功')
    }
    folderPickerVisible.value = false
    await loadNotes(searchQuery.value, tagStore.activeTag, listFolderParam.value)
    folderStore.loadFolders()
    tagStore.loadTags()
  } catch (e) {
    message.error(e.response?.data?.error || (folderPickMode === 'move' ? '移动失败' : '复制失败'))
  } finally {
    folderPickerLoading.value = false
  }
}

// 下拉菜单内不便嵌套 popconfirm，删除确认改为弹窗
async function confirmRemoveNote() {
  const ok = await message.confirm('确定删除这个笔记吗？', {
    title: '删除笔记',
    confirmButtonText: '删除',
    cancelButtonText: '取消',
    type: 'warning',
    danger: true
  })
  if (ok) removeNote()
}


async function handlePwdSubmit() {
  await _pwdSubmit(enterEditMode)
}

function loadAllNotes() { router.push('/notes-list') }

// ---- 生命周期 ----
// v21.106 P1-3：跨路由离开统一为「先保存再离开」——与应用内切换笔记同策略
// （此前只弹「未保存确定离开吗」、确认即丢弃，与 selectNote 的切换前保存双标）。
// saveBeforeSwitch 成功→直接放行；失败→其内部已弹分类原因 +「放弃并继续/留下重试」，
// 用户选择留下则取消导航。
onBeforeRouteLeave(async (to, from, next) => {
  if (!currentNote.value) return next()
  ensureFreshContent()
  if (!isDirty.value) return next()
  const ok = await saveBeforeSwitch(currentNote.value)
  return ok ? next() : next(false)
})

const notesRootRef = ref(null)
let stopAutoContrast = null
let stopSyncRefresh = null

onMounted(async () => {
  checkMobile()
  window.addEventListener('resize', checkMobile)
  window.addEventListener('keydown', handleKeydown)
  window.addEventListener('keydown', handleGlobalFindKeydown, true)
  window.addEventListener('beforeunload', handleBeforeUnload)
  // v21.104（方案 C）：目标笔记与文件夹/列表/标签并行加载，消除「欢迎回来」空态闪现。
  // openingNote 初值已按 route.query.note_id 置位；此处并行发起，finally 统一收口防骨架屏卡死。
  const noteId = route.query.note_id
  try {
    await Promise.all([
      noteId ? openNoteFromQuery(noteId) : Promise.resolve(null),
      folderStore.loadFolders(),
      loadNotes('', tagStore.activeTag, listFolderParam.value),
      tagStore.loadTags().then((tags) => { allTags.value = [...tags] })
    ])
  } finally {
    openingNote.value = false
  }
  // v21.107 P2-4：深链指向不存在/已删笔记——打开失败时清掉 URL 残留，避免停在错误态链接上
  if (noteId && !currentNote.value) {
    const q = { ...route.query }
    delete q.note_id
    delete q.edit
    router.replace({ query: q })
  }
  // v21.107 P1-11：?edit=1 意图参数（移动端列表「新建笔记」直达编辑态，与 PC 行为对齐）
  if (currentNote.value && route.query.edit === '1') {
    editMode.value = true
    previewMode.value = false
    const q = { ...route.query }
    delete q.edit
    router.replace({ query: q })
  }
  // v21.106 P1-8：深链/移动端入口同样触发草稿恢复提示
  // （此前 checkDraft 仅挂在 selectNote 上，从 /notes-list 点卡片或 ?note_id= 直达永不提示）
  if (noteId && currentNote.value && String(currentNote.value.id) === String(noteId)) {
    resetBaseline(currentNote.value)
    await checkDraft(currentNote.value)
    maybeAutoPromptDecrypt()
  }
  // v21.118 评审修复（问题①）：暗色下按 WCAG 4.5:1 保色相提亮低对比文字（仅显示层，不改存储/导出）
  await nextTick()
  stopAutoContrast = installAutoContrast(notesRootRef.value)
  // v21.153（R-1 通知接线）：桌面后台同步每完成一轮 → 重载列表与文件夹。
  // 背景：首登自动 Bootstrap 换库完成后前端零通知，列表/侧栏停留空态直到重启（192 真机实证）。
  // isDirty 时跳过本轮避免打断编辑（下一轮自然补上）；Web 构建下 install 内部自guards。
  if (IS_DESKTOP) {
    stopSyncRefresh = installSyncRefreshPolling(() => {
      if (isDirty.value) return
      folderStore.loadFolders()
      tagStore.loadTags()
      // Wave 2 (W2-F5)：已续载多页时不强行打回第 1 页（仅首页态全量刷新）
      if (notes.value.length <= 20) {
        loadNotes(searchQuery.value, tagStore.activeTag, listFolderParam.value)
      }
    })
  }
})

onUnmounted(() => {
  window.removeEventListener('resize', checkMobile)
  window.removeEventListener('keydown', handleKeydown)
  window.removeEventListener('keydown', handleGlobalFindKeydown, true)
  window.removeEventListener('beforeunload', handleBeforeUnload)
  if (stopAutoContrast) { stopAutoContrast(); stopAutoContrast = null }
  if (stopSyncRefresh) { stopSyncRefresh(); stopSyncRefresh = null }
  if (outlineScrollTimer) { clearTimeout(outlineScrollTimer); outlineScrollTimer = null }
  // 2.6.7：离开笔记页时清除文件夹蓝点提示，避免残留在左侧列表
  folderStore.setNoteFolderHint(null)
  cleanupTimers()
})

watch(() => route.query.note_id, async (newId) => {
  if (!newId) return
  if (currentNote.value && String(newId) === String(currentNote.value.id)) return
  // v21.106 P1-2：同路由 query 变更不会触发 onBeforeRouteLeave，此前 watch 直接
  // openNoteFromQuery 覆盖 currentNote——浏览器前进/后退/改地址栏切换笔记会
  // 静默丢弃未保存内容。统一补「先保存后切换」；用户选择留下时把 URL 拨回当前笔记。
  ensureFreshContent()
  if (isDirty.value && currentNote.value) {
    const saved = await saveBeforeSwitch(currentNote.value)
    if (!saved) {
      router.replace({ query: { ...route.query, note_id: String(currentNote.value.id) } })
      return
    }
  }
  await nextTick()
  openingNote.value = true
  try {
    await Promise.all([
      openNoteFromQuery(newId),
      loadNotes(searchQuery.value, tagStore.activeTag, listFolderParam.value),
      tagStore.loadTags().then((tags) => { allTags.value = [...tags] })
    ])
  } finally {
    openingNote.value = false
  }
  clearSaveState()
  // v21.106 P1-8：URL 直达路径同样触发草稿恢复提示
  if (currentNote.value && String(currentNote.value.id) === String(newId)) {
    resetBaseline(currentNote.value)
    await checkDraft(currentNote.value)
    maybeAutoPromptDecrypt()
  }
})

// v21.106 P1-1：409 冲突处理对话框——自动保存撞冲突后重试必再失败（本地 version 过期），
// 给用户一条明确出路：「重新加载服务器版本」（拉最新数据，未保存内容经本地草稿可恢复；
// 加密笔记无草稿则明示将丢失）或「继续编辑」（暂停自动保存，Ctrl+S 仍可手动重试）。
watch(saveConflict, (v) => {
  if (!v || !currentNote.value) return
  const enc = !!currentNote.value.is_encrypted
  ElMessageBox.confirm(
    enc
      ? '该笔记已在其他设备被修改，本地改动无法保存（继续重试也会冲突）。加密笔记没有本地草稿：重新加载将丢失当前未保存内容。'
      : '该笔记已在其他设备被修改，本地改动无法保存（继续重试也会冲突）。选择「重新加载」将获取服务器最新版本，你的未保存内容保留在本地草稿中，加载后可选择恢复。',
    '保存冲突',
    { confirmButtonText: '重新加载服务器版本', cancelButtonText: '继续编辑', type: 'warning' }
  ).then(async () => {
    saveConflict.value = false
    isDirty.value = false
    editMode.value = false
    const id = currentNote.value.id
    await _select(currentNote.value)
    if (currentNote.value && String(currentNote.value.id) === String(id)) {
      resetBaseline(currentNote.value)
      if (!currentNote.value.is_encrypted) await checkDraft(currentNote.value)
    }
  }).catch(() => { /* 继续编辑：自动保存已暂停，Ctrl+S 可再次尝试并重新弹出处理对话框 */ })
})

// 2.6.7：全部笔记视图选中笔记 → 把其归属文件夹写入 folderStore，供左侧文件夹列表显示蓝点。
// 仅 UI 提示，不改数据；取消选中（currentNote 置空）时写入 null 使蓝点消失。
watch(currentNote, (note) => {
  folderStore.setNoteFolderHint(resolveNoteFolderHint(note))
}, { immediate: true })

// v21.86：切换文件夹 → 按当前文件夹重新拉取笔记列表（搜索词与标签条件保留）
watch(() => folderStore.activeFolderId, async () => {
  await loadNotes(searchQuery.value, tagStore.activeTag, listFolderParam.value)
})

// v2.7.2：左侧标签栏切换筛选标签 → 重置置顶折叠并按全库可见笔记筛选
watch(() => tagStore.activeTag, async (nextTag) => {
  activeTag.value = nextTag || ''
  await loadNotes(searchQuery.value, nextTag, listFolderParam.value)
})

// v2.7.2：标签重命名/删除后同步刷新列表与当前打开笔记的标签展示
watch(() => tagStore.tagRefreshTick, async () => {
  allTags.value = [...tagStore.tags]
  await loadNotes(searchQuery.value, tagStore.activeTag, listFolderParam.value)
  if (currentNote.value && !isDirty.value) {
    try {
      const { data } = await getNote(currentNote.value.id)
      if (currentNote.value && currentNote.value.id === data.id) {
        currentNote.value = {
          ...currentNote.value,
          tags: data.tags,
          version: data.version
        }
        currentTagInput.value = splitTags(data.tags)
        resetBaseline(currentNote.value)
      }
    } catch { /* ignore */ }
  }
})

// v2.3.0：文件夹加密/解密/解锁后刷新列表与标签（锁定笔记立即从「全部笔记」消失）
watch(() => folderStore.notesRefreshTick, async () => {
  await loadNotes(searchQuery.value, tagStore.activeTag, listFolderParam.value)
  await tagStore.loadTags()
  allTags.value = [...tagStore.tags]
})

// v2.3.0：正在查看的笔记所属文件夹被锁定 → 立即关闭，避免继续展示已隐藏内容
watch(() => folderStore.lockSignal, (sig) => {
  if (!sig || !currentNote.value) return
  if (String(currentNote.value.folder_id ?? '') !== String(sig.folderId)) return
  isDirty.value = false
  editMode.value = false
  currentNote.value = null
  clearSaveState()
  message.warning('该文件夹已加密，当前笔记已关闭')
})

// v21.88：移动端 LOGO/便签点击（homeTick 自增）→ 关闭当前打开的笔记回到列表态。
// 复用 selectNote 的切换前保存逻辑（isDirty 时先保存，失败则阻止关闭防丢数据）。
watch(() => folderStore.homeTick, async () => {
  if (!currentNote.value) return
  ensureFreshContent()
  if (isDirty.value) {
    // v21.106 P1-1：saveBeforeSwitch 内部已分类提示并给用户「放弃/留下」选择
    const saved = await saveBeforeSwitch(currentNote.value)
    if (!saved) return
  }
  isDirty.value = false
  editMode.value = false
  currentNote.value = null
  clearSaveState()
})

watch(() => currentNote.value?.id, () => {
  viewSearchOpen.value = false
  resetOnNoteChange()
  outlineScrolling.value = false
  if (outlineScrollTimer) { clearTimeout(outlineScrollTimer); outlineScrollTimer = null }
})

watch([editMode, previewMode], () => {
  viewSearchOpen.value = false
})

  return {
    router, route, folderStore, folderSecurity, tagStore, customFolders,
    currentNote, currentTagInput, editMode, previewMode, isMobile, sidebarOpen, sidebarCollapsed,
    imageViewerVisible, imageViewerList, imageViewerIndex, openingNote, editorRef,
    checkMobile, openImageViewer, onPreviewCheckboxToggle,
    noteSidebarWidth, persistNoteSidebarWidth,
    notes, displayedNotes, recentNotes, loading, listError, loadingMore, total, pinnedTotal, effectivePinnedTotal, pinnedExpanded, showPinnedToggle, togglePinnedExpanded, hasMore, loadMoreNotes, loadNotes, loadTags,
    noteListRef, onListScroll,
    searchQuery, activeTag, allTags, showShortQueryHint, debouncedSearch,
    isDirty, encryptUnlocked, encryptPassword, isEncryptedLocked, pwdDialogVisible, pwdDialogMode, pwdDialogTitle,
    pwdPlaceholder, pwdInput, pwdConfirm, pwdLoading, showEncryptDialog, showPasswordDialog, downloadNote,
    resetOnNoteChange, ensureFreshContent,
    saveStatus, markDirty, saveBeforeSwitch, checkDraft, clearDraft, clearSaveState, saveConflict,
    syncBaselineContent, resetBaseline, handleKeydown, handleBeforeUnload, cleanupTimers,
    fileInput, sanitizedContent, previewSanitizedContent,
    noteOutline, editOutlineOpen, toggleEditOutline, scrollToOutlineHeading, scrollToMindmapHeading, outlineScrolling, onOutlineScroll, onOutlineWheel,
    historyDialogVisible, onHistoryRestored,
    mindmapDialogVisible, openMindmapDialog,
    shareDialogVisible,
    tagDialogVisible, tagSaving, openTagDialog, handleTagDialogConfirm,
    viewContentRef, notePreviewContentRef, viewSearchOpen, viewSearchBarRef, viewSearchTargetEl, closeViewSearch, noteHighlight, notePreviewText,
    createNewNote, triggerImport, handleImportFile, selectNote, enterEditMode, togglePreview, quickEditNote,
    removeNote, handleViewAction, togglePinNote, exportNoteAsImage,
    noteCtx, noteCtxUnlocked, openNoteContextMenu, toggleViewMoreMenu, closeNoteContextMenu, handleNoteContextCommand,
    isLastPinnedIndex, isPinnedToggleAfterIndex, onNoteItemMouseDown, activeFolderBreadcrumb,
    folderPickerVisible, folderPickerTitle, folderPickerLoading, handleFolderPick,
    confirmRemoveNote, handlePwdSubmit, handlePwdDialogCancel, loadAllNotes, notesRootRef
  }
}
