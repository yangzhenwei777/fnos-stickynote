/**
 * api/attachments.js — 通用附件上传、按笔记查询、引用保护删除及预览流拉取接口。
 */
import api, { getAccessToken } from './request'
import {
  normalizeAttachmentMeta,
  toAttachmentPreviewUrl,
  getFileExt,
  recordSessionUploadSize
} from '@/utils/attachments'

/**
 * 上传单个非图片附件（支持进度回调与 AbortSignal 取消）。
 * 后端返回：{ url, filename, original_name, size, mime_type, ext, is_attachment }
 */
export async function uploadAttachment(file, { signal, onProgress } = {}) {
  if (!file) throw new Error('未选择附件文件')
  const formData = new FormData()
  formData.append('file', file)
  const { data } = await api.post('/upload', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
    signal,
    onUploadProgress: (ev) => {
      if (typeof onProgress !== 'function') return
      const total = ev.total || file.size || 0
      const pct = total > 0 ? Math.min(99, Math.round((ev.loaded / total) * 100)) : 0
      onProgress(pct)
    }
  })
  if (!data?.url) throw new Error('附件上传失败，请重试')
  const meta = normalizeAttachmentMeta({
    ...data,
    original_name: data.original_name || file.name,
    size: data.size ?? file.size,
    mime_type: data.mime_type || file.type,
    ext: data.ext || getFileExt(file.name)
  }, { defaultForNew: true })
  recordSessionUploadSize(meta.filename || meta.src, meta.size)
  return {
    ...meta,
    is_attachment: data.is_attachment !== undefined ? Boolean(data.is_attachment) : true
  }
}

/** 查询当前笔记引用的附件列表 */
export async function listNoteAttachments(noteId) {
  if (!noteId) return []
  const { data } = await api.get('/attachments', {
    params: { note_id: noteId }
  })
  const rawList = Array.isArray(data?.attachments) ? data.attachments : []
  return rawList.map((item) => normalizeAttachmentMeta(item))
}

/**
 * 永久删除附件文件。
 * 若其他笔记仍引用且 force=false，服务端返回 409 { error, ref_count }。
 */
export async function deleteAttachment(filename, { excludeNoteId, force = false } = {}) {
  if (!filename) throw new Error('缺少附件文件名')
  const params = {}
  if (excludeNoteId !== undefined && excludeNoteId !== null && excludeNoteId !== '') {
    params.exclude_note_id = excludeNoteId
  }
  if (force) params.force = 1
  const { data } = await api.delete(`/attachments/${encodeURIComponent(filename)}`, { params })
  return data
}

function buildAuthFetchHeaders() {
  const headers = {}
  const token = getAccessToken()
  if (token) headers.Authorization = `Bearer ${token}`
  return headers
}

/** 带凭证与大小上限检查地拉取附件二进制内容（供 PDF / Office / ZIP / 文本预览使用） */
export async function fetchAttachmentArrayBuffer(src, { signal, maxBytes } = {}) {
  const url = toAttachmentPreviewUrl(src)
  if (!url) throw new Error('无效的附件路径')
  const resp = await fetch(url, {
    method: 'GET',
    credentials: 'include',
    headers: buildAuthFetchHeaders(),
    signal
  })
  if (!resp.ok) {
    throw new Error(`附件加载失败（HTTP ${resp.status}）`)
  }
  const contentLen = Number(resp.headers?.get?.('content-length') || 0)
  if (maxBytes && contentLen > maxBytes) {
    const err = new Error(`文件超出在线预览体积上限（${Math.round(maxBytes / (1024 * 1024))} MB）`)
    err.code = 'PREVIEW_TOO_LARGE'
    throw err
  }
  const buf = await resp.arrayBuffer()
  if (maxBytes && buf.byteLength > maxBytes) {
    const err = new Error(`文件超出在线预览体积上限（${Math.round(maxBytes / (1024 * 1024))} MB）`)
    err.code = 'PREVIEW_TOO_LARGE'
    throw err
  }
  return buf
}

export async function fetchAttachmentText(src, { signal, maxBytes = 5 * 1024 * 1024 } = {}) {
  const buf = await fetchAttachmentArrayBuffer(src, { signal, maxBytes })
  const decoder = new TextDecoder('utf-8', { fatal: false })
  return decoder.decode(buf)
}
