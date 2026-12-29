<template>
  <div
    v-if="editor"
    class="tiptap-editor"
  >
    <EditorToolbar
      :editor="editor"
      :tick="toolbarTick"
      :search-open="searchOpen"
      :shortcuts-open="shortcutsOpen"
      :show-outline-btn="showOutlineBtn"
      :outline-open="outlineOpen"
      @toggle-search="toggleSearchBar"
      @open-shortcuts="shortcutsOpen = true"
      @toggle-outline="emit('toggle-outline')"
    />

    <SearchReplaceBar
      ref="searchBarRef"
      :editor="editor"
      :visible="searchOpen"
      :show-replace="searchShowReplace"
      :scroll-host="editorScrollRef"
      :tick="toolbarTick"
      @close="closeSearchBar"
    />

    <div class="editor-body">
      <div
        ref="editorScrollRef"
        class="editor-content"
        @mousedown.capture="onEditorMouseDown"
        @mousemove="onEditorMouseMove"
        @mouseleave="hideTablePlus"
        @scroll.passive="hideTablePlus"
        @contextmenu="handleContentContextMenu"
      >
        <editor-content :editor="editor" />

        <!-- v2.7.2 表格悬停快速增列/增行 + 按钮（Joplin 风格：贴合当前列右边框/首列下边框交界线） -->
        <button
          v-if="tablePlus.colVisible"
          type="button"
          class="table-plus-btn table-plus-col"
          title="右侧插入列"
          aria-label="右侧插入列"
          :style="{ left: tablePlus.colX + 'px', top: tablePlus.colY + 'px' }"
          @mousedown.prevent.stop
          @click.stop="onTablePlusAddCol"
        >
          <svg
            viewBox="0 0 16 16"
            width="11"
            height="11"
            fill="none"
            stroke="currentColor"
            stroke-width="2.2"
            stroke-linecap="round"
          ><line
            x1="8"
            y1="3"
            x2="8"
            y2="13"
          /><line
            x1="3"
            y1="8"
            x2="13"
            y2="8"
          /></svg>
        </button>
        <button
          v-if="tablePlus.rowVisible"
          type="button"
          class="table-plus-btn table-plus-row"
          title="下方插入行"
          aria-label="下方插入行"
          :style="{ left: tablePlus.rowX + 'px', top: tablePlus.rowY + 'px' }"
          @mousedown.prevent.stop
          @click.stop="onTablePlusAddRow"
        >
          <svg
            viewBox="0 0 16 16"
            width="11"
            height="11"
            fill="none"
            stroke="currentColor"
            stroke-width="2.2"
            stroke-linecap="round"
          ><line
            x1="8"
            y1="3"
            x2="8"
            y2="13"
          /><line
            x1="3"
            y1="8"
            x2="13"
            y2="8"
          /></svg>
        </button>
      </div>
      <slot name="outline" />
    </div>

    <TableContextMenu
      :visible="tableCtx.visible"
      :x="tableCtx.x"
      :y="tableCtx.y"
      :context="tableCtx.context"
      @close="closeTableContextMenu"
      @command="handleTableCtxCommand"
    />

    <EditorContextMenu
      :visible="editorCtx.visible"
      :x="editorCtx.x"
      :y="editorCtx.y"
      :has-selection="editorCtx.hasSelection"
      :marks="editorCtx.marks"
      @close="closeEditorContextMenu"
      @command="handleEditorCtxCommand"
    />

    <SlashMenu
      v-if="slashOpen"
      ref="slashMenuRef"
      :items="slashItems"
      :active-index="slashIndex"
      :top="slashPos.top"
      :left="slashPos.left"
      @select="applySlashItem"
      @hover="slashIndex = $event"
    />

    <EditorShortcutsPanel
      :visible="shortcutsOpen"
      @close="shortcutsOpen = false"
    />
  </div>
</template>

