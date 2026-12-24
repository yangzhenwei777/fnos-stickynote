/**
 * useNoteAttachments.js — NotesView 当前笔记附件编排：
 * - 上传队列 + 笔记切换防误插守卫（{ noteId, sessionGen }）
 * - 阅读态 / 预览态内联胶囊 DOM 增强 + ⋮ 更多菜单
 * - 当前笔记附件列表弹窗（合并当前正文实时胶囊 + 服务端 ref_count）
 * - 只读预览中心弹窗状态与永久删除（含 409 跨笔记引用二次确认）
 * - provide(ATTACHMENT_ACTIONS_KEY) 供 TiptapEditor / EditorToolbar / AttachmentChipView / NoteHistoryDialog 共享
 */
import { ref, computed, watch, nextTick, provide, onBeforeUnmount } from 'vue'
import { listNoteAttachments, deleteAttachment } from '@/api/attachments'
import {
  extractAttachmentsFromHtml,
  removeAttachmentRefsFromHtml,
  updateAttachmentDisplayInHtml,
  buildAttachmentCapsuleHtml,
  hydrateAttachmentCapsules,
  triggerAttachmentDownload,
  toAttachmentDownloadUrl,
  formatAttachmentSize,
  getAttachmentTypeLabel,
  extractFilenameFromUploadUrl
} from '@/utils/attachments'
import {
  useAttachmentUploadQueue,
  ATTACHMENT_ACTIONS_KEY
} from '@/composables/useAttachmentUploadQueue'
import { message } from '@/utils/message'

