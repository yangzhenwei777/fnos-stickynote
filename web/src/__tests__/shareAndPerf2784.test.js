import { describe, it, expect, afterEach } from 'vitest'
import { hydrateAttachmentCapsules } from '@/utils/attachments'
import { buildPosterElement } from '@/utils/notePoster'
import { setEditorDirty, isEditorDirty, canReloadForUpdate } from '@/utils/swUpdate'

afterEach(() => {
  setEditorDirty(false)
})

describe('2.7.8-4 分享页平铺视频与附件下载按钮', () => {
  it('分享页平铺视频渲染 video 播放器并走受控分享 URL，普通附件保留下载按钮', () => {
    const div = document.createElement('div')
    div.innerHTML =
      '<p><span data-type="attachment" data-attachment-src="/uploads/v1.mp4" data-attachment-name="demo.mp4" data-attachment-size="2048" data-attachment-ext=".mp4" data-attachment-display="block">demo.mp4</span></p>' +
      '<p><span data-type="attachment" data-attachment-src="/uploads/v2.mp4" data-attachment-name="clip.mp4" data-attachment-size="1024" data-attachment-ext=".mp4" data-attachment-display="inline">clip.mp4</span></p>' +
      '<p><span data-type="attachment" data-attachment-src="/uploads/d1.pdf" data-attachment-name="spec.pdf" data-attachment-size="4096" data-attachment-ext=".pdf">spec.pdf</span></p>'

    const downloads = []
    hydrateAttachmentCapsules(div, {
      mode: 'share',
      resolvePreviewUrl: (src) => `/api/share/tok123/files/${src.split('/').pop()}?preview=1`,
      onDownload: (meta) => downloads.push(meta.name)
    })

    const videoEl = div.querySelector('video')
    expect(videoEl).toBeTruthy()
    expect(videoEl.getAttribute('src')).toBe('/api/share/tok123/files/v1.mp4?preview=1')

    const dlBtns = div.querySelectorAll('.sn-att-dl')
    expect(dlBtns.length).toBe(2) // 胶囊视频 + PDF 均保留下载按钮
    dlBtns[0].click()
    dlBtns[1].click()
    expect(downloads).toEqual(['clip.mp4', 'spec.pdf'])
  })
})

describe('2.7.8-4 导出长图平铺视频封面卡片', () => {
  it('平铺视频构建 16:9 封面播放舞台而非横向胶囊', () => {
    const el = buildPosterElement({
      title: '视频导出测试',
      html: '<p><span data-type="attachment" data-attachment-src="/uploads/v1.mp4" data-attachment-name="demo.mp4" data-attachment-size="5120" data-attachment-ext=".mp4" data-attachment-display="block" data-attachment-width="480">demo.mp4</span></p>',
      updated: '2026-12-24 16:00'
    })
    const card = el.querySelector('.poster-video-card')
    expect(card).toBeTruthy()
    expect(card.style.width).toBe('480px')
    expect(card.style.height).toBe('auto')
    expect(card.querySelector('.poster-vid-stage')?.style.height).toBe('270px')
    expect(card.querySelector('.poster-vid-play')).toBeTruthy()
    expect(card.querySelector('.poster-vid-name')?.textContent).toBe('demo.mp4')
  })
})

describe('2.7.8-4 Service Worker 编辑态重载守卫', () => {
  it('有未保存内容时禁止自动重载', () => {
    expect(isEditorDirty()).toBe(false)
    expect(canReloadForUpdate()).toBe(true)
    setEditorDirty(true)
    expect(isEditorDirty()).toBe(true)
    expect(canReloadForUpdate()).toBe(false)
  })
})

describe('2.7.8-6 分享页精简顶栏与图片点击大图预览', () => {
  it('NoteImagePreview 支持按钮缩放、双击缩放与复位', async () => {
    const { mount } = await import('@vue/test-utils')
    const NoteImagePreview = (await import('@/components/NoteImagePreview.vue')).default
    const wrapper = mount(NoteImagePreview, {
      props: {
        visible: true,
        list: ['/api/share/tok/files/a.png'],
        index: 0,
        title: '测试图'
      },
      global: {
        stubs: {
          Teleport: true,
          'el-icon': { template: '<i><slot /></i>' }
        }
      }
    })
    expect(wrapper.vm.scale).toBe(1)
    await wrapper.find('.iv-zoom-in').trigger('click')
    expect(wrapper.vm.scale).toBeGreaterThan(1)
    await wrapper.find('.iv-zoom-reset').trigger('click')
    expect(wrapper.vm.scale).toBe(1)
    await wrapper.find('.iv-img').trigger('dblclick')
    expect(wrapper.vm.scale).toBe(2)
    await wrapper.find('.iv-img').trigger('dblclick')
    expect(wrapper.vm.scale).toBe(1)
    wrapper.unmount()
  })
})
