// useToolbarController —— EditorToolbar 的全部工具栏逻辑（2026-11-03 巨型 Vue 拆分 刀5）。
// 抽取原则：零行为变化（script 体机械搬移），模板与 scoped 样式原样不动；
// 图标 IC / 字体常量（模板 v-for 引用）/ ColorPicker 留在 EditorToolbar.vue。
// 历史修复点注释（v21.85/89/200/220 等）全部原样保留——改动前先读懂，别删。
import { computed, ref, watch, inject, onMounted, onBeforeUnmount } from 'vue'
import { message } from '@/utils/message'
import { IS_DESKTOP } from '@/api/local/transport'
import { pickAndUploadImage, pickAndUploadAttachments } from '@/api/local/desktopNativeFile'
import { IC } from './icons'
import { FONTS } from './constants'
import { uploadAndInsertImageFiles } from './imageUpload'
import { uploadAttachment } from '@/api/attachments'
import { classifyUploadFiles } from '@/utils/attachments'
import { ATTACHMENT_ACTIONS_KEY } from '@/composables/useAttachmentUploadQueue'
import { getActiveLineHeight, resolveLineHeightPreset } from './lineHeight'
import {
  getTableCellContext,
  isTableBackgroundSelection,
  applyTableCellBackground,
  collectSelectedTableCells,
  stepTableRowHeight
} from './tableOps'
import { TABLE_ROW_HEIGHT_STEP } from './tableExt'
import {
  hasMultiSelection,
  applyMultiToggleMark,
  applyMultiTextStyleAttr,
  applyMultiHighlight,
  applyMultiLink,
  applyMultiClearFormat,
  applyMultiBlockType,
  applyMultiTextAlign,
  applyMultiIndent,
  applyMultiLineHeight,
  applyMultiListOrQuote
} from './multiSelection'

