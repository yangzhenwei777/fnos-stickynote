import { ref } from 'vue'
import { TextSelection } from '@tiptap/pm/state'
import { message } from '@/utils/message'
import { IS_DESKTOP } from '@/api/local/transport'
import { readDesktopClipboardText, readDesktopClipboardPayload } from '@/api/local/desktopNativeFile'
import { inspectHtmlImages, MIME_TO_EXT } from '@/utils/imageDetect'
import { uploadAndInsertImageFiles, pasteHtmlWithEmbeddedImages } from './imageUpload'
import { isMarkdownPaste, mdToHtml } from './pasteMarkdown'
import {
  isTableBackgroundSelection,
  applyTableCellBackground
} from './tableOps'
import {
  hasMultiSelection,
  extractMultiSelectionText,
  applyMultiToggleMark,
  applyMultiHighlight,
  applyMultiClearFormat,
  applyMultiDelete
} from './multiSelection'

/**
 * useEditorContextMenu — v2.7.4 非表格富文本编辑区自绘右键菜单状态与命令编排。
 *
 * 与既有右键体系分流：
 * - Shift + 右键 → 放行浏览器原生菜单；
 * - 命中 <img> → 放行原生图片菜单（复制图片/另存为）；
 * - 命中表格 <td>/<th> → 交由既有 TableContextMenu（保留多格 CellSelection）；
 * - 非表格 .ProseMirror 正文 → 打开本菜单。
 */
