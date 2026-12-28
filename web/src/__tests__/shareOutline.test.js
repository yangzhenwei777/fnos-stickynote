import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

const getSharedNoteMock = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => ({ query: { t: 'tok-outline-1' } })
}))

vi.mock('@/api/share', () => ({
  getSharedNote: (...args) => getSharedNoteMock(...args)
}))

import ShareView from '@/views/ShareView.vue'

describe('v2.8.1-7 分享链接页面右侧大纲与收起/展开', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.removeItem('sn_outline_collapsed')
    localStorage.removeItem('sn_share_wide')
  })

  it('包含 ≥2 个标题时显示右侧大纲，支持收起/展开及点击导图弹出思维导图', async () => {
    getSharedNoteMock.mockResolvedValue({
      data: {
        title: '分享文档',
        content: '<h1>第一章</h1><p>正文一</p><h2>第二节</h2><p>正文二</p>'
      }
    })
    const w = mount(ShareView, {
      global: { stubs: { Teleport: true } }
    })
    await flushPromises()

    const outline = w.find('.share-outline')
    expect(outline.exists()).toBe(true)
    expect(w.findAll('.note-outline-item').map((el) => el.text().trim())).toEqual(['第一章', '第二节'])

    // 点击「收起」隐藏目录并切换为悬浮展开按钮，再点「展开」恢复
    expect(w.find('.note-outline-toggle-btn').text().trim()).toBe('收起')
    await w.find('.note-outline-toggle-btn').trigger('click')
    expect(outline.classes()).toContain('is-collapsed')
    expect(w.find('.note-outline-toggle-btn').text().trim()).toBe('展开')

    await w.find('.note-outline-toggle-btn').trigger('click')
    expect(outline.classes()).not.toContain('is-collapsed')

    // 点击「导图」弹出思维导图预览弹窗
    expect(w.find('.sn-mindmap-modal').exists()).toBe(false)
    await w.find('.note-outline-mindmap-btn').trigger('click')
    await flushPromises()
    expect(w.find('.sn-mindmap-modal').exists()).toBe(true)

    w.unmount()
  })

  it('标题不足 2 个时不显示右侧大纲', async () => {
    getSharedNoteMock.mockResolvedValue({
      data: {
        title: '短分享',
        content: '<h1>唯一标题</h1><p>内容</p>'
      }
    })
    const w = mount(ShareView, {
      global: { stubs: { Teleport: true } }
    })
    await flushPromises()

    expect(w.find('.share-outline').exists()).toBe(false)
    w.unmount()
  })
})
