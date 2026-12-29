import { toRaw } from 'vue'
import { TextSelection } from '@tiptap/pm/state'
import { TableMap } from '@tiptap/pm/tables'
import { normalizeTableWidth, minTableWidthForCols, TABLE_WIDTH_MAX } from './tablePctView'
import {
  normalizeRowHeight,
  TABLE_ROW_HEIGHT_MIN,
  TABLE_ROW_HEIGHT_MAX,
  TABLE_ROW_HEIGHT_STEP
} from './tableExt'

export const DEFAULT_ROW_HEIGHT_FALLBACK = 64

function isCellSelection (sel) {
  return Boolean(sel && sel.$anchorCell && sel.$headCell && typeof sel.forEachCell === 'function')
}

/**
 * tableOps.js — v2.7.2 表格行列定位与移动纯逻辑（兼容 PctTableView 列宽与首行表头锁定）。
 *
 * 规则：
 *   - 锁定第 1 行表头（首行含 tableHeader / <th>）不参与上下移动；
 *   - 跨行 rowspan 阻挡行移动、跨列 colspan 阻挡列移动，防破表；
 *   - 整列移动时完整搬运单元格 attrs（含 colwidth），PctTableView 自动重算百分比列宽。
 */

/**
 * 从当前选区解析所在表格及单元格行列坐标与可移动边界。
 * @param {import('@tiptap/pm/state').EditorState} state
 * @returns {object|null}
 */
export function getTableCellContext (state) {
  if (!state || !state.selection) return null
  const sel = state.selection
  let tableNode = null
  let tablePos = -1
  let cellPos = -1
  let cellNode = null

  if (isCellSelection(sel)) {
    const $anchor = sel.$anchorCell
    const tableDepth = $anchor.depth - 1
    if (tableDepth >= 0 && $anchor.node(tableDepth)?.type?.name === 'table') {
      tableNode = $anchor.node(tableDepth)
      tablePos = $anchor.before(tableDepth)
      cellPos = $anchor.pos
      cellNode = $anchor.nodeAfter
    }
  } else {
    const { $from } = sel
    let tableDepth = -1
    let cellDepth = -1
    for (let d = $from.depth; d > 0; d--) {
      const name = $from.node(d).type.name
      if (cellDepth === -1 && (name === 'tableCell' || name === 'tableHeader')) {
        cellDepth = d
      }
      if (name === 'table') {
        tableDepth = d
        break
      }
    }
    if (tableDepth !== -1 && cellDepth !== -1) {
      tableNode = $from.node(tableDepth)
      tablePos = $from.before(tableDepth)
      cellPos = $from.before(cellDepth)
      cellNode = $from.node(cellDepth)
    }
  }

  if (!tableNode || !cellNode || tablePos < 0 || cellPos < 0) return null
  const tableStart = tablePos + 1
  const relCellPos = cellPos - tableStart
  const map = TableMap.get(tableNode)
  if (!map || !map.map.includes(relCellPos)) return null

  const rect = map.findCell(relCellPos)
  const rowIndex = rect.top
  const colIndex = rect.left
  const rowCount = map.height
  const colCount = map.width

  // 判断首行是否为表头行（任一单元格为 tableHeader）
  const firstRow = tableNode.childCount > 0 ? tableNode.child(0) : null
  let hasHeaderRow = false
  if (firstRow) {
    for (let i = 0; i < firstRow.childCount; i++) {
      if (firstRow.child(i).type.name === 'tableHeader') {
        hasHeaderRow = true
        break
      }
    }
  }

  const rowHasRowspan = (r) => {
    if (r < 0 || r >= rowCount) return true
    for (let c = 0; c < colCount; c++) {
      const cellOffset = map.map[r * colCount + c]
      const cellNode = tableNode.nodeAt(cellOffset)
      if (!cellNode || (cellNode.attrs.rowspan || 1) > 1) return true
    }
    return false
  }

  const colHasColspan = (c) => {
    if (c < 0 || c >= colCount) return true
    for (let r = 0; r < rowCount; r++) {
      const cellOffset = map.map[r * colCount + c]
      const cellNode = tableNode.nodeAt(cellOffset)
      if (!cellNode || (cellNode.attrs.colspan || 1) > 1) return true
    }
    return false
  }

  // 锁定首行表头不参与上下移动（v2.7.2 用户拍板）
  const firstMovableRow = hasHeaderRow ? 1 : 0
  const canMoveRowUp = rowIndex > firstMovableRow && !rowHasRowspan(rowIndex) && !rowHasRowspan(rowIndex - 1)
  const canMoveRowDown = rowIndex >= firstMovableRow && rowIndex < rowCount - 1 && !rowHasRowspan(rowIndex) && !rowHasRowspan(rowIndex + 1)
  const canMoveColLeft = colIndex > 0 && !colHasColspan(colIndex) && !colHasColspan(colIndex - 1)
  const canMoveColRight = colIndex < colCount - 1 && !colHasColspan(colIndex) && !colHasColspan(colIndex + 1)

  const targetRowInfo = collectTargetTableRows(state, 'auto')
  const rowHeightSummary = summarizeRowHeights(targetRowInfo ? targetRowInfo.rows : [])

  return {
    tableNode,
    tablePos,
    tableStart,
    cellPos,
    map,
    rowIndex,
    colIndex,
    rowCount,
    colCount,
    hasHeaderRow,
    isHeaderCell: cellNode.type.name === 'tableHeader',
    isMultiCellSelection: isCellSelection(sel) && sel.$anchorCell.pos !== sel.$headCell.pos,
    canMoveRowUp,
    canMoveRowDown,
    canMoveColLeft,
    canMoveColRight,
    tableWidth: normalizeTableWidth(tableNode.attrs?.tableWidth) || TABLE_WIDTH_MAX,
    minTableWidth: minTableWidthForCols(colCount),
    rowHeight: rowHeightSummary.value,
    rowHeightMode: rowHeightSummary.mode,
    rowHeightTarget: targetRowInfo?.isPartialSelection ? 'selection' : 'table',
    canIncreaseRowHeight: rowHeightSummary.canIncrease,
    canDecreaseRowHeight: rowHeightSummary.canDecrease
  }
}