// props 为父组件传入的响应式 props 对象（editor 实例 + tick 信号），原样沿用。
export function useToolbarController (props) {

// ---- 格式刷状态机（B4-4c 阶段B 内聚；行为与阶段A父端逐字一致，含 v21.83 拖选稳定 180ms 修复）----
const painterActive = ref(false)
let painterMarks = null
let painterTimer = null

function cancelPainter() {
  if (painterTimer) {
    clearTimeout(painterTimer)
    painterTimer = null
  }
  painterMarks = null
  painterActive.value = false
}

function flushPainter() {
  const ed = props.editor
  if (!painterMarks || !ed) return
  if (ed.state.selection.empty) return
  const marks = painterMarks
  cancelPainter()
  let chain = ed.chain().focus()
  marks.forEach(({ type, attrs }) => {
    const markType = ed.schema.marks[type]
    if (markType) chain = chain.setMark(markType, attrs)
  })
  chain.run()
}

function togglePainter() {
  const ed = props.editor
  if (!ed) return
  if (painterActive.value) {
    cancelPainter()
    return
  }
  const { from, to, empty } = ed.state.selection
  if (empty) {
    message.info('请先选中带有格式的文字，再点击格式刷')
    return
  }
  const marks = []
  ed.state.doc.nodesBetween(from, to, (node) => {
    node.marks.forEach((m) => {
      if (!marks.some((x) => x.type === m.type.name)) {
        marks.push({ type: m.type.name, attrs: { ...m.attrs } })
      }
    })
  })
  if (!marks.length) {
    message.info('所选文字没有可复制的格式')
    return
  }
  painterMarks = marks
  painterActive.value = true
}

// ---- 插入链接（B4-4c 阶段B 内聚）----
function insertLink() {
  const ed = props.editor
  if (!ed) return
  const prev = ed.getAttributes('link')
  const url = window.prompt('输入链接地址', prev?.href || 'https://')
  if (url === null) return
  if (hasMultiSelection(ed.state)) {
    applyMultiLink(ed, url)
    return
  }
  if (url === '') {
    ed.chain().focus().unsetLink().run()
    return
  }
  ed.chain().focus().setLink({ href: url }).run()
}

// editor 事件订阅：selectionUpdate 驱动格式刷"选区稳定 180ms 后套用"；blur 作废待执行格式刷；
// Esc 取消。onMounted 注册、onBeforeUnmount 解绑（editor 实例由父组件持有，卸载时先解绑避免悬挂）。
function onSelectionUpdate() {
  if (painterActive.value && painterMarks) {
    const ed = props.editor
    if (!ed || ed.state.selection.empty) return
    if (painterTimer) clearTimeout(painterTimer)
    painterTimer = setTimeout(flushPainter, 180)
  }
}
function onBlur() {
  if (painterTimer) {
    clearTimeout(painterTimer)
    painterTimer = null
  }
}
function onKeydown(e) {
  if (e.key === 'Escape' && painterActive.value) cancelPainter()
}

let editorDom = null // onMounted 时捕获，卸载期不再回读 ed.view（彼时 view 已销毁）

onMounted(() => {
  const ed = props.editor
  if (!ed) return
  ed.on('selectionUpdate', onSelectionUpdate)
  ed.on('blur', onBlur)
  try {
    editorDom = ed.view.dom
    editorDom.addEventListener('keydown', onKeydown)
  } catch {
    // 极端情况下 view 未就绪：Esc 为增强项，事件订阅已生效，忽略
  }
})
onBeforeUnmount(() => {
  const ed = props.editor
  if (ed) {
    ed.off('selectionUpdate', onSelectionUpdate)
    ed.off('blur', onBlur)
  }
  if (editorDom) {
    editorDom.removeEventListener('keydown', onKeydown)
    editorDom = null
  }
  if (painterTimer) { clearTimeout(painterTimer); painterTimer = null }
  detachColorOutsideListeners()
})

// 读取 tick 建立渲染依赖：editor 实例非响应式，isActive/can 结果仅靠本函数登记后随 tick 失效重算。
function trackToolbar() {
  return props.tick
}

// v21.89 颜色弹框受控开关：点【应用】后自动关闭（用户反馈：之前不关闭）；
// v2.7.1-5：两颜色弹框严格互斥（同一时间仅显示一个），且点击弹框与触发按钮外任意区域或按 Esc 自动收起。
const colorPopoverVisible = ref(false)
const bgPopoverVisible = ref(false)
const colorBtnRef = ref(null)
const bgBtnRef = ref(null)

function closeColorPopovers() {
  colorPopoverVisible.value = false
  bgPopoverVisible.value = false
}

function toggleColorPopover() {
  const next = !colorPopoverVisible.value
  bgPopoverVisible.value = false
  colorPopoverVisible.value = next
}

function toggleBgPopover() {
  const next = !bgPopoverVisible.value
  colorPopoverVisible.value = false
  bgPopoverVisible.value = next
}

function onColorOutsideMousedown(e) {
  if (!colorPopoverVisible.value && !bgPopoverVisible.value) return
  const target = e.target
  if (colorBtnRef.value?.contains(target) || bgBtnRef.value?.contains(target)) return
  if (target instanceof Element && target.closest('.tb-color-popper')) return
  closeColorPopovers()
}

function onColorOutsideKeydown(e) {
  if (e.key === 'Escape' && (colorPopoverVisible.value || bgPopoverVisible.value)) {
    closeColorPopovers()
  }
}

let colorListenersAttached = false
function attachColorOutsideListeners() {
  if (colorListenersAttached || typeof document === 'undefined') return
  colorListenersAttached = true
  document.addEventListener('mousedown', onColorOutsideMousedown, true)
  document.addEventListener('keydown', onColorOutsideKeydown, true)
}

function detachColorOutsideListeners() {
  if (!colorListenersAttached || typeof document === 'undefined') return
  colorListenersAttached = false
  document.removeEventListener('mousedown', onColorOutsideMousedown, true)
  document.removeEventListener('keydown', onColorOutsideKeydown, true)
}

watch([colorPopoverVisible, bgPopoverVisible], ([cOpen, bOpen]) => {
  if (cOpen || bOpen) attachColorOutsideListeners()
  else detachColorOutsideListeners()
})

const textColor = computed(() => {
  trackToolbar()
  if (!props.editor) return '#000000'
  return props.editor.getAttributes('textStyle').color || '#000000'
})

function isTableCellBgTarget(ed) {
  return isTableBackgroundSelection(ed)
}

const bgColor = computed(() => {
  trackToolbar()
  const ed = props.editor
  if (!ed) return '#fde047'
  if (isTableCellBgTarget(ed)) {
    return ed.getAttributes('tableCell').backgroundColor ||
      ed.getAttributes('tableHeader').backgroundColor ||
      '#fde047'
  }
  return ed.getAttributes('highlight').color || '#fde047'
})

const isParagraph = computed(() => {
  trackToolbar()
  const ed = props.editor
  if (!ed) return true
  return !ed.isActive('heading', { level: 1 }) &&
    !ed.isActive('heading', { level: 2 }) &&
    !ed.isActive('heading', { level: 3 })
})

const blockLabel = computed(() => {
  trackToolbar()
  const ed = props.editor
  if (!ed) return '正文'
  if (ed.isActive('heading', { level: 1 })) return '标题 1'
  if (ed.isActive('heading', { level: 2 })) return '标题 2'
  if (ed.isActive('heading', { level: 3 })) return '标题 3'
  return '正文'
})

const currentFontFamily = computed(() => {
  trackToolbar()
  return props.editor?.getAttributes('textStyle').fontFamily || ''
})
const currentFontSize = computed(() => {
  trackToolbar()
  return props.editor?.getAttributes('textStyle').fontSize || ''
})

// v21.220（D1 拍板）：光标在代码块内时禁用字体/字号——CodeBlock schema marks:"" 禁一切
// textStyle mark，命令必然静默无效（用户 219 内测反馈「代码块字体换不了」的根因）。
// 与其静默失败，不如显式禁用 + title 提示。代码块锁定等宽字体为既定设计（业界惯例）。
const inCodeBlock = computed(() => {
  trackToolbar()
  const ed = props.editor
  if (!ed) return false
  return ed.isActive('codeBlock')
})
const fontLabel = computed(() => {
  const hit = FONTS.find((f) => f.value === currentFontFamily.value)
  return hit ? hit.label : '字体'
})
const sizeLabel = computed(() => currentFontSize.value || '字号')

const alignIcon = computed(() => {
  trackToolbar()
  const ed = props.editor
  if (ed?.isActive({ textAlign: 'center' })) return IC.alignCenter
  if (ed?.isActive({ textAlign: 'right' })) return IC.alignRight
  return IC.alignLeft
})

const activeLineHeightPreset = computed(() => {
  trackToolbar()
  return resolveLineHeightPreset(getActiveLineHeight(props.editor))
})

const currentLineHeight = computed(() => activeLineHeightPreset.value.value)
const lineHeightLabel = computed(() => (currentLineHeight.value ? activeLineHeightPreset.value.label : ''))

const canMergeCells = computed(() => {
  trackToolbar()
  return Boolean(props.editor?.can().mergeCells())
})

const canSplitCell = computed(() => {
  trackToolbar()
  return Boolean(props.editor?.can().splitCell())
})

const tableRowHeightState = computed(() => {
  trackToolbar()
  const ed = props.editor
  if (!ed || !ed.isActive('table')) return null
  return getTableCellContext(ed.state)
})

const canIncreaseRowHeight = computed(() => {
  const ctx = tableRowHeightState.value
  return Boolean(ctx && ctx.canIncreaseRowHeight !== false)
})

const canDecreaseRowHeight = computed(() => {
  const ctx = tableRowHeightState.value
  return Boolean(ctx && ctx.canDecreaseRowHeight !== false)
})

const rowHeightIncTitle = computed(() => {
  const ctx = tableRowHeightState.value
  if (!ctx) return '增加行高'
  if (ctx.rowHeightMode === 'uniform' && ctx.rowHeight) return `增加行高（当前 ${ctx.rowHeight}px）`
  return '增加行高'
})

const rowHeightDecTitle = computed(() => {
  const ctx = tableRowHeightState.value
  if (!ctx) return '减少行高'
  if (ctx.rowHeightMode === 'uniform' && ctx.rowHeight) return `减少行高（当前 ${ctx.rowHeight}px）`
  return '减少行高'
})

function increaseTableRowHeight() {
  const ed = props.editor
  if (!ed) return
  stepTableRowHeight(ed, TABLE_ROW_HEIGHT_STEP)
}

function decreaseTableRowHeight() {
  const ed = props.editor
  if (!ed) return
  stepTableRowHeight(ed, -TABLE_ROW_HEIGHT_STEP)
}

// ---- 工具栏命令 ----
function toggleInlineMark(markName) {
  const ed = props.editor
  if (!ed) return
  if (hasMultiSelection(ed.state) && applyMultiToggleMark(ed, markName)) return
  const chain = ed.chain().focus()
  if (markName === 'bold') chain.toggleBold().run()
  else if (markName === 'italic') chain.toggleItalic().run()
  else if (markName === 'underline') chain.toggleUnderline().run()
  else if (markName === 'strike') chain.toggleStrike().run()
}

function toggleListOrQuote(kind) {
  const ed = props.editor
  if (!ed) return
  if (hasMultiSelection(ed.state) && applyMultiListOrQuote(ed, kind)) return
  const chain = ed.chain().focus()
  if (kind === 'bulletList') chain.toggleBulletList().run()
  else if (kind === 'orderedList') chain.toggleOrderedList().run()
  else if (kind === 'taskList') chain.toggleTaskList().run()
  else if (kind === 'blockquote') chain.toggleBlockquote().run()
}

function clearFormat() {
  const ed = props.editor
  if (!ed) return
  if (hasMultiSelection(ed.state) && applyMultiClearFormat(ed)) return
  const shouldClearCellBg = isTableCellBgTarget(ed)
  if (shouldClearCellBg) {
    applyTableCellBackground(ed, null)
  }
  ed.chain().unsetAllMarks().clearNodes().focus().run()
}

function applyBlock(cmd) {
  const ed = props.editor
  if (!ed) return
  if (hasMultiSelection(ed.state) && applyMultiBlockType(ed, cmd)) return
  if (cmd === 'paragraph') {
    ed.chain().focus().setParagraph().run()
  } else {
    ed.chain().focus().toggleHeading({ level: Number(cmd[1]) }).run()
  }
}

function applyFont(cmd) {
  const ed = props.editor
  if (!ed) return
  if (hasMultiSelection(ed.state) && applyMultiTextStyleAttr(ed, 'fontFamily', cmd || null)) return
  if (cmd) ed.chain().focus().setFontFamily(cmd).run()
  else ed.chain().focus().unsetFontFamily().run()
}

function applySize(cmd) {
  const ed = props.editor
  if (!ed) return
  if (hasMultiSelection(ed.state) && applyMultiTextStyleAttr(ed, 'fontSize', cmd || null)) return
  if (cmd) ed.chain().focus().setFontSize(cmd).run()
  else ed.chain().focus().unsetFontSize().run()
}

function applyAlign(align) {
  const ed = props.editor
  if (!ed) return
  if (hasMultiSelection(ed.state) && applyMultiTextAlign(ed, align)) return
  ed.chain().focus().setTextAlign(align).run()
}

function applyLineHeight(val) {
  const ed = props.editor
  if (!ed) return
  const next = val || null
  if (hasMultiSelection(ed.state) && applyMultiLineHeight(ed, next)) return
  if (next) ed.chain().focus().setLineHeight(next).run()
  else ed.chain().focus().unsetLineHeight().run()
}

function indent() {
  const ed = props.editor
  if (!ed) return
  if (hasMultiSelection(ed.state) && applyMultiIndent(ed, 1)) return
  if (ed.can().sinkListItem('listItem')) {
    ed.chain().focus().sinkListItem('listItem').run()
  } else if (ed.can().sinkListItem('taskItem')) {
    ed.chain().focus().sinkListItem('taskItem').run()
  } else {
    ed.chain().focus().increaseIndent().run()
  }
}

function outdent() {
  const ed = props.editor
  if (!ed) return
  if (hasMultiSelection(ed.state) && applyMultiIndent(ed, -1)) return
  if (ed.can().liftListItem('listItem')) {
    ed.chain().focus().liftListItem('listItem').run()
  } else if (ed.can().liftListItem('taskItem')) {
    ed.chain().focus().liftListItem('taskItem').run()
  } else {
    ed.chain().focus().decreaseIndent().run()
  }
}

function tableOp(cmd) {
  const ed = props.editor
  if (!ed) return
  const chain = ed.chain().focus()
  switch (cmd) {
    case 'rowBefore': chain.addRowBefore().run(); break
    case 'rowAfter': chain.addRowAfter().run(); break
    case 'colBefore': chain.addColumnBefore().run(); break
    case 'colAfter': chain.addColumnAfter().run(); break
    case 'mergeCells': ed.chain().mergeCells().focus().run(); break
    case 'splitCell': ed.chain().splitCell().focus().run(); break
    case 'deleteRow': chain.deleteRow().run(); break
    case 'deleteCol': chain.deleteColumn().run(); break
    case 'deleteTable': chain.deleteTable().run(); break
    default: break
  }
}

function setColor(color) {
  const ed = props.editor
  if (!ed) return
  if (hasMultiSelection(ed.state) && applyMultiTextStyleAttr(ed, 'color', color || null)) return
  ed.chain().focus().setColor(color).run()
}

function clearColor() {
  const ed = props.editor
  if (!ed) return
  if (hasMultiSelection(ed.state) && applyMultiTextStyleAttr(ed, 'color', null)) return
  ed.chain().focus().unsetColor().removeEmptyTextStyle().run()
}

function setBgColor(color) {
  const ed = props.editor
  if (!ed) return
  if (hasMultiSelection(ed.state) && applyMultiHighlight(ed, color || null)) return
  if (isTableCellBgTarget(ed)) {
    applyTableCellBackground(ed, color || null)
    ed.commands.focus()
    return
  }
  ed.chain().focus().setHighlight({ color }).run()
}

function clearBgColor() {
  const ed = props.editor
  if (!ed) return
  if (hasMultiSelection(ed.state) && applyMultiHighlight(ed, null)) return
  const hasCells = collectSelectedTableCells(ed.state).size > 0
  if (hasCells) {
    applyTableCellBackground(ed, null)
  }
  ed.chain().unsetHighlight().focus().run()
}

// v20.1 / v2.7.4: 插入表格（默认 3×3，支持可视化行列选择器传参）
function insertTable(rows = 3, cols = 3, withHeaderRow = true) {
  const r = Math.max(1, Math.min(20, Number(rows) || 3))
  const c = Math.max(1, Math.min(20, Number(cols) || 3))
  props.editor?.chain().focus().insertTable({ rows: r, cols: c, withHeaderRow: Boolean(withHeaderRow) }).run()
}

function insertTableWithSize({ rows, cols, withHeaderRow } = {}) {
  insertTable(rows, cols, withHeaderRow)
}

// ---- 图片上传（B4-4c 阶段B-3 内聚；行为与父端逐字一致）----
const imageInput = ref(null)

async function triggerImageUpload() {
  if (IS_DESKTOP) {
    const ed = props.editor
    if (!ed) return
    try {
      const res = await pickAndUploadImage()
      if (!res || res.cancelled || !res.url) return
      ed.chain().focus().insertContent(`<img src="${res.url}" alt="图片" />`).run()
    } catch (error) {
      message.errorOnce(error?.response?.data?.error || error?.message || '图片上传失败，请重试')
      console.error('Native image upload error:', error)
    }
    return
  }
  imageInput.value?.click()
}

function handleImageSelect(event) {
  const files = event.target.files ? Array.from(event.target.files) : []
  if (files.length) {
    uploadAndInsertImageFiles(props.editor, files)
    event.target.value = ''
  }
}

// ---- 2.7.8-2 通用附件上传（桌面走原生多选对话框，Web 走队列/回退直传）----
const attachmentActions = inject(ATTACHMENT_ACTIONS_KEY, null)
const attachmentInput = ref(null)

async function triggerAttachmentUpload() {
  if (IS_DESKTOP) {
    const ed = props.editor
    if (!ed) return
    try {
      const res = await pickAndUploadAttachments()
      if (!res || res.cancelled) return
      const uploaded = Array.isArray(res.uploaded) ? res.uploaded : []
      const failed = Array.isArray(res.failed) ? res.failed : []
      for (const item of uploaded) {
        if (item?.url || item?.src) {
          ed.chain().focus().insertAttachment(item).run()
        }
      }
      if (failed.length) {
        const first = failed[0]
        const suffix = failed.length > 1 ? ` 等 ${failed.length} 个文件上传失败` : ` 上传失败：${first?.error || '格式不支持或超限'}`
        message.warning(`${first?.filename || '附件'}${suffix}`)
      }
    } catch (error) {
      message.errorOnce(error?.response?.data?.error || error?.message || '附件上传失败，请重试')
      console.error('Native attachment upload error:', error)
    }
    return
  }
  attachmentInput.value?.click()
}

async function handleAttachmentSelect(event) {
  const files = event.target.files ? Array.from(event.target.files) : []
  event.target.value = ''
  if (!files.length) return
  const ed = props.editor
  const { images, attachments, rejected } = classifyUploadFiles(files)
  if (images.length && ed) {
    uploadAndInsertImageFiles(ed, images)
  }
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

  return {
    painterActive, togglePainter, clearFormat, insertLink,
    toggleInlineMark, toggleListOrQuote,
    colorPopoverVisible, bgPopoverVisible, colorBtnRef, bgBtnRef,
    toggleColorPopover, toggleBgPopover, closeColorPopovers, textColor, bgColor,
    isParagraph, blockLabel, applyBlock,
    inCodeBlock, fontLabel, sizeLabel, applyFont, applySize,
    alignIcon, applyAlign, currentLineHeight, lineHeightLabel, applyLineHeight,
    canMergeCells, canSplitCell, indent, outdent, tableOp,
    canIncreaseRowHeight, canDecreaseRowHeight, rowHeightIncTitle, rowHeightDecTitle,
    increaseTableRowHeight, decreaseTableRowHeight,
    setColor, clearColor, setBgColor, clearBgColor, insertTable, insertTableWithSize,
    imageInput, triggerImageUpload, handleImageSelect,
    attachmentInput, triggerAttachmentUpload, handleAttachmentSelect
  }
}
