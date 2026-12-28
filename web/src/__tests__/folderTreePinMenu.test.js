import { describe, it, expect, vi, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { mount } from '@vue/test-utils'

vi.mock('@/api/folder', () => ({
  getFolders: vi.fn(),
  createFolder: vi.fn(),
  renameFolder: vi.fn(),
  moveFolder: vi.fn(),
  deleteFolder: vi.fn(),
  encryptFolder: vi.fn(),
  decryptFolder: vi.fn(),
  unlockFolder: vi.fn()
}))

vi.mock('@/utils/message', () => ({
  message: { error: vi.fn(), success: vi.fn(), warning: vi.fn() }
}))

import * as folderApi from '@/api/folder'
import { useFolderStore } from '@/stores/folder'
import NoteContextMenu from '@/components/NoteContextMenu.vue'
import FolderContextMenu from '@/components/FolderContextMenu.vue'
import UserContextMenu from '@/components/UserContextMenu.vue'

describe('2.7.1 三级文件夹 store 与菜单交互', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    sessionStorage.clear()
    vi.clearAllMocks()
  })

  it('构建 3 级 folderTree、面包屑路径及折叠态蓝点穿透', async () => {
    folderApi.getFolders.mockResolvedValue({
      data: {
        folders: [
          { id: null, name: '我的笔记', is_default: true, sort_order: 0 },
          { id: 1, parent_id: null, name: '工作', sort_order: 1, is_encrypted: false },
          { id: 2, parent_id: 1, name: '归档', sort_order: 1, is_encrypted: false },
          { id: 3, parent_id: 2, name: '2026', sort_order: 1, is_encrypted: false },
          { id: 4, parent_id: null, name: '生活', sort_order: 2, is_encrypted: false },
          { id: 5, parent_id: 4, name: '归档', sort_order: 1, is_encrypted: false }
        ]
      }
    })
    const store = useFolderStore()
    await store.loadFolders()

    expect(store.folderTree).toHaveLength(2)
    expect(store.folderTree[0].children[0].depth).toBe(2)
    expect(store.folderTree[0].children[0].children[0].depth).toBe(3)
    expect(store.folderBreadcrumb(3)).toBe('工作 / 归档 / 2026')
    expect(store.folderBreadcrumb(5)).toBe('生活 / 归档')

    // 折叠态蓝点穿透：选中 3 级笔记时，1 级未展开 → 蓝点落到 1 级；展开 1 级 → 落到 2 级；全展开 → 落到 3 级
    store.setNoteFolderHint(3)
    expect(store.effectiveHintFolderId).toBe(1)
    store.expandFolder(1)
    expect(store.effectiveHintFolderId).toBe(2)
    store.expandFolder(2)
    expect(store.effectiveHintFolderId).toBe(3)
  })

  it('未解锁父夹不允许展开子夹，解锁后自动展开子文件夹', async () => {
    folderApi.getFolders.mockResolvedValue({
      data: {
        folders: [
          { id: null, name: '我的笔记', is_default: true },
          { id: 10, parent_id: null, name: '私密', sort_order: 1, is_encrypted: true },
          { id: 11, parent_id: 10, name: '子夹', sort_order: 1, is_encrypted: false }
        ]
      }
    })
    folderApi.unlockFolder.mockResolvedValue({ data: { unlock_token: 'tok-10' } })
    const store = useFolderStore()
    await store.loadFolders()

    // 未解锁时强制不允许展开
    expect(store.toggleFolderExpand(10)).toBe(false)
    expect(store.isFolderExpanded(10)).toBe(false)

    // 解锁后自动展开
    await store.unlockFolderById(10, 'secret')
    expect(store.isFolderLocked({ id: 10, is_encrypted: true })).toBe(false)
    expect(store.isFolderExpanded(10)).toBe(true)
  })

  it('NoteContextMenu 顺序严格为 加密→置顶→移动到→复制到… 且加密未解锁显示解密与置顶/取消置顶', () => {
    const w1 = mount(NoteContextMenu, {
      props: {
        visible: true,
        mode: 'context',
        x: 20,
        y: 20,
        note: { id: 1, title: '测试', is_encrypted: false, is_pinned: false },
        unlocked: false
      },
      global: { stubs: { Teleport: true, ElIcon: true } }
    })
    const labels1 = w1.findAll('.sn-ctx-item').map(b => b.text().trim())
    expect(labels1.slice(0, 4)).toEqual(['加密', '置顶', '移动到', '复制到'])

    // 加密未解锁且已置顶：显示【解密】【取消置顶】
    const w2 = mount(NoteContextMenu, {
      props: {
        visible: true,
        mode: 'sheet',
        note: { id: 2, title: '密文', is_encrypted: true, is_pinned: true },
        unlocked: false
      },
      global: { stubs: { Teleport: true, ElIcon: true } }
    })
    const labels2 = w2.findAll('.sn-sheet-item').map(b => b.text().trim())
    expect(labels2).toEqual(['解密', '取消置顶'])

    // 加密未解锁且未置顶：显示【解密】【置顶】
    const w3 = mount(NoteContextMenu, {
      props: {
        visible: true,
        mode: 'context',
        x: 20,
        y: 20,
        note: { id: 3, title: '密文2', is_encrypted: true, is_pinned: false },
        unlocked: false
      },
      global: { stubs: { Teleport: true, ElIcon: true } }
    })
    const labels3 = w3.findAll('.sn-ctx-item').map(b => b.text().trim())
    expect(labels3).toEqual(['解密', '置顶'])
    expect(w3.findAll('.sn-ctx-divider')).toHaveLength(1)
  })

  it('UserContextMenu 仅在关于与退出登录间设一条分割线，且跨菜单打开时互斥关闭', () => {
    const wUser = mount(UserContextMenu, {
      props: {
        visible: true,
        user: { username: 'admin', role: 'admin' },
        isDesktop: false
      },
      global: { stubs: { Teleport: true, ElIcon: true } }
    })
    const labels = wUser.findAll('.sn-ctx-item').map(b => b.text().trim())
    expect(labels).toEqual(['个人中心', '用户管理', '系统配置', '系统备份', '操作日志', '锁定窗口', '关于', '退出登录'])
    expect(wUser.findAll('.sn-ctx-divider')).toHaveLength(1)

    // 打开另一菜单时，前一个已打开菜单必须收到 close 互斥关闭
    const wFolder = mount(FolderContextMenu, {
      props: {
        visible: true,
        x: 10,
        y: 10,
        folder: { id: 1, name: '目录', depth: 1, siblingIndex: 0, siblingCount: 1, is_encrypted: false }
      },
      global: { stubs: { Teleport: true, ElIcon: true } }
    })
    expect(wUser.emitted('close')).toBeTruthy()
    wUser.unmount()
    wFolder.unmount()
  })

  it('FolderContextMenu 仅 1/2 级显示新建子文件夹，3 级隐藏', () => {
    const w2 = mount(FolderContextMenu, {
      props: {
        visible: true,
        x: 10,
        y: 10,
        folder: { id: 2, name: '二级', depth: 2, siblingIndex: 0, siblingCount: 2, is_encrypted: false }
      },
      global: { stubs: { Teleport: true, ElIcon: true } }
    })
    expect(w2.text()).toContain('新建子文件夹')

    const w3 = mount(FolderContextMenu, {
      props: {
        visible: true,
        x: 10,
        y: 10,
        folder: { id: 3, name: '三级', depth: 3, siblingIndex: 0, siblingCount: 1, is_encrypted: false }
      },
      global: { stubs: { Teleport: true, ElIcon: true } }
    })
    expect(w3.text()).not.toContain('新建子文件夹')
  })
})