function findCurrentTable (state) {
  if (!state || !state.selection) return null
  const sel = state.selection
  if (isCellSelection(sel)) {
    const $anchor = sel.$anchorCell
    const tableDepth = $anchor.depth - 1
    if (tableDepth >= 0 && $anchor.node(tableDepth)?.type?.name === 'table') {
      return {
        tableNode: $anchor.node(tableDepth),
        tablePos: $anchor.before(tableDepth),
        cellPos: $anchor.pos
      }
    }
    return null
  }
  const { $from } = sel
  let cellPos = -1
  for (let d = $from.depth; d > 0; d--) {
    const name = $from.node(d).type.name
    if (cellPos === -1 && (name === 'tableCell' || name === 'tableHeader')) {
      cellPos = $from.before(d)
    }
    if (name === 'table') {
      return {
        tableNode: $from.node(d),
        tablePos: $from.before(d),
        cellPos
      }
    }
  }
  return null
}

/**
 * 收集行高操作目标行（方案 A）：
 * - scope='auto'：若用户框选了多格/跨多格，仅作用于所选行；否则作用于整张表格所有行；
 * - scope='table'：始终作用于整张表格所有行；
 * - scope='row'：仅作用于当前光标所在行。
 * @param {import('@tiptap/pm/state').EditorState} state
 * @param {'auto'|'table'|'row'} [scope]
 * @returns {{ tableNode: object, tablePos: number, rows: Array<{rowIndex: number, pos: number, node: object}>, isPartialSelection: boolean }|null}
 */