<script setup>
// 纪律 5.1（v21.85 豁免；评审 B4 拆分进行中）：本文件工具栏呈现层已外提，行数进一步下降。
// 已外提（纯定义、零组件实例依赖）→ editor/ 目录：
//   icons.js：svg/IC；constants.js：FONTS、FONT_SIZES、EMIT_DEBOUNCE、EMIT_MAX_WAIT、IMAGE_MAX_EDGE、IMAGE_SKIP_TYPES；
//   extensions.js：FontFamily、FontSize、ResizableImage、IndentParagraph(+changeIndent)、StickyTaskItem(+isTouchDevice)。
// 剩余组件耦合部分（引用 editor.value 与组件本地 ref：toolbarTick、scheduleEmit）：
//   ① ✅ 工具栏模板 + 纯命令处理器 → editor/EditorToolbar.vue（B4-4c 阶段A：呈现层/命令按钮迁入；
//        阶段B：格式刷状态机 + 插入链接 + 图片上传/粘贴（含 Markdown）全部内聚进子组件，
//        子组件自订阅 editor selectionUpdate/blur + view.dom Esc/paste，本组件不再持有 painter/上传逻辑）；
//   ② useEditor 生命周期胶水 + 内容回流（scheduleEmit/flushContent）+ toolbarTick 驱动留本组件；
//   ③ 与 NotesView 的弹框组件化联动（另立项）。
import { useEditor, EditorContent } from '@tiptap/vue-3'
import { watch, ref, inject } from 'vue'
import '@/styles/attachment-capsule.css'
import StarterKit from '@tiptap/starter-kit'
// v21.109 tiptap 3.x 迁移：Placeholder 并入 @tiptap/extensions（命名导入；本项目仅用 placeholder 文本，
// 被移除的 considerAnyAsEmpty 选项未使用）
import { Placeholder } from '@tiptap/extensions'
import Color from '@tiptap/extension-color'
// v21.109 tiptap 3.x：extension-text-style 改为命名导出（v3 无 default；新增 TextStyleKit 可选，本项目沿用单包）
import { TextStyle } from '@tiptap/extension-text-style'
import Underline from '@tiptap/extension-underline'
import Link from '@tiptap/extension-link'
import TextAlign from '@tiptap/extension-text-align'
import Highlight from '@tiptap/extension-highlight'
// v21.109 tiptap 3.x 迁移：task-list / task-item 并入 @tiptap/extension-list（命名导入）
import { TaskList } from '@tiptap/extension-list'
import CodeBlockLowlight from '@tiptap/extension-code-block-lowlight'
// v21.220：代码块复制按钮（widget decoration，不动 schema/渲染，见 codeBlockCopy.js 头注）
import { CodeBlockCopy } from './editor/codeBlockCopy'
// v2.2.2 R3：单元格列宽回读三通道（colwidth 属性 / col width 属性 / col style width）——
// 替代 R2 的「载入前正则改写 HTML」（那实现残留 '>' 致「每点一次编辑多一行 >」）
// v2.8.3-3：StickyTableRow 扩展表格行高属性（rowHeight → <tr style="height: Npx">）
import { StickyTableCell, StickyTableHeader, StickyTableRow } from './editor/tableExt'
import { getTableCellContext } from './editor/tableOps'
// v2.2.2 R4（方案 A）：列宽渲染投影为百分比（colgroup % + 固定布局 + 100% 宽），
// 与预览/长图/md 同比例；存储仍保留 px（拖拽算法依赖 px）
import { StickyTable, PctTableView } from './editor/tablePctView'
// v2.2.2 R5：百分比渲染与官方 px 拖拽协议的桥接（按下前归一 px 域 + 松开后
// 保持总宽重平衡），修复 R4「把手与光标错位 / 表格乱跳 / 拖 80 只变 35」。
import { TablePctResize } from './editor/tablePctResize'
import { lowlight } from 'lowlight/lib/common.js'
import EditorToolbar from './editor/EditorToolbar.vue'
import SearchReplaceBar from './editor/SearchReplaceBar.vue'
import SlashMenu from './editor/SlashMenu.vue'
import TableContextMenu from './editor/TableContextMenu.vue'
import EditorContextMenu from './editor/EditorContextMenu.vue'
import EditorShortcutsPanel from './editor/EditorShortcutsPanel.vue'
import { MultiSelection } from './editor/multiSelection'
import { LineHeight, getActiveLineHeight } from './editor/lineHeight'
import { SearchReplace, getSearchState } from './editor/searchReplace'
import { useSlashMenu } from './editor/useSlashMenu'
import { useTableInteractions } from './editor/useTableInteractions'
import { useEditorContextMenu } from './editor/useEditorContextMenu'
import { EMIT_DEBOUNCE, EMIT_MAX_WAIT } from './editor/constants'
import { FontFamily, FontSize, ResizableImage, IndentParagraph, StickyTaskItem } from './editor/extensions'
import { AttachmentNode } from './editor/attachmentNode'
// v2.2.1（用户反馈 2b）：Markdown 粘贴转换迁移至官方 editorProps.handlePaste（防双插）
import { isMarkdownPaste, mdToHtml } from './editor/pasteMarkdown'
import { IS_DESKTOP } from '@/api/local/transport'
import { readDesktopClipboardPayload } from '@/api/local/desktopNativeFile'
import { inspectHtmlImages } from '@/utils/imageDetect'
import { classifyUploadFiles } from '@/utils/attachments'
import { uploadAttachment } from '@/api/attachments'
import { ATTACHMENT_ACTIONS_KEY } from '@/composables/useAttachmentUploadQueue'
import { message } from '@/utils/message'
import {
  extractClipboardImageFiles,
  uploadAndInsertImageFiles,
  pasteHtmlWithEmbeddedImages
} from './editor/imageUpload'
// v2.2.2 R3（R2 缺陷修复）：清理 R2 列宽缺陷遗留的「表格前纯 > 段落」。
// 只剥紧邻表格的纯 '>' 段落，真实正文不受影响；幂等（清理后再载入无变化）。
import { stripLegacyColWidthArtifacts } from './editor/tableColWidth'

