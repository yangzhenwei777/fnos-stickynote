/**
 * imageUpload.js — v2.7.5 编辑器图片/动图统一上传与剪贴板富文本内嵌图转存管线。
 *
 * 供 EditorToolbar（点击选图）、TiptapEditor（Ctrl+V 粘贴 / 拖拽文件）与
 * useEditorContextMenu（自绘右键粘贴）共享，确保动图保护、文件名规范化、
 * 大小预检与错误提示全链路一致。
 */
import api from '@/api/request'
import { message } from '@/utils/message'
import { IMAGE_MAX_EDGE, IMAGE_SKIP_TYPES } from './constants'
import { recordSessionUploadSize } from '@/utils/attachments'
import {
  MAX_IMAGE_UPLOAD_BYTES,
  isAnimatedImage,
  isUploadableImageFile,
  normalizeUploadImageFile,
  dataUriToImageFile
} from '@/utils/imageDetect'

/**
 * 仅对非动图的大尺寸静图进行前端 Canvas 压缩（缩至最长边 1600px）；
 * 动图（GIF / 动态 WebP / APNG）100% 跳过 Canvas 重编码，完整保留全部动画帧。
 */
export async function compressImageIfStatic(file) {
  if (!file) return file
  const normalized = await normalizeUploadImageFile(file)
  if (IMAGE_SKIP_TYPES.includes(normalized.type) || !normalized.type.startsWith('image/')) {
    return normalized
  }
  if (await isAnimatedImage(normalized)) {
    return normalized
  }
  if (typeof createImageBitmap !== 'function' || typeof document === 'undefined') {
    return normalized
  }
  try {
    const bitmap = await createImageBitmap(normalized, { imageOrientation: 'from-image' })
    const { width, height } = bitmap
    if (Math.max(width, height) <= IMAGE_MAX_EDGE && normalized.size < 200 * 1024) {
      bitmap.close()
      return normalized
    }
    const scale = Math.min(1, IMAGE_MAX_EDGE / Math.max(width, height))
    const w = Math.max(1, Math.round(width * scale))
    const h = Math.max(1, Math.round(height * scale))
    const canvas = document.createElement('canvas')
    canvas.width = w
    canvas.height = h
    const ctx = canvas.getContext('2d')
    ctx.drawImage(bitmap, 0, 0, w, h)
    bitmap.close()

    const outType = normalized.type === 'image/png'
      ? 'image/png'
      : normalized.type === 'image/webp'
        ? 'image/webp'
        : 'image/jpeg'
    const blob = await new Promise((resolve) => canvas.toBlob(resolve, outType, 0.85))
    if (!blob || blob.size >= normalized.size) {
      return normalized
    }
    const ext = outType === 'image/png' ? '.png' : outType === 'image/webp' ? '.webp' : '.jpg'
    const name = (normalized.name || 'image').replace(/\.[a-zA-Z0-9]+$/, '') + ext
    return new File([blob], name, { type: outType })
  } catch (e) {
    console.warn('图片压缩失败，按原图上传:', e)
    return normalized
  }
}

/** 上传单个图片文件并返回受控路径 /uploads/<uuid>.<ext>。 */
export async function uploadSingleImage(file) {
  if (!file) throw new Error('未选择图片文件')
  if (file.size > MAX_IMAGE_UPLOAD_BYTES) {
    throw new Error(`图片文件过大（上限 ${Math.round(MAX_IMAGE_UPLOAD_BYTES / (1024 * 1024))}MB）`)
  }
  const processed = await compressImageIfStatic(file)
  const formData = new FormData()
  formData.append('file', processed)
  const { data } = await api.post('/upload', formData, {
    headers: { 'Content-Type': 'multipart/form-data' }
  })
  if (!data?.url) throw new Error('图片上传失败，请重试')
  recordSessionUploadSize(data.filename || data.url, data.size ?? processed.size ?? file.size)
  return data.url
}

