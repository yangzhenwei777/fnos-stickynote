import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { Editor } from '@tiptap/core'
import StarterKit from '@tiptap/starter-kit'
import Underline from '@tiptap/extension-underline'
import { TextStyle } from '@tiptap/extension-text-style'
import Color from '@tiptap/extension-color'
import Highlight from '@tiptap/extension-highlight'
import TextAlign from '@tiptap/extension-text-align'
import { TableRow } from '@tiptap/extension-table'
import fs from 'node:fs'
import path from 'node:path'

import FolderPickerDialog from '@/components/FolderPickerDialog.vue'
import FolderTreeItem from '@/components/FolderTreeItem.vue'
import NoteTagDialog from '@/components/NoteTagDialog.vue'
import SidebarTagSection from '@/components/SidebarTagSection.vue'
import TableContextMenu from '@/components/editor/TableContextMenu.vue'
import { useFolderStore } from '@/stores/folder'
import { IndentParagraph, FontSize } from '@/components/editor/extensions'
import { StickyTable } from '@/components/editor/tablePctView'
import { StickyTableCell, StickyTableHeader } from '@/components/editor/tableExt'
import {
  MultiSelection,
  normalizeRanges,
  setMultiRanges,
  getMultiRanges,
  applyMultiToggleMark,
  applyMultiTextStyleAttr,
  applyMultiBlockType,
  applyMultiTextAlign,
  applyMultiDelete,
  extractMultiSelectionText
} from '@/components/editor/multiSelection'
import {
  getTableCellContext,
  moveTableRow,
  moveTableColumn
} from '@/components/editor/tableOps'
import {
  noteDragState,
  startNoteDragMouseDown,
  cancelNoteDrag
} from '@/composables/useNoteDragMove'

function readSrc (rel) {
  return fs.readFileSync(path.resolve(process.cwd(), 'src', rel), 'utf8')
}