export function useNoteAttachments({
  currentNote,
  editMode,
  previewMode,
  isEncryptedLocked,
  editorRef,
  viewContentRef,
  notePreviewContentRef,
  sanitizedContent,
  previewSanitizedContent,
  markDirty
}) {
  const sessionGen = ref(0)

  // 只读预览中心
  const previewVisible = ref(false)
  const previewAttachment = ref(null)

  // 当前笔记附件弹窗
  const dialogVisible = ref(false)
  const dialogLoading = ref(false)
  const serverAttachments = ref([])

  // 阅读态 / 编辑内预览态胶囊 ⋮ 菜单
  const readMenu = ref({
    visible: false,
    left: 0,
    top: 0,
    meta: null
  })

  function openPreview(meta) {
    if (!meta || !(meta.src || meta.url)) return
    previewAttachment.value = meta
    previewVisible.value = true
  }

  function closeReadMenu() {
    if (!readMenu.value.visible) return
    readMenu.value = { visible: false, left: 0, top: 0, meta: null }
    detachReadMenuListeners()
  }

  function onDocMousedown(e) {
    if (!readMenu.value.visible) return
    const t = e.target
    if (t instanceof Element && t.closest('.sn-att-read-menu, .sn-att-more')) return
    closeReadMenu()
  }

  function onDocKeydown(e) {
    if (e.key === 'Escape') closeReadMenu()
  }

  function attachReadMenuListeners() {
    document.addEventListener('mousedown', onDocMousedown, true)
    document.addEventListener('keydown', onDocKeydown, true)
    window.addEventListener('scroll', closeReadMenu, true)
  }

  function detachReadMenuListeners() {
    document.removeEventListener('mousedown', onDocMousedown, true)
    document.removeEventListener('keydown', onDocKeydown, true)
    window.removeEventListener('scroll', closeReadMenu, true)
  }

  function openReadMenu(meta, event) {
    const btn = event?.currentTarget
    const rect = btn?.getBoundingClientRect?.()
    const vw = window.innerWidth || 1024
    const vh = window.innerHeight || 768
    const menuW = 168
    const menuH = 228
    const left = rect
      ? Math.min(Math.max(8, rect.right - menuW), vw - menuW - 8)
      : Math.min(Math.max(8, (event?.clientX || 16) - menuW), vw - menuW - 8)
    const top = rect
      ? (rect.bottom + menuH + 8 > vh ? Math.max(8, rect.top - menuH - 4) : rect.bottom + 4)
      : Math.min(Math.max(8, event?.clientY || 16), vh - menuH - 8)
    readMenu.value = {
      visible: true,
      left: Math.round(left),
      top: Math.round(top),
      meta
    }
    attachReadMenuListeners()
  }

  function insertUploadedIntoCurrentNote(uploaded) {
    if (!currentNote.value || !uploaded?.src) return
    if (editMode.value && !previewMode.value && editorRef.value?.editor) {
      editorRef.value.editor.chain().focus().insertAttachment(uploaded).run()
      markDirty()
      return
    }
    const capsule = buildAttachmentCapsuleHtml(uploaded, { defaultForNew: true })
    if (!capsule) return
    currentNote.value.content = `${currentNote.value.content || ''}<p>${capsule}</p>`
    markDirty()
  }

  const uploadQueue = useAttachmentUploadQueue({
    concurrency: 2,
    getActiveContext: () => ({
      noteId: currentNote.value?.id ?? null,
      sessionGen: sessionGen.value
    }),
    onInsertAttachment: insertUploadedIntoCurrentNote
  })

  const htmlAttachments = computed(() => {
    if (!currentNote.value || isEncryptedLocked.value) return []
    return extractAttachmentsFromHtml(currentNote.value.content || '')
  })

  const noteAttachments = computed(() => {
    if (!currentNote.value || isEncryptedLocked.value) return []
    const byFilename = new Map()
    for (const item of serverAttachments.value) {
      if (item.filename) byFilename.set(item.filename, item)
    }
    return htmlAttachments.value.map((item) => {
      const srv = item.filename ? byFilename.get(item.filename) : null
      if (!srv) return item
      return {
        ...item,
        ref_count: srv.ref_count ?? item.ref_count,
        created_at: srv.created_at || item.created_at,
        size: item.size || srv.size
      }
    })
  })

  const noteAttachmentCount = computed(() => noteAttachments.value.length)

  async function refreshServerAttachments() {
    const id = currentNote.value?.id
    if (!id || isEncryptedLocked.value) {
      serverAttachments.value = []
      return
    }
    dialogLoading.value = true
    try {
      serverAttachments.value = await listNoteAttachments(id)
    } catch {
      serverAttachments.value = []
    } finally {
      dialogLoading.value = false
    }
  }

  function openAttachmentsDialog() {
    if (!currentNote.value || isEncryptedLocked.value) return
    dialogVisible.value = true
    refreshServerAttachments()
  }

  function removeAttachmentRefFromCurrentNote(meta) {
    if (!currentNote.value || !meta) return false
    const target = meta.filename || extractFilenameFromUploadUrl(meta.src)
    if (!target) return false
    if (editMode.value && !previewMode.value && editorRef.value?.editor) {
      const ed = editorRef.value.editor
      const positions = []
      ed.state.doc.descendants((node, pos) => {
        if (node.type.name === 'attachment') {
          const fn = extractFilenameFromUploadUrl(node.attrs?.src || '')
          if (fn === target) positions.push({ from: pos, to: pos + node.nodeSize })
        }
      })
      if (positions.length) {
        const tr = ed.state.tr
        for (let i = positions.length - 1; i >= 0; i--) {
          tr.delete(positions[i].from, positions[i].to)
        }
        ed.view.dispatch(tr)
        markDirty()
        return true
      }
    }
    const nextHtml = removeAttachmentRefsFromHtml(currentNote.value.content || '', target)
    if (nextHtml !== currentNote.value.content) {
      currentNote.value.content = nextHtml
      markDirty()
      return true
    }
    return false
  }

  async function handleRemoveRef(meta) {
    const removed = removeAttachmentRefFromCurrentNote(meta)
    if (removed) {
      message.info('已移除附件引用（文件仍保留在服务器）')
    }
  }

  async function permanentDeleteAttachment(meta) {
    if (!meta) return false
    const filename = meta.filename || extractFilenameFromUploadUrl(meta.src)
    if (!filename) return false
    const ok = await message.confirm(
      `确定永久删除附件「${meta.name}」吗？删除后磁盘文件将无法恢复。`,
      {
        title: '永久删除附件',
        confirmButtonText: '永久删除',
        cancelButtonText: '取消',
        type: 'warning',
        danger: true
      }
    )
    if (!ok) return false

    const noteId = currentNote.value?.id ?? null
    try {
      await deleteAttachment(filename, { excludeNoteId: noteId, force: false })
    } catch (err) {
      if (err?.response?.status === 409) {
        const refCount = Number(err.response?.data?.ref_count || 0)
        const refHint = refCount > 0
          ? `该附件还被其他 ${refCount} 篇笔记引用，强制删除将导致这些笔记中的附件失效。确定仍要强制删除吗？`
          : '该附件仍被其他笔记引用，确定仍要强制删除吗？'
        const forceOk = await message.confirm(refHint, {
          title: '附件仍被其他笔记引用',
          confirmButtonText: '强制删除',
          cancelButtonText: '取消',
          type: 'warning',
          danger: true
        })
        if (!forceOk) return false
        try {
          await deleteAttachment(filename, { excludeNoteId: noteId, force: true })
        } catch (err2) {
          message.error(err2?.response?.data?.error || '永久删除附件失败')
          return false
        }
      } else if (err?.response?.status !== 404) {
        message.error(err?.response?.data?.error || '永久删除附件失败')
        return false
      }
    }

    removeAttachmentRefFromCurrentNote(meta)
    serverAttachments.value = serverAttachments.value.filter((a) => a.filename !== filename)
    message.success('附件已永久删除')
    return true
  }

  async function copyText(val, okMsg) {
    try {
      if (navigator?.clipboard?.writeText) {
        await navigator.clipboard.writeText(val)
        message.success(okMsg)
        return
      }
    } catch { /* fallback */ }
    message.info(val)
  }

  async function runReadMenuAction(cmd) {
    const meta = readMenu.value.meta
    closeReadMenu()
    if (!meta) return
    if (cmd === 'collapse' || cmd === 'expand') {
      if (!currentNote.value || isEncryptedLocked.value) return
      const nextDisplay = cmd === 'expand' ? 'block' : 'inline'
      const nextHtml = updateAttachmentDisplayInHtml(currentNote.value.content || '', meta.filename || meta.src, nextDisplay)
      if (nextHtml !== currentNote.value.content) {
        currentNote.value.content = nextHtml
        markDirty()
      }
      return
    }
    if (cmd === 'preview') {
      openPreview(meta)
      return
    }
    if (cmd === 'copy-name') {
      await copyText(meta.name, '文件名已复制')
      return
    }
    if (cmd === 'copy-link') {
      const dlUrl = toAttachmentDownloadUrl(meta.src)
      const full = dlUrl.startsWith('/') && typeof window !== 'undefined'
        ? `${window.location.origin}${dlUrl}`
        : dlUrl
      await copyText(full, '附件链接已复制')
      return
    }
    if (cmd === 'details') {
      ElMessageBox.alert(
        `文件名：${meta.name}\n类型：${getAttachmentTypeLabel(meta.ext)} (${meta.mime})\n大小：${formatAttachmentSize(meta.size)}\n存储路径：${meta.src}`,
        '附件详情',
        { confirmButtonText: '关闭' }
      ).catch(() => {})
      return
    }
    if (cmd === 'remove-ref') {
      await handleRemoveRef(meta)
      return
    }
    if (cmd === 'delete-permanent') {
      await permanentDeleteAttachment(meta)
    }
  }

  function hydrateReadModeContainers() {
    nextTick(() => {
      const opts = {
        mode: 'view',
        onPreview: openPreview,
        onDownload: (meta) => triggerAttachmentDownload(meta.src, meta.name),
        onMore: openReadMenu
      }
      if (viewContentRef.value) hydrateAttachmentCapsules(viewContentRef.value, opts)
      if (notePreviewContentRef.value) hydrateAttachmentCapsules(notePreviewContentRef.value, opts)
    })
  }

  watch(
    () => [currentNote.value?.id, isEncryptedLocked.value],
    ([id, locked], prev) => {
      if (prev && prev[0] !== id) {
        sessionGen.value++
        closeReadMenu()
      }
      if (!id || locked) {
        serverAttachments.value = []
        return
      }
      refreshServerAttachments()
    },
    { immediate: true }
  )

  watch(
    [sanitizedContent, previewSanitizedContent, editMode, previewMode],
    hydrateReadModeContainers,
    { immediate: true }
  )

  provide(ATTACHMENT_ACTIONS_KEY, {
    openPreview,
    enqueueFiles: uploadQueue.enqueueFiles,
    permanentDeleteAttachment,
    refreshServerAttachments
  })

  onBeforeUnmount(() => {
    detachReadMenuListeners()
  })

  return {
    uploadQueue,
    previewVisible,
    previewAttachment,
    openPreview,
    dialogVisible,
    dialogLoading,
    serverUploads: serverAttachments,
    noteAttachments,
    noteAttachmentCount,
    openAttachmentsDialog,
    handleRemoveRef,
    permanentDeleteAttachment,
    readMenu,
    closeReadMenu,
    runReadMenuAction,
    triggerAttachmentDownload
  }
}