export function collectTargetTableRows (state, scope = 'auto') {
  const found = findCurrentTable(state)
  if (!found) return null
  const { tableNode, tablePos, cellPos } = found
  const rowCount = tableNode.childCount
  if (rowCount <= 0) return null
  const tableStart = tablePos + 1
  const tableEnd = tablePos + tableNode.nodeSize
  const map = TableMap.get(tableNode)
  const sel = state.selection
  const targetIndices = new Set()
  let isPartialSelection = false

  if (scope === 'row' && cellPos >= 0 && map) {
    const rel = cellPos - tableStart
    if (map.map.includes(rel)) {
      const rect = map.findCell(rel)
      for (let r = rect.top; r < rect.bottom; r++) targetIndices.add(r)
      isPartialSelection = targetIndices.size > 0 && targetIndices.size < rowCount
    }
  } else if (scope === 'auto' && map) {
    if (isCellSelection(sel) && sel.$anchorCell.pos !== sel.$headCell.pos) {
      sel.forEachCell((_node, pos) => {
        if (pos < tableStart || pos >= tableEnd) return
        const rel = pos - tableStart
        if (!map.map.includes(rel)) return
        const rect = map.findCell(rel)
        for (let r = rect.top; r < rect.bottom; r++) targetIndices.add(r)
      })
      if (targetIndices.size > 0 && targetIndices.size < rowCount) {
        isPartialSelection = true
      }
    } else if (!sel.empty) {
      const cells = collectSelectedTableCells(state)
      let inTableCellCount = 0
      for (const pos of cells.keys()) {
        if (pos < tableStart || pos >= tableEnd) continue
        inTableCellCount += 1
        const rel = pos - tableStart
        if (!map.map.includes(rel)) continue
        const rect = map.findCell(rel)
        for (let r = rect.top; r < rect.bottom; r++) targetIndices.add(r)
      }
      if (inTableCellCount < 2) {
        targetIndices.clear()
      } else if (targetIndices.size > 0 && targetIndices.size < rowCount) {
        isPartialSelection = true
      }
    }
  }

  if (targetIndices.size === 0) {
    for (let r = 0; r < rowCount; r++) targetIndices.add(r)
    isPartialSelection = false
  }

  const rows = []
  let offset = tableStart
  for (let r = 0; r < rowCount; r++) {
    const rowNode = tableNode.child(r)
    if (targetIndices.has(r)) {
      rows.push({ rowIndex: r, pos: offset, node: rowNode })
    }
    offset += rowNode.nodeSize
  }
  return { tableNode, tablePos, rows, isPartialSelection }
}

/**
 * 汇总目标行的显式行高状态（纯状态计算，无 DOM 依赖）。
 * @param {Array<{node: object}>} rows
 */
export function summarizeRowHeights (rows) {
  if (!Array.isArray(rows) || !rows.length) {
    return { mode: 'default', value: null, canIncrease: false, canDecrease: false }
  }
  const heights = rows.map((r) => normalizeRowHeight(r.node?.attrs?.rowHeight))
  const explicit = heights.filter((h) => h !== null)
  if (!explicit.length) {
    return { mode: 'default', value: null, canIncrease: true, canDecrease: true }
  }
  if (explicit.length === heights.length && explicit.every((h) => h === explicit[0])) {
    const val = explicit[0]
    return {
      mode: 'uniform',
      value: val,
      canIncrease: val < TABLE_ROW_HEIGHT_MAX,
      canDecrease: val > TABLE_ROW_HEIGHT_MIN
    }
  }
  return {
    mode: 'mixed',
    value: null,
    canIncrease: heights.some((h) => h === null || h < TABLE_ROW_HEIGHT_MAX),
    canDecrease: heights.some((h) => h === null || h > TABLE_ROW_HEIGHT_MIN)
  }
}

/**
 * 读取指定 tableRow 节点的当前 DOM 渲染高度（无 DOM 或高度为 0 时回退默认基准）。
 * @param {object} editor
 * @param {number} rowPos
 * @returns {number}
 */
export function measureRowDomHeight (editor, rowPos) {
  try {
    const dom = editor?.view?.nodeDOM?.(rowPos)
    if (dom && typeof dom.getBoundingClientRect === 'function') {
      const h = dom.getBoundingClientRect().height
      if (Number.isFinite(h) && h > 0) return Math.round(h)
    }
  } catch { /* ignore */ }
  return DEFAULT_ROW_HEIGHT_FALLBACK
}

