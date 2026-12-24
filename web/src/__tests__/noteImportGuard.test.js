// isImportedNote 与多文件批量导入契约测试：
// 1. isImportedNote 返回体形状闸门（反向锁定「无 id 错误体被当笔记插入」历史缺陷）；
// 2. importNoteFiles 多文件顺序导入、单篇失败隔离、整批仅发 1 条汇总提示；
// 3. importNotesNativeDesktop 原生批量导入与取消/部分失败汇总；
// 4. useNoteImport 多篇插入尊重置顶排序并选中最新一篇。
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { ref } from 'vue'

vi.mock('@/api/request', () => ({
  default: {
    post: vi.fn()
  }
}))

vi.mock('@/utils/message', () => ({
  message: {
    success: vi.fn(),
    warning: vi.fn(),
    error: vi.fn()
  }
}))

vi.mock('@/api/local/desktopNativeFile', () => ({
  pickAndImportNote: vi.fn(),
  pickAndImportNotes: vi.fn()
}))

import api from '@/api/request'
import { message } from '@/utils/message'
import { pickAndImportNotes } from '@/api/local/desktopNativeFile'
import {
  isImportedNote,
  importNoteFiles,
  importNotesNativeDesktop,
  useNoteImport
} from '@/composables/useNoteImport'

function makeFile (name, content = '# hello') {
  return new File([content], name, { type: 'text/markdown' })
}

describe('isImportedNote 导入返回体形状闸门', () => {
  it('合法笔记（有正整数 id）→ true', () => {
    expect(isImportedNote({ id: 9, title: 't', content: '<p>x</p>' })).toBe(true)
    expect(isImportedNote({ id: '9' })).toBe(true) // 兼容字符串数字
  })

  it('历史缺陷体：未接线错误对象 → false（绝不当笔记插入）', () => {
    expect(isImportedNote({ error: '桌面版尚未支持该功能（POST /notes/import）', code: 'DESKTOP_UNMAPPED' })).toBe(false)
  })

  it('无 id / id 非法 → false', () => {
    for (const v of [null, undefined, {}, { title: '无标题' }, { id: 0 }, { id: -1 }, { id: 'abc' }, { id: NaN }, [], 'x', 1]) {
      expect(isImportedNote(v), `value=${JSON.stringify(v)}`).toBe(false)
    }
  })
})

describe('importNoteFiles 多文件批量导入', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('空列表直接返回 cancelled=true 且不弹提示', async () => {
    const res = await importNoteFiles([])
    expect(res).toEqual({ imported: [], failed: [], skippedImages: 0, cancelled: true })
    expect(api.post).not.toHaveBeenCalled()
    expect(message.success).not.toHaveBeenCalled()
    expect(message.warning).not.toHaveBeenCalled()
    expect(message.error).not.toHaveBeenCalled()
  })

  it('单文件成功沿用既有提示文案', async () => {
    api.post.mockResolvedValueOnce({ data: { id: 11, title: 'a', content: '<p>a</p>' } })
    const res = await importNoteFiles([makeFile('a.md')], 7)
    expect(res.imported).toHaveLength(1)
    expect(res.failed).toHaveLength(0)
    expect(message.success).toHaveBeenCalledTimes(1)
    expect(message.success).toHaveBeenCalledWith('导入成功')
    // 自定义文件夹应传入 folder_id
    const formData = api.post.mock.calls[0][1]
    expect(formData.get('folder_id')).toBe('7')
  })

  it('多文件全部成功时仅发 1 条汇总提示，且默认文件夹不传 folder_id', async () => {
    api.post
      .mockResolvedValueOnce({ data: { id: 1, title: 'n1', content: '<p>1</p>' } })
      .mockResolvedValueOnce({ data: { id: 2, title: 'n2', content: '<p>2</p>' } })
      .mockResolvedValueOnce({ data: { id: 3, title: 'n3', content: '<p>3</p>' } })

    const res = await importNoteFiles([makeFile('1.md'), makeFile('2.md'), makeFile('3.md')], 'all')
    expect(res.imported.map(n => n.id)).toEqual([1, 2, 3])
    expect(res.failed).toEqual([])
    expect(api.post).toHaveBeenCalledTimes(3)
    expect(api.post.mock.calls[0][1].get('folder_id')).toBeNull()
    expect(message.success).toHaveBeenCalledTimes(1)
    expect(message.success).toHaveBeenCalledWith('成功导入 3 篇笔记')
    expect(message.warning).not.toHaveBeenCalled()
    expect(message.error).not.toHaveBeenCalled()
  })

  it('单篇失败不中断后续文件，最终仅发 1 条部分失败汇总提示', async () => {
    api.post
      .mockResolvedValueOnce({ data: { id: 10, title: 'ok1', content: '<p>1</p>', skipped_images: 1 } })
      .mockRejectedValueOnce({ response: { data: { error: '不支持的文件格式' } } })
      .mockResolvedValueOnce({ data: { error: 'invalid shape' } })
      .mockResolvedValueOnce({ data: { id: 12, title: 'ok2', content: '<p>2</p>' } })

    const res = await importNoteFiles([
      makeFile('ok1.md'),
      makeFile('bad.exe'),
      makeFile('weird.md'),
      makeFile('ok2.txt')
    ])

    expect(res.imported.map(n => n.id)).toEqual([10, 12])
    expect(res.failed).toEqual([
      { filename: 'bad.exe', error: '不支持的文件格式' },
      { filename: 'weird.md', error: '未返回有效的笔记数据' }
    ])
    expect(res.skippedImages).toBe(1)
    expect(api.post).toHaveBeenCalledTimes(4)
    expect(message.success).not.toHaveBeenCalled()
    expect(message.error).not.toHaveBeenCalled()
    expect(message.warning).toHaveBeenCalledTimes(1)
    const msg = message.warning.mock.calls[0][0]
    expect(msg).toContain('成功导入 2/4 篇')
    expect(msg).toContain('失败 2 篇')
    expect(msg).toContain('bad.exe（不支持的文件格式）')
    expect(msg).toContain('weird.md（未返回有效的笔记数据）')
    expect(msg).toContain('已跳过 1 张异常或超限图片')
  })

  it('全部失败时仅发 1 条错误汇总提示', async () => {
    api.post
      .mockRejectedValueOnce({ response: { data: { error: '文件过大' } } })
      .mockRejectedValueOnce({ response: { data: { error: '编码异常' } } })

    const res = await importNoteFiles([makeFile('a.md'), makeFile('b.md')])
    expect(res.imported).toEqual([])
    expect(res.failed).toHaveLength(2)
    expect(message.success).not.toHaveBeenCalled()
    expect(message.warning).not.toHaveBeenCalled()
    expect(message.error).toHaveBeenCalledTimes(1)
    expect(message.error.mock.calls[0][0]).toContain('导入失败（共 2 篇）')
    expect(message.error.mock.calls[0][0]).toContain('a.md（文件过大）')
    expect(message.error.mock.calls[0][0]).toContain('b.md（编码异常）')
  })
})

