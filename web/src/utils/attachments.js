/**
 * attachments.js — 通用非图片附件白名单校验、胶囊/视频平铺 HTML 契约、大小统计与只读增强工具。
 *
 * 安全红线（与后端 notetext/sanitize.go 与 app/attachment_validate.go 严格对齐）：
 * - 严格白名单放行（禁止 .svg/.html/.htm/.js/.mjs/.css/.exe/.bat/.cmd/.sh/.msi/.apk/.docm/.xlsm/.pptm）
 * - 图片（.jpg/.jpeg/.png/.apng/.gif/.webp）维持既有直出图片流，不走附件胶囊
 * - 所有类型图标均使用线性 Feather 风格 SVG，禁止使用彩色 emoji（如 📎）
 * - 2.7.8-3：新增视频附件平铺属性 data-attachment-display (inline|block) 与 data-attachment-width (180~2400)
 */
import { isUploadUrl, toDisplayUrl } from './uploadUrl'
import { isUploadableImageFile, ALLOWED_IMAGE_EXTS } from './imageDetect'
import { hydrateTiledVideoCard } from './videoHydrator'

export const ATTACHMENT_EXT_GROUPS = {
  docs: ['.pdf', '.doc', '.docx', '.xls', '.xlsx', '.ppt', '.pptx'],
  text: ['.txt', '.md', '.csv', '.json', '.xml', '.yaml', '.yml', '.log'],
  archives: ['.zip', '.7z', '.rar'],
  media: ['.mp3', '.wav', '.m4a', '.mp4', '.mov', '.webm']
}

export const ALLOWED_ATTACHMENT_EXTS = [
  ...ATTACHMENT_EXT_GROUPS.docs,
  ...ATTACHMENT_EXT_GROUPS.text,
  ...ATTACHMENT_EXT_GROUPS.archives,
  ...ATTACHMENT_EXT_GROUPS.media
]

export const ALLOWED_ATTACHMENT_EXT_SET = new Set(ALLOWED_ATTACHMENT_EXTS)
export const ALLOWED_IMAGE_EXT_SET = new Set(ALLOWED_IMAGE_EXTS)
export const VIDEO_ATTACHMENT_EXTS = new Set(['.mp4', '.mov', '.webm'])
export const VIDEO_SPEED_OPTIONS = [1, 1.5, 2, 3]
export const VIDEO_WIDTH_MIN = 180
export const VIDEO_WIDTH_MAX = 2400
export const VIDEO_WIDTH_DEFAULT = 560

/** HTML <input type="file" accept="..."> 过滤字符串（仅非图片附件） */
export const ATTACHMENT_ACCEPT_ATTR = ALLOWED_ATTACHMENT_EXTS.join(',')

const DANGEROUS_MIMES = new Set([
  'image/svg+xml',
  'text/html',
  'application/xhtml+xml',
  'text/javascript',
  'application/javascript',
  'application/x-javascript',
  'text/css',
  'application/x-msdownload',
  'application/x-sh',
  'application/vnd.android.package-archive'
])

const SAFE_UPLOAD_PATH_RE = /^\/uploads\/[a-zA-Z0-9][a-zA-Z0-9._-]{0,200}$/
const SAFE_MIME_RE = /^[a-z0-9][a-z0-9.+-]{0,60}\/[a-z0-9][a-z0-9.+-]{0,60}$/i
const VALID_WIDTH_RE = /^(?:1[89]\d|[2-9]\d{2}|1\d{3}|2[0-3]\d{2}|2400)$/

// 会话内刚上传但尚未落库的文件大小缓存（filename -> bytes），供 NoteSizeBadge 实时累加
const sessionUploadSizeMap = new Map()

export function recordSessionUploadSize(filenameOrSrc, size) {
  const n = Number(size)
  if (!filenameOrSrc || !Number.isFinite(n) || n < 0) return
  const fn = String(filenameOrSrc).includes('/uploads/')
    ? extractFilenameFromUploadUrl(filenameOrSrc)
    : String(filenameOrSrc).trim()
  if (!fn) return
  if (sessionUploadSizeMap.size > 500) sessionUploadSizeMap.clear()
  sessionUploadSizeMap.set(fn, Math.floor(n))
}