/**
 * 获取当前表格行高综合摘要（含实测 DOM 高度，供工具栏、右键菜单与自定义弹窗预填使用）。
 * @param {object} editor
 * @param {'auto'|'table'|'row'} [scope]
 */
export function getTableRowHeightSummary (editor, scope = 'auto') {
  const ed = toRaw(editor)
  if (!ed || !ed.state) return null
  const target = collectTargetTableRows(ed.state, scope)
  if (!target || !target.rows.length) return null
  const summary = summarizeRowHeights(target.rows)
  let measured = summary.value
  if (measured === null) {
    const samples = target.rows.map((r) => normalizeRowHeight(r.node?.attrs?.rowHeight) ?? measureRowDomHeight(ed, r.pos))
    measured = normalizeRowHeight(Math.min(...samples)) || DEFAULT_ROW_HEIGHT_FALLBACK
  }
  return {
    ...summary,
    measured,
    tablePos: target.tablePos,
    rowIndices: target.rows.map((r) => r.rowIndex),
    targetCount: target.rows.length,
    isPartialSelection: target.isPartialSelection
  }
}

/**
 * 设置表格行高（heightPx 为 null 表示恢复默认自适应高度；支持显式传入 tablePos/rowIndices 以应对异步弹窗失焦）。
 * @param {object} editor
 * @param {number|string|null} heightPx
 * @param {{ scope?: 'auto'|'table'|'row', tablePos?: number|null, rowIndices?: number[]|null, focus?: boolean }} [options]
 * @returns {boolean}
 */
export function setTableRowHeight (editor, heightPx, options = {}) {
  const ed = toRaw(editor)
  if (!ed || !ed.state || !ed.view) return false
  const { scope = 'auto', tablePos = null, rowIndices = null, focus = true } = options
  const nextAttr = (heightPx === null || heightPx === undefined || heightPx === '')
    ? null
    : normalizeRowHeight(heightPx)

  const runOn = (state, tr, dispatch) => {
    let rows = null
    if (Number.isInteger(tablePos) && tablePos >= 0) {
      const tableNode = state.doc.nodeAt(tablePos)
      if (tableNode && tableNode.type?.name === 'table') {
        const indexSet = Array.isArray(rowIndices) && rowIndices.length
          ? new Set(rowIndices)
          : null
        rows = []
        let offset = tablePos + 1
        for (let r = 0; r < tableNode.childCount; r++) {
          const rowNode = tableNode.child(r)
          if (!indexSet || indexSet.has(r)) {
            rows.push({ rowIndex: r, pos: offset, node: rowNode })
          }
          offset += rowNode.nodeSize
        }
      }
    }
    if (!rows || !rows.length) {
      const target = collectTargetTableRows(state, scope)
      if (!target || !target.rows.length) return false
      rows = target.rows
    }
    let changed = false
    for (const row of rows) {
      const cur = normalizeRowHeight(row.node?.attrs?.rowHeight)
      if (cur === nextAttr) continue
      tr.setNodeMarkup(row.pos, undefined, { ...row.node.attrs, rowHeight: nextAttr })
      changed = true
    }
    if (changed && dispatch) {
      dispatch(tr)
    }
    return true
  }

  const ok = typeof ed.commands?.command === 'function'
    ? ed.commands.command(({ state, tr, dispatch }) => runOn(state, tr, dispatch))
    : runOn(ed.state, ed.state.tr, (t) => ed.view.dispatch(t))
  if (ok && focus) {
    ed.view.focus()
  }
  return ok
}

/**
 * 步进增减表格行高（默认 ±8px）。
 * 纯默认态起步时取目标行实测最小行高作为统一基线，保证首次点击即呈现平滑一致的增高/缩矮。
 * @param {object} editor
 * @param {number} [deltaPx]
 * @param {{ scope?: 'auto'|'table'|'row', focus?: boolean }} [options]
 * @returns {boolean}
 */
