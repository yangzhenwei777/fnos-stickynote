import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import { Editor } from '@tiptap/core'
import StarterKit from '@tiptap/starter-kit'
import { CellSelection } from '@tiptap/pm/tables'
import { ElMessageBox } from 'element-plus'
import {
  StickyTableCell,
  StickyTableHeader,
  StickyTableRow,
  normalizeRowHeight,
  TABLE_ROW_HEIGHT_MIN,
  TABLE_ROW_HEIGHT_MAX,
  TABLE_ROW_HEIGHT_STEP
} from '@/components/editor/tableExt'
import { StickyTable, PctTableView } from '@/components/editor/tablePctView'
import {
  getTableCellContext,
  getTableRowHeightSummary,
  setTableRowHeight,
  stepTableRowHeight
} from '@/components/editor/tableOps'
import { useTableInteractions } from '@/components/editor/useTableInteractions'
import TableContextMenu from '@/components/editor/TableContextMenu.vue'
import EditorToolbar from '@/components/editor/EditorToolbar.vue'
import { sanitizeNoteHtml } from '@/utils/sanitize'

function createTableEditor (content = '<p></p>', resizable = false) {
  return new Editor({
    extensions: [
      StarterKit,
      StickyTable.configure({ resizable, View: PctTableView }),
      StickyTableRow,
      StickyTableHeader,
      StickyTableCell
    ],
    content
  })
}

function findTableCells (ed) {
  const cells = []
  ed.state.doc.descendants((node, pos) => {
    if (node.type.name === 'tableCell' || node.type.name === 'tableHeader') {
      cells.push({ node, pos })
    }
  })
  return cells
}

