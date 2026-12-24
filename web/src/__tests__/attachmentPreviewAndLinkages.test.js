import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { buildPosterElement } from '@/utils/notePoster'
import ShareView from '@/views/ShareView.vue'
import AttachmentPreviewHost from '@/components/attachments/AttachmentPreviewHost.vue'

vi.mock('vue-router', () => ({
  useRoute: () => ({ query: { t: 'tok123' } })
}))

vi.mock('@/api/share', () => ({
  getSharedNote: vi.fn().mockResolvedValue({
    data: {
      title: '分享含附件笔记',
      updated_at: '2026-12-24T10:00:00Z',
      content: '<p>见附件 <span data-type="attachment" data-attachment-src="/uploads/file1.pdf" data-attachment-name="架构设计.pdf" data-attachment-size="20480" data-attachment-ext=".pdf" data-attachment-mime="application/pdf">架构设计.pdf</span></p>'
    }
  })
}))

describe('ShareView.vue — 公开分享页附件胶囊实时下载权限控制（2.7.8-4）', () => {
  it('渲染图标+文件名+类型胶囊并保留 ↓ 下载按钮（点击由后端实时校验），隐藏 ⋮ 更多按钮', async () => {
    const wrapper = mount(ShareView)
    await flushPromises()
    await flushPromises()

    const pill = wrapper.find('span[data-type="attachment"]')
    expect(pill.exists()).toBe(true)
    expect(pill.classes()).toContain('sn-att-pill-static')
    expect(pill.find('.sn-att-name').text()).toBe('架构设计.pdf')
    expect(pill.find('.sn-att-meta').text()).toContain('PDF')
    expect(pill.find('.sn-att-dl').exists()).toBe(true)
    expect(pill.find('.sn-att-more').exists()).toBe(false)
    expect(pill.find('a').exists()).toBe(false)
    wrapper.unmount()
  })
})

describe('notePoster.js — 导出长图剥离附件交互按钮并保留静态胶囊', () => {
  it('隐藏 ↓ / ⋮ 按钮，保留紧凑静态外观', () => {
    const html = '<p>文档 <span data-type="attachment" data-attachment-src="/uploads/a.docx" data-attachment-name="说明书.docx" data-attachment-size="4096" data-attachment-ext=".docx" data-attachment-mime="application/vnd.openxmlformats-officedocument.wordprocessingml.document">说明书.docx</span></p>'
    const el = buildPosterElement({ title: '长图测试', html })
    const pill = el.querySelector('.poster-attachment-pill')
    expect(pill).not.toBeNull()
    expect(pill.querySelector('.poster-att-name')?.textContent).toBe('说明书.docx')
    expect(pill.querySelector('.poster-att-size')?.textContent).toContain('4.0 KB')
    expect(el.querySelector('.sn-att-dl')).toBeNull()
    expect(el.querySelector('.sn-att-more')).toBeNull()
    expect(el.querySelector('.sn-att-btn')).toBeNull()
  })

  it('长文件名胶囊在导出长图中完整展示不截断（不出现 text-overflow:ellipsis 且允许软换行）', () => {
    const longName = '2026年度企业级全链路架构评审与灾备演练验收报告_终稿修订版_含附录明细清单.docx'
    const html = `<p>附件 <span data-type="attachment" data-attachment-src="/uploads/long.docx" data-attachment-name="${longName}" data-attachment-size="1048576" data-attachment-ext=".docx" data-attachment-mime="application/vnd.openxmlformats-officedocument.wordprocessingml.document">${longName}</span></p>`
    const el = buildPosterElement({ title: '长文件名长图测试', html })
    const pill = el.querySelector('.poster-attachment-pill')
    expect(pill).not.toBeNull()
    expect(pill.querySelector('.poster-att-name')?.textContent).toBe(longName)
    const styleText = el.querySelector('style')?.textContent || ''
    expect(styleText).toContain('.poster-att-name{min-width:0;flex:0 1 auto;overflow:visible;text-overflow:clip;white-space:normal;overflow-wrap:anywhere;word-break:break-word;font-weight:500;}')
    expect(styleText).not.toContain('.poster-att-name{min-width:0;overflow:hidden;text-overflow:ellipsis')
  })
})

describe('AttachmentPreviewHost.vue — 不支持格式降级与 Blob URL 自动释放', () => {
  const origCreate = URL.createObjectURL
  const origRevoke = URL.revokeObjectURL
  let createSpy
  let revokeSpy

  beforeEach(() => {
    createSpy = vi.fn().mockReturnValue('blob:mock-preview-1')
    revokeSpy = vi.fn()
    URL.createObjectURL = createSpy
    URL.revokeObjectURL = revokeSpy
  })

  afterEach(() => {
    URL.createObjectURL = origCreate
    URL.revokeObjectURL = origRevoke
  })

  it('旧版 .doc / .7z / .rar 安全降级至文件详情 + 显式下载按钮，绝不自动下载', async () => {
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    const wrapper = mount(AttachmentPreviewHost, {
      props: {
        visible: true,
        attachment: {
          src: '/uploads/legacy.7z',
          name: 'archive.7z',
          size: 51200,
          ext: '.7z',
          mime: 'application/x-7z-compressed'
        }
      },
      global: { stubs: { Teleport: true } }
    })
    await flushPromises()

    expect(wrapper.find('.sn-prev-fallback').exists()).toBe(true)
    expect(wrapper.text()).toContain('archive.7z')
    expect(wrapper.text()).toContain('下载原文件')
    // 未点击下载时绝不自动触发下载
    expect(clickSpy).not.toHaveBeenCalled()

    // 关闭与卸载时自动 revokeObjectURL
    const blobUrl = wrapper.vm.createTrackedBlobUrl(new Blob(['x']))
    expect(blobUrl).toBe('blob:mock-preview-1')

    await wrapper.setProps({ visible: false })
    await flushPromises()
    expect(revokeSpy).toHaveBeenCalledWith('blob:mock-preview-1')

    clickSpy.mockRestore()
    wrapper.unmount()
  })

  it('未聚焦预览蒙层时在 window 按 Esc 仍可立即关闭预览并释放 Blob URL', async () => {
    const wrapper = mount(AttachmentPreviewHost, {
      props: {
        visible: true,
        attachment: {
          src: '/uploads/old.doc',
          name: 'old.doc',
          size: 1024,
          ext: '.doc',
          mime: 'application/msword'
        }
      },
      global: { stubs: { Teleport: true } }
    })
    await flushPromises()
    wrapper.vm.createTrackedBlobUrl(new Blob(['esc']))

    // 显式将焦点移出蒙层，模拟异步挂载或点击内部控件后焦点不在 backdropRef 的场景
    document.body.focus()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await flushPromises()

    expect(wrapper.emitted('update:visible')).toEqual([[false]])
    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(revokeSpy).toHaveBeenCalledWith('blob:mock-preview-1')
    wrapper.unmount()
  })

  it('卸载组件时同样自动清理全部已注册 Blob URL', async () => {
    const wrapper = mount(AttachmentPreviewHost, {
      props: {
        visible: true,
        attachment: {
          src: '/uploads/old.doc',
          name: 'old.doc',
          size: 1024,
          ext: '.doc',
          mime: 'application/msword'
        }
      },
      global: { stubs: { Teleport: true } }
    })
    await flushPromises()
    wrapper.vm.createTrackedBlobUrl(new Blob(['abc']))
    wrapper.unmount()
    expect(revokeSpy).toHaveBeenCalledWith('blob:mock-preview-1')
  })
})