export function getSessionUploadSize(filename) {
  if (!filename) return undefined
  return sessionUploadSizeMap.get(filename)
}

export function clearSessionUploadSizesForTest() {
  sessionUploadSizeMap.clear()
}

/** 提取小写点号扩展名（如 ".pdf"），无扩展名返回 "" */
export function getFileExt(filename) {
  if (!filename || typeof filename !== 'string') return ''
  const clean = filename.split(/[?#]/)[0].trim()
  const base = clean.split(/[\\/]/).pop() || ''
  const dot = base.lastIndexOf('.')
  if (dot <= 0 || dot === base.length - 1) return ''
  return base.slice(dot).toLowerCase()
}

export function isAllowedAttachmentExt(ext) {
  if (!ext || typeof ext !== 'string') return false
  const norm = ext.startsWith('.') ? ext.toLowerCase() : `.${ext.toLowerCase()}`
  return ALLOWED_ATTACHMENT_EXT_SET.has(norm)
}

export function isVideoAttachmentExt(ext) {
  if (!ext || typeof ext !== 'string') return false
  const norm = ext.startsWith('.') ? ext.toLowerCase() : `.${ext.toLowerCase()}`
  return VIDEO_ATTACHMENT_EXTS.has(norm)
}

export function normalizeAttachmentDisplay(display, ext, { defaultForNew = false } = {}) {
  const isVideo = isVideoAttachmentExt(ext)
  if (!isVideo) return 'inline'
  const raw = String(display || '').trim().toLowerCase()
  if (raw === 'block' || raw === 'inline') return raw
  return defaultForNew ? 'block' : 'inline'
}

export function normalizeAttachmentWidth(width) {
  if (width === null || width === undefined || width === '') return null
  const s = String(width).trim()
  if (!VALID_WIDTH_RE.test(s)) return null
  const n = Number(s)
  if (!Number.isInteger(n) || n < VIDEO_WIDTH_MIN || n > VIDEO_WIDTH_MAX) return null
  return n
}

export function isAllowedAttachmentFile(file) {
  if (!file || typeof file.name !== 'string') return false
  const mime = (file.type || '').toLowerCase().trim()
  if (mime && DANGEROUS_MIMES.has(mime)) return false
  const ext = getFileExt(file.name)
  return isAllowedAttachmentExt(ext)
}

export function isImageFile(file) {
  return isUploadableImageFile(file)
}

/**
 * 将一批拖拽/粘贴/选择的文件分流为：图片、白名单附件、被安全策略拒绝的文件。
 * @param {FileList|File[]} files
 */
export function classifyUploadFiles(files) {
  const images = []
  const attachments = []
  const rejected = []
  const list = Array.from(files || []).filter(Boolean)
  for (const file of list) {
    if (isImageFile(file)) {
      images.push(file)
      continue
    }
    if (isAllowedAttachmentFile(file)) {
      attachments.push(file)
      continue
    }
    const ext = getFileExt(file.name)
    rejected.push({
      file,
      reason: ext
        ? `不支持的文件格式 ${ext}（安全策略已拦截）`
        : '不支持无扩展名或未知类型的文件'
    })
  }
  return { images, attachments, rejected }
}

/** 格式化字节数为人类可读大小 */
export function formatAttachmentSize(bytes) {
  const n = Number(bytes)
  if (!Number.isFinite(n) || n < 0) return '0 B'
  if (n < 1024) return `${Math.round(n)} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(n < 10 * 1024 ? 1 : 0)} KB`
  if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(1)} MB`
  return `${(n / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

/** 附件大类：驱动线性 SVG 图标与只读预览分派 */
export function getAttachmentCategory(ext) {
  const e = (ext || '').toLowerCase()
  if (e === '.pdf') return 'pdf'
  if (e === '.doc' || e === '.docx') return 'doc'
  if (e === '.xls' || e === '.xlsx') return 'sheet'
  if (e === '.ppt' || e === '.pptx') return 'slide'
  if (e === '.md') return 'markdown'
  if (e === '.txt' || e === '.csv' || e === '.log') return 'text'
  if (e === '.json' || e === '.xml' || e === '.yaml' || e === '.yml') return 'code'
  if (e === '.zip' || e === '.7z' || e === '.rar') return 'archive'
  if (e === '.mp3' || e === '.wav' || e === '.m4a') return 'audio'
  if (e === '.mp4' || e === '.mov' || e === '.webm') return 'video'
  if (ALLOWED_IMAGE_EXT_SET.has(e)) return 'image'
  return 'file'
}

export function getAttachmentTypeLabel(ext) {
  const e = (ext || '').replace(/^\./, '').trim().toUpperCase()
  return e || 'FILE'
}

function wrapSvg(inner) {
  return `<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${inner}</svg>`
}

const CATEGORY_ICON_INNER = {
  pdf: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><path d="M9 15v-4h1.8a1.2 1.2 0 0 1 0 2.4H9"/><path d="M14 15v-4h1a2 2 0 0 1 0 4h-1"/>',
  doc: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="8" y1="13" x2="16" y2="13"/><line x1="8" y1="17" x2="13" y2="17"/>',
  sheet: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><rect x="8" y="12" width="8" height="6" rx="1"/><line x1="12" y1="12" x2="12" y2="18"/><line x1="8" y1="15" x2="16" y2="15"/>',
  slide: '<rect x="2" y="4" width="20" height="13" rx="2"/><line x1="12" y1="17" x2="12" y2="21"/><line x1="8" y1="21" x2="16" y2="21"/><path d="m10 9 4 2-4 2V9z"/>',
  markdown: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><path d="M8 16v-4l2 2 2-2v4"/><path d="M16 12v4"/>',
  text: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="8" y1="13" x2="16" y2="13"/><line x1="8" y1="17" x2="16" y2="17"/>',
  code: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><polyline points="10 13 8 15 10 17"/><polyline points="14 13 16 15 14 17"/>',
  archive: '<path d="M21 8v13H3V8"/><path d="M1 3h22v5H1z"/><path d="M10 12h4"/>',
  audio: '<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>',
  video: '<rect x="2" y="5" width="15" height="14" rx="2"/><polygon points="23 7 17 12 23 17 23 7"/>',
  image: '<rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.1-3.1a2 2 0 0 0-2.8 0L6 21"/>',
  file: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/>'
}

export const ATTACHMENT_ACTION_ICONS = {
  download: wrapSvg('<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/>'),
  more: wrapSvg('<circle cx="12" cy="5" r="1.4" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.4" fill="currentColor" stroke="none"/><circle cx="12" cy="19" r="1.4" fill="currentColor" stroke="none"/>'),
  paperclip: wrapSvg('<path d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l8.57-8.57A4 4 0 1 1 18 8.84l-8.59 8.57a2 2 0 0 1-2.83-2.83l8.49-8.48"/>'),
  fullscreen: wrapSvg('<polyline points="15 3 21 3 21 9"/><polyline points="9 21 3 21 3 15"/><line x1="21" y1="3" x2="14" y2="10"/><line x1="3" y1="21" x2="10" y2="14"/>'),
  exitFullscreen: wrapSvg('<polyline points="4 14 10 14 10 20"/><polyline points="20 10 14 10 14 4"/><line x1="14" y1="10" x2="21" y2="3"/><line x1="3" y1="21" x2="10" y2="14"/>'),
  video: wrapSvg('<rect x="2" y="5" width="15" height="14" rx="2"/><polygon points="23 7 17 12 23 17 23 7"/>')
}

export function getAttachmentIconSvg(ext) {
  const cat = getAttachmentCategory(ext)
  return wrapSvg(CATEGORY_ICON_INNER[cat] || CATEGORY_ICON_INNER.file)
}

/** 将展示态或带 query 的上传路径归一回存储态 /uploads/<name> */
export function normalizeUploadStorageSrc(src) {
  if (!src || typeof src !== 'string') return ''
  const noQuery = src.split(/[?#]/)[0].trim()
  const idx = noQuery.indexOf('/uploads/')
  if (idx < 0) return ''
  const canonical = noQuery.slice(idx)
  if (!SAFE_UPLOAD_PATH_RE.test(canonical) || canonical.includes('..')) return ''
  return canonical
}

/** 校验胶囊 src 是否安全有效 */
export function isValidAttachmentSrc(src) {
  if (!src || typeof src !== 'string') return false
  if (!isUploadUrl(src.split(/[?#]/)[0])) return false
  const canonical = normalizeUploadStorageSrc(src)
  if (!canonical) return false
  const ext = getFileExt(canonical)
  return isAllowedAttachmentExt(ext) || ALLOWED_IMAGE_EXT_SET.has(ext)
}

export function extractFilenameFromUploadUrl(src) {
  const canonical = normalizeUploadStorageSrc(src)
  if (!canonical) return ''
  return canonical.slice('/uploads/'.length)
}

export function toAttachmentDownloadUrl(src) {
  const canonical = normalizeUploadStorageSrc(src)
  if (!canonical) return ''
  return `${toDisplayUrl(canonical)}?download=1`
}

export function toAttachmentPreviewUrl(src) {
  const canonical = normalizeUploadStorageSrc(src)
  if (!canonical) return ''
  return `${toDisplayUrl(canonical)}?preview=1`
}

export function sanitizeAttachmentName(name, fallback = '附件') {
  const raw = String(name || '')
  let out = ''
  for (let i = 0; i < raw.length; i++) {
    const code = raw.charCodeAt(i)
    out += (code < 0x20 || code === 0x7f) ? ' ' : raw[i]
  }
  const cleaned = out.replace(/\s+/g, ' ').trim().slice(0, 255)
  return cleaned || fallback
}

export function sanitizeAttachmentMime(mime) {
  const m = String(mime || '').trim().toLowerCase()
  if (m && SAFE_MIME_RE.test(m) && !DANGEROUS_MIMES.has(m)) return m
  return 'application/octet-stream'
}

export function normalizeAttachmentMeta(raw = {}, options = {}) {
  const src = normalizeUploadStorageSrc(raw.src || raw.url || '')
  const filename = raw.filename || extractFilenameFromUploadUrl(src)
  const ext = (raw.ext ? String(raw.ext).toLowerCase() : '') || getFileExt(filename) || getFileExt(raw.original_name || raw.name || '')
  const normalizedExt = ext ? (ext.startsWith('.') ? ext : `.${ext}`) : ''
  const name = sanitizeAttachmentName(raw.name || raw.original_name || filename, filename || '附件')
  const sizeNum = Number(raw.size)
  const size = Number.isFinite(sizeNum) && sizeNum >= 0 ? Math.floor(sizeNum) : 0
  const mime = sanitizeAttachmentMime(raw.mime || raw.mime_type)
  const display = normalizeAttachmentDisplay(raw.display, normalizedExt, options)
  const width = isVideoAttachmentExt(normalizedExt) ? normalizeAttachmentWidth(raw.width) : null
  return {
    src,
    url: src,
    filename,
    name,
    original_name: name,
    size,
    ext: normalizedExt,
    mime,
    mime_type: mime,
    display,
    width,
    is_attachment: raw.is_attachment !== undefined ? Boolean(raw.is_attachment) : !ALLOWED_IMAGE_EXT_SET.has(normalizedExt),
    created_at: raw.created_at || '',
    ref_count: Number.isFinite(Number(raw.ref_count)) ? Number(raw.ref_count) : undefined
  }
}

function escapeAttr(str) {
  return String(str || '')
    .replace(/&/g, '&amp;')
    .replace(/"/g, '&quot;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
}

function escapeText(str) {
  return String(str || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
}

/** 生成与后端 notetext/sanitize.go 完全同构的内联附件胶囊 / 视频平铺 HTML */
export function buildAttachmentCapsuleHtml(raw, options = {}) {
  const meta = normalizeAttachmentMeta(raw, options)
  if (!meta.src) return ''
  const displayAttr = meta.display === 'block' && isVideoAttachmentExt(meta.ext)
    ? ' data-attachment-display="block"'
    : ''
  const widthAttr = meta.width ? ` data-attachment-width="${meta.width}"` : ''
  return `<span data-type="attachment" data-attachment-src="${escapeAttr(meta.src)}" data-attachment-name="${escapeAttr(meta.name)}" data-attachment-size="${meta.size}" data-attachment-ext="${escapeAttr(meta.ext)}" data-attachment-mime="${escapeAttr(meta.mime)}"${displayAttr}${widthAttr}>${escapeText(meta.name)}</span>`
}

/** 从笔记 HTML 提取所有非图片附件胶囊列表（按出现顺序去重） */
export function extractAttachmentsFromHtml(html) {
  if (!html || typeof html !== 'string' || (!html.includes('data-type="attachment"') && !html.includes("data-type='attachment'"))) {
    return []
  }
  if (typeof DOMParser === 'undefined') return []
  try {
    const doc = new DOMParser().parseFromString(html, 'text/html')
    const nodes = doc.querySelectorAll('span[data-type="attachment"]')
    const seen = new Set()
    const list = []
    nodes.forEach((el) => {
      const meta = normalizeAttachmentMeta({
        src: el.getAttribute('data-attachment-src'),
        name: el.getAttribute('data-attachment-name') || el.textContent,
        size: el.getAttribute('data-attachment-size'),
        ext: el.getAttribute('data-attachment-ext'),
        mime: el.getAttribute('data-attachment-mime'),
        display: el.getAttribute('data-attachment-display'),
        width: el.getAttribute('data-attachment-width')
      })
      if (!meta.src || seen.has(meta.src)) return
      seen.add(meta.src)
      list.push(meta)
    })
    return list
  } catch {
    return []
  }
}

/** 从笔记 HTML 中提取去重后的本站图片文件名列表（用于统计笔记总大小） */
export function extractImageFilenamesFromHtml(html) {
  if (!html || typeof html !== 'string' || !/<img\b/i.test(html) || typeof DOMParser === 'undefined') {
    return []
  }
  try {
    const doc = new DOMParser().parseFromString(html, 'text/html')
    const seen = new Set()
    const out = []
    doc.querySelectorAll('img').forEach((img) => {
      const fn = extractFilenameFromUploadUrl(img.getAttribute('src') || '')
      if (!fn || seen.has(fn)) return
      seen.add(fn)
      out.push(fn)
    })
    return out
  } catch {
    return []
  }
}

/** 从笔记 HTML 中移除指定附件的全部胶囊引用（不删除磁盘文件） */
export function removeAttachmentRefsFromHtml(html, targetSrcOrFilename) {
  if (!html || typeof html !== 'string' || !targetSrcOrFilename || typeof DOMParser === 'undefined') {
    return html || ''
  }
  const targetFilename = targetSrcOrFilename.includes('/uploads/')
    ? extractFilenameFromUploadUrl(targetSrcOrFilename)
    : targetSrcOrFilename
  if (!targetFilename) return html
  try {
    const doc = new DOMParser().parseFromString(html, 'text/html')
    let changed = false
    doc.querySelectorAll('span[data-type="attachment"]').forEach((el) => {
      const fn = extractFilenameFromUploadUrl(el.getAttribute('data-attachment-src') || '')
      if (fn && fn === targetFilename) {
        el.remove()
        changed = true
      }
    })
    return changed ? doc.body.innerHTML : html
  } catch {
    return html
  }
}

/** 更新笔记 HTML 中指定视频附件的展示形态（inline | block） */
export function updateAttachmentDisplayInHtml(html, targetSrcOrFilename, nextDisplay) {
  if (!html || typeof html !== 'string' || !targetSrcOrFilename || typeof DOMParser === 'undefined') {
    return html || ''
  }
  const targetFilename = targetSrcOrFilename.includes('/uploads/')
    ? extractFilenameFromUploadUrl(targetSrcOrFilename)
    : targetSrcOrFilename
  if (!targetFilename) return html
  try {
    const doc = new DOMParser().parseFromString(html, 'text/html')
    let changed = false
    doc.querySelectorAll('span[data-type="attachment"]').forEach((el) => {
      const fn = extractFilenameFromUploadUrl(el.getAttribute('data-attachment-src') || '')
      if (fn && fn === targetFilename && isVideoAttachmentExt(getFileExt(fn))) {
        if (nextDisplay === 'block') el.setAttribute('data-attachment-display', 'block')
        else el.setAttribute('data-attachment-display', 'inline')
        changed = true
      }
    })
    return changed ? doc.body.innerHTML : html
  } catch {
    return html
  }
}

/** 多视频互斥播放：开始播放一个视频时自动暂停页面其他正在播放的视频 */
export function pauseOtherVideos(currentVideoEl) {
  if (typeof document === 'undefined') return
  document.querySelectorAll('video').forEach((v) => {
    if (v !== currentVideoEl && !v.paused) {
      try { v.pause() } catch { /* ignore */ }
    }
  })
}

/** 显式触发浏览器下载（始终走 ?download=1，使用插入时的原始文件名） */
export function triggerAttachmentDownload(src, filename) {
  const url = toAttachmentDownloadUrl(src)
  if (!url || typeof document === 'undefined') return false
  const a = document.createElement('a')
  a.href = url
  a.download = sanitizeAttachmentName(filename || extractFilenameFromUploadUrl(src), 'attachment')
  a.rel = 'noopener noreferrer'
  document.body.appendChild(a)
  a.click()
  a.remove()
  return true
}

/** 读取任意 span[data-type="attachment"] 元素上的标准化元数据 */
export function readAttachmentFromElement(el) {
  if (!el) return null
  const meta = normalizeAttachmentMeta({
    src: el.getAttribute('data-attachment-src'),
    name: el.getAttribute('data-attachment-name') || el.textContent,
    size: el.getAttribute('data-attachment-size'),
    ext: el.getAttribute('data-attachment-ext'),
    mime: el.getAttribute('data-attachment-mime'),
    display: el.getAttribute('data-attachment-display'),
    width: el.getAttribute('data-attachment-width')
  })
  return meta.src ? meta : null
}

/**
 * 幂等增强只读容器（阅读态 / 编辑内预览 / 历史版本 / 分享页）内的 span[data-type="attachment"]。
 * - mode='share':
 *     - 视频且 data-attachment-display="block" → 渲染平铺播放器（1X/1.5X/2X/3X 倍速 + 全屏 + 原文件名下载）
 *     - 其余附件（含胶囊视频）→ 渲染 26px 紧凑胶囊并保留下载按钮（点击由调用方实时校验服务端下载权限）
 * - mode='view' | 'history':
 *     - 视频且 data-attachment-display="block" → 渲染平铺播放器（1X/1.5X/2X/3X 倍速 + 全屏 + 原文件名下载 + ⋮ 菜单）
 *     - 其余 → 渲染 26px 紧凑单行胶囊
 */
export function hydrateAttachmentCapsules(containerEl, options = {}) {
  if (!containerEl || typeof containerEl.querySelectorAll !== 'function') return
  const { mode = 'view', onPreview, onDownload, onMore, resolvePreviewUrl } = options
  const isShare = mode === 'share'
  const nodes = containerEl.querySelectorAll('span[data-type="attachment"]')
  nodes.forEach((el) => {
    const meta = readAttachmentFromElement(el)
    if (!meta) return
    const wantKind = isVideoAttachmentExt(meta.ext) && meta.display === 'block' ? 'video' : 'pill'
    const sig = `${mode}:${wantKind}:${meta.width || ''}`
    if (el.getAttribute('data-sn-hydrated') === sig) return
    el.setAttribute('data-sn-hydrated', sig)

    if (wantKind === 'video') {
      const previewUrl = typeof resolvePreviewUrl === 'function'
        ? resolvePreviewUrl(meta.src)
        : toAttachmentPreviewUrl(meta.src)
      hydrateTiledVideoCard(el, meta, {
        previewUrl,
        sizeLabel: formatAttachmentSize(meta.size),
        icons: ATTACHMENT_ACTION_ICONS,
        speedOptions: VIDEO_SPEED_OPTIONS,
        pauseOthers: pauseOtherVideos,
        onDownload: (m) => {
          if (typeof onDownload === 'function') onDownload(m)
          else triggerAttachmentDownload(m.src, m.name)
        },
        onMore: isShare ? undefined : onMore
      })
      return
    }

    el.classList.remove('sn-att-video-host')
    el.classList.add('sn-att-pill')
    if (isShare) {
      el.classList.add('sn-att-pill-static')
    } else {
      el.setAttribute('role', 'button')
      el.setAttribute('tabindex', '0')
      el.setAttribute('title', `${meta.name} (${formatAttachmentSize(meta.size)}) — 点击预览`)
    }

    const cat = getAttachmentCategory(meta.ext)
    el.setAttribute('data-att-cat', cat)
    el.textContent = ''

    const iconSpan = document.createElement('span')
    iconSpan.className = 'sn-att-icon'
    iconSpan.innerHTML = getAttachmentIconSvg(meta.ext)

    const nameSpan = document.createElement('span')
    nameSpan.className = 'sn-att-name'
    nameSpan.textContent = meta.name

    const metaSpan = document.createElement('span')
    metaSpan.className = 'sn-att-meta'
    metaSpan.textContent = isShare
      ? `· ${getAttachmentTypeLabel(meta.ext)}`
      : `· ${formatAttachmentSize(meta.size)}`

    el.append(iconSpan, nameSpan, metaSpan)

    const dlBtn = document.createElement('button')
    dlBtn.type = 'button'
    dlBtn.className = 'sn-att-btn sn-att-dl'
    dlBtn.title = '下载附件'
    dlBtn.setAttribute('aria-label', `下载 ${meta.name}`)
    dlBtn.innerHTML = ATTACHMENT_ACTION_ICONS.download
    dlBtn.addEventListener('click', (ev) => {
      ev.preventDefault()
      ev.stopPropagation()
      if (typeof onDownload === 'function') onDownload(meta)
      else triggerAttachmentDownload(meta.src, meta.name)
    })
    el.appendChild(dlBtn)

    if (!isShare) {
      if (typeof onMore === 'function') {
        const moreBtn = document.createElement('button')
        moreBtn.type = 'button'
        moreBtn.className = 'sn-att-btn sn-att-more'
        moreBtn.title = '更多操作'
        moreBtn.setAttribute('aria-label', `${meta.name} 更多操作`)
        moreBtn.innerHTML = ATTACHMENT_ACTION_ICONS.more
        moreBtn.addEventListener('click', (ev) => {
          ev.preventDefault()
          ev.stopPropagation()
          onMore(meta, ev, el)
        })
        el.appendChild(moreBtn)
      }

      const handleOpen = (ev) => {
        if (ev.target instanceof Element && ev.target.closest('.sn-att-btn')) return
        ev.preventDefault()
        ev.stopPropagation()
        if (typeof onPreview === 'function') onPreview(meta)
      }
      el.addEventListener('click', handleOpen)
      el.addEventListener('keydown', (ev) => {
        if (ev.key === 'Enter' || ev.key === ' ') {
          handleOpen(ev)
        }
      })
    }
  })
}
