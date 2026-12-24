/**
 * attachmentNode.js — Tiptap 行内附件原子节点（Inline Atom Node）。
 *
 * HTML 序列化契约（与后端 notetext/sanitize.go & utils/sanitize.js 完全对齐）：
 * <span data-type="attachment" data-attachment-src="/uploads/<uuid>.<ext>"
 *       data-attachment-name="<originalName>" data-attachment-size="<bytes>"
 *       data-attachment-ext=".<ext>" data-attachment-mime="<mime>"
 *       [data-attachment-display="block|inline"] [data-attachment-width="560"]>originalName</span>
 *
 * 2.7.8-3：新插入的视频附件（.mp4/.mov/.webm）默认 display='block'（平铺播放）；
 * 存量未携带 data-attachment-display 的视频默认 'inline'（胶囊），可双向切换。
 */
import { Node } from '@tiptap/core'
import { VueNodeViewRenderer } from '@tiptap/vue-3'
import AttachmentChipView from './AttachmentChipView.vue'
import {
  normalizeAttachmentMeta,
  normalizeAttachmentDisplay,
  normalizeAttachmentWidth,
  isVideoAttachmentExt,
  getFileExt
} from '@/utils/attachments'

export const AttachmentNode = Node.create({
  name: 'attachment',
  group: 'inline',
  inline: true,
  atom: true,
  selectable: true,
  draggable: true,

  addAttributes() {
    return {
      src: {
        default: '',
        parseHTML: (el) => el.getAttribute('data-attachment-src') || '',
        renderHTML: (attrs) => ({ 'data-attachment-src': attrs.src || '' })
      },
      name: {
        default: '',
        parseHTML: (el) => el.getAttribute('data-attachment-name') || el.textContent || '',
        renderHTML: (attrs) => ({ 'data-attachment-name': attrs.name || '' })
      },
      size: {
        default: 0,
        parseHTML: (el) => {
          const n = Number(el.getAttribute('data-attachment-size') || '0')
          return Number.isFinite(n) && n >= 0 ? Math.floor(n) : 0
        },
        renderHTML: (attrs) => ({ 'data-attachment-size': String(Number(attrs.size) || 0) })
      },
      ext: {
        default: '',
        parseHTML: (el) => (el.getAttribute('data-attachment-ext') || '').toLowerCase(),
        renderHTML: (attrs) => ({ 'data-attachment-ext': attrs.ext || '' })
      },
      mime: {
        default: 'application/octet-stream',
        parseHTML: (el) => el.getAttribute('data-attachment-mime') || 'application/octet-stream',
        renderHTML: (attrs) => ({ 'data-attachment-mime': attrs.mime || 'application/octet-stream' })
      },
      display: {
        default: 'inline',
        parseHTML: (el) => {
          const ext = (el.getAttribute('data-attachment-ext') || '').toLowerCase() ||
            getFileExt(el.getAttribute('data-attachment-src') || '')
          return normalizeAttachmentDisplay(el.getAttribute('data-attachment-display'), ext)
        },
        renderHTML: (attrs) => {
          if (attrs.display === 'block' && isVideoAttachmentExt(attrs.ext)) {
            return { 'data-attachment-display': 'block' }
          }
          return {}
        }
      },
      width: {
        default: null,
        parseHTML: (el) => normalizeAttachmentWidth(el.getAttribute('data-attachment-width')),
        renderHTML: (attrs) => {
          if (!isVideoAttachmentExt(attrs.ext)) return {}
          const w = normalizeAttachmentWidth(attrs.width)
          return w ? { 'data-attachment-width': String(w) } : {}
        }
      }
    }
  },

  parseHTML() {
    return [
      {
        tag: 'span[data-type="attachment"]'
      }
    ]
  },

  renderHTML({ node, HTMLAttributes }) {
    const meta = normalizeAttachmentMeta(node.attrs)
    const out = {
      ...HTMLAttributes,
      'data-type': 'attachment',
      'data-attachment-src': meta.src,
      'data-attachment-name': meta.name,
      'data-attachment-size': String(meta.size),
      'data-attachment-ext': meta.ext,
      'data-attachment-mime': meta.mime
    }
    if (meta.display === 'block' && isVideoAttachmentExt(meta.ext)) {
      out['data-attachment-display'] = 'block'
    } else {
      delete out['data-attachment-display']
    }
    if (meta.width && isVideoAttachmentExt(meta.ext)) {
      out['data-attachment-width'] = String(meta.width)
    } else {
      delete out['data-attachment-width']
    }
    return ['span', out, meta.name]
  },

  addCommands() {
    return {
      insertAttachment: (raw) => ({ chain }) => {
        const meta = normalizeAttachmentMeta(raw, { defaultForNew: true })
        if (!meta.src) return false
        return chain()
          .focus()
          .insertContent([
            {
              type: this.name,
              attrs: {
                src: meta.src,
                name: meta.name,
                size: meta.size,
                ext: meta.ext,
                mime: meta.mime,
                display: meta.display,
                width: meta.width
              }
            },
            { type: 'text', text: ' ' }
          ])
          .run()
      }
    }
  },

  addNodeView() {
    return VueNodeViewRenderer(AttachmentChipView)
  }
})
