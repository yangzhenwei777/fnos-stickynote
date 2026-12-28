import { Table, TableView, createColGroup } from '@tiptap/extension-table'
import { TableMap } from '@tiptap/pm/tables'
import { mergeAttributes } from '@tiptap/core'
import { percentsFromPx } from '@/utils/tableColPct'

// tablePctView.js — 表格渲染层「列宽比例投影」（v2.2.2 R4，方案 A）+ 表格整体宽度调节（v2.8.1）。
//
// 1. 内部列宽：存储仍是 px（单元格 colwidth），渲染投影为百分比（占当前表格宽度的比例）。
// 2. 表格整体宽度（v2.8.1）：通过 `tableWidth` 属性（百分比 25~100，100 时省去/null 兼容存量）
//    控制 `<table style="width: X%">`，内部 `<col>` 比例自动等比缩放，互不干扰。
//    新建表格按列数自动分配舒适默认宽：2 列 35% / 3 列 50% / 4 列 75% / 5 列及以上 100%。

export const TABLE_WIDTH_MIN = 25
export const TABLE_WIDTH_MAX = 100
export const TABLE_WIDTH_PRESETS = [35, 50, 75, 100]

const PCT_WIDTH_RE = /^(\d+(?:\.\d+)?)%$/

/**
 * 规范化表格整体宽度百分比：返回 25~99 的整数；100 或无效值返回 null（表示默认 100%）。
 * @param {string|number|null|undefined} raw
 * @returns {number|null}
 */
export function normalizeTableWidth (raw) {
  if (raw === null || raw === undefined || raw === '') return null
  let num = NaN
  if (typeof raw === 'number') {
    num = raw
  } else if (typeof raw === 'string') {
    const trimmed = raw.trim()
    const m = PCT_WIDTH_RE.exec(trimmed)
    if (m) num = parseFloat(m[1])
    else if (/^\d+(?:\.\d+)?$/.test(trimmed)) num = parseFloat(trimmed)
  }
  if (!Number.isFinite(num)) return null
  const clamped = Math.round(Math.max(TABLE_WIDTH_MIN, Math.min(TABLE_WIDTH_MAX, num)))
  return clamped >= TABLE_WIDTH_MAX ? null : clamped
}

/**
 * 新建表格默认整体宽度（v2.8.1 用户拍板）：
 * 2 列（及 1 列）默认 35%，3 列默认 50%，4 列默认 75%，5 列及以上默认 100%（返回 null）。
 * @param {number} cols
 * @returns {number|null}
 */
export function defaultTableWidthForCols (cols) {
  const c = Number(cols) || 0
  if (c <= 2) return 35
  if (c === 3) return 50
  if (c === 4) return 75
  return null
}

/**
 * 按列数计算表格整体宽度的最小安全百分比，避免多列表格被压成竖排单字。
 * @param {number} cols
 * @returns {number}
 */
export function minTableWidthForCols (cols) {
  const c = Math.max(1, Number(cols) || 1)
  return Math.min(TABLE_WIDTH_MAX, Math.max(TABLE_WIDTH_MIN, c * 8))
}

function snapTableWidth (pct) {
  for (const preset of TABLE_WIDTH_PRESETS) {
    if (Math.abs(pct - preset) <= 2) return preset
  }
  return pct
}

function findTablePosByDom (view, tableEl) {
  if (!view || !tableEl) return -1
  try {
    const pos = view.posAtDOM(tableEl, 0)
    if (typeof pos !== 'number' || pos < 0) return -1
    const $pos = view.state.doc.resolve(Math.min(pos, view.state.doc.content.size))
    for (let d = $pos.depth; d >= 0; d--) {
      if ($pos.node(d).type.name === 'table') {
        return d === 0 ? 0 : $pos.before(d)
      }
    }
    const after = $pos.nodeAfter
    if (after && after.type.name === 'table') return $pos.pos
  } catch { /* ignore */ }
  return -1
}

/**
 * 从表格节点首行提取逐列宽度（px，未指定为 0；colspan 展开）。
 * @param {object} node Tiptap table 节点
 * @returns {number[]}
 */
