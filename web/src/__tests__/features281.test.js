import { describe, it, expect, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { Editor } from '@tiptap/core'
import StarterKit from '@tiptap/starter-kit'
import { TableRow } from '@tiptap/extension-table'
import {
  MINDMAP_LAYOUTS,
  buildMindmapTree,
  hasMindmapOutline,
  countDescendants,
  collectBranchIds
} from '@/utils/mindmapTree'
import { computeMindmapLayout } from '@/utils/mindmapLayout'
import NoteMindmapDialog from '@/components/NoteMindmapDialog.vue'
import NoteOutlineAside from '@/components/NoteOutlineAside.vue'
import EditorToolbar from '@/components/editor/EditorToolbar.vue'
import WindowLockOverlay from '@/components/WindowLockOverlay.vue'
import {
  StickyTable,
  defaultTableWidthForCols,
  minTableWidthForCols,
  normalizeTableWidth
} from '@/components/editor/tablePctView'
import { StickyTableCell, StickyTableHeader, normalizeCellBgColor } from '@/components/editor/tableExt'
import { getTableCellContext, setTableWidth, applyTableCellBackground, isTableBackgroundSelection } from '@/components/editor/tableOps'
import TableContextMenu from '@/components/editor/TableContextMenu.vue'
import { sanitizeNoteHtml } from '@/utils/sanitize'
import {
  useWindowLockStore,
  WINDOW_LOCK_HASH_KEY,
  WINDOW_LOCK_ACTIVE_KEY
} from '@/stores/windowLock'
import MobileListMoreMenu from '@/components/MobileListMoreMenu.vue'

describe('v2.8.1 大纲思维导图（树构建、4 种布局与折叠/展开文字）', () => {
  const sampleHtml = `
    <p>导语说明文字</p>
    <h1>第一章 规划</h1>
    <p>这是第一章的正文详情，用来验证正文折叠与展开功能。</p>
    <h2>1.1 目标拆解</h2>
    <ul><li>核心目标一</li><li>核心目标二</li></ul>
    <h3>1.1.1 里程碑</h3>
    <p>月底完成测试包验收。</p>
    <h1>第二章 执行</h1>
    <h3>跳级小节</h3>
    <p>测试 H1 直连 H3 跳级容错。</p>
  `

  beforeEach(() => {
    localStorage.removeItem('sn_mindmap_layout')
    localStorage.removeItem('sn_mindmap_node_widths')
  })

  it('buildMindmapTree：解析标题层级、跳级容错并将正文挂载至对应标题节点', () => {
    expect(hasMindmapOutline('<p>纯正文无标题</p>')).toBe(false)
    expect(hasMindmapOutline(sampleHtml)).toBe(true)

    const { root, headingCount, totalNodes } = buildMindmapTree('项目复盘', sampleHtml)
    expect(root.text).toBe('项目复盘')
    expect(root.bodyText).toContain('导语说明文字')
    expect(headingCount).toBe(5)
    expect(totalNodes).toBe(6)
    expect(root.children).toHaveLength(2)

    const ch1 = root.children[0]
    expect(ch1.text).toBe('第一章 规划')
    expect(ch1.bodyText).toContain('第一章的正文详情')
    expect(ch1.children[0].text).toBe('1.1 目标拆解')
    expect(ch1.children[0].bodyText).toContain('核心目标一')
    expect(ch1.children[0].children[0].text).toBe('1.1.1 里程碑')

    // 跳级容错：第二章（H1）下直接跟 H3
    const ch2 = root.children[1]
    expect(ch2.text).toBe('第二章 执行')
    expect(ch2.children).toHaveLength(1)
    expect(ch2.children[0].text).toBe('跳级小节')
    expect(countDescendants(root)).toBe(5)
    expect(collectBranchIds(root, 1)).toEqual([ch1.id, ch1.children[0].id, ch2.id])
  })

  it('computeMindmapLayout：支持 4 种结构切换、分支折叠与文字展开重算', () => {
    const { root } = buildMindmapTree('架构设计', sampleHtml)

    // 1. 逻辑结构图（向右）
    const logic = computeMindmapLayout(root, { layoutType: 'logic' })
    expect(logic.nodes).toHaveLength(6)
    const logicRoot = logic.nodes.find((n) => n.id === 'root')
    const logicCh1 = logic.nodes.find((n) => n.text === '第一章 规划')
    expect(logicCh1.x).toBeGreaterThan(logicRoot.x)

    // 2. 思维导图（左右均衡）
    const mind = computeMindmapLayout(root, { layoutType: 'mindmap' })
    const mindRoot = mind.nodes.find((n) => n.id === 'root')
    const mindCh1 = mind.nodes.find((n) => n.text === '第一章 规划')
    const mindCh2 = mind.nodes.find((n) => n.text === '第二章 执行')
    expect(mindCh1.side).toBe('right')
    expect(mindCh2.side).toBe('left')
    expect(mindCh1.x).toBeGreaterThan(mindRoot.x)
    expect(mindCh2.x).toBeLessThan(mindRoot.x)

    // 3. 组织架构图（向下）
    const org = computeMindmapLayout(root, { layoutType: 'org' })
    const orgRoot = org.nodes.find((n) => n.id === 'root')
    const orgCh1 = org.nodes.find((n) => n.text === '第一章 规划')
    expect(orgCh1.y).toBeGreaterThan(orgRoot.y)

    // 4. 目录组织图（纵向缩进）
    const cat = computeMindmapLayout(root, { layoutType: 'catalog' })
    const catRoot = cat.nodes.find((n) => n.id === 'root')
    const catCh1 = cat.nodes.find((n) => n.text === '第一章 规划')
    expect(catCh1.x).toBeGreaterThan(catRoot.x)
    expect(catCh1.y).toBeGreaterThan(catRoot.y)

    // 分支折叠：隐藏子树并计算 hiddenCount
    const collapsed = computeMindmapLayout(root, {
      layoutType: 'logic',
      collapsedIds: new Set([logicCh1.id])
    })
    expect(collapsed.nodes).toHaveLength(4)
    const collapsedCh1 = collapsed.nodes.find((n) => n.id === logicCh1.id)
    expect(collapsedCh1.collapsed).toBe(true)
    expect(collapsedCh1.hiddenCount).toBe(2)

    // 正文文字展开：节点高度增加并产出 bodyLines
    const expanded = computeMindmapLayout(root, {
      layoutType: 'logic',
      expandedTextIds: new Set([logicCh1.id])
    })
    const expandedCh1 = expanded.nodes.find((n) => n.id === logicCh1.id)
    expect(expandedCh1.textExpanded).toBe(true)
    expect(expandedCh1.bodyLines.length).toBeGreaterThan(0)
    expect(expandedCh1.height).toBeGreaterThan(logicCh1.height)
  })

  it('NoteMindmapDialog：类型切换持久化、分支折叠(+N)、文字展开/收起与定位事件', async () => {
    const w = mount(NoteMindmapDialog, {
      props: {
        modelValue: true,
        noteTitle: '测试导图',
        noteHtml: sampleHtml
      },
      global: { stubs: { Teleport: true } }
    })
    await flushPromises()

    // 4 种布局按钮齐全
    const layoutBtns = w.findAll('.sn-mm-layout-btn')
    expect(layoutBtns.map((b) => b.text().trim())).toEqual(MINDMAP_LAYOUTS.map((l) => l.label))

    // 切换到组织架构图并写入 localStorage
    await layoutBtns[2].trigger('click')
    await flushPromises()
    expect(localStorage.getItem('sn_mindmap_layout')).toBe('org')
    expect(w.findAll('.sn-mm-layout-btn')[2].classes()).toContain('active')

    // 点击节点展开正文文字，再点击收起
    const getCh1 = () => w.findAll('.sn-mm-node').find((n) => n.text().includes('第一章 规划'))
    expect(getCh1().text()).toContain('展开正文')
    expect(getCh1().text()).not.toContain('第一章的正文详情')
    await getCh1().trigger('click')
    await flushPromises()
    expect(getCh1().text()).toContain('第一章的正文详情')
    expect(getCh1().text()).toContain('收起文字')
    await getCh1().trigger('click')
    await flushPromises()
    expect(getCh1().text()).not.toContain('第一章的正文详情')

    // 点击分支折叠圆点
    const foldBtns = w.findAll('.sn-mm-fold-btn')
    expect(foldBtns.length).toBeGreaterThan(0)
    await foldBtns[1].trigger('click')
    await flushPromises()
    expect(w.text()).toContain('+2')

    // 点击定位原文触发 locate 事件并关闭弹窗
    const locateBtns = w.findAll('.sn-mm-locate-btn')
    await locateBtns[0].trigger('click')
    expect(w.emitted('locate')).toBeTruthy()
    expect(w.emitted('update:modelValue')?.[0]).toEqual([false])

    w.unmount()
  })

  it('NoteMindmapDialog：支持全屏按钮切换与节点右键菜单跳转到文档位置', async () => {
    const w = mount(NoteMindmapDialog, {
      props: {
        modelValue: true,
        noteTitle: '全屏右键测试',
        noteHtml: sampleHtml
      },
      global: { stubs: { Teleport: true } }
    })
    await flushPromises()

    // 切换全屏再退出全屏
    expect(w.find('.sn-mindmap-modal.is-fullscreen').exists()).toBe(false)
    await w.find('.sn-mm-fullscreen-btn').trigger('click')
    await flushPromises()
    expect(w.find('.sn-mindmap-modal.is-fullscreen').exists()).toBe(true)
    await w.find('.sn-mm-fullscreen-btn').trigger('click')
    await flushPromises()
    expect(w.find('.sn-mindmap-modal.is-fullscreen').exists()).toBe(false)

    // 节点右键弹出轻量菜单并点击「跳转到文档位置」
    const ch1 = w.findAll('.sn-mm-node').find((n) => n.text().includes('第一章 规划'))
    await ch1.trigger('contextmenu', { clientX: 120, clientY: 120 })
    await flushPromises()
    expect(w.find('.sn-mm-ctx-menu').exists()).toBe(true)
    await w.find('.sn-mm-ctx-item.is-primary').trigger('click')
    await flushPromises()
    expect(w.emitted('locate')?.[0]).toEqual([0])
    expect(w.emitted('update:modelValue')?.[0]).toEqual([false])

    w.unmount()
  })

  it('computeMindmapLayout 与 NoteMindmapDialog：支持全节点宽度调节、内容自适应换行与持久化重置', async () => {
    const longHtml = '<h1>这是一个非常非常长的标题用来测试节点宽度变窄和变宽时的自动折行效果</h1><p>正文内容也会随着节点宽度调整而自动重新换行。</p>'
    const { root } = buildMindmapTree('宽窄调节', longHtml)
    const narrow = computeMindmapLayout(root, {
      layoutType: 'logic',
      nodeWidths: new Map([['h-0', 110]]),
      expandedTextIds: new Set(['h-0'])
    })
    const wide = computeMindmapLayout(root, {
      layoutType: 'logic',
      nodeWidths: new Map([['h-0', 460]]),
      expandedTextIds: new Set(['h-0'])
    })
    const narrowNode = narrow.nodes.find((n) => n.id === 'h-0')
    const wideNode = wide.nodes.find((n) => n.id === 'h-0')
    expect(narrowNode.width).toBe(110)
    expect(wideNode.width).toBe(460)
    expect(narrowNode.titleLines.length).toBeGreaterThan(wideNode.titleLines.length)
    expect(narrowNode.height).toBeGreaterThan(wideNode.height)

    // 挂载弹窗并拖拽节点边缘调整宽度，验证持久化与「重置宽度」
    const w = mount(NoteMindmapDialog, {
      props: {
        modelValue: true,
        noteId: 'note-99',
        noteTitle: '宽窄调节',
        noteHtml: longHtml
      },
      global: { stubs: { Teleport: true } }
    })
    await flushPromises()

    const handles = w.findAll('.sn-mm-resize-handle')
    expect(handles.length).toBe(2) // 根节点 + 1 个标题节点均有宽度调节把手
    await handles[1].trigger('mousedown', { button: 0, clientX: 200 })
    window.dispatchEvent(new MouseEvent('mousemove', { clientX: 320 }))
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()

    const saved = JSON.parse(localStorage.getItem('sn_mindmap_node_widths') || '{}')
    expect(saved['note-99']?.['h-0']).toBeGreaterThan(200)
    expect(w.text()).toContain('重置宽度')

    // 点击「重置宽度」恢复自动宽度并清空持久化
    const resetBtn = w.findAll('.sn-mm-tool-btn').find((b) => b.text().trim() === '重置宽度')
    await resetBtn.trigger('click')
    await flushPromises()
    expect(w.text()).not.toContain('重置宽度')
    const afterReset = JSON.parse(localStorage.getItem('sn_mindmap_node_widths') || '{}')
    expect(afterReset['note-99']).toBeUndefined()
    w.unmount()
  })

  it('NoteMindmapDialog：思维导图视图左侧节点提供左右双边调宽把手且折叠圆点留出净空（v2.8.3-1）', async () => {
    const { root } = buildMindmapTree('左右均衡', sampleHtml)
    const mind = computeMindmapLayout(root, { layoutType: 'mindmap' })
    const leftBranch = mind.nodes.find((n) => n.side === 'left' && n.hasChildren)
    const rightBranch = mind.nodes.find((n) => n.side === 'right' && n.hasChildren)
    expect(leftBranch).toBeTruthy()
    expect(rightBranch).toBeTruthy()
    // 折叠圆点半径 9px，圆心距节点边缘 13px → 留出 4px 净空不与边缘把手交叠
    expect(leftBranch.x - leftBranch.foldBtn.x).toBeGreaterThanOrEqual(13)
    expect(rightBranch.foldBtn.x - (rightBranch.x + rightBranch.width)).toBeGreaterThanOrEqual(13)

    const w = mount(NoteMindmapDialog, {
      props: {
        modelValue: true,
        noteId: 'note-mm-left',
        noteTitle: '左右均衡',
        noteHtml: sampleHtml
      },
      global: { stubs: { Teleport: true } }
    })
    await flushPromises()

    // 切换到「思维导图」左右均衡视图
    const mmBtn = w.findAll('.sn-mm-layout-btn').find((b) => b.text().trim() === '思维导图')
    await mmBtn.trigger('click')
    await flushPromises()

    const ch2Node = w.findAll('.sn-mm-node').find((n) => n.text().includes('第二章 执行'))
    expect(ch2Node).toBeTruthy()
    const leftEdge = ch2Node.find('.sn-mm-resize-handle.is-left-edge')
    const rightEdge = ch2Node.find('.sn-mm-resize-handle.is-right-edge')
    expect(leftEdge.exists()).toBe(true)
    expect(rightEdge.exists()).toBe(true)

    // 1) 拖动左边缘向左拉宽（dx < 0, direction = -1）
    await leftEdge.trigger('mousedown', { button: 0, clientX: 300 })
    window.dispatchEvent(new MouseEvent('mousemove', { clientX: 180 }))
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()
    const savedAfterLeft = JSON.parse(localStorage.getItem('sn_mindmap_node_widths') || '{}')
    const wAfterLeft = savedAfterLeft['note-mm-left']?.[leftBranch.id]
    expect(wAfterLeft).toBeGreaterThan(leftBranch.width + 60)

    // 2) 拖动右边缘向右拉宽（dx > 0, direction = +1）
    await rightEdge.trigger('mousedown', { button: 0, clientX: 200 })
    window.dispatchEvent(new MouseEvent('mousemove', { clientX: 300 }))
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()
    const savedAfterRight = JSON.parse(localStorage.getItem('sn_mindmap_node_widths') || '{}')
    const wAfterRight = savedAfterRight['note-mm-left']?.[leftBranch.id]
    expect(wAfterRight).toBeGreaterThan(wAfterLeft + 40)

    w.unmount()
  })

  it('NoteMindmapDialog：全部展开/全部折叠按钮在多级标题与单层标题下两段式联动生效（v2.8.3-2 方案 A）', async () => {
    // 1) 多级标题笔记：两段折叠（二级及以下分支 → 根节点，再点不反向展开）+ 两段展开（分支 → 全部正文）
    const w = mount(NoteMindmapDialog, {
      props: {
        modelValue: true,
        noteTitle: '多级大纲测试',
        noteHtml: sampleHtml
      },
      global: { stubs: { Teleport: true } }
    })
    await flushPromises()

    const findToolBtn = (wrapper, label) => wrapper.findAll('.sn-mm-tool-btn').find((b) => b.text().trim() === label)
    expect(w.findAll('.sn-mm-node').length).toBe(6)

    // 默认全分支展开态直接点「全部展开」→ 展开全部节点正文（不空转）
    await findToolBtn(w, '全部展开').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('第一章的正文详情')
    expect(w.text()).toContain('导语说明文字')

    // 第 1 次点「全部折叠」→ 收起正文并折叠二级及以下分支（仅保留根节点 + 2 个一级章节）
    await findToolBtn(w, '全部折叠').trigger('click')
    await flushPromises()
    expect(w.findAll('.sn-mm-node').length).toBe(3)
    expect(w.text()).not.toContain('第一章的正文详情')
    expect(w.text()).not.toContain('导语说明文字')

    // 第 2 次点「全部折叠」→ 进一步折叠至仅剩根节点 (+5)
    await findToolBtn(w, '全部折叠').trigger('click')
    await flushPromises()
    expect(w.findAll('.sn-mm-node').length).toBe(1)
    expect(w.text()).toContain('+5')

    // 第 3 次点「全部折叠」→ 保持根节点折叠，不反向展开
    await findToolBtn(w, '全部折叠').trigger('click')
    await flushPromises()
    expect(w.findAll('.sn-mm-node').length).toBe(1)

    // 第 1 次点「全部展开」→ 恢复全部 6 个大纲节点（正文保持收起，结构清晰）
    await findToolBtn(w, '全部展开').trigger('click')
    await flushPromises()
    expect(w.findAll('.sn-mm-node').length).toBe(6)
    expect(w.text()).not.toContain('第一章的正文详情')

    // 第 2 次点「全部展开」→ 展开全部节点正文
    await findToolBtn(w, '全部展开').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('第一章的正文详情')
    expect(w.text()).toContain('月底完成测试包验收')
    w.unmount()

    // 2) 单层标题笔记（全篇仅 H2 无子标题）：同样可展开正文、收起正文、折叠至根节点并恢复
    const flatHtml = '<h2>节一</h2><p>第一段详情</p><h2>节二</h2><p>第二段详情</p><h2>节三</h2>'
    const wf = mount(NoteMindmapDialog, {
      props: {
        modelValue: true,
        noteTitle: '单层标题测试',
        noteHtml: flatHtml
      },
      global: { stubs: { Teleport: true } }
    })
    await flushPromises()
    expect(wf.findAll('.sn-mm-node').length).toBe(4)

    // 点「全部展开」→ 展开全部正文
    await findToolBtn(wf, '全部展开').trigger('click')
    await flushPromises()
    expect(wf.text()).toContain('第一段详情')
    expect(wf.text()).toContain('第二段详情')

    // 第 1 次点「全部折叠」→ 先收起全部正文，保留 4 节点
    await findToolBtn(wf, '全部折叠').trigger('click')
    await flushPromises()
    expect(wf.findAll('.sn-mm-node').length).toBe(4)
    expect(wf.text()).not.toContain('第一段详情')

    // 第 2 次点「全部折叠」→ 折叠至仅剩根节点 (+3)
    await findToolBtn(wf, '全部折叠').trigger('click')
    await flushPromises()
    expect(wf.findAll('.sn-mm-node').length).toBe(1)
    expect(wf.text()).toContain('+3')

    // 点「全部展开」→ 恢复全部 4 个节点
    await findToolBtn(wf, '全部展开').trigger('click')
    await flushPromises()
    expect(wf.findAll('.sn-mm-node').length).toBe(4)
    wf.unmount()
  })
})

describe('v2.8.1 表格整体宽度调节与新建默认宽', () => {
  function createTableEditor(content = '<p></p>') {
    return new Editor({
      extensions: [
        StarterKit,
        StickyTable.configure({ resizable: false }),
        TableRow,
        StickyTableHeader,
        StickyTableCell
      ],
      content
    })
  }

  it('defaultTableWidthForCols 与 normalizeTableWidth 口径符合 2→35% / 3→50% / 4→75% / 5+→100%', () => {
    expect(defaultTableWidthForCols(2)).toBe(35)
    expect(defaultTableWidthForCols(3)).toBe(50)
    expect(defaultTableWidthForCols(4)).toBe(75)
    expect(defaultTableWidthForCols(5)).toBeNull()
    expect(defaultTableWidthForCols(8)).toBeNull()

    expect(normalizeTableWidth('35%')).toBe(35)
    expect(normalizeTableWidth('100%')).toBeNull()
    expect(normalizeTableWidth(15)).toBe(25)
    expect(minTableWidthForCols(2)).toBe(25)
    expect(minTableWidthForCols(6)).toBe(48)
  })

  it('insertTable 按列数写入默认总宽，setTableWidth 可修改并穿透 sanitizeNoteHtml', () => {
    const ed = createTableEditor()

    ed.commands.insertTable({ rows: 2, cols: 2, withHeaderRow: true })
    const html2 = ed.getHTML()
    expect(html2).toContain('width: 35%')
    expect(sanitizeNoteHtml(html2)).toContain('width: 35%')

    // 通过 setTableWidth 改为 75%
    expect(setTableWidth(ed, 75)).toBe(true)
    expect(getTableCellContext(ed.state).tableWidth).toBe(75)
    expect(ed.getHTML()).toContain('width: 75%')

    // 改为 100% 时恢复 null（无多余百分比样式）
    expect(setTableWidth(ed, 100)).toBe(true)
    expect(getTableCellContext(ed.state).tableWidth).toBe(100)

    ed.destroy()

    // 3 列 → 50%、4 列 → 75%、5 列 → 默认 100%
    const ed3 = createTableEditor()
    ed3.commands.insertTable({ rows: 2, cols: 3, withHeaderRow: true })
    expect(ed3.getHTML()).toContain('width: 50%')
    ed3.destroy()

    const ed4 = createTableEditor()
    ed4.commands.insertTable({ rows: 2, cols: 4, withHeaderRow: true })
    expect(ed4.getHTML()).toContain('width: 75%')
    ed4.destroy()

    const ed5 = createTableEditor()
    ed5.commands.insertTable({ rows: 2, cols: 5, withHeaderRow: true })
    expect(ed5.getHTML()).not.toContain('width: 35%')
    expect(ed5.getHTML()).not.toContain('width: 50%')
    expect(ed5.getHTML()).not.toContain('width: 75%')
    ed5.destroy()
  })

  it('TableContextMenu 展示 4 档表格宽度快捷胶囊并触发 width 命令', async () => {
    const w = mount(TableContextMenu, {
      props: {
        visible: true,
        x: 60,
        y: 60,
        context: {
          tableWidth: 50,
          minTableWidth: 25,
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
    const pills = w.findAll('.sn-table-width-pill')
    expect(pills.map((p) => p.text().trim())).toEqual(['35%', '50%', '75%', '100%'])
    expect(pills[1].classes()).toContain('active')

    await pills[2].trigger('click')
    expect(w.emitted('command')?.[0]).toEqual(['width:75'])
    w.unmount()
  })

  it('StickyTableCell/Header 支持 backgroundColor 背景填充、清除与消毒透传', () => {
    expect(normalizeCellBgColor('#dbeafe')).toBe('#dbeafe')
    expect(normalizeCellBgColor('transparent')).toBeNull()
    expect(normalizeCellBgColor('url(javascript:alert(1))')).toBeNull()

    const ed = createTableEditor()
    ed.commands.insertTable({ rows: 2, cols: 2, withHeaderRow: true })
    ed.chain().focus().setCellAttribute('backgroundColor', '#dbeafe').run()
    const htmlWithBg = ed.getHTML()
    expect(htmlWithBg).toMatch(/background-color:\s*(?:#dbeafe|rgb\(219,\s*234,\s*254\))/i)
    expect(sanitizeNoteHtml(htmlWithBg)).toMatch(/background-color:\s*(?:#dbeafe|rgb\(219,\s*234,\s*254\))/i)

    ed.chain().focus().setCellAttribute('backgroundColor', null).run()
    expect(ed.getHTML()).not.toMatch(/background-color/i)
    ed.destroy()
  })

  it('跨多张表格全选时，applyTableCellBackground 一次性清除全部表格单元格背景色', () => {
    const html =
      '<table><tbody><tr><th style="background-color: #dbeafe"><p>A1</p></th><th style="background-color: #fef3c7"><p>B1</p></th></tr>' +
      '<tr><td style="background-color: #dcfce7"><p>A2</p></td><td style="background-color: #fce7f3"><p>B2</p></td></tr></tbody></table>' +
      '<p>分隔段</p>' +
      '<table><tbody><tr><td style="background-color: #ede9fe"><p>C1</p></td><td style="background-color: #fee2e2"><p>D1</p></td></tr></tbody></table>'
    const ed = createTableEditor(html)
    ed.commands.selectAll()
    expect(isTableBackgroundSelection(ed)).toBe(true)
    expect(applyTableCellBackground(ed, null)).toBe(true)
    expect(ed.getHTML()).not.toMatch(/background-color/i)
    ed.destroy()
  })
})

describe('v2.8.1 窗口锁定（独立本地密码、防 F5 绕过、修改与清除）', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.removeItem(WINDOW_LOCK_HASH_KEY)
    localStorage.removeItem(WINDOW_LOCK_ACTIVE_KEY)
  })

  it('设置独立锁定密码本地哈希持久化、锁定后重建 store 仍保持锁定（防 F5 绕过）、校验错码与解锁', async () => {
    const store = useWindowLockStore()
    expect(store.hasPassword).toBe(false)
    expect(store.isLocked).toBe(false)

    // 未设密码时点击锁定 → 打开首次设置弹窗
    expect(store.requestLock()).toBe(false)
    expect(store.setupDialogVisible).toBe(true)

    // 设置密码并立即锁定（验证本地不存明文）
    await store.setPassword('8899', true)
    expect(store.hasPassword).toBe(true)
    expect(store.isLocked).toBe(true)
    const rawStored = localStorage.getItem(WINDOW_LOCK_HASH_KEY) || ''
    expect(rawStored).not.toContain('8899')
    expect(localStorage.getItem(WINDOW_LOCK_ACTIVE_KEY)).toBe('1')

    // 模拟 F5 刷新：新建 Pinia 与 Store 实例仍自动处于锁定态
    setActivePinia(createPinia())
    const reloaded = useWindowLockStore()
    expect(reloaded.hasPassword).toBe(true)
    expect(reloaded.isLocked).toBe(true)

    // 错码拦截，正码解锁
    const bad = await reloaded.unlockWithPassword('1111')
    expect(bad.ok).toBe(false)
    expect(reloaded.isLocked).toBe(true)

    const good = await reloaded.unlockWithPassword('8899')
    expect(good.ok).toBe(true)
    expect(reloaded.isLocked).toBe(false)
    expect(localStorage.getItem(WINDOW_LOCK_ACTIVE_KEY)).toBeNull()

    // 修改密码与清除密码
    await reloaded.changePassword('8899', '4321')
    expect(await reloaded.verifyPassword('4321')).toBe(true)
    await reloaded.removePassword('4321')
    expect(reloaded.hasPassword).toBe(false)
    expect(localStorage.getItem(WINDOW_LOCK_HASH_KEY)).toBeNull()
  })

  it('WindowLockOverlay：点击「忘记锁定密码」在锁屏卡片内切换二级确认视图，取消恢复密码输入', async () => {
    const store = useWindowLockStore()
    await store.setPassword('8899', true)
    const w = mount(WindowLockOverlay, {
      global: {
        stubs: {
          Teleport: true,
          'el-button': { emits: ['click'], template: '<button @click="$emit(\'click\')"><slot /></button>' }
        }
      }
    })
    await flushPromises()

    expect(w.text()).toContain('窗口已锁定')
    await w.find('.sn-window-lock-forgot').trigger('click')
    await flushPromises()

    expect(w.text()).toContain('重置窗口锁定')
    expect(w.find('.sn-window-lock-confirm-actions').exists()).toBe(true)

    // 点击取消回到锁屏密码输入界面
    const cancelBtn = w.findAll('.sn-window-lock-confirm-actions button')[0]
    await cancelBtn.trigger('click')
    await flushPromises()
    expect(w.text()).toContain('窗口已锁定')
    expect(w.find('.sn-window-lock-confirm-actions').exists()).toBe(false)
    w.unmount()
  })
})

describe('v2.8.1-4 移动端笔记列表右上角更多菜单', () => {
  it('MobileListMoreMenu 展开 3 项操作并正确派发事件', async () => {
    const w = mount(MobileListMoreMenu, {
      props: { batchMode: false, exportingAll: false },
      global: { stubs: { ElIcon: true } }
    })
    expect(w.find('.nl-more-popover').exists()).toBe(false)
    await w.find('.nl-more-trigger').trigger('click')
    const items = w.findAll('.nl-more-item')
    expect(items.map((el) => el.text().trim())).toEqual(['导入笔记', '批量管理', '导出全部'])
    await items[1].trigger('click')
    expect(w.emitted('toggle-batch')).toBeTruthy()
    expect(w.find('.nl-more-popover').exists()).toBe(false)
    w.unmount()
  })
})

describe('v2.8.1-5 笔记预览右侧大纲文字收起/展开按钮', () => {
  beforeEach(() => {
    localStorage.removeItem('sn_outline_collapsed')
  })

  it('点击「收起」隐藏目录与导图按钮仅留「展开」，点击「展开」恢复并持久化', async () => {
    const w = mount(NoteOutlineAside, {
      props: {
        items: [
          { level: 1, text: '标题一' },
          { level: 2, text: '标题二' }
        ]
      }
    })
    expect(w.find('.note-outline').classes()).not.toContain('is-collapsed')
    expect(w.find('.note-outline-mindmap-btn').exists()).toBe(true)
    expect(w.find('.note-outline-toggle-btn').text().trim()).toBe('收起')
    expect(w.findAll('.note-outline-item')).toHaveLength(2)

    await w.find('.note-outline-toggle-btn').trigger('click')
    expect(w.find('.note-outline').classes()).toContain('is-collapsed')
    expect(w.find('.note-outline-mindmap-btn').exists()).toBe(false)
    expect(w.findAll('.note-outline-item')).toHaveLength(0)
    expect(w.find('.note-outline-toggle-btn').text().trim()).toBe('展开')
    expect(localStorage.getItem('sn_outline_collapsed')).toBe('1')

    await w.find('.note-outline-toggle-btn').trigger('click')
    expect(w.find('.note-outline').classes()).not.toContain('is-collapsed')
    expect(w.find('.note-outline-toggle-btn').text().trim()).toBe('收起')
    expect(localStorage.getItem('sn_outline_collapsed')).toBe('0')
    w.unmount()
  })

  it('编辑态（collapsible=false）：隐藏收起/展开按钮、不受预览收起记忆影响，并支持空态提示与导图事件', async () => {
    localStorage.setItem('sn_outline_collapsed', '1')
    const w = mount(NoteOutlineAside, {
      props: {
        items: [],
        collapsible: false,
        emptyText: '暂无大纲标题，添加 H1–H3 标题后将自动生成大纲'
      }
    })
    expect(w.find('.note-outline').classes()).not.toContain('is-collapsed')
    expect(w.find('.note-outline').classes()).toContain('is-editor-mode')
    expect(w.find('.note-outline-toggle-btn').exists()).toBe(false)
    expect(w.find('.note-outline-mindmap-btn').exists()).toBe(true)
    expect(w.find('.note-outline-empty').text()).toContain('暂无大纲标题')
    await w.find('.note-outline-mindmap-btn').trigger('click')
    expect(w.emitted('open-mindmap')).toBeTruthy()
    w.unmount()
  })

  it('EditorToolbar：在搜索按钮前渲染大纲按钮并触发 toggle-outline 事件', async () => {
    const ed = new Editor({ extensions: [StarterKit], content: '<p>hello</p>' })
    const w = mount(EditorToolbar, {
      props: {
        editor: ed,
        showOutlineBtn: true,
        outlineOpen: true
      }
    })
    const outlineBtn = w.find('.tb-outline-btn')
    const searchBtn = w.find('.tb-search-btn')
    expect(outlineBtn.exists()).toBe(true)
    expect(searchBtn.exists()).toBe(true)
    expect(outlineBtn.classes()).toContain('active')
    // 验证大纲按钮位于搜索按钮之前
    const allBtns = w.findAll('button.tb-btn')
    const outlineIdx = allBtns.findIndex((b) => b.classes().includes('tb-outline-btn'))
    const searchIdx = allBtns.findIndex((b) => b.classes().includes('tb-search-btn'))
    expect(outlineIdx).toBeGreaterThan(-1)
    expect(outlineIdx).toBeLessThan(searchIdx)

    await outlineBtn.trigger('click')
    expect(w.emitted('toggle-outline')).toBeTruthy()
    w.unmount()
    ed.destroy()
  })
})
