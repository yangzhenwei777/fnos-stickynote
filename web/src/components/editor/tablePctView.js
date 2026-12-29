import { Table, TableView, createColGroup } from '@tiptap/extension-table'
import { TableMap } from '@tiptap/pm/tables'
import { mergeAttributes } from '@tiptap/core'
import { percentsFromPx } from '@/utils/tableColPct'
import { normalizeRowHeight, TABLE_ROW_HEIGHT_MIN } from './tableExt'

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

function setStyleIfChanged (el, prop, value) {
  if (!el || !el.style) return
  if (el.style[prop] !== value) el.style[prop] = value
}

function getDirectTableRows (tableEl) {
  if (!tableEl) return []
  const rows = []
  for (const child of Array.from(tableEl.children || [])) {
    const tag = child.tagName && child.tagName.toUpperCase()
    if (tag === 'TR') {
      rows.push(child)
    } else if (tag === 'THEAD' || tag === 'TBODY' || tag === 'TFOOT') {
      for (const tr of Array.from(child.children || [])) {
        if (tr.tagName && tr.tagName.toUpperCase() === 'TR') rows.push(tr)
      }
    }
  }
  return rows
}

/** 官方 TableView 子类：列宽投影为百分比 + 表格整体宽度/行高拖拽把手 + 单行下边框调高 */
export class PctTableView extends TableView {
  constructor (node, cellMinWidth, view, HTMLAttributes = {}) {
    super(node, cellMinWidth, view, HTMLAttributes)
    this.view = view
    this._draggingWidth = false
    this._draggingHeight = false
    this._draggingRow = false
    this._widthHandle = null
    this._widthBadge = null
    this._heightHandle = null
    this._heightBadge = null
    this._rowResizeLine = null
    this._rowResizeBadge = null
    this._activeRowIndex = -1
    this._activeRowEl = null
    this._onHandleMouseDown = null
    this._onHeightHandleMouseDown = null
    this._onHandleMouseEnter = () => {
      if (!this._draggingRow) this._hideRowResizeLine()
    }
    this._onRowLineMouseDown = null
    this._onTableMouseMove = null
    this._onWrapperMouseLeave = null
    this._onWindowMouseMove = null
    this._onWindowMouseUp = null
    this._setupWidthHandle()
    this._setupHeightHandle()
    this._setupRowResize()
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
      const formatWidthBadge = (pct) => `宽度 ${pct}% (${Math.round(wrapperW * pct / 100)}px)`
      badge.textContent = formatWidthBadge(latestPct)

      this._onWindowMouseMove = (moveEvent) => {
        const dx = moveEvent.clientX - startX
        const rawPct = Math.round(((startW + dx) / wrapperW) * 100)
        const clamped = Math.max(minPct, Math.min(TABLE_WIDTH_MAX, rawPct))
        // 默认 1% 平滑无死区跟手，仅按住 Shift 时吸附 35/50/75/100 预设档位
        latestPct = moveEvent.shiftKey ? snapTableWidth(clamped) : clamped
        this.table.style.width = `${latestPct}%`
        this._positionWidthHandle(latestPct)
        badge.textContent = formatWidthBadge(latestPct)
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
    handle.addEventListener('mouseenter', this._onHandleMouseEnter)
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

  _setupHeightHandle () {
    if (!this.dom || typeof document === 'undefined') return
    if (this.view && this.view.editable === false) return
    const handle = document.createElement('div')
    handle.className = 'sn-table-height-handle'
    handle.setAttribute('contenteditable', 'false')
    handle.setAttribute('role', 'separator')
    handle.setAttribute('aria-orientation', 'horizontal')
    handle.setAttribute('title', '拖动调节表格高度')

    const badge = document.createElement('span')
    badge.className = 'sn-table-height-badge'
    handle.appendChild(badge)

    this._onHeightHandleMouseDown = (e) => {
      if (e.button !== 0) return
      e.preventDefault()
      e.stopPropagation()
      const trs = getDirectTableRows(this.table)
      if (!trs.length) return
      const rowCount = trs.length
      const startY = e.clientY
      // 若所有行已统一设置显式行高则以该值为基准，否则以当前表格平均实测行高为基准
      const explicitHeights = []
      for (let r = 0; r < this.node.childCount; r++) {
        explicitHeights.push(normalizeRowHeight(this.node.child(r).attrs?.rowHeight))
      }
      const isUniform = explicitHeights.length > 0 &&
        explicitHeights[0] !== null &&
        explicitHeights.every((h) => h === explicitHeights[0])
      const tableH = this.table.getBoundingClientRect().height || (rowCount * 64)
      const startRowH = isUniform
        ? explicitHeights[0]
        : (normalizeRowHeight(tableH / rowCount) || 64)

      this._draggingHeight = true
      this._hideRowResizeLine()
      for (const tr of trs) {
        tr.dataset.snDraggingHeight = '1'
      }
      let latestRowH = startRowH
      handle.classList.add('is-dragging')
      badge.textContent = `行高 ${latestRowH}px`

      this._onWindowMouseMove = (moveEvent) => {
        const dy = moveEvent.clientY - startY
        latestRowH = normalizeRowHeight(startRowH + dy / Math.max(1, rowCount)) || TABLE_ROW_HEIGHT_MIN
        for (const tr of trs) {
          tr.style.height = `${latestRowH}px`
        }
        badge.textContent = `行高 ${latestRowH}px`
      }

      this._onWindowMouseUp = () => {
        this._cleanupDragListeners()
        this._draggingHeight = false
        for (const tr of trs) {
          delete tr.dataset.snDraggingHeight
        }
        handle.classList.remove('is-dragging')
        if (!this.view) return
        const tablePos = findTablePosByDom(this.view, this.table)
        if (tablePos < 0) return
        const curNode = this.view.state.doc.nodeAt(tablePos)
        if (!curNode || curNode.type.name !== 'table') return
        const tr = this.view.state.tr
        let changed = false
        let offset = tablePos + 1
        for (let r = 0; r < curNode.childCount; r++) {
          const rowNode = curNode.child(r)
          if (normalizeRowHeight(rowNode.attrs?.rowHeight) !== latestRowH) {
            tr.setNodeMarkup(offset, undefined, { ...rowNode.attrs, rowHeight: latestRowH })
            changed = true
          }
          offset += rowNode.nodeSize
        }
        if (changed) this.view.dispatch(tr)
      }

      window.addEventListener('mousemove', this._onWindowMouseMove)
      window.addEventListener('mouseup', this._onWindowMouseUp)
    }

    handle.addEventListener('mousedown', this._onHeightHandleMouseDown)
    handle.addEventListener('mouseenter', this._onHandleMouseEnter)
    this.dom.appendChild(handle)
    this._heightHandle = handle
    this._heightBadge = badge
  }

  _hideRowResizeLine () {
    if (!this._rowResizeLine) return
    this._rowResizeLine.classList.remove('is-visible', 'is-dragging')
    this._activeRowIndex = -1
    this._activeRowEl = null
  }

  _setupRowResize () {
    if (!this.dom || !this.table || typeof document === 'undefined') return
    if (this.view && this.view.editable === false) return

    const line = document.createElement('div')
    line.className = 'sn-row-resize-line'
    line.setAttribute('contenteditable', 'false')
    line.setAttribute('role', 'separator')
    line.setAttribute('aria-orientation', 'horizontal')
    line.setAttribute('title', '拖动调节该行高度')

    const badge = document.createElement('span')
    badge.className = 'sn-row-resize-badge'
    line.appendChild(badge)

    this._onTableMouseMove = (e) => {
      if (this._draggingWidth || this._draggingHeight || this._draggingRow) return
      if (this.view && this.view.editable === false) return
      if (this.view?.dom?.classList?.contains('resize-cursor')) {
        this._hideRowResizeLine()
        return
      }
      const target = e.target
      if (!(target instanceof Element)) return
      if (target.closest('.sn-table-width-handle, .sn-table-height-handle, .table-plus-btn, .column-resize-handle')) {
        this._hideRowResizeLine()
        return
      }
      const cell = target.closest('td, th')
      if (!cell || cell.closest('table') !== this.table) {
        this._hideRowResizeLine()
        return
      }
      const trs = getDirectTableRows(this.table)
      const cellTr = cell.closest('tr')
      const baseIdx = trs.indexOf(cellTr)
      if (baseIdx < 0) {
        this._hideRowResizeLine()
        return
      }
      const rsRaw = parseInt(cell.getAttribute('rowspan') || '1', 10)
      const rowspan = Number.isFinite(rsRaw) && rsRaw > 1 ? rsRaw : 1
      const targetIdx = Math.min(trs.length - 1, baseIdx + rowspan - 1)
      const targetTr = trs[targetIdx]
      if (!targetTr) {
        this._hideRowResizeLine()
        return
      }
      const cellRect = cell.getBoundingClientRect()
      // 避让列宽拖拽热区（单元格左右 ±6px），防止边角位置与列宽把手互相抢焦
      if (e.clientX - cellRect.left <= 6 || cellRect.right - e.clientX <= 6) {
        this._hideRowResizeLine()
        return
      }
      const rowRect = targetTr.getBoundingClientRect()
      if (Math.abs(e.clientY - rowRect.bottom) > 5) {
        this._hideRowResizeLine()
        return
      }
      // 避让首列下边框中点的快速增行 + 按钮
      const rowCells = Array.from(cellTr.children).filter((el) => el.tagName === 'TD' || el.tagName === 'TH')
      if (rowCells[0] === cell) {
        if (Math.abs(e.clientX - (cellRect.left + cellRect.width / 2)) <= 14) {
          this._hideRowResizeLine()
          return
        }
      }
      const tableRect = this.table.getBoundingClientRect()
      // 末行底部居中区域让位给整表高度拖拽把手
      if (targetIdx === trs.length - 1 && Math.abs(e.clientX - (tableRect.left + tableRect.width / 2)) <= 36) {
        this._hideRowResizeLine()
        return
      }
      const wrapperRect = this.dom.getBoundingClientRect()
      const maxLineW = this.dom.clientWidth > 0 ? this.dom.clientWidth : Math.round(tableRect.width)
      line.style.top = `${Math.round(rowRect.bottom - wrapperRect.top)}px`
      line.style.left = `${Math.round(tableRect.left - wrapperRect.left)}px`
      line.style.width = `${Math.min(Math.round(tableRect.width), maxLineW)}px`
      line.classList.add('is-visible')
      this._activeRowIndex = targetIdx
      this._activeRowEl = targetTr
    }

    this._onWrapperMouseLeave = () => {
      if (!this._draggingRow) this._hideRowResizeLine()
    }

    this._onRowLineMouseDown = (e) => {
      if (e.button !== 0) return
      if (this._activeRowIndex < 0 || !this._activeRowEl) return
      e.preventDefault()
      e.stopPropagation()

      const rowIdx = this._activeRowIndex
      const rowEl = this._activeRowEl
      const startY = e.clientY
      const startH = Math.round(rowEl.getBoundingClientRect().height) || 64
      let latestH = normalizeRowHeight(startH) || TABLE_ROW_HEIGHT_MIN

      this._draggingRow = true
      rowEl.dataset.snDraggingHeight = '1'
      line.classList.add('is-visible', 'is-dragging')
      badge.textContent = `第 ${rowIdx + 1} 行 · ${latestH}px`

      this._onWindowMouseMove = (moveEvent) => {
        const dy = moveEvent.clientY - startY
        latestH = normalizeRowHeight(startH + dy) || TABLE_ROW_HEIGHT_MIN
        rowEl.style.height = `${latestH}px`
        const rowRect = rowEl.getBoundingClientRect()
        const wrapperRect = this.dom.getBoundingClientRect()
        line.style.top = `${Math.round(rowRect.bottom - wrapperRect.top)}px`
        badge.textContent = `第 ${rowIdx + 1} 行 · ${latestH}px`
      }

      this._onWindowMouseUp = () => {
        this._cleanupDragListeners()
        this._draggingRow = false
        delete rowEl.dataset.snDraggingHeight
        this._hideRowResizeLine()
        if (!this.view) return
        const tablePos = findTablePosByDom(this.view, this.table)
        if (tablePos < 0) return
        const curNode = this.view.state.doc.nodeAt(tablePos)
        if (!curNode || curNode.type.name !== 'table' || rowIdx >= curNode.childCount) return
        let offset = tablePos + 1
        for (let r = 0; r < rowIdx; r++) {
          offset += curNode.child(r).nodeSize
        }
        const rowNode = curNode.child(rowIdx)
        if (!rowNode || normalizeRowHeight(rowNode.attrs?.rowHeight) === latestH) return
        const tr = this.view.state.tr.setNodeMarkup(offset, undefined, {
          ...rowNode.attrs,
          rowHeight: latestH
        })
        this.view.dispatch(tr)
      }

      window.addEventListener('mousemove', this._onWindowMouseMove)
      window.addEventListener('mouseup', this._onWindowMouseUp)
    }

    this.table.addEventListener('mousemove', this._onTableMouseMove)
    this.dom.addEventListener('mouseleave', this._onWrapperMouseLeave)
    line.addEventListener('mousedown', this._onRowLineMouseDown)
    this.dom.appendChild(line)
    this._rowResizeLine = line
    this._rowResizeBadge = badge
  }

  _positionWidthHandle (pct) {
    const p = pct || 100
    if (this._widthHandle) {
      // 100% 宽时把手宽 12px，left=calc(100% - 12px) 避免右溢触发 .tableWrapper 横向滚动条
      const nextLeft = p >= 100 ? 'calc(100% - 12px)' : `calc(${p}% - 6px)`
      setStyleIfChanged(this._widthHandle, 'left', nextLeft)
    }
    if (this._heightHandle) {
      setStyleIfChanged(this._heightHandle, 'width', `${p}%`)
    }
  }

  ignoreMutation (mutation) {
    // v2.8.3-5：拖动整表高度或单行高度期间会直接写 <tr> 内联 style.height 做 1:1 实时预览；
    // 父类 TableView.ignoreMutation 对 contentDOM(<tbody>) 内部返回 false，会导致 ProseMirror
    // DOMObserver 逐帧回滚 tr.style.height（表现为“拖动空气、松手才跳变”）。拖拽期间显式放行。
    if ((this._draggingHeight || this._draggingRow) && mutation.type === 'attributes' && mutation.attributeName === 'style') {
      const target = mutation.target
      if (target && target.nodeName === 'TR' && this.table && this.table.contains(target)) {
        return true
      }
    }
    return typeof super.ignoreMutation === 'function' ? super.ignoreMutation(mutation) : false
  }

  _syncColCount (count) {
    if (!this.colgroup || typeof document === 'undefined') return
    const target = Math.max(0, Number(count) || 0)
    while (this.colgroup.children.length < target) {
      this.colgroup.appendChild(document.createElement('col'))
    }
    while (this.colgroup.children.length > target) {
      this.colgroup.lastChild.remove()
    }
  }

  update (node) {
    if (node.type !== this.node.type) return false
    // 不调父类 TableView.update()，避免其内部 updateColumns() 先把 table.style.width 清空
    // （导致 50% 表宽瞬间回退为 CSS 100% 引发闪宽与多次无意义回流），直接由 applyColPercents 幂等维护。
    this.node = node
    this.applyColPercents()
    return true
  }

  /** 取代官方 px 列宽：col 写百分比，表格按 tableWidth 渲染（全属性脏检查，零无效 DOM 写入） */
  applyColPercents () {
    const tablePct = normalizeTableWidth(this.node.attrs?.tableWidth)
    const widthCss = tablePct ? `${tablePct}%` : '100%'
    const rawWidths = colWidthsFromTableNode(this.node)
    this._syncColCount(rawWidths.length)
    const pct = percentsFromPx(rawWidths)
    const cols = this.colgroup ? this.colgroup.children : null
    if (!pct || !cols || cols.length !== pct.length) {
      // 无显式列宽（从未拖过内部列）→ 保持自定义总宽（若有），否则交回自适应
      if (cols) {
        const minCol = `${this.cellMinWidth || 25}px`
        for (let i = 0; i < cols.length; i += 1) {
          setStyleIfChanged(cols[i], 'width', '')
          setStyleIfChanged(cols[i], 'minWidth', minCol)
        }
      }
      setStyleIfChanged(this.table, 'tableLayout', '')
      setStyleIfChanged(this.table, 'width', widthCss)
      setStyleIfChanged(this.table, 'maxWidth', '100%')
      setStyleIfChanged(this.table, 'minWidth', '')
      this._positionWidthHandle(tablePct || 100)
      return
    }
    for (let i = 0; i < cols.length; i += 1) {
      setStyleIfChanged(cols[i], 'width', `${pct[i]}%`)
      setStyleIfChanged(cols[i], 'minWidth', '')
    }
    setStyleIfChanged(this.table, 'width', widthCss)
    setStyleIfChanged(this.table, 'maxWidth', '100%')
    setStyleIfChanged(this.table, 'minWidth', '')
    setStyleIfChanged(this.table, 'tableLayout', 'fixed')
    this._positionWidthHandle(tablePct || 100)
  }

  destroy () {
    this._cleanupDragListeners()
    if (this._widthHandle && this._onHandleMouseDown) {
      this._widthHandle.removeEventListener('mousedown', this._onHandleMouseDown)
    }
    if (this._widthHandle && this._onHandleMouseEnter) {
      this._widthHandle.removeEventListener('mouseenter', this._onHandleMouseEnter)
    }
    if (this._heightHandle && this._onHeightHandleMouseDown) {
      this._heightHandle.removeEventListener('mousedown', this._onHeightHandleMouseDown)
    }
    if (this._heightHandle && this._onHandleMouseEnter) {
      this._heightHandle.removeEventListener('mouseenter', this._onHandleMouseEnter)
    }
    if (this._rowResizeLine && this._onRowLineMouseDown) {
      this._rowResizeLine.removeEventListener('mousedown', this._onRowLineMouseDown)
    }
    if (this.table && this._onTableMouseMove) {
      this.table.removeEventListener('mousemove', this._onTableMouseMove)
    }
    if (this.dom && this._onWrapperMouseLeave) {
      this.dom.removeEventListener('mouseleave', this._onWrapperMouseLeave)
    }
    this._widthHandle?.remove()
    this._widthHandle = null
    this._widthBadge = null
    this._heightHandle?.remove()
    this._heightHandle = null
    this._heightBadge = null
    this._rowResizeLine?.remove()
    this._rowResizeLine = null
    this._rowResizeBadge = null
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