export function colWidthsFromTableNode (node) {
  const widths = []
  const row = node && node.firstChild
  if (!row) return widths
  for (let i = 0; i < row.childCount; i += 1) {
    const { colspan, colwidth } = row.child(i).attrs
    for (let j = 0; j < colspan; j += 1) {
      widths.push(colwidth && colwidth[j] ? colwidth[j] : 0)
    }
  }
  // v2.7.4：首行存在合并单元格且某列宽为空时，按 TableMap 从其余行补齐同列显式宽
  if (widths.some((w) => w === 0)) {
    try {
      const map = TableMap.get(node)
      if (map && map.width === widths.length) {
        const seen = new Set()
        for (let r = 0; r < map.height; r++) {
          for (let c = 0; c < map.width; c++) {
            const offset = map.map[r * map.width + c]
            if (seen.has(offset)) continue
            seen.add(offset)
            const cell = node.nodeAt(offset)
            if (!cell) continue
            const cw = cell.attrs?.colwidth
            const cs = cell.attrs?.colspan || 1
            if (Array.isArray(cw)) {
              for (let j = 0; j < cs && c + j < widths.length; j++) {
                if (!widths[c + j] && cw[j] > 0) widths[c + j] = cw[j]
              }
            }
          }
        }
      }
    } catch { /* fallback to first row */ }
  }
  return widths
}

/** 官方 TableView 子类：列宽投影为百分比 + 表格整体宽度 + 右边缘拖拽调节把手 */
export class PctTableView extends TableView {
  constructor (node, cellMinWidth, view, HTMLAttributes = {}) {
    super(node, cellMinWidth, view, HTMLAttributes)
    this.view = view
    this._draggingWidth = false
    this._widthHandle = null
    this._widthBadge = null
    this._onHandleMouseDown = null
    this._onWindowMouseMove = null
    this._onWindowMouseUp = null
    this._setupWidthHandle()
    this.applyColPercents()
  }

  _setupWidthHandle () {
    if (!this.dom || typeof document === 'undefined') return
    if (this.view && this.view.editable === false) return
    const handle = document.createElement('div')
    handle.className = 'sn-table-width-handle'
    handle.setAttribute('contenteditable', 'false')
    handle.setAttribute('role', 'separator')
    handle.setAttribute('aria-orientation', 'vertical')
    handle.setAttribute('title', '拖动调节表格宽度')

    const badge = document.createElement('span')
    badge.className = 'sn-table-width-badge'
    handle.appendChild(badge)

    this._onHandleMouseDown = (e) => {
      if (e.button !== 0) return
      e.preventDefault()
      e.stopPropagation()
      const wrapperW = this.dom.clientWidth || this.table.parentElement?.clientWidth || 0
      if (!(wrapperW > 0)) return
      const startX = e.clientX
      const currentPct = normalizeTableWidth(this.node.attrs?.tableWidth) || 100
      const startW = this.table.getBoundingClientRect().width || (wrapperW * currentPct / 100)
      const cols = Math.max(1, colWidthsFromTableNode(this.node).length)
      const minPct = minTableWidthForCols(cols)

      this._draggingWidth = true
      let latestPct = currentPct
      handle.classList.add('is-dragging')
      badge.textContent = `${latestPct}%`

      this._onWindowMouseMove = (moveEvent) => {
        const dx = moveEvent.clientX - startX
        const rawPct = Math.round(((startW + dx) / wrapperW) * 100)
        const clamped = Math.max(minPct, Math.min(TABLE_WIDTH_MAX, rawPct))
        latestPct = snapTableWidth(clamped)
        this.table.style.width = `${latestPct}%`
        this._positionWidthHandle(latestPct)
        badge.textContent = `${latestPct}%`
      }

      this._onWindowMouseUp = () => {
        this._cleanupDragListeners()
        this._draggingWidth = false
        handle.classList.remove('is-dragging')
        if (!this.view) return
        const tablePos = findTablePosByDom(this.view, this.table)
        if (tablePos < 0) return
        const curNode = this.view.state.doc.nodeAt(tablePos)
        if (!curNode || curNode.type.name !== 'table') return
        const nextAttr = latestPct >= TABLE_WIDTH_MAX ? null : latestPct
        if ((curNode.attrs?.tableWidth ?? null) === nextAttr) return
        const tr = this.view.state.tr.setNodeMarkup(tablePos, undefined, {
          ...curNode.attrs,
          tableWidth: nextAttr
        })
        this.view.dispatch(tr)
      }

      window.addEventListener('mousemove', this._onWindowMouseMove)
      window.addEventListener('mouseup', this._onWindowMouseUp)
    }

    handle.addEventListener('mousedown', this._onHandleMouseDown)
    this.dom.appendChild(handle)
    this._widthHandle = handle
    this._widthBadge = badge
  }

  _cleanupDragListeners () {
    if (this._onWindowMouseMove) {
      window.removeEventListener('mousemove', this._onWindowMouseMove)
      this._onWindowMouseMove = null
    }
    if (this._onWindowMouseUp) {
      window.removeEventListener('mouseup', this._onWindowMouseUp)
      this._onWindowMouseUp = null
    }
  }

  _positionWidthHandle (pct) {
    if (!this._widthHandle) return
    const p = pct || 100
    this._widthHandle.style.left = p >= 100 ? 'calc(100% - 6px)' : `calc(${p}% - 4px)`
  }