/** 从 DataTransfer（clipboardData / dragEvent.dataTransfer）提取可上传的图片文件列表。 */
export function extractClipboardImageFiles(dt) {
  if (!dt) return []
  const files = []
  const seen = new Set()
  const addFile = (f) => {
    if (!f || !isUploadableImageFile(f)) return
    const key = `${f.name || ''}|${f.size || 0}|${f.type || ''}|${f.lastModified || 0}`
    if (seen.has(key)) return
    seen.add(key)
    files.push(f)
  }
  if (dt.files && dt.files.length) {
    for (const f of Array.from(dt.files)) addFile(f)
  }
  if (dt.items && dt.items.length) {
    for (const item of Array.from(dt.items)) {
      if (item.kind === 'file' || (item.type && item.type.startsWith('image/'))) {
        const f = typeof item.getAsFile === 'function' ? item.getAsFile() : null
        if (f) addFile(f)
      }
    }
  }
  return files
}

/** 上传一张或多张图片并依次插入编辑器（大图/动图给出非阻塞上传提示）。 */
export async function uploadAndInsertImageFiles(editor, files) {
  if (!editor || !files || !files.length) return 0
  const list = Array.from(files).filter(Boolean)
  if (!list.length) return 0

  let showUploadingHint = false
  for (const f of list) {
    if ((f.size || 0) >= 512 * 1024 || await isAnimatedImage(f)) {
      showUploadingHint = true
      break
    }
  }
  if (showUploadingHint) {
    message.info(list.length > 1 ? `正在上传 ${list.length} 张图片…` : '正在上传图片…')
  }

  let inserted = 0
  for (const file of list) {
    try {
      const url = await uploadSingleImage(file)
      editor.chain().focus().insertContent(`<img src="${url}" alt="图片" />`).run()
      inserted++
    } catch (error) {
      message.errorOnce(error?.response?.data?.error || error?.message || '图片上传失败，请重试')
      console.error('Image upload error:', error)
    }
  }
  return inserted
}

/**
 * 解析富文本粘贴 HTML：将内嵌 data:image/...;base64,... 上传落盘为 /uploads/<uuid>.<ext>，
 * 原位替换 src 后插入编辑器；遵循产品禁外链红线，跳过外部 URL 图片并温和提示。
 */
export async function pasteHtmlWithEmbeddedImages(editor, html) {
  if (!editor || !html || typeof DOMParser === 'undefined') return false
  const doc = new DOMParser().parseFromString(html, 'text/html')
  const imgs = Array.from(doc.querySelectorAll('img'))
  const uploadedMap = new Map()
  let uploadedCount = 0
  let skippedExternal = 0
  let skippedFailed = 0

  for (let i = 0; i < imgs.length; i++) {
    const img = imgs[i]
    const src = (img.getAttribute('src') || '').trim()
    if (!src) {
      img.remove()
      continue
    }
    if (src.startsWith('/uploads/')) continue
    if (/^data:image\//i.test(src)) {
      if (uploadedMap.has(src)) {
        img.setAttribute('src', uploadedMap.get(src))
        uploadedCount++
        continue
      }
      const file = dataUriToImageFile(src, i)
      if (!file) {
        img.remove()
        skippedFailed++
        continue
      }
      try {
        const url = await uploadSingleImage(file)
        uploadedMap.set(src, url)
        img.setAttribute('src', url)
        uploadedCount++
      } catch (err) {
        img.remove()
        skippedFailed++
        console.warn('Embedded pasted image upload failed:', err)
      }
      continue
    }
    if (/^https?:\/\//i.test(src)) {
      img.remove()
      skippedExternal++
    } else {
      img.remove()
    }
  }

  const outHtml = doc.body.innerHTML.trim()
  if (outHtml) {
    editor.chain().focus().insertContent(outHtml).run()
  }
  if (skippedExternal > 0) {
    message.info(`已跳过 ${skippedExternal} 张外链图片（安全策略不支持外链，可保存本地后粘贴或插入）`)
  } else if (skippedFailed > 0 && uploadedCount === 0) {
    message.warning('剪贴板图片格式不受支持或超限，已跳过')
  }
  return uploadedCount > 0 || Boolean(outHtml)
}