export function stepTableRowHeight (editor, deltaPx = TABLE_ROW_HEIGHT_STEP, options = {}) {
  const ed = toRaw(editor)
  if (!ed || !ed.state || !ed.view) return false
  const { scope = 'auto', focus = true } = options
  const delta = Number(deltaPx) || 0
  if (!delta) return false

  const runOn = (state, tr, dispatch) => {
    const target = collectTargetTableRows(state, scope)
    if (!target || !target.rows.length) return false
    const allDefault = target.rows.every((r) => normalizeRowHeight(r.node?.attrs?.rowHeight) === null)
    let changed = false

    if (allDefault) {
      const measuredList = target.rows.map((r) => measureRowDomHeight(ed, r.pos))
      const base = Math.min(...measuredList)
      const nextAttr = normalizeRowHeight(base + delta)
      for (const row of target.rows) {
        tr.setNodeMarkup(row.pos, undefined, { ...row.node.attrs, rowHeight: nextAttr })
        changed = true
      }
    } else {
      for (const row of target.rows) {
        const cur = normalizeRowHeight(row.node?.attrs?.rowHeight)
        const base = cur ?? measureRowDomHeight(ed, row.pos)
        const nextAttr = normalizeRowHeight(base + delta)
        if (cur === nextAttr) continue
        tr.setNodeMarkup(row.pos, undefined, { ...row.node.attrs, rowHeight: nextAttr })
        changed = true
      }
    }

    if (changed && dispatch) {
      dispatch(tr)
    }
    return changed
  }

  const changed = typeof ed.commands?.command === 'function'
    ? ed.commands.command(({ state, tr, dispatch }) => runOn(state, tr, dispatch))
    : runOn(ed.state, ed.state.tr, (t) => ed.view.dispatch(t))
  if (focus) {
    ed.view.focus()
  }
  return changed
}

/**
 * 设置当前所在表格的整体宽度百分比（25~100；100 时存为 null 兼容存量）。
 * @param {object} editor
 * @param {number} pct
 * @returns {boolean}
 */
export function setTableWidth (editor, pct) {
  if (!editor) return false
  const ctx = getTableCellContext(editor.state)
  if (!ctx) return false
  const minW = minTableWidthForCols(ctx.colCount)
  const clamped = Math.round(Math.max(minW, Math.min(TABLE_WIDTH_MAX, Number(pct) || TABLE_WIDTH_MAX)))
  const nextAttr = clamped >= TABLE_WIDTH_MAX ? null : clamped
  if ((ctx.tableNode.attrs?.tableWidth ?? null) === nextAttr) return true
  const tr = editor.state.tr.setNodeMarkup(ctx.tablePos, undefined, {
    ...ctx.tableNode.attrs,
    tableWidth: nextAttr
  })
  editor.view.dispatch(tr)
  editor.view.focus()
  return true
}

/**
 * 在替换表格后把光标定位到目标 (rowIndex, colIndex) 单元格内。
 */
function selectCellAt (tr, tablePos, targetRow, targetCol) {
  const newTable = tr.doc.nodeAt(tablePos)
  if (!newTable || newTable.type.name !== 'table') return
  const map = TableMap.get(newTable)
  if (!map || targetRow < 0 || targetRow >= map.height || targetCol < 0 || targetCol >= map.width) return
  const relOffset = map.map[targetRow * map.width + targetCol]
  const absPos = tablePos + 1 + relOffset + 1
  try {
    tr.setSelection(TextSelection.near(tr.doc.resolve(Math.min(absPos, tr.doc.content.size))))
  } catch { /* ignore */ }
}

/**
 * 向上或向下移动当前行（direction = -1 上移 / +1 下移）。
 * @param {object} editor Tiptap editor
 * @param {-1|1} direction
 * @returns {boolean}
 */