const props = defineProps({
  modelValue: {
    type: String,
    default: ''
  },
  showOutlineBtn: {
    type: Boolean,
    default: false
  },
  outlineOpen: {
    type: Boolean,
    default: false
  }
})

const emit = defineEmits(['update:modelValue', 'ready', 'toggle-outline'])
const attachmentActions = inject(ATTACHMENT_ACTIONS_KEY, null)

function extractAllTransferFiles(dt) {
  if (!dt) return []
  const files = []
  const seen = new Set()
  const push = (f) => {
    if (!f) return
    const key = `${f.name || ''}|${f.size || 0}|${f.type || ''}|${f.lastModified || 0}`
    if (seen.has(key)) return
    seen.add(key)
    files.push(f)
  }
  if (dt.files && dt.files.length) {
    for (const f of Array.from(dt.files)) push(f)
  }
  if (dt.items && dt.items.length) {
    for (const item of Array.from(dt.items)) {
      if (item.kind === 'file') {
        const f = typeof item.getAsFile === 'function' ? item.getAsFile() : null
        if (f) push(f)
      }
    }
  }
  return files
}

async function handleNonImageAttachments(ed, attachments, rejected) {
  if (attachments.length) {
    if (typeof attachmentActions?.enqueueFiles === 'function') {
      attachmentActions.enqueueFiles(attachments)
    } else if (ed) {
      for (const file of attachments) {
        try {
          const uploaded = await uploadAttachment(file)
          ed.chain().focus().insertAttachment(uploaded).run()
        } catch (err) {
          message.errorOnce(err?.response?.data?.error || err?.message || `附件「${file.name}」上传失败`)
        }
      }
    }
  }
  if (rejected.length) {
    const first = rejected[0]
    const more = rejected.length > 1 ? ` 等 ${rejected.length} 个文件` : ''
    message.warning(`${first.reason}（${first.file?.name || '未知文件'}${more}）`)
  }
}

// ---- 工具栏线性图标（Feather/Lucide 风格，参照为知笔记扁平线框设计）----

// 字体 / 字号选项

// 段落缩进扩展：data-indent(0~5) → margin-left 步进 2em