describe('v2.7.2 六项新功能回归测试', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    cancelNoteDrag()
    vi.useRealTimers()
  })

  it('功能 1：工作区置顶区 >5 条默认收起保留前 5 条，且按钮文案为 展开/收起置顶（N）', () => {
    const viewSrc = readSrc('views/NotesView.vue')
    const compSrc = readSrc('composables/useNotesView.js')
    expect(compSrc).toContain('const PINNED_COLLAPSE_LIMIT = 5')
    expect(compSrc).toContain('const pinnedExpanded = ref(false)')
    expect(compSrc).toContain('if (pinned.length < PINNED_COLLAPSE_LIMIT) pinned.push(n)')
    expect(viewSrc).toContain('收起置顶（${effectivePinnedTotal}）')
    expect(viewSrc).toContain('展开置顶（${effectivePinnedTotal}）')
  })

  it('功能 2：PC 端笔记长按 200ms 启动拖拽、松开触发跨文件夹移动且不误触短按', () => {
    vi.useFakeTimers()
    const onDrop = vi.fn()
    const note = { id: 10, title: '测试笔记', folder_id: null }

    // 模拟目标文件夹 DOM
    const dropEl = document.createElement('div')
    dropEl.setAttribute('data-drop-folder-id', '7')
    document.body.appendChild(dropEl)
    const origElemFromPoint = document.elementFromPoint
    document.elementFromPoint = vi.fn(() => dropEl)

    try {
      // 短按 (<200ms) 松开不触发拖拽
      startNoteDragMouseDown({ button: 0, clientX: 20, clientY: 20, target: document.body }, note, { onDrop })
      vi.advanceTimersByTime(100)
      expect(noteDragState.active).toBe(false)
      window.dispatchEvent(new MouseEvent('mouseup', { clientX: 20, clientY: 20 }))
      expect(onDrop).not.toHaveBeenCalled()

      // 长按 >=200ms 启动拖拽 → 拖到目标文件夹 7 → 松开完成回调
      startNoteDragMouseDown({ button: 0, clientX: 20, clientY: 20, target: document.body }, note, { onDrop })
      vi.advanceTimersByTime(220)
      expect(noteDragState.active).toBe(true)
      window.dispatchEvent(new MouseEvent('mousemove', { clientX: 50, clientY: 50 }))
      expect(noteDragState.overFolderId).toBe(7)
      window.dispatchEvent(new MouseEvent('mouseup', { clientX: 50, clientY: 50 }))
      expect(noteDragState.active).toBe(false)
      expect(onDrop).toHaveBeenCalledWith(note, 7)
    } finally {
      document.elementFromPoint = origElemFromPoint
      dropEl.remove()
    }

    // 验证主工作区与全部笔记卡片页均接入拖拽并提示「笔记移动成功」
    expect(readSrc('composables/useNotesView.js')).toContain("message.success('笔记移动成功')")
    expect(readSrc('composables/useNotesListView.js')).toContain("message.success('笔记移动成功')")
  })

  it('功能 3：FolderPickerDialog 二/三级显示 SVG 层级分支图标、移除右侧父路径灰字，且列表页同步使用', () => {
    const w = mount(FolderPickerDialog, {
      props: {
        modelValue: true,
        title: '移动到',
        folders: [
          { id: 1, name: '一级', parent_id: null },
          { id: 2, name: '二级', parent_id: 1 },
          { id: 3, name: '三级', parent_id: 2 }
        ]
      },
      global: {
        stubs: {
          'el-dialog': { template: '<div class="el-dialog"><slot /><slot name="footer" /></div>' },
          'el-icon': { template: '<i class="el-icon"><slot /></i>' },
          'el-button': { template: '<button class="el-button"><slot /></button>' }
        }
      }
    })
    const items = w.findAll('.fp-item')
    // 0=我的笔记, 1=一级, 2=二级, 3=三级
    expect(items[1].find('svg.fp-branch-mark').exists()).toBe(false)
    expect(items[2].find('svg.fp-branch-mark').exists()).toBe(true)
    expect(items[3].find('svg.fp-branch-mark').exists()).toBe(true)
    expect(w.find('.fp-parent-path').exists()).toBe(false)

    const listViewSrc = readSrc('views/NotesListView.vue')
    expect(listViewSrc).toContain('FolderBranchIcon')
    expect(listViewSrc).toContain('nl-branch-mark')
    expect(listViewSrc).not.toContain('>┕<')
  })

  it('功能 4：编辑器 Ctrl 多选批量加粗/设色/段落标题/对齐/Ctrl+C 拼接复制/批量退格删除', () => {
    expect(normalizeRanges([{ from: 8, to: 10 }, { from: 2, to: 5 }, { from: 4, to: 7 }], 20))
      .toEqual([{ from: 2, to: 7 }, { from: 8, to: 10 }])

    const editor = new Editor({
      extensions: [
        StarterKit.configure({ paragraph: false, underline: false }),
        IndentParagraph,
        Underline,
        TextStyle,
        Color,
        FontSize,
        Highlight.configure({ multicolor: true }),
        TextAlign.configure({ types: ['heading', 'paragraph'] }),
        MultiSelection
      ],
      content: '<p>hello world</p><p>second line</p>'
    })

    // 选中第一段 "hello" (1..6) 与第二段 "second" (14..20)
    setMultiRanges(editor.view, [{ from: 1, to: 6 }, { from: 14, to: 20 }], false)
    expect(getMultiRanges(editor.state)).toEqual([{ from: 1, to: 6 }, { from: 14, to: 20 }])

    // Ctrl+C 文本按换行拼接
    expect(extractMultiSelectionText(editor.state)).toBe('hello\nsecond')

    // 批量加粗并保持多选高亮
    expect(applyMultiToggleMark(editor, 'bold')).toBe(true)
    expect(editor.getHTML()).toContain('<strong>hello</strong>')
    expect(editor.getHTML()).toContain('<strong>second</strong>')
    expect(getMultiRanges(editor.state).length).toBe(2)

    // 批量设置文字颜色并继续保持多选高亮（jsdom 会把 #C00000 序列化为 rgb(192, 0, 0)）
    expect(applyMultiTextStyleAttr(editor, 'color', '#C00000')).toBe(true)
    expect(editor.getHTML()).toMatch(/#C00000|rgb\(192,\s*0,\s*0\)/i)
    expect(getMultiRanges(editor.state).length).toBe(2)

    // 批量段落级操作（设为标题 2 + 居中对齐）
    expect(applyMultiBlockType(editor, 'h2')).toBe(true)
    expect(applyMultiTextAlign(editor, 'center')).toBe(true)
    expect(editor.getHTML()).toMatch(/<h2[^>]*text-align:\s*center/i)

    // 批量退格删除（单事务删除全部多选文本）
    expect(applyMultiDelete(editor.view)).toBe(true)
    expect(editor.getText()).not.toContain('hello')
    expect(editor.getText()).not.toContain('second')
    expect(getMultiRanges(editor.state).length).toBe(0)

    editor.destroy()
  })

  it('功能 5：表格锁定首行 th 不移动、支持数据行上下移/列左右移，且右键菜单严格中文无删除表格', () => {
    const editor = new Editor({
      extensions: [
        StarterKit,
        StickyTable.configure({ resizable: false }),
        TableRow,
        StickyTableHeader,
        StickyTableCell
      ],
      content: `
        <table>
          <tbody>
            <tr><th><p>H1</p></th><th><p>H2</p></th><th><p>H3</p></th></tr>
            <tr><td><p>A1</p></td><td><p>A2</p></td><td><p>A3</p></td></tr>
            <tr><td><p>B1</p></td><td><p>B2</p></td><td><p>B3</p></td></tr>
          </tbody>
        </table>
      `
    })

    // 定位到首行表头 H1：禁止上移与下移
    editor.commands.setTextSelection(4)
    const headerCtx = getTableCellContext(editor.state)
    expect(headerCtx.rowIndex).toBe(0)
    expect(headerCtx.canMoveRowUp).toBe(false)
    expect(headerCtx.canMoveRowDown).toBe(false)

    // 定位到第 2 行第 3 列 A3（对应图 3 位置）：仅允许下移行 + 左移列
    const posA3 = editor.state.doc.textBetween(0, editor.state.doc.content.size, '\n').indexOf('A3')
    expect(posA3).toBeGreaterThan(0)
    let targetPos = 0
    editor.state.doc.descendants((node, pos) => {
      if (node.isText && node.text === 'A3') targetPos = pos + 1
    })
    editor.commands.setTextSelection(targetPos)
    const ctxA3 = getTableCellContext(editor.state)
    expect(ctxA3.rowIndex).toBe(1)
    expect(ctxA3.colIndex).toBe(2)
    expect(ctxA3.canMoveRowUp).toBe(false)
    expect(ctxA3.canMoveRowDown).toBe(true)
    expect(ctxA3.canMoveColLeft).toBe(true)
    expect(ctxA3.canMoveColRight).toBe(false)

    // 下移行：A 行与 B 行互换，H 表头不动
    expect(moveTableRow(editor, 1)).toBe(true)
    const htmlAfterRow = editor.getHTML()
    expect(htmlAfterRow.indexOf('H1')).toBeLessThan(htmlAfterRow.indexOf('B1'))
    expect(htmlAfterRow.indexOf('B1')).toBeLessThan(htmlAfterRow.indexOf('A1'))

    // 左移列：原第 3 列 (H3/B3/A3) 移动到第 2 列
    expect(moveTableColumn(editor, -1)).toBe(true)
    const htmlAfterCol = editor.getHTML()
    expect(htmlAfterCol.indexOf('H3')).toBeLessThan(htmlAfterCol.indexOf('H2'))

    // TableContextMenu 中文项严格对齐图 3（不含删除表格）
    const menuW = mount(TableContextMenu, {
      props: {
        visible: true,
        x: 100,
        y: 100,
        context: ctxA3
      },
      global: {
        stubs: { teleport: true }
      }
    })
    const text = menuW.text()
    expect(text).toContain('上方插入行')
    expect(text).toContain('下方插入行')
    expect(text).toContain('左侧插入列')
    expect(text).toContain('右侧插入列')
    expect(text).toContain('下移行')
    expect(text).toContain('左移列')
    expect(text).not.toContain('上移行')
    expect(text).not.toContain('右移列')
    expect(text).toContain('删除行')
    expect(text).toContain('删除列')
    expect(text).not.toContain('删除表格')

    menuW.unmount()
    editor.destroy()
  })

  it('功能 6：Joplin 标签弹窗编辑 + 左侧标签栏 32px 间距/左折叠箭头/无计数/右键重命名与删除', async () => {
    const dlg = mount(NoteTagDialog, {
      props: {
        modelValue: true,
        tags: ['工作'],
        allTags: ['工作', '灵感', '项目']
      },
      global: {
        stubs: {
          'el-dialog': { template: '<div class="el-dialog"><slot /><slot name="footer" /></div>' },
          'el-input': {
            props: ['modelValue'],
            emits: ['update:modelValue', 'input'],
            template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value); $emit(\'input\', $event.target.value)" />'
          },
          'el-button': { template: '<button class="el-button" @click="$emit(\'click\')"><slot /></button>' }
        }
      }
    })
    // 点击已有建议标签「灵感」添加，再点「确定」发出 ['工作', '灵感']
    const suggestBtns = dlg.findAll('.ntd-suggest-btn')
    expect(suggestBtns.map(b => b.text())).toContain('+ 灵感')
    await suggestBtns[0].trigger('click')
    const confirmBtn = dlg.findAll('button').find(b => b.text() === '确定')
    await confirmBtn.trigger('click')
    expect(dlg.emitted('confirm')[0]).toEqual([['工作', '灵感']])

    // SidebarTagSection：验证无计数、左折叠按钮存在、32px 上边距与右键菜单
    const secSrc = readSrc('components/SidebarTagSection.vue')
    expect(secSrc).toContain('margin-top: 32px;')
    const sec = mount(SidebarTagSection, {
      props: {
        collapsed: false,
        expanded: true,
        isNotesRoute: true,
        tags: ['工作', '灵感'],
        activeTag: '工作'
      },
      global: {
        stubs: {
          'el-icon': { template: '<i class="el-icon"><slot /></i>' },
          TagContextMenu: { template: '<div class="tag-ctx-stub" />' }
        }
      }
    })
    expect(sec.find('.sb-tags-toggle').exists()).toBe(true)
    const tagItems = sec.findAll('.sb-tag-item')
    expect(tagItems.length).toBe(2)
    expect(tagItems[0].text()).toBe('工作')
    expect(tagItems[0].classes()).toContain('active')
    await tagItems[1].trigger('click')
    expect(sec.emitted('select')[0]).toEqual(['灵感'])

    // 验证 NotesView 标题下文案「单击以添加标签……」
    expect(readSrc('views/NotesView.vue')).toContain('单击以添加标签……')
  })

  it('v2.7.2-2 细节优化：左侧菜单防高度压缩、点击父文件夹行同时选中并展开/折叠、暗色红字统一 #ff5c5c', async () => {
    // 1. 左侧栏按钮防 flex 压缩
    const sidebarSrc = readSrc('components/AppSidebar.vue')
    expect(sidebarSrc).toMatch(/\.sb-item\s*\{[\s\S]*?height:\s*36px;[\s\S]*?flex-shrink:\s*0;/)
    expect(sidebarSrc).toMatch(/\.sb-folder-list\s*\{[\s\S]*?flex-shrink:\s*0;/)

    // 2. 点击含子文件夹整行：折叠态选中并自动展开；已展开态再点整行仅选中不折叠，仅点左箭头才折叠
    const folderStore = useFolderStore()
    folderStore.folders = [
      { id: 101, name: '父目录', parent_id: null, is_encrypted: false, is_default: false },
      { id: 102, name: '子目录', parent_id: 101, is_encrypted: false, is_default: false }
    ]
    const parentNode = folderStore.folderTree[0]
    const treeW = mount(FolderTreeItem, {
      props: {
        node: parentNode,
        activeFolderId: 'all',
        isNotesRoute: true
      },
      global: {
        stubs: {
          'el-icon': { template: '<i class="el-icon"><slot /></i>' }
        }
      }
    })
    expect(folderStore.isFolderExpanded(101)).toBe(false)
    // 一级文件夹带 is-level-1 加粗标记
    expect(treeW.find('.sb-folder-item').classes()).toContain('is-level-1')
    // 折叠态点击整行 → 选中并自动展开
    await treeW.find('.sb-folder-item').trigger('click')
    expect(folderStore.isFolderExpanded(101)).toBe(true)
    expect(treeW.emitted('select')).toEqual([[101]])
    // 展开后可见二级子文件夹不带 is-level-1
    const allFolderItems = treeW.findAll('.sb-folder-item')
    expect(allFolderItems).toHaveLength(2)
    expect(allFolderItems[1].classes()).not.toContain('is-level-1')
    // 已展开态再次点击上级文件夹整行 → 仅触发选中，保持展开不折叠
    await allFolderItems[0].trigger('click')
    expect(folderStore.isFolderExpanded(101)).toBe(true)
    expect(treeW.emitted('select').length).toBe(2)
    // 点击左侧折叠箭头 → 折叠下级文件夹，不触发 select
    await treeW.find('.sb-tree-toggle').trigger('click')
    expect(folderStore.isFolderExpanded(101)).toBe(false)
    expect(treeW.emitted('select').length).toBe(2)
    // 再次点击左侧折叠箭头 → 展开下级文件夹，不触发 select
    await treeW.find('.sb-tree-toggle').trigger('click')
    expect(folderStore.isFolderExpanded(101)).toBe(true)
    expect(treeW.emitted('select').length).toBe(2)

    // 2b. 「我的笔记」加粗样式 & 列分割线渐变阴影样式门禁
    expect(sidebarSrc).toMatch(/\.sb-folder-default\s+\.sb-folder-name\s*\{[\s\S]*?font-weight:\s*600;/)
    const resizerSrc = readSrc('components/DragResizer.vue')
    expect(resizerSrc).toContain('margin-right: -5px;')
    expect(resizerSrc).toContain('linear-gradient(')

    // 3. 暗色红字统一为 #ff5c5c，亮色维持 #dc2626 不变
    const globalCss = readSrc('styles/global.css')
    const darkBlock = globalCss.slice(globalCss.indexOf('html[data-theme="dark"]'))
    const lightBlock = globalCss.slice(0, globalCss.indexOf('html[data-theme="dark"]'))
    expect(lightBlock).toContain('--danger-text-color: #dc2626;')
    expect(darkBlock).toContain('--danger-text-color: #ff5c5c;')
    expect(darkBlock).toContain('--danger-color: #ff5c5c;')
    expect(readSrc('styles/ctx-menu.css')).toContain('var(--danger-text-color')
  })
})