describe('v2.8.3-3 表格高度调节（方案 A：整表统一 + 选区行 + 单行拖拽）', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
  })

  it('normalizeRowHeight 严格校验并夹紧 28 ~ 400 px', () => {
    expect(normalizeRowHeight(null)).toBeNull()
    expect(normalizeRowHeight('')).toBeNull()
    expect(normalizeRowHeight('auto')).toBeNull()
    expect(normalizeRowHeight('0px')).toBeNull()
    expect(normalizeRowHeight('javascript:alert(1)')).toBeNull()
    expect(normalizeRowHeight(10)).toBe(TABLE_ROW_HEIGHT_MIN)
    expect(normalizeRowHeight('28px')).toBe(28)
    expect(normalizeRowHeight('56.4px')).toBe(56)
    expect(normalizeRowHeight('72')).toBe(72)
    expect(normalizeRowHeight('999px')).toBe(TABLE_ROW_HEIGHT_MAX)
  })

  it('StickyTableRow 序列化/解析往返幂等且穿透 sanitizeNoteHtml，超界与非 tr 高度被剥离', () => {
    const htmlIn =
      '<table><tbody>' +
      '<tr style="height: 48px"><th><p>表头</p></th></tr>' +
      '<tr height="96"><td><p>数据</p></td></tr>' +
      '<tr><td><p>默认</p></td></tr>' +
      '</tbody></table>'
    const ed = createTableEditor(htmlIn)
    const out = ed.getHTML()
    expect(out).toContain('height: 48px')
    expect(out).toContain('height: 96px')

    const sanitized = sanitizeNoteHtml(out)
    expect(sanitized).toContain('height: 48px')
    expect(sanitized).toContain('height: 96px')

    // 边界/非法消毒断言
    const dirty =
      '<table><tbody>' +
      '<tr style="height: 28px"><td>min ok</td></tr>' +
      '<tr style="height: 400px"><td>max ok</td></tr>' +
      '<tr style="height: 12px"><td>too small</td></tr>' +
      '<tr style="height: 999px"><td>too large</td></tr>' +
      '<tr style="height: url(javascript:alert(1))"><td>xss</td></tr>' +
      '</tbody></table>' +
      '<div style="height: 120px">non-tr</div>'
    const clean = sanitizeNoteHtml(dirty)
    expect(clean).toContain('height: 28px')
    expect(clean).toContain('height: 400px')
    expect(clean).not.toContain('12px')
    expect(clean).not.toContain('999px')
    expect(clean).not.toContain('javascript:')
    expect(clean).not.toContain('120px')
    ed.destroy()
  })

  it('光标在表内时 stepTableRowHeight / setTableRowHeight 调节整表所有行，框选多格时仅调节所选行', () => {
    const ed = createTableEditor()
    ed.commands.insertTable({ rows: 3, cols: 2, withHeaderRow: true })

    // 初始为默认高度
    let ctx = getTableCellContext(ed.state)
    expect(ctx.rowHeightMode).toBe('default')
    expect(ctx.rowHeight).toBeNull()
    expect(ctx.canIncreaseRowHeight).toBe(true)
    expect(ctx.canDecreaseRowHeight).toBe(true)

    // 步进增加行高（fallback 64 + 8 = 72）
    expect(stepTableRowHeight(ed, TABLE_ROW_HEIGHT_STEP)).toBe(true)
    ctx = getTableCellContext(ed.state)
    expect(ctx.rowHeightMode).toBe('uniform')
    expect(ctx.rowHeight).toBe(72)

    // 步进减少行高（72 - 8 = 64）
    expect(stepTableRowHeight(ed, -TABLE_ROW_HEIGHT_STEP)).toBe(true)
    expect(getTableCellContext(ed.state).rowHeight).toBe(64)

    // 触达边界后禁用态准确
    expect(setTableRowHeight(ed, TABLE_ROW_HEIGHT_MAX)).toBe(true)
    expect(getTableCellContext(ed.state).canIncreaseRowHeight).toBe(false)
    expect(getTableCellContext(ed.state).canDecreaseRowHeight).toBe(true)

    expect(setTableRowHeight(ed, TABLE_ROW_HEIGHT_MIN)).toBe(true)
    expect(getTableCellContext(ed.state).canDecreaseRowHeight).toBe(false)
    expect(getTableCellContext(ed.state).canIncreaseRowHeight).toBe(true)

    // 恢复默认高度
    expect(setTableRowHeight(ed, null)).toBe(true)
    expect(getTableCellContext(ed.state).rowHeightMode).toBe('default')
    expect(ed.getHTML()).not.toContain('height:')

    // 框选第 2 行的两个单元格 → 仅修改第 2 行，进入 mixed 态
    const cells = findTableCells(ed)
    // 3x2 表格：index 0,1 为第 1 行；2,3 为第 2 行；4,5 为第 3 行
    const sel = CellSelection.create(ed.state.doc, cells[2].pos, cells[3].pos)
    ed.view.dispatch(ed.state.tr.setSelection(sel))
    expect(setTableRowHeight(ed, 100)).toBe(true)
    const tableNode = ed.state.doc.firstChild
    expect(tableNode.child(0).attrs.rowHeight).toBeNull()
    expect(tableNode.child(1).attrs.rowHeight).toBe(100)
    expect(tableNode.child(2).attrs.rowHeight).toBeNull()

    const summary = getTableRowHeightSummary(ed, 'auto')
    expect(summary.isPartialSelection).toBe(true)
    expect(summary.value).toBe(100)
    ed.destroy()
  })

  it('EditorToolbar 在光标进入表格后于「表格」操作按钮后渲染增加/减少行高按钮并触发调高', async () => {
    const ed = createTableEditor()
    const tick = ref(0)
    ed.on('transaction', () => { tick.value++ })

    const w = mount(EditorToolbar, {
      props: { editor: ed, tick: tick.value }
    })
    // 表外不显示
    expect(w.find('.tb-row-height-inc').exists()).toBe(false)
    expect(w.find('.tb-row-height-dec').exists()).toBe(false)

    // 插入表格进入表内
    ed.commands.insertTable({ rows: 2, cols: 2, withHeaderRow: true })
    await w.setProps({ tick: tick.value + 1 })

    const incBtn = w.find('.tb-row-height-inc')
    const decBtn = w.find('.tb-row-height-dec')
    expect(incBtn.exists()).toBe(true)
    expect(decBtn.exists()).toBe(true)

    // 验证紧跟在「表格操作」按钮之后
    const allBtns = w.findAll('button.tb-btn')
    const tableOpIdx = allBtns.findIndex((b) => b.attributes('title') === '表格操作')
    const incIdx = allBtns.findIndex((b) => b.classes().includes('tb-row-height-inc'))
    const decIdx = allBtns.findIndex((b) => b.classes().includes('tb-row-height-dec'))
    expect(tableOpIdx).toBeGreaterThan(-1)
    expect(incIdx).toBe(tableOpIdx + 1)
    expect(decIdx).toBe(incIdx + 1)

    // 点击增加行高与减少行高
    await incBtn.trigger('click')
    expect(getTableCellContext(ed.state).rowHeight).toBe(72)
    await decBtn.trigger('click')
    expect(getTableCellContext(ed.state).rowHeight).toBe(64)

    // 达上限时增加按钮禁用
    setTableRowHeight(ed, TABLE_ROW_HEIGHT_MAX)
    await w.setProps({ tick: tick.value + 2 })
    expect(w.find('.tb-row-height-inc').attributes('disabled')).toBeDefined()

    w.unmount()
    ed.destroy()
  })

  it('TableContextMenu 在表格宽度下方渲染表格高度 4 项按钮并触发对应命令', async () => {
    const w = mount(TableContextMenu, {
      props: {
        visible: true,
        x: 60,
        y: 60,
        context: {
          tableWidth: 50,
          minTableWidth: 25,
          rowHeight: null,
          rowHeightMode: 'default',
          canIncreaseRowHeight: true,
          canDecreaseRowHeight: true,
          canMergeCells: false,
          canSplitCell: false,
          canMoveRowUp: false,
          canMoveRowDown: false,
          canMoveColLeft: false,
          canMoveColRight: false
        }
      },
      global: { stubs: { Teleport: true } }
    })

    const widthRow = w.find('.sn-table-width-row')
    const heightRow = w.find('.sn-table-height-row')
    expect(widthRow.exists()).toBe(true)
    expect(heightRow.exists()).toBe(true)
    expect(w.find('.sn-table-height-current').text()).toBe('默认')

    const btns = w.findAll('.sn-table-height-btn')
    expect(btns.map((b) => b.text().trim())).toEqual(['默认高度', '增加高度', '减少高度', '自定义高度'])
    expect(btns[0].classes()).toContain('active')

    await btns[1].trigger('click')
    expect(w.emitted('command')?.[0]).toEqual(['height:inc'])

    await w.setProps({
      context: {
        ...w.props('context'),
        rowHeight: 56,
        rowHeightMode: 'uniform'
      }
    })
    expect(w.find('.sn-table-height-current').text()).toBe('56px')
    expect(w.findAll('.sn-table-height-btn')[0].classes()).not.toContain('active')

    await w.findAll('.sn-table-height-btn')[3].trigger('click')
    expect(w.emitted('command')?.[1]).toEqual(['height:custom'])
    w.unmount()
  })

  it('useTableInteractions 处理右键自定义高度弹窗输入并即时应用行高', async () => {
    const ed = createTableEditor()
    ed.commands.insertTable({ rows: 2, cols: 2, withHeaderRow: true })
    const edRef = ref(ed)
    const scrollRef = ref(null)
    const { handleTableCtxCommand } = useTableInteractions(edRef, scrollRef)

    const promptSpy = vi.spyOn(ElMessageBox, 'prompt').mockResolvedValueOnce({ value: '88' })
    handleTableCtxCommand('height:custom')
    await vi.waitFor(() => {
      expect(getTableCellContext(ed.state).rowHeight).toBe(88)
    })
    expect(promptSpy).toHaveBeenCalledTimes(1)
    const opts = promptSpy.mock.calls[0][2]
    expect(opts.inputValidator('88')).toBe(true)
    expect(typeof opts.inputValidator('10')).toBe('string')
    expect(typeof opts.inputValidator('500')).toBe('string')
    expect(typeof opts.inputValidator('abc')).toBe('string')

    handleTableCtxCommand('height:default')
    expect(getTableCellContext(ed.state).rowHeightMode).toBe('default')
    ed.destroy()
  })

  it('PctTableView 底部整表高度把手支持鼠标拖拽调节整表行高', () => {
    const ed = createTableEditor('', false)
    ed.commands.insertTable({ rows: 2, cols: 2, withHeaderRow: true })
    const handle = ed.view.dom.querySelector('.sn-table-height-handle')
    expect(handle).not.toBeNull()

    // 模拟向下拖拽 40px（2 行表格，每行增长 20px：64 -> 84）
    handle.dispatchEvent(new MouseEvent('mousedown', { button: 0, clientY: 100, bubbles: true }))
    window.dispatchEvent(new MouseEvent('mousemove', { clientY: 140, bubbles: true }))
    window.dispatchEvent(new MouseEvent('mouseup', { clientY: 140, bubbles: true }))

    const tableNode = ed.state.doc.firstChild
    expect(tableNode.child(0).attrs.rowHeight).toBe(84)
    expect(tableNode.child(1).attrs.rowHeight).toBe(84)
    ed.destroy()
  })

  it('PctTableView 单行下边框拖拽辅助线支持单独调节该行高度而不影响其余行', () => {
    const ed = createTableEditor('', false)
    ed.commands.insertTable({ rows: 2, cols: 2, withHeaderRow: true })
    const table = ed.view.dom.querySelector('table')
    const rows = table.querySelectorAll('tr')
    const firstRow = rows[0]
    const secondCell = firstRow.querySelectorAll('th, td')[1]
    const line = ed.view.dom.querySelector('.sn-row-resize-line')
    expect(line).not.toBeNull()

    // 模拟几何布局（jsdom 默认 rect 为 0）
    vi.spyOn(table, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, right: 400, bottom: 128, width: 400, height: 128 })
    vi.spyOn(firstRow, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, right: 400, bottom: 64, width: 400, height: 64 })
    vi.spyOn(secondCell, 'getBoundingClientRect').mockReturnValue({ left: 200, top: 0, right: 400, bottom: 64, width: 200, height: 64 })
    vi.spyOn(ed.view.dom.querySelector('.tableWrapper'), 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, right: 400, bottom: 128, width: 400, height: 128 })

    // 悬停到第 1 行下边框触发辅助线，再向下拖拽 30px（64 -> 94）
    secondCell.dispatchEvent(new MouseEvent('mousemove', { clientX: 300, clientY: 63, bubbles: true }))
    expect(line.classList.contains('is-visible')).toBe(true)

    line.dispatchEvent(new MouseEvent('mousedown', { button: 0, clientY: 63, bubbles: true }))
    window.dispatchEvent(new MouseEvent('mousemove', { clientY: 93, bubbles: true }))
    window.dispatchEvent(new MouseEvent('mouseup', { clientY: 93, bubbles: true }))

    const tableNode = ed.state.doc.firstChild
    expect(tableNode.child(0).attrs.rowHeight).toBe(94)
    expect(tableNode.child(1).attrs.rowHeight).toBeNull()
    ed.destroy()
  })

  it('v2.8.3-4 / v2.8.3-5 回归：100% 宽表右把手不溢出、列边框热区自动避让行调高线且拖拽高度时 ignoreMutation 放行 tr.style', () => {
    const ed = createTableEditor('', false)
    ed.commands.insertTable({ rows: 2, cols: 5, withHeaderRow: true })
    const widthHandle = ed.view.dom.querySelector('.sn-table-width-handle')
    expect(widthHandle).not.toBeNull()
    // 100% 宽时把手宽 12px，left 应为 calc(100% - 12px) 防横向溢出
    expect(widthHandle.style.left).toBe('calc(100% - 12px)')

    // 悬停靠近单元格左右列边框（±6px）时不点亮单行调高线，避免边角抢焦
    const table = ed.view.dom.querySelector('table')
    const firstRow = table.querySelectorAll('tr')[0]
    const secondCell = firstRow.querySelectorAll('th, td')[1]
    const line = ed.view.dom.querySelector('.sn-row-resize-line')
    vi.spyOn(table, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, right: 500, bottom: 128, width: 500, height: 128 })
    vi.spyOn(firstRow, 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, right: 500, bottom: 64, width: 500, height: 64 })
    vi.spyOn(secondCell, 'getBoundingClientRect').mockReturnValue({ left: 100, top: 0, right: 200, bottom: 64, width: 100, height: 64 })
    vi.spyOn(ed.view.dom.querySelector('.tableWrapper'), 'getBoundingClientRect').mockReturnValue({ left: 0, top: 0, right: 500, bottom: 128, width: 500, height: 128 })

    secondCell.dispatchEvent(new MouseEvent('mousemove', { clientX: 198, clientY: 63, bubbles: true }))
    expect(line.classList.contains('is-visible')).toBe(false)

    // 远离列边框（单元格中部）时正常点亮，移入宽度把手后立刻隐藏
    secondCell.dispatchEvent(new MouseEvent('mousemove', { clientX: 150, clientY: 63, bubbles: true }))
    expect(line.classList.contains('is-visible')).toBe(true)
    widthHandle.dispatchEvent(new MouseEvent('mouseenter', { bubbles: true }))
    expect(line.classList.contains('is-visible')).toBe(false)

    // 拖动底部高度把手期间，DOM 上 tr.style.height 实时生效不被回滚
    const heightHandle = ed.view.dom.querySelector('.sn-table-height-handle')
    heightHandle.dispatchEvent(new MouseEvent('mousedown', { button: 0, clientY: 128, bubbles: true }))
    window.dispatchEvent(new MouseEvent('mousemove', { clientY: 168, bubbles: true }))
    expect(firstRow.style.height).toBe('84px')
    window.dispatchEvent(new MouseEvent('mouseup', { clientY: 168, bubbles: true }))
    expect(ed.state.doc.firstChild.child(0).attrs.rowHeight).toBe(84)
    ed.destroy()
  })
})
