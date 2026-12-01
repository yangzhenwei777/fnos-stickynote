import DOMPurify from 'dompurify'
import { isUploadUrl, toDisplayUrl } from './uploadUrl'
import { stripLegacyColWidthArtifacts } from '@/components/editor/tableColWidth'
import { projectColPercentsInHtml } from './tableColPct'

// 评审 P2 / Wave 2 W2-F4：笔记 HTML 消毒使用独立 DOMPurify 实例，不污染全局单例；
// 对 style 实施严格属性白名单过滤，对 input 严格限定 taskItem 内 checkbox。
const ALLOWED_STYLE_PROPS = new Set([
  'color',
  'background-color',
  'font-family',
  'font-size',
  'text-align',
  'margin-left',
  'width',
  'min-width'
])
const DANGEROUS_STYLE_VAL_RE = /(?:url\s*\(|expression\s*\(|@import|javascript:|behavior\s*:|-moz-binding)/i

function filterSafeStyle(rawStyle) {
  if (!rawStyle) return ''
  const kept = []
  for (const decl of rawStyle.split(';')) {
    const idx = decl.indexOf(':')
    if (idx <= 0) continue
    const prop = decl.slice(0, idx).trim().toLowerCase()
    const val = decl.slice(idx + 1).trim()
    if (!ALLOWED_STYLE_PROPS.has(prop) || !val || DANGEROUS_STYLE_VAL_RE.test(val)) continue
    kept.push(`${prop}: ${val}`)
  }
  return kept.join('; ')
}

let notePurify = null
function getNotePurify() {
  if (notePurify) return notePurify
  const inst = typeof window !== 'undefined' && typeof DOMPurify === 'function'
    ? DOMPurify(window)
    : DOMPurify
  inst.addHook('afterSanitizeAttributes', (node) => {
    if (node.tagName === 'IMG') {
      const src = node.getAttribute('src') || ''
      if (!isUploadUrl(src)) {
        node.remove()
        return
      }
      node.setAttribute('src', toDisplayUrl(src))
    }
    if (node.tagName === 'INPUT') {
      const isCheckbox = (node.getAttribute('type') || '').toLowerCase() === 'checkbox'
      const inTaskItem = typeof node.closest === 'function' && !!node.closest('li[data-type="taskItem"]')
      if (!isCheckbox || !inTaskItem) {
        node.remove()
        return
      }
    }
    if (node.hasAttribute && node.hasAttribute('style')) {
      const safe = filterSafeStyle(node.getAttribute('style') || '')
      if (safe) {
        node.setAttribute('style', safe)
      } else {
        node.removeAttribute('style')
      }
    }
    if (node.tagName === 'A' && node.getAttribute('href')) {
      node.setAttribute('target', '_blank')
      node.setAttribute('rel', 'noopener noreferrer')
    }
    if (node.tagName === 'TABLE' && node.querySelector('colgroup')) {
      const cols = node.querySelectorAll('col')
      for (const c of cols) {
        if (c.style && c.style.width) {
          node.setAttribute('data-has-colwidth', 'true')
          break
        }
      }
    }
  })
  notePurify = inst
  return notePurify
}

const ALLOWED_TAGS = ['p', 'br', 'hr', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'strong', 'b', 'em', 'i', 'u', 's', 'del', 'strike', 'code', 'pre', 'blockquote', 'ul', 'ol', 'li', 'span', 'mark', 'table', 'thead', 'tbody', 'tr', 'th', 'td', 'colgroup', 'col', 'a', 'img', 'div', 'label', 'input']
const ALLOWED_ATTR = ['href', 'src', 'alt', 'title', 'width', 'height', 'style', 'type', 'checked', 'disabled', 'target', 'rel']

export function sanitizeNoteHtml(html) {
  const cleaned = stripLegacyColWidthArtifacts(getNotePurify().sanitize(html || '', {
    ALLOWED_TAGS,
    ALLOWED_ATTR,
    ALLOWED_URI_REGEXP: /^(?:(?:https?|mailto):|[^a-z]|[a-z+.-]+(?:[^a-z+.\-:]|$))/i
  }))
  return projectColPercentsInHtml(cleaned)
}

// 列表搜索高亮片段：仅放行 <mark>（不经过笔记 hook）
export function sanitizeHighlight(html) {
  return DOMPurify.sanitize(html || '', { ALLOWED_TAGS: ['mark'] })
}