describe('importNotesNativeDesktop 原生多选导入', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('取消选择返回 cancelled=true 且不弹提示', async () => {
    pickAndImportNotes.mockResolvedValueOnce({ cancelled: true })
    const res = await importNotesNativeDesktop(3)
    expect(res.cancelled).toBe(true)
    expect(res.imported).toEqual([])
    expect(message.success).not.toHaveBeenCalled()
    expect(message.warning).not.toHaveBeenCalled()
    expect(message.error).not.toHaveBeenCalled()
  })

  it('部分失败且含非法返回项时过滤并仅发 1 条汇总提示', async () => {
    pickAndImportNotes.mockResolvedValueOnce({
      cancelled: false,
      imported: [
        { id: 21, title: 'doc1', content: '<p>1</p>' },
        { title: 'broken-no-id' }
      ],
      failed: [{ filename: 'corrupt.html', error: '读取失败' }],
      skipped_images: 0
    })

    const res = await importNotesNativeDesktop('default')
    expect(res.cancelled).toBe(false)
    expect(res.imported).toHaveLength(1)
    expect(res.imported[0].id).toBe(21)
    expect(res.failed).toHaveLength(2)
    expect(message.warning).toHaveBeenCalledTimes(1)
    expect(message.warning.mock.calls[0][0]).toContain('成功导入 1/3 篇')
    expect(message.warning.mock.calls[0][0]).toContain('corrupt.html（读取失败）')
  })
})

describe('useNoteImport 列表插入与选中行为', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('批量导入尊重置顶顺序，选中最新导入笔记并重置 input', async () => {
    api.post
      .mockResolvedValueOnce({ data: { id: 101, title: 'first', content: '<p>1</p>', tags: 't1' } })
      .mockResolvedValueOnce({ data: { id: 102, title: 'second', content: '<p>2</p>', tags: 't2, t3' } })

    const { fileInput, handleImportFile } = useNoteImport()
    const inputEl = { value: 'fakepath' }
    fileInput.value = inputEl

    const notes = ref([
      { id: 1, title: 'pinned', is_pinned: true },
      { id: 2, title: 'old', is_pinned: false }
    ])
    const currentNote = ref(notes.value[1])
    const currentTagInput = ref([])

    const res = await handleImportFile(
      { target: { files: [makeFile('1.md'), makeFile('2.md')] } },
      notes,
      currentNote,
      currentTagInput,
      'default'
    )

    expect(res.imported).toHaveLength(2)
    // 置顶仍在第 0 位，其后依次为最新导入的 102、101、旧笔记 2
    expect(notes.value.map(n => n.id)).toEqual([1, 102, 101, 2])
    expect(currentNote.value.id).toBe(102)
    expect(currentTagInput.value).toEqual(['t2', 't3'])
    expect(inputEl.value).toBe('')
  })

  it('全部失败时不篡改现有列表和当前笔记', async () => {
    api.post.mockRejectedValueOnce({ response: { data: { error: '配额不足' } } })

    const { fileInput, handleImportFile } = useNoteImport()
    fileInput.value = { value: 'x' }
    const notes = ref([{ id: 5, title: 'existing' }])
    const currentNote = ref(notes.value[0])
    const currentTagInput = ref(['keep'])

    const res = await handleImportFile(
      { target: { files: [makeFile('fail.md')] } },
      notes,
      currentNote,
      currentTagInput
    )

    expect(res.imported).toEqual([])
    expect(notes.value.map(n => n.id)).toEqual([5])
    expect(currentNote.value.id).toBe(5)
    expect(currentTagInput.value).toEqual(['keep'])
    expect(fileInput.value.value).toBe('')
  })
})
