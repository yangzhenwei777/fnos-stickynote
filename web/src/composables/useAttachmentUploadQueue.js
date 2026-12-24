/**
 * useAttachmentUploadQueue.js — 通用附件异步上传队列状态机 + 笔记切换防误插守卫。
 *
 * 特性：
 * - 并发度受控（默认 2，允许 2~3）；
 * - 单项实时进度（0~100%）、取消（AbortController）、失败原因展示与单条重试；
 * - 强绑定入队时的 { noteId, sessionGen }：若上传完成前用户切换了笔记或退出该会话，
 *   绝不把附件胶囊错插进新笔记，而是弹出温和提示并在队列条目保留「复制链接」按钮。
 */
import { ref, computed } from 'vue'
import { uploadAttachment } from '@/api/attachments'
import { isAllowedAttachmentFile, getFileExt, toAttachmentDownloadUrl } from '@/utils/attachments'
import { message } from '@/utils/message'

export const ATTACHMENT_ACTIONS_KEY = Symbol('sn-attachment-actions')

let taskSeed = 0

export function useAttachmentUploadQueue(options = {}) {
  const {
    concurrency = 2,
    getActiveContext = () => ({ noteId: null, sessionGen: 0 }),
    onInsertAttachment = null,
    uploader = uploadAttachment
  } = options

  const maxConcurrency = Math.max(1, Math.min(3, Number(concurrency) || 2))
  const tasks = ref([])
  const collapsed = ref(false)
  const controllers = new Map()
  let activeCount = 0

  const visible = computed(() => tasks.value.length > 0)
  const totalCount = computed(() => tasks.value.length)
  const completedCount = computed(() =>
    tasks.value.filter((t) => t.status === 'done' || t.status === 'switched').length
  )
  const activeUploadCount = computed(() =>
    tasks.value.filter((t) => t.status === 'queued' || t.status === 'uploading').length
  )

  function isSameContext(task) {
    const cur = getActiveContext() || {}
    return cur.noteId === task.noteId && cur.sessionGen === task.sessionGen
  }

  function pump() {
    while (activeCount < maxConcurrency) {
      const next = tasks.value.find((t) => t.status === 'queued')
      if (!next) break
      startTask(next)
    }
  }

  async function startTask(task) {
    activeCount++
    task.status = 'uploading'
    task.progress = 5
    task.error = ''
    const ac = new AbortController()
    controllers.set(task.id, ac)

    try {
      const uploaded = await uploader(task.file, {
        signal: ac.signal,
        onProgress: (pct) => {
          if (task.status === 'uploading') {
            task.progress = Math.max(task.progress, Math.min(99, pct))
          }
        }
      })
      if (task.status === 'cancelled') return
      task.progress = 100
      task.result = uploaded

      if (isSameContext(task)) {
        task.status = 'done'
        if (typeof onInsertAttachment === 'function') {
          onInsertAttachment(uploaded)
        }
      } else {
        // 笔记已切换：绝不插入新笔记，提示并保留复制链接入口
        task.status = 'switched'
        message.info(`附件「${uploaded.name}」已上传，因已切换笔记未自动插入，可在上传队列中复制链接`)
      }
    } catch (err) {
      if (task.status === 'cancelled' || err?.name === 'CanceledError' || err?.code === 'ERR_CANCELED' || ac.signal.aborted) {
        task.status = 'cancelled'
        task.error = '已取消'
      } else {
        task.status = 'error'
        task.error = err?.response?.data?.error || err?.message || '上传失败'
      }
    } finally {
      controllers.delete(task.id)
      activeCount = Math.max(0, activeCount - 1)
      pump()
    }
  }

  /**
   * 批量入队非图片附件；非法后缀直接拦截并提示。
   * @param {File[]|FileList} files
   * @returns {object[]} 成功入队的任务列表
   */
  function enqueueFiles(files) {
    const list = Array.from(files || []).filter(Boolean)
    if (!list.length) return []
    const ctx = getActiveContext() || {}
    const enqueued = []
    const rejectedNames = []

    for (const file of list) {
      if (!isAllowedAttachmentFile(file)) {
        const ext = getFileExt(file.name)
        rejectedNames.push(ext ? `${file.name}` : `${file.name || '未知文件'}`)
        continue
      }
      const task = {
        id: `att-up-${++taskSeed}`,
        file,
        name: file.name || '附件',
        size: Number(file.size) || 0,
        ext: getFileExt(file.name),
        noteId: ctx.noteId ?? null,
        sessionGen: ctx.sessionGen ?? 0,
        status: 'queued',
        progress: 0,
        error: '',
        result: null
      }
      tasks.value.push(task)
      enqueued.push(task)
    }

    if (rejectedNames.length) {
      const sample = rejectedNames.slice(0, 2).join('、')
      const more = rejectedNames.length > 2 ? ` 等 ${rejectedNames.length} 个文件` : ''
      message.warning(`安全策略不支持上传：${sample}${more}`)
    }

    if (enqueued.length) {
      collapsed.value = false
      pump()
    }
    return enqueued
  }

  function cancelTask(taskId) {
    const task = tasks.value.find((t) => t.id === taskId)
    if (!task) return
    if (task.status === 'queued') {
      task.status = 'cancelled'
      task.error = '已取消'
      return
    }
    if (task.status === 'uploading') {
      task.status = 'cancelled'
      task.error = '已取消'
      const ac = controllers.get(taskId)
      if (ac) ac.abort()
    }
  }

  function retryTask(taskId) {
    const task = tasks.value.find((t) => t.id === taskId)
    if (!task || (task.status !== 'error' && task.status !== 'cancelled')) return
    const ctx = getActiveContext() || {}
    task.noteId = ctx.noteId ?? task.noteId
    task.sessionGen = ctx.sessionGen ?? task.sessionGen
    task.status = 'queued'
    task.progress = 0
    task.error = ''
    pump()
  }

  function removeTask(taskId) {
    cancelTask(taskId)
    tasks.value = tasks.value.filter((t) => t.id !== taskId)
  }

  function clearFinished() {
    tasks.value = tasks.value.filter((t) => t.status === 'queued' || t.status === 'uploading')
  }

  function cancelAll() {
    for (const t of tasks.value) {
      if (t.status === 'queued' || t.status === 'uploading') cancelTask(t.id)
    }
  }

  async function copyTaskLink(task) {
    const url = task?.result?.src ? toAttachmentDownloadUrl(task.result.src) : ''
    if (!url) return false
    const fullUrl = typeof window !== 'undefined' && url.startsWith('/')
      ? `${window.location.origin}${url}`
      : url
    try {
      if (navigator?.clipboard?.writeText) {
        await navigator.clipboard.writeText(fullUrl)
        message.success('附件链接已复制')
        return true
      }
    } catch { /* fallback below */ }
    message.info(`附件链接：${fullUrl}`)
    return false
  }

  return {
    tasks,
    collapsed,
    visible,
    totalCount,
    completedCount,
    activeUploadCount,
    enqueueFiles,
    cancelTask,
    retryTask,
    removeTask,
    clearFinished,
    cancelAll,
    copyTaskLink
  }
}