// ---- v21.85 性能优化：去除"每事务全量序列化 + v-model 回流"热路径 ----
// 旧实现每次事务都 editor.getHTML() 全量序列化并 emit，父组件更新 currentNote.content
// 又经 props 回流触发本组件重渲染 + watch 内二次 getHTML() 比对，大笔记下单次格式操作
// 100~600ms。新实现：① 内容真相留在 ProseMirror，emit 防抖合并；② watch 用
// lastEmittedHtml 字符串比对，不再二次 getHTML()；③ 工具栏高亮由 onTransaction 驱动
// 轻量 toolbarTick，不再依赖父组件重渲染；④ 关键路径经 flushContent() 立即同步。
// 回流基线必须取编辑器**规范化后**的 HTML（onMount 时落定）。若用原始 props 串作基线，
// 换行、链接 rel、b→strong、样式顺序、表格列宽投影等规范化差异会被误判为用户编辑 ⇒
// 点【编辑】再点【预览】即 markDirty → 自动保存 → updated_at 变化 → 笔记被置顶。
let lastEmittedHtml = props.modelValue
let emitTimer = null
let firstDirtyAt = 0

function flushContent() {
  const ed = editor.value
  if (!ed) return ''
  const html = ed.getHTML()
  if (html !== lastEmittedHtml) {
    lastEmittedHtml = html
    emit('update:modelValue', html)
  }
  return html
}

function scheduleEmit() {
  const now = Date.now()
  if (!firstDirtyAt) firstDirtyAt = now
  if (emitTimer) clearTimeout(emitTimer)
  // 连续输入不逐键序列化；停顿 250ms 或最长 2000ms 必发一次
  const delay = now - firstDirtyAt >= EMIT_MAX_WAIT ? 0 : EMIT_DEBOUNCE
  emitTimer = setTimeout(() => {
    emitTimer = null
    firstDirtyAt = 0
    flushContent()
  }, delay)
}

function cancelPendingEmit() {
  if (emitTimer) { clearTimeout(emitTimer); emitTimer = null }
  firstDirtyAt = 0
}

// 工具栏状态响应式驱动：editor 实例非响应式，事务发生后递增本 tick。
// B4-4c 拆分后本 tick 经 :tick 传入 editor/EditorToolbar.vue，其内部 computed 依赖
// props.tick → 子组件重渲染 → 工具栏 isActive/can 重算（沿用旧版「光标移入粗体区即点亮」修复）。
const toolbarTick = ref(0)
let toolbarSig = ''

// 工具栏可见状态签名：全部高亮/禁用态相关探针的轻量拼接。
// 探针均为选区级遍历（廉价），整体远小于一次工具栏重渲染的成本。
function computeToolbarSig() {
  const ed = editor.value
  if (!ed) return ''
  const parts = []
  const names = ['bold', 'italic', 'underline', 'strike', 'bulletList', 'orderedList', 'taskList', 'blockquote', 'codeBlock', 'link', 'table']
  for (const n of names) parts.push(ed.isActive(n) ? 1 : 0)
  parts.push(ed.isActive('heading', { level: 1 }) ? 1 : 0)
  parts.push(ed.isActive('heading', { level: 2 }) ? 1 : 0)
  parts.push(ed.isActive('heading', { level: 3 }) ? 1 : 0)
  parts.push(ed.isActive({ textAlign: 'center' }) ? 1 : 0)
  parts.push(ed.isActive({ textAlign: 'right' }) ? 1 : 0)
  const ts = ed.getAttributes('textStyle')
  parts.push(ts.color || '', ts.fontFamily || '', ts.fontSize || '')
  parts.push(ed.getAttributes('highlight').color || '')
  parts.push(getActiveLineHeight(ed))
  parts.push(ed.can().mergeCells() ? 1 : 0)
  parts.push(ed.can().splitCell() ? 1 : 0)
  if (ed.isActive('table')) {
    const tctx = getTableCellContext(ed.state)
    parts.push(
      tctx?.rowHeightMode || '',
      tctx?.rowHeight ?? '',
      tctx?.canIncreaseRowHeight ? 1 : 0,
      tctx?.canDecreaseRowHeight ? 1 : 0
    )
  }
  const sr = getSearchState(ed)
  parts.push(sr.matches.length, sr.activeIndex, sr.invalidRegex ? 1 : 0)
  parts.push(ed.can().undo() ? 1 : 0)
  parts.push(ed.can().redo() ? 1 : 0)
  return parts.join('|')
}