  update (node) {
    if (node.type !== this.node.type) return false
    const ok = super.update(node)
    if (!ok) return false
    this.applyColPercents()
    return true
  }

  /** 取代官方 px 列宽：col 写百分比，表格按 tableWidth 渲染 */
  applyColPercents () {
    const tablePct = normalizeTableWidth(this.node.attrs?.tableWidth)
    const widthCss = tablePct ? `${tablePct}%` : '100%'
    const pct = percentsFromPx(colWidthsFromTableNode(this.node))
    const cols = this.colgroup ? this.colgroup.children : null
    if (!pct || !cols || cols.length !== pct.length) {
      // 无显式列宽（从未拖过内部列）→ 保持自定义总宽（若有），否则交回自适应
      this.table.style.tableLayout = ''
      this.table.style.width = widthCss
      this.table.style.maxWidth = '100%'
      this.table.style.minWidth = ''
      this._positionWidthHandle(tablePct || 100)
      return
    }
    for (let i = 0; i < cols.length; i += 1) {
      cols[i].style.width = `${pct[i]}%`
      cols[i].style.minWidth = ''
    }
    this.table.style.width = widthCss
    this.table.style.maxWidth = '100%'
    this.table.style.minWidth = ''
    this.table.style.tableLayout = 'fixed'
    this._positionWidthHandle(tablePct || 100)
  }

  destroy () {
    this._cleanupDragListeners()
    if (this._widthHandle && this._onHandleMouseDown) {
      this._widthHandle.removeEventListener('mousedown', this._onHandleMouseDown)
    }
    this._widthHandle?.remove()
    this._widthHandle = null
    this._widthBadge = null
    if (typeof super.destroy === 'function') super.destroy()
  }
}

/**
 * 扩展 Table：列宽输出百分比（colgroup）+ 表格整体宽度（tableWidth）+ 新建智能默认宽。
 */
export const StickyTable = Table.extend({
  addAttributes () {
    return {
      ...this.parent?.(),
      tableWidth: {
        default: null,
        parseHTML: (element) => normalizeTableWidth(element?.style?.width),
        renderHTML: () => ({})
      }
    }
  },

  addCommands () {
    const parentCommands = this.parent?.() || {}
    return {
      ...parentCommands,
      insertTable: (options = {}) => ({ tr, dispatch, editor, commands, state }) => {
        const cols = Math.max(1, Number(options.cols) || 3)
        const ok = parentCommands.insertTable?.(options)?.({ tr, dispatch, editor, commands, state })
        if (!ok) return false
        const targetWidth = options.tableWidth !== undefined
          ? normalizeTableWidth(options.tableWidth)
          : defaultTableWidthForCols(cols)
        if (targetWidth && dispatch) {
          // 定位刚插入的 table 节点并写入默认 tableWidth
          const $from = tr.selection.$from
          for (let d = $from.depth; d > 0; d--) {
            const n = $from.node(d)
            if (n.type.name === 'table') {
              const pos = $from.before(d)
              tr.setNodeMarkup(pos, undefined, { ...n.attrs, tableWidth: targetWidth })
              break
            }
          }
        }
        return true
      }
    }
  },

  renderHTML ({ node, HTMLAttributes }) {
    const pct = percentsFromPx(colWidthsFromTableNode(node))
    let colgroup
    if (pct) {
      colgroup = ['colgroup', {}, ...pct.map((p) => ['col', { style: `width: ${p}%` }])]
    } else {
      // 无显式列宽：沿用官方（min-width 列），表格保持自适应
      colgroup = createColGroup(node, this.options.cellMinWidth).colgroup
    }
    const tablePct = normalizeTableWidth(node.attrs?.tableWidth)
    const userStyles = HTMLAttributes.style
    let style = userStyles
    if (!style) {
      if (tablePct) style = `width: ${tablePct}%`
      else if (pct) style = 'width: 100%'
    }
    const table = [
      'table',
      mergeAttributes(this.options.HTMLAttributes, HTMLAttributes, style ? { style } : {}),
      colgroup,
      ['tbody', 0]
    ]
    return this.options.renderWrapper ? ['div', { class: 'tableWrapper' }, table] : table
  },

  addNodeView () {
    // 与官方一致：仅「可编辑 + resizable」时由 columnResizing 插件用 options.View 建视图
    const isResizable = this.options.resizable && this.editor.isEditable
    if (isResizable) return null
    if (!this.options.View) return null
    return ({ node, view, HTMLAttributes }) => {
      const merged = mergeAttributes(this.options.HTMLAttributes, HTMLAttributes)
      return new this.options.View(node, this.options.cellMinWidth, view, merged)
    }
  }
})