export function moveTableRow (editor, direction) {
  if (!editor || (direction !== -1 && direction !== 1)) return false
  const ctx = getTableCellContext(editor.state)
  if (!ctx) return false
  if (direction === -1 && !ctx.canMoveRowUp) return false
  if (direction === 1 && !ctx.canMoveRowDown) return false

  const targetRow = ctx.rowIndex + direction
  const rows = []
  for (let r = 0; r < ctx.tableNode.childCount; r++) {
    rows.push(ctx.tableNode.child(r))
  }
  const tmp = rows[ctx.rowIndex]
  rows[ctx.rowIndex] = rows[targetRow]
  rows[targetRow] = tmp

  const newTable = ctx.tableNode.type.create(ctx.tableNode.attrs, rows)
  const tr = editor.state.tr.replaceWith(ctx.tablePos, ctx.tablePos + ctx.tableNode.nodeSize, newTable)
  selectCellAt(tr, ctx.tablePos, targetRow, ctx.colIndex)
  editor.view.dispatch(tr)
  editor.view.focus()
  return true
}

/**
 * 向左或向右移动当前列（direction = -1 左移 / +1 右移），单元格 colwidth 同步搬运。
 * @param {object} editor Tiptap editor
 * @param {-1|1} direction
 * @returns {boolean}
 */
export function moveTableColumn (editor, direction) {
  if (!editor || (direction !== -1 && direction !== 1)) return false
  const ctx = getTableCellContext(editor.state)
  if (!ctx) return false
  if (direction === -1 && !ctx.canMoveColLeft) return false
  if (direction === 1 && !ctx.canMoveColRight) return false

  const targetCol = ctx.colIndex + direction
  const newRows = []
  for (let r = 0; r < ctx.tableNode.childCount; r++) {
    const rowNode = ctx.tableNode.child(r)
    const cells = []
    for (let c = 0; c < rowNode.childCount; c++) {
      cells.push(rowNode.child(c))
    }
    if (ctx.colIndex < cells.length && targetCol < cells.length) {
      const tmp = cells[ctx.colIndex]
      cells[ctx.colIndex] = cells[targetCol]
      cells[targetCol] = tmp
    }
    newRows.push(rowNode.type.create(rowNode.attrs, cells))
  }

  const newTable = ctx.tableNode.type.create(ctx.tableNode.attrs, newRows)
  const tr = editor.state.tr.replaceWith(ctx.tablePos, ctx.tablePos + ctx.tableNode.nodeSize, newTable)
  selectCellAt(tr, ctx.tablePos, ctx.rowIndex, targetCol)
  editor.view.dispatch(tr)
  editor.view.focus()
  return true
}

/**
 * 判断右键命中的 DOM 单元格是否正处于当前多格 CellSelection 内。
 * 若是，右键弹出表格菜单时必须保留该多格选区，否则无法执行 mergeCells()。
 * @param {object} editor
 * @param {Element} cellEl
 * @returns {boolean}
 */
export function isDomCellInCellSelection (editor, cellEl) {
  if (!editor || !editor.view || !cellEl) return false
  const sel = editor.state?.selection
  if (!isCellSelection(sel) || sel.$anchorCell.pos === sel.$headCell.pos) return false
  let hit = false
  sel.forEachCell((_node, pos) => {
    if (hit) return
    try {
      const dom = editor.view.nodeDOM(pos)
      if (dom === cellEl || (dom instanceof Element && dom.contains(cellEl))) {
        hit = true
      }
    } catch { /* ignore */ }
  })
  return hit
}

/**
 * 把 ProseMirror 光标移动到指定 DOM 单元格（<td>/<th>）内部。
 * @param {object} editor
 * @param {Element} cellEl
 * @returns {boolean}
 */
export function focusTableDomCell (editor, cellEl) {
  if (!editor || !editor.view || !cellEl) return false
  try {
    const pos = editor.view.posAtDOM(cellEl, 0)
    if (typeof pos !== 'number' || pos < 0) return false
    const clamped = Math.min(pos, editor.state.doc.content.size)
    const tr = editor.state.tr.setSelection(TextSelection.near(editor.state.doc.resolve(clamped)))
    tr.setMeta('addToHistory', false)
    editor.view.dispatch(tr)
    return true
  } catch {
    return false
  }
}

/**
 * 解析悬停单元格在所属表格中的行/列索引与表头行引用（用于定位交界线 + 号）。
 * @param {Element} cellEl
 * @returns {{ table: Element, row: Element, headerRow: Element|null, rowIndex: number, colIndex: number }|null}
 */
