import { TextSelection } from '@tiptap/pm/state'
import { TableMap } from '@tiptap/pm/tables'
import { normalizeTableWidth, minTableWidthForCols, TABLE_WIDTH_MAX } from './tablePctView'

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
    minTableWidth: minTableWidthForCols(colCount)
  }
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
