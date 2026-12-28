import { ref } from 'vue'
import { CellSelection } from '@tiptap/pm/tables'
import {
  getTableCellContext,
  moveTableRow,
  moveTableColumn,
  setTableWidth,
  focusTableDomCell,
  isDomCellInCellSelection,
  resolveHoveredCellGrid
} from './tableOps'

/**
 * useTableInteractions — v2.7.2 表格悬停交界线 + 号与表内右键编辑菜单状态管理（抽自 TiptapEditor.vue）。
 */
export function useTableInteractions(editor, editorScrollRef) {
  const tablePlus = ref({
    colVisible: false,
    colX: 0,
    colY: 0,
    rowVisible: false,
    rowX: 0,
    rowY: 0,
    cellEl: null
  })
  const tableCtx = ref({
    visible: false,
    x: 0,
    y: 0,
    context: null,
    cellEl: null,
    cellSelection: null
  })

  function hideTablePlus() {
    tablePlus.value = {
      colVisible: false,
      colX: 0,
      colY: 0,
      rowVisible: false,
      rowX: 0,
      rowY: 0,
      cellEl: null
    }
  }

  function clearTableCtxHighlight() {
    if (tableCtx.value.cellEl) {
      tableCtx.value.cellEl.classList.remove('sn-table-ctx-cell')
    }
  }

  function closeTableContextMenu() {
    clearTableCtxHighlight()
    tableCtx.value = { visible: false, x: 0, y: 0, context: null, cellEl: null, cellSelection: null }
  }

  // v2.7.4：右键按下命中已拖选的多格 CellSelection 时阻止浏览器把 DOM 选区塌缩为单格光标，
  // 既保持菜单展开期间多格蓝色高亮，也防止 Chromium 异步 selectionchange 覆盖 CellSelection。
  function onEditorMouseDown(e) {
    if (e.button !== 2 || e.shiftKey) return
    const ed = editor.value
    if (!ed) return
    const target = e.target
    if (!(target instanceof Element)) return
    if ((target.tagName || '').toUpperCase() === 'IMG') return
    const cell = target.closest('.ProseMirror table td, .ProseMirror table th')
    if (!cell) return
    if (isDomCellInCellSelection(ed, cell)) {
      e.preventDefault()
    }
  }

  function onEditorMouseMove(e) {
    if (tableCtx.value.visible) return
    const target = e.target
    if (!(target instanceof Element)) return
    if (target.closest('.table-plus-btn') || target.closest('.sn-table-width-handle')) return
    if (e.buttons === 1 && target.closest('.resize-cursor')) {
      hideTablePlus()
      return
    }
    const cell = target.closest('.ProseMirror table td, .ProseMirror table th')
    if (!cell) {
      if (tablePlus.value.colVisible || tablePlus.value.rowVisible) hideTablePlus()
      return
    }
    const host = editorScrollRef.value
    if (!host) return
    const grid = resolveHoveredCellGrid(cell)
    if (!grid) {
      hideTablePlus()
      return
    }
    const hostRect = host.getBoundingClientRect()
    const cellRect = cell.getBoundingClientRect()
    const headerRect = (grid.headerRow || grid.row).getBoundingClientRect()
    const colAnchorRect = headerRect.bottom > hostRect.top + 8 ? headerRect : cellRect
    const colX = cellRect.right - hostRect.left + host.scrollLeft
    const colY = colAnchorRect.top + colAnchorRect.height / 2 - hostRect.top + host.scrollTop
    const showRow = grid.colIndex === 0
    const rowX = cellRect.left + cellRect.width / 2 - hostRect.left + host.scrollLeft
    const rowY = cellRect.bottom - hostRect.top + host.scrollTop

    tablePlus.value = {
      colVisible: true,
      colX,
      colY,
      rowVisible: showRow,
      rowX,
      rowY,
      cellEl: cell
    }
  }

  function onTablePlusAddCol() {
    const ed = editor.value
    const cell = tablePlus.value.cellEl
    if (!ed || !cell) return
    hideTablePlus()
    if (focusTableDomCell(ed, cell)) {
      ed.chain().focus().addColumnAfter().run()
    }
  }

  function onTablePlusAddRow() {
    const ed = editor.value
    const cell = tablePlus.value.cellEl
    if (!ed || !cell) return
    hideTablePlus()
    if (focusTableDomCell(ed, cell)) {
      ed.chain().focus().addRowAfter().run()
    }
  }

  function onEditorContextMenu(e) {
    const ed = editor.value
    if (!ed) return
    const target = e.target
    if (!(target instanceof Element)) return
    // 右键直接命中表格单元格内的图片时，不截断、交给浏览器原生图片右键菜单（复制图片/另存为）
    if ((target.tagName || '').toUpperCase() === 'IMG') return
    const cell = target.closest('.ProseMirror table td, .ProseMirror table th')
    if (!cell) return
    e.preventDefault()
    e.stopPropagation()
    hideTablePlus()
    clearTableCtxHighlight()
    // v2.7.4：若当前已是跨多格拖选且右键命中该选区内，保留并快照 CellSelection 以支持「合并单元格」
    const keepMultiCell = isDomCellInCellSelection(ed, cell)
    let savedCellSelection = null
    if (keepMultiCell && ed.state.selection?.$anchorCell && ed.state.selection?.$headCell) {
      savedCellSelection = {
        anchorCellPos: ed.state.selection.$anchorCell.pos,
        headCellPos: ed.state.selection.$headCell.pos
      }
    } else {
      focusTableDomCell(ed, cell)
    }
    const ctx = getTableCellContext(ed.state)
    if (!ctx) return
    ctx.canMergeCells = ed.can().mergeCells()
    ctx.canSplitCell = ed.can().splitCell()
    cell.classList.add('sn-table-ctx-cell')
    tableCtx.value = {
      visible: true,
      x: e.clientX,
      y: e.clientY,
      context: ctx,
      cellEl: cell,
      cellSelection: savedCellSelection
    }
    return true
  }

  function handleTableCtxCommand(cmd) {
    const ed = editor.value
    if (!ed) return
    switch (cmd) {
      case 'rowBefore': ed.chain().focus().addRowBefore().run(); break
      case 'rowAfter': ed.chain().focus().addRowAfter().run(); break
      case 'colBefore': ed.chain().focus().addColumnBefore().run(); break
      case 'colAfter': ed.chain().focus().addColumnAfter().run(); break
      case 'mergeCells': {
        const snap = tableCtx.value.cellSelection
        if (!ed.can().mergeCells() && snap) {
          try {
            const restored = CellSelection.create(ed.state.doc, snap.anchorCellPos, snap.headCellPos)
            const tr = ed.state.tr.setSelection(restored)
            tr.setMeta('addToHistory', false)
            ed.view.dispatch(tr)
          } catch { /* ignore */ }
        }
        ed.chain().mergeCells().focus().run()
        break
      }
      case 'splitCell': ed.chain().splitCell().focus().run(); break
      case 'moveRowUp': moveTableRow(ed, -1); break
      case 'moveRowDown': moveTableRow(ed, 1); break
      case 'moveColLeft': moveTableColumn(ed, -1); break
      case 'moveColRight': moveTableColumn(ed, 1); break
      case 'deleteRow': ed.chain().focus().deleteRow().run(); break
      case 'deleteCol': ed.chain().focus().deleteColumn().run(); break
      default:
        if (typeof cmd === 'string' && cmd.startsWith('width:')) {
          setTableWidth(ed, Number(cmd.slice(6)))
        }
        break
    }
  }

  return {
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
  }
}