export function resolveHoveredCellGrid (cellEl) {
  if (!cellEl) return null
  const table = cellEl.closest('table')
  const row = cellEl.closest('tr')
  if (!table || !row) return null
  const rows = Array.from(table.querySelectorAll(':scope > tr, :scope > thead > tr, :scope > tbody > tr, :scope > tfoot > tr'))
  const rowIndex = rows.indexOf(row)
  if (rowIndex < 0) return null
  const cells = Array.from(row.children).filter((el) => el.tagName === 'TD' || el.tagName === 'TH')
  const colIndex = cells.indexOf(cellEl)
  if (colIndex < 0) return null
  return {
    table,
    row,
    headerRow: rows[0] || row,
    rowIndex,
    colIndex
  }
}

function findAncestorCell ($pos) {
  if (!$pos) return null
  for (let d = $pos.depth; d > 0; d -= 1) {
    const node = $pos.node(d)
    if (node.type.name === 'tableCell' || node.type.name === 'tableHeader') {
      return { node, pos: $pos.before(d) }
    }
  }
  return null
}

/**
 * 收集当前选区覆盖的所有表格单元格（支持 CellSelection、跨单表/多表 TextSelection、NodeSelection 与表内折叠光标）。
 * @param {object} state ProseMirror EditorState
 * @returns {Map<number, object>}
 */
export function collectSelectedTableCells (state) {
  const cells = new Map()
  const sel = state?.selection
  if (!sel || !state?.doc) return cells

  if (sel.$anchorCell && sel.$headCell && typeof sel.forEachCell === 'function') {
    sel.forEachCell((node, pos) => {
      if (node.type.name === 'tableCell' || node.type.name === 'tableHeader') {
        cells.set(pos, node)
      }
    })
    return cells
  }

  if (sel.empty) {
    const hit = findAncestorCell(sel.$from)
    if (hit) cells.set(hit.pos, hit.node)
    return cells
  }

  const fromCell = findAncestorCell(sel.$from)
  const toCell = findAncestorCell(sel.$to)
  if (fromCell) cells.set(fromCell.pos, fromCell.node)
  if (toCell) cells.set(toCell.pos, toCell.node)

  state.doc.nodesBetween(sel.from, sel.to, (node, pos) => {
    if (node.type.name === 'tableCell' || node.type.name === 'tableHeader') {
      cells.set(pos, node)
      return false
    }
    return true
  })
  return cells
}

/**
 * 判断当前选区是否应作为“单元格背景”目标（而非单格内的部分文字高亮）：
 * - CellSelection（单格/多格框选）
 * - 光标在表内且未选中文字
 * - 选区跨越了 >=2 个单元格，或直接选中了整个表格节点（NodeSelection）
 * @param {object} editor
 * @returns {boolean}
 */
export function isTableBackgroundSelection (editor) {
  const state = editor?.state
  const sel = state?.selection
  if (!sel) return false
  if (sel.$anchorCell && sel.$headCell && typeof sel.forEachCell === 'function') return true
  if (sel.node && sel.node.type?.name === 'table') return true
  if (sel.empty) return Boolean(findAncestorCell(sel.$from))
  return collectSelectedTableCells(state).size >= 2
}

/**
 * 批量设置或清除当前选区覆盖的所有表格单元格背景色（单事务完成，支持跨多表）。
 * @param {object} editor
 * @param {string|null} color null 表示清除背景色
 * @returns {boolean} 是否实际修改了至少一个单元格
 */
export function applyTableCellBackground (editor, color) {
  if (!editor || !editor.state || !editor.view) return false
  const cells = collectSelectedTableCells(editor.state)
  if (!cells.size) return false
  const nextBg = color || null
  const tr = editor.state.tr
  let changed = false
  for (const [pos, node] of cells.entries()) {
    const curBg = node.attrs?.backgroundColor ?? null
    if (curBg === nextBg) continue
    tr.setNodeMarkup(pos, undefined, { ...node.attrs, backgroundColor: nextBg })
    changed = true
  }
  if (changed) {
    editor.view.dispatch(tr)
  }
  return changed
}