// ---- v2.7.4 查找和替换状态（Ctrl/Cmd+F 查找、Ctrl/Cmd+H 替换）+ v2.7.5-2 快捷键说明浮层 ----
const searchOpen = ref(false)
const searchShowReplace = ref(false)
const searchBarRef = ref(null)
const shortcutsOpen = ref(false)

function openSearchBar(withReplace = false) {
  searchShowReplace.value = Boolean(withReplace)
  if (searchOpen.value) {
    searchBarRef.value?.focusFind(true)
    return
  }
  searchOpen.value = true
}

function closeSearchBar() {
  searchOpen.value = false
  searchShowReplace.value = false
}

function toggleSearchBar() {
  if (searchOpen.value) closeSearchBar()
  else openSearchBar(false)
}

function handleEditorKeyDown(_view, event) {
  if (handleSlashKeyDown(event)) return true
  const mod = event.ctrlKey || event.metaKey
  if (mod && !event.altKey) {
    const k = (event.key || '').toLowerCase()
    if (k === 'f') {
      event.preventDefault()
      openSearchBar(false)
      return true
    }
    if (k === 'h') {
      event.preventDefault()
      openSearchBar(true)
      return true
    }
  }
  return false
}

const editor = useEditor({
  editorProps: {
    // v2.7.5 统一收口粘贴管线（消除工具栏 DOM paste 与 editorProps.handlePaste 双监听竞态）：
    // 1. HTML 含内嵌动图（data:image/gif|webp|apng）且文件项无动图时优先提取 HTML 真动图（避免浏览器复制图片退化为静态 PNG）；
    // 2. 剪贴板含图片/动图文件项（兼容空 MIME）直接走动图保护上传；
    // 3. 桌面端若 WebView2 未暴露 CF_HDROP 文件流，回退 Wails ReadClipboardPayload 读取本地复制的动图文件；
    // 4. HTML 含静态 data:image/ 内嵌图时先上传替换为 /uploads/... 再插入；
    // 5. 纯 Markdown 文本沿用 v2.2.1 官方转换。
    handlePaste: (_view, event) => {
      const cd = event.clipboardData
      if (!cd) return false
      const text = cd.getData('text/plain') || ''
      const html = cd.getData('text/html') || ''
      const files = extractClipboardImageFiles(cd)
      const allFiles = extractAllTransferFiles(cd)
      const { attachments: nonImageAttachments, rejected: rejectedFiles } = classifyUploadFiles(
        allFiles.filter((f) => !files.includes(f))
      )
      const htmlInfo = inspectHtmlImages(html)
      const hasAnimatedFile = files.some(f => /^(image\/gif|image\/apng)$/i.test(f.type || '') || /\.(gif|apng)$/i.test(f.name || ''))

      if (htmlInfo.hasAnimatedDataImage && !hasAnimatedFile) {
        event.preventDefault()
        pasteHtmlWithEmbeddedImages(editor.value, html)
        return true
      }
      if ((files.length > 0 || nonImageAttachments.length > 0 || rejectedFiles.length > 0) && !(text && isMarkdownPaste(text))) {
        event.preventDefault()
        if (files.length > 0) {
          uploadAndInsertImageFiles(editor.value, files)
        }
        if (nonImageAttachments.length > 0 || rejectedFiles.length > 0) {
          handleNonImageAttachments(editor.value, nonImageAttachments, rejectedFiles)
        }
        return true
      }
      if (IS_DESKTOP && !text && !html && allFiles.length === 0) {
        event.preventDefault()
        readDesktopClipboardPayload().then((payload) => {
          const ed = editor.value
          if (!ed || !payload) return
          if ((payload.kind === 'images' || payload.kind === 'mixed') && Array.isArray(payload.urls) && payload.urls.length) {
            for (const url of payload.urls) {
              ed.chain().focus().insertContent(`<img src="${url}" alt="图片" />`).run()
            }
          }
          if ((payload.kind === 'attachments' || payload.kind === 'mixed') && Array.isArray(payload.attachments) && payload.attachments.length) {
            for (const att of payload.attachments) {
              if (att?.url || att?.src) {
                ed.chain().focus().insertAttachment(att).run()
              }
            }
          }
          if (payload.kind === 'text' && payload.text) {
            if (isMarkdownPaste(payload.text)) {
              const converted = mdToHtml(payload.text)
              ed.chain().focus().insertContent(converted !== payload.text ? converted : payload.text).run()
            } else {
              ed.chain().focus().insertContent(payload.text).run()
            }
          }
          if (payload.skipped_files > 0) {
            message.warning(`已跳过 ${payload.skipped_files} 个不支持或超限的剪贴板文件`)
          }
        }).catch(() => { /* ignore fallback error */ })
        return true
      }
      if (htmlInfo.hasDataImage) {
        event.preventDefault()
        pasteHtmlWithEmbeddedImages(editor.value, html)
        return true
      }
      if (!text || !isMarkdownPaste(text)) return false
      const converted = mdToHtml(text)
      if (converted === text) return false
      event.preventDefault()
      editor.value?.chain().focus().insertContent(converted).run()
      return true
    },
    handleDOMEvents: {
      // v2.8.1-8：禁止在表格内选中表格或文字后触发原生/ProseMirror 拖拽移动（防误操作；列宽/总宽把手走 mousedown 不受影响）
      dragstart: (view, event) => {
        const target = event.target
        if (target instanceof Element && target.closest('table')) {
          event.preventDefault()
          return true
        }
        const sel = view.state?.selection
        if (sel) {
          if (sel.$anchorCell || sel.$headCell) {
            event.preventDefault()
            return true
          }
          const inTable = ($pos) => {
            for (let d = $pos.depth; d > 0; d--) {
              if ($pos.node(d).type.name === 'table') return true
            }
            return false
          }
          if (inTable(sel.$from) || inTable(sel.$to)) {
            event.preventDefault()
            return true
          }
        }
        return false
      }
    },
    handleDrop: (view, event, _slice, moved) => {
      if (moved) {
        const target = event.target
        const sel = view.state?.selection
        const inTableTarget = target instanceof Element && Boolean(target.closest('table'))
        const inTableSel = Boolean(sel && (sel.$anchorCell || sel.$headCell || (() => {
          for (let d = sel.$from.depth; d > 0; d--) {
            if (sel.$from.node(d).type.name === 'table') return true
          }
          return false
        })()))
        if (inTableTarget || inTableSel) {
          event.preventDefault()
          return true
        }
        return false
      }
      const allFiles = extractAllTransferFiles(event.dataTransfer)
      if (!allFiles.length) return false
      const { images, attachments, rejected } = classifyUploadFiles(allFiles)
      event.preventDefault()
      try {
        const coords = view.posAtCoords({ left: event.clientX, top: event.clientY })
        if (coords && typeof coords.pos === 'number') {
          editor.value?.commands.setTextSelection(coords.pos)
        }
      } catch { /* fallback to current selection */ }
      if (images.length) {
        uploadAndInsertImageFiles(editor.value, images)
      }
      if (attachments.length || rejected.length) {
        handleNonImageAttachments(editor.value, attachments, rejected)
      }
      return true
    },
    handleKeyDown: (view, event) => handleEditorKeyDown(view, event)
  },
  extensions: [
    // v21.109 tiptap 3.x：StarterKit 默认内置 Link/Underline/ListKeymap——本项目对
    // Link（openOnClick/HTMLAttributes）与 Underline（保持独立配置位）单独 configure，
    // 故在 StarterKit 内禁用对应版本避免双实例；paragraph:false 沿用（IndentParagraph 接管）。
    // codeBlock 同样由下方 CodeBlockLowlight 接管，避免重复注册导致扩展配置不确定。
    StarterKit.configure({ paragraph: false, link: false, underline: false, codeBlock: false }),
    IndentParagraph,
    Placeholder.configure({
      placeholder: '开始写作...'
    }),
    Color,
    TextStyle,
    FontFamily,
    FontSize,
    Underline,
    Link.configure({
      openOnClick: true,
      // 评审 P2：编辑态点击即生效，须在此校验 href，拒绝 javascript:/data:/vbscript: 等危险协议
      validate: (href) => /^(?:https?:|mailto:|tel:|\/|#)/i.test((href || '').trim()),
      HTMLAttributes: { target: '_blank', rel: 'noopener noreferrer' }
    }),
    TextAlign.configure({
      types: ['heading', 'paragraph']
    }),
    Highlight.configure({ multicolor: true }),
    TaskList,
    // v21.113：StickyTaskItem = 官方 TaskItem 覆写（触屏勾选跳过 focus，修复移动端弹键盘/跳顶）
    StickyTaskItem.configure({ nested: true }),
    ResizableImage.configure({
      inline: false,
      allowBase64: true
    }),
    AttachmentNode,
    CodeBlockLowlight.configure({
      lowlight
    }),
    // v21.220：代码块右上角复制按钮（编辑态；预览态由 NotesView 调 attachCodeCopyButtons）
    CodeBlockCopy,
    // v2.7.2：Ctrl 多选文本与批量格式化/删除/拼接复制扩展
    MultiSelection,
    // v2.7.4：段落/标题行距与自研查找替换装饰器
    LineHeight,
    SearchReplace,
    StickyTable.configure({
      resizable: true,
      View: PctTableView,
      // v2.2.2 R5：固定宽（100%）表格里最后一列右边界没有可移动空间，
      // 关闭最后一列拖拽，避免「拖右边缘却整表缩放」的错位感
      lastColumnResizable: false
    }),
    TablePctResize,
    StickyTableRow,
    StickyTableHeader,
    StickyTableCell
  ],
  content: stripLegacyColWidthArtifacts(props.modelValue),
  onMount: ({ editor: ed }) => {
    // onCreate 是 setTimeout(0) 异步事件，不能作为"未修改"基线落定点；
    // onMount 在视图创建后同步触发，先于任何用户/程序化事务。
    lastEmittedHtml = ed.getHTML()
    emit('ready', lastEmittedHtml)
  },
  onUpdate: () => {
    // v21.85：不再每事务全量 getHTML() 回流，防抖合并后统一发出
    updateSlashState()
    scheduleEmit()
  },
  onSelectionUpdate: () => {
    if (slashOpen.value) updateSlashState()
  },
  onBlur: () => {
    closeSlash()
  },
  onTransaction: () => {
    // v21.85：工具栏高亮改由事务驱动（含纯选区变化），不再依赖 v-model 回流。
    // 仅当工具栏可见状态签名实际变化时才触发重渲染——连续输入/拖选时
    // 签名稳定 → 几乎零重渲染；单次格式操作即时刷新（无帧延迟）
    const sig = computeToolbarSig()
    if (sig !== toolbarSig) {
      toolbarSig = sig
      toolbarTick.value++
    }
  },
  // 注：v2.2.1 起 Markdown 文本粘贴转换经上方 editorProps.handlePaste 官方钩子处理；
  //     图片粘贴兜底与格式刷 Esc/selectionUpdate/blur 仍在 EditorToolbar.vue 自订阅
  //     （onMounted 注册、onBeforeUnmount 解绑）。
  onDestroy: () => {
    // v21.85：卸载前把防抖窗口内的未发内容同步给父组件，防止编辑丢失
    flushContent()
    cancelPendingEmit()
    closeSlash()
    closeSearchBar()
    closeEditorContextMenu()
    clearTableCtxHighlight()
  }
})

// ---- 2.4.0 斜杠命令（逻辑外提至 useSlashMenu.js；v2.7.5-2 接入滚动容器与菜单实测高度）----
const editorScrollRef = ref(null)
const slashMenuRef = ref(null)
const {
  slashOpen,
  slashIndex,
  slashPos,
  slashItems,
  closeSlash,
  updateSlashState,
  applySlashItem,
  handleSlashKeyDown
} = useSlashMenu(editor, editorScrollRef, () => slashMenuRef.value?.getHeight?.() || 0)

// ---- v2.7.2 表格悬停交界线 + 号与表内右键编辑菜单（逻辑外提至 useTableInteractions.js）----
const {
  tablePlus,
  tableCtx,
  hideTablePlus,
  clearTableCtxHighlight,
  closeTableContextMenu,
  onEditorMouseDown,
  onEditorMouseMove,
  onTablePlusAddCol,
  onTablePlusAddRow,
  onEditorContextMenu,
  handleTableCtxCommand
} = useTableInteractions(editor, editorScrollRef)

// ---- v2.7.4 非表格编辑区自绘右键菜单（逻辑外提至 useEditorContextMenu.js）----
const {
  editorCtx,
  openEditorContextMenu,
  closeEditorContextMenu,
  handleEditorCtxCommand
} = useEditorContextMenu(editor, () => openSearchBar(false))

// v2.7.4 编辑区右键四路分流：Shift+右键/图片放行原生 → 表格走 TableContextMenu → 非表格正文走 EditorContextMenu
function handleContentContextMenu(e) {
  if (e.shiftKey) return
  const target = e.target
  if (!(target instanceof Element)) return
  if ((target.tagName || '').toUpperCase() === 'IMG') return
  if (target.closest('.sn-att-node-wrap, span[data-type="attachment"]')) return
  if (target.closest('.ProseMirror table td, .ProseMirror table th')) {
    closeEditorContextMenu()
    onEditorContextMenu(e)
    return
  }
  if (!target.closest('.ProseMirror')) return
  e.preventDefault()
  e.stopPropagation()
  hideTablePlus()
  closeTableContextMenu()
  openEditorContextMenu(e)
}

function scrollToHeading(index, selector = 'h1, h2, h3', flash = false) {
  const host = editorScrollRef.value
  if (!host) return
  if (typeof index !== 'number' || index < 0) {
    host.scrollTo({ top: 0, behavior: 'smooth' })
    return
  }
  const headings = host.querySelectorAll(selector)
  const target = headings[index]
  if (!target) return
  target.scrollIntoView({ behavior: 'smooth', block: 'start' })
  if (flash) {
    target.classList.remove('sn-heading-jump-flash')
    void target.offsetWidth
    target.classList.add('sn-heading-jump-flash')
    setTimeout(() => target.classList.remove('sn-heading-jump-flash'), 1600)
  }
}

// v21.85：flushContent 供父组件在保存/切换/预览等关键路径强制同步内容；
// v2.7.5-2：openSearchBar / closeSearchBar 供 NotesView 全局 Ctrl+F/H 接管调用；
// v2.8.1-6：scrollToHeading 供编辑态大纲 / 思维导图节点跳转调用；
// editor 暴露供组件测试断言（生产代码不应直接使用）
defineExpose({ flushContent, editor, openSearchBar, closeSearchBar, scrollToHeading })

watch(() => props.modelValue, (newValue) => {
  const ed = editor.value
  if (!ed) return
  // v21.85：与上次已发出内容比对即可识别"自身 emit 的回声"，
  // 不再调 editor.getHTML() 二次序列化；仅外部变更（草稿恢复/解密/切换笔记）才 setContent
  if (newValue === lastEmittedHtml) return
  // v21.109 tiptap 3.x：v3 的 setContent 默认触发 update（v2 默认不触发）——
  // 必须显式 emitUpdate:false，否则外部 set 会回声触发 onUpdate→scheduleEmit→dirty 误置。
  // v2.2.2 R3：外部变更（草稿恢复/解密/切换笔记）同样只做存量 > 段落清理（字符串比较仍用原始串）
  ed.commands.setContent(stripLegacyColWidthArtifacts(newValue), { emitUpdate: false })
  // 外部变更后的回声基线同样取规范化结果，避免下一次 flush 把规范化差异当成用户编辑
  lastEmittedHtml = ed.getHTML()
})

</script>

<style src="@/styles/tiptap-editor.css" scoped></style>