export function useEditorContextMenu (editor, onOpenSearch) {
  const editorCtx = ref({
    visible: false,
    x: 0,
    y: 0,
    blockPos: 0,
    hasSelection: false,
    isMultiSelection: false,
    marks: {
      bold: false,
      italic: false,
      underline: false,
      highlight: false
    }
  })

  function closeEditorContextMenu () {
    editorCtx.value = { ...editorCtx.value, visible: false }
  }

  function openEditorContextMenu (event) {
    const ed = editor.value
    if (!ed || !ed.view) return false
    let blockPos = ed.state.selection.from
    try {
      const coords = ed.view.posAtCoords({ left: event.clientX, top: event.clientY })
      if (typeof coords?.pos === 'number') blockPos = coords.pos
    } catch {
      try {
        if (event.target instanceof Node) {
          const domPos = ed.view.posAtDOM(event.target, 0)
          if (typeof domPos === 'number' && domPos >= 0) blockPos = domPos
        }
      } catch { /* fallback to selection.from */ }
    }
    const isMulti = hasMultiSelection(ed.state)
    const hasSel = isMulti || !ed.state.selection.empty
    editorCtx.value = {
      visible: true,
      x: event.clientX,
      y: event.clientY,
      blockPos,
      hasSelection: hasSel,
      isMultiSelection: isMulti,
      marks: {
        bold: ed.isActive('bold'),
        italic: ed.isActive('italic'),
        underline: ed.isActive('underline'),
        highlight: ed.isActive('highlight')
      }
    }
    return true
  }

  async function writeClipboardText (text) {
    if (!text) return false
    try {
      if (navigator?.clipboard?.writeText) {
        await navigator.clipboard.writeText(text)
        return true
      }
    } catch { /* fallback below */ }
    try {
      return document.execCommand('copy')
    } catch {
      return false
    }
  }

  async function readPlainClipboardText () {
    if (IS_DESKTOP) {
      try {
        const text = await readDesktopClipboardText()
        if (typeof text === 'string') return { ok: true, text }
      } catch { /* fallback below */ }
    }
    try {
      if (navigator?.clipboard?.readText) {
        const text = await navigator.clipboard.readText()
        return { ok: true, text: text || '' }
      }
    } catch { /* HTTP non-secure context or permission denied */ }
    return { ok: false, text: '' }
  }

  function getSelectedText (ed) {
    if (hasMultiSelection(ed.state)) return extractMultiSelectionText(ed.state)
    const { from, to, empty } = ed.state.selection
    if (empty) return ''
    return ed.state.doc.textBetween(from, to, '\n')
  }

  function focusBlockAt (ed, blockPos) {
    const maxPos = ed.state.doc.content.size
    const clamped = Math.max(0, Math.min(maxPos, blockPos))
    const tr = ed.state.tr.setSelection(TextSelection.near(ed.state.doc.resolve(clamped)))
    tr.setMeta('addToHistory', false)
    ed.view.dispatch(tr)
  }

  function deleteBlockAt (ed, blockPos) {
    const { state, view } = ed
    const maxPos = state.doc.content.size
    const clamped = Math.max(0, Math.min(maxPos, blockPos))
    const $pos = state.doc.resolve(clamped)
    // 向上寻找位于 doc 直接子级的顶层块（整段/标题/列表/引用/代码块）
    let depth = $pos.depth
    while (depth > 1) {
      const parentName = $pos.node(depth - 1).type.name
      if (parentName === 'doc') break
      depth--
    }
    if (depth < 1) return false
    const start = $pos.before(depth)
    const end = $pos.after(depth)
    const tr = state.tr
    if (state.doc.childCount <= 1) {
      tr.replaceWith(start, end, state.schema.nodes.paragraph.create())
    } else {
      tr.delete(start, end)
    }
    try {
      const nextPos = Math.max(0, Math.min(start + 1, tr.doc.content.size))
      tr.setSelection(TextSelection.near(tr.doc.resolve(nextPos)))
    } catch { /* ignore */ }
    view.dispatch(tr)
    view.focus()
    return true
  }

  async function handleEditorCtxCommand (cmd) {
    const ed = editor.value
    if (!ed) return
    const blockPos = editorCtx.value.blockPos
    switch (cmd) {
      case 'copy': {
        const text = getSelectedText(ed)
        if (!text) return
        const ok = await writeClipboardText(text)
        if (!ok) message.info('请使用 Ctrl+C 复制选中内容')
        ed.commands.focus()
        return
      }
      case 'cut': {
        const text = getSelectedText(ed)
        if (!text) return
        await writeClipboardText(text)
        if (hasMultiSelection(ed.state)) {
          applyMultiDelete(ed.view)
        } else {
          ed.chain().focus().deleteSelection().run()
        }
        return
      }
      case 'paste': {
        if (IS_DESKTOP) {
          try {
            const payload = await readDesktopClipboardPayload()
            if ((payload?.kind === 'images' || payload?.kind === 'attachments' || payload?.kind === 'mixed')) {
              if (Array.isArray(payload.urls) && payload.urls.length) {
                for (const url of payload.urls) {
                  ed.chain().focus().insertContent(`<img src="${url}" alt="图片" />`).run()
                }
              }
              if (Array.isArray(payload.attachments) && payload.attachments.length) {
                for (const att of payload.attachments) {
                  if (att?.url || att?.src) {
                    ed.chain().focus().insertAttachment(att).run()
                  }
                }
              }
              if (payload.skipped_files > 0) {
                message.info(`已跳过 ${payload.skipped_files} 个不支持或超限的剪贴板文件`)
              }
              return
            }
            if (payload?.kind === 'text' && payload.text) {
              if (isMarkdownPaste(payload.text)) {
                const html = mdToHtml(payload.text)
                ed.chain().focus().insertContent(html !== payload.text ? html : payload.text).run()
              } else {
                ed.chain().focus().insertContent(payload.text).run()
              }
              return
            }
            if (payload?.skipped_files > 0) {
              message.warning('剪贴板文件格式不受支持或超出大小限制')
              ed.commands.focus()
              return
            }
            ed.commands.focus()
            return
          } catch { /* fallback below */ }
        }
        try {
          if (navigator?.clipboard?.read) {
            const clipItems = await navigator.clipboard.read()
            let htmlStr = ''
            const imgFiles = []
            for (const item of clipItems) {
              if (item.types.includes('text/html')) {
                const blob = await item.getType('text/html')
                htmlStr = await blob.text()
              }
              for (const t of ['image/gif', 'image/webp', 'image/apng', 'image/png', 'image/jpeg']) {
                if (item.types.includes(t)) {
                  const blob = await item.getType(t)
                  const ext = MIME_TO_EXT[t] || '.png'
                  imgFiles.push(new File([blob], `clipboard${ext}`, { type: t }))
                  break
                }
              }
            }
            const htmlInfo = inspectHtmlImages(htmlStr)
            if (htmlInfo.hasAnimatedDataImage && !imgFiles.some(f => f.type === 'image/gif')) {
              await pasteHtmlWithEmbeddedImages(ed, htmlStr)
              return
            }
            if (imgFiles.length > 0) {
              await uploadAndInsertImageFiles(ed, imgFiles)
              return
            }
            if (htmlInfo.hasDataImage) {
              await pasteHtmlWithEmbeddedImages(ed, htmlStr)
              return
            }
          }
        } catch { /* fall back to plain text below */ }
        const res = await readPlainClipboardText()
        if (!res.ok) {
          message.info('当前浏览环境限制直接读取剪贴板，请使用 Ctrl+V 粘贴')
          ed.commands.focus()
          return
        }
        if (res.text) {
          ed.chain().focus().insertContent(res.text).run()
        } else {
          ed.commands.focus()
        }
        return
      }
      case 'pastePlain': {
        const res = await readPlainClipboardText()
        if (!res.ok) {
          message.info('当前浏览环境限制直接读取剪贴板，请使用 Ctrl+V 粘贴')
          ed.commands.focus()
          return
        }
        if (res.text) {
          ed.chain().focus().insertContent(res.text).run()
        } else {
          ed.commands.focus()
        }
        return
      }
      case 'selectAll':
        ed.chain().focus().selectAll().run()
        return
      case 'bold':
      case 'italic':
      case 'underline':
        if (hasMultiSelection(ed.state) && applyMultiToggleMark(ed, cmd)) return
        if (cmd === 'bold') ed.chain().focus().toggleBold().run()
        else if (cmd === 'italic') ed.chain().focus().toggleItalic().run()
        else ed.chain().focus().toggleUnderline().run()
        return
      case 'highlight':
        if (hasMultiSelection(ed.state) && applyMultiHighlight(ed, '#fde047')) return
        ed.chain().focus().toggleHighlight({ color: '#fde047' }).run()
        return
      case 'clearFormat':
        if (hasMultiSelection(ed.state) && applyMultiClearFormat(ed)) return
        if (isTableBackgroundSelection(ed)) {
          applyTableCellBackground(ed, null)
        }
        ed.chain().unsetAllMarks().clearNodes().focus().run()
        return
      case 'search':
        if (typeof onOpenSearch === 'function') onOpenSearch()
        return
      case 'deleteBlock':
        deleteBlockAt(ed, blockPos)
        return
      default:
        break
    }

    if (cmd.startsWith('convert:')) {
      const target = cmd.slice('convert:'.length)
      focusBlockAt(ed, blockPos)
      const chain = ed.chain().focus()
      if (target === 'paragraph') chain.setParagraph().run()
      else if (target === 'h1') chain.toggleHeading({ level: 1 }).run()
      else if (target === 'h2') chain.toggleHeading({ level: 2 }).run()
      else if (target === 'h3') chain.toggleHeading({ level: 3 }).run()
      else if (target === 'bulletList') chain.toggleBulletList().run()
      else if (target === 'orderedList') chain.toggleOrderedList().run()
      else if (target === 'taskList') chain.toggleTaskList().run()
      else if (target === 'blockquote') chain.toggleBlockquote().run()
      else if (target === 'codeBlock') chain.toggleCodeBlock().run()
    }
  }

  return {
    editorCtx,
    openEditorContextMenu,
    closeEditorContextMenu,
    handleEditorCtxCommand
  }
}
