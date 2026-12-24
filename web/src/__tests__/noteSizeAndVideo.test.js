import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import NoteSizeBadge from '@/components/NoteSizeBadge.vue'
import AttachmentVideoCard from '@/components/editor/AttachmentVideoCard.vue'
import PreviewMedia from '@/components/attachments/PreviewMedia.vue'
import TiptapEditor from '@/components/TiptapEditor.vue'
import ShareView from '@/views/ShareView.vue'
import { sanitizeNoteHtml } from '@/utils/sanitize'
import { buildPosterElement } from '@/utils/notePoster'
import { ATTACHMENT_ACTIONS_KEY } from '@/composables/useAttachmentUploadQueue'
import {
  isVideoAttachmentExt,
  recordSessionUploadSize,
  clearSessionUploadSizesForTest,
  hydrateAttachmentCapsules,
  pauseOtherVideos
} from '@/utils/attachments'

vi.mock('vue-router', () => ({
  useRoute: () => ({ query: { t: 'vidshare1' } })
}))

vi.mock('@/api/share', () => ({
  getSharedNote: vi.fn().mockResolvedValue({
    data: {
      title: '分享含平铺视频笔记',
      updated_at: '2026-12-24T14:00:00Z',
      content: '<p><span data-type="attachment" data-attachment-src="/uploads/clip1.mp4" data-attachment-name="演示录屏.mp4" data-attachment-size="2097152" data-attachment-ext=".mp4" data-attachment-mime="video/mp4" data-attachment-display="block" data-attachment-width="560">演示录屏.mp4</span></p>'
    }
  })
}))

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
async function waitEditorReady(wrapper) {
  await flushPromises()
  let tries = 0
  while (!wrapper.vm.editor && tries++ < 100) {
    await sleep(10)
    await flushPromises()
  }
  await flushPromises()
  return wrapper.vm.editor
}

describe('NoteSizeBadge.vue — 笔记总大小、去重统计、悬停明细与加密态', () => {
  beforeEach(() => {
    clearSessionUploadSizesForTest()
  })

  it('准确汇总正文 + 去重图片 + 去重附件大小，悬停 title 显示三项明细', async () => {
    recordSessionUploadSize('newimg.png', 4096)
    const html = [
      '<p>Hello 世界</p>',
      '<img src="/uploads/img1.png"><img src="/uploads/img1.png"><img src="/uploads/newimg.png">',
      '<span data-type="attachment" data-attachment-src="/uploads/a.pdf" data-attachment-name="a.pdf" data-attachment-size="10240" data-attachment-ext=".pdf" data-attachment-mime="application/pdf">a.pdf</span>',
      '<span data-type="attachment" data-attachment-src="/uploads/a.pdf" data-attachment-name="a.pdf" data-attachment-size="10240" data-attachment-ext=".pdf" data-attachment-mime="application/pdf">a.pdf</span>'
    ].join('')

    const wrapper = mount(NoteSizeBadge, {
      props: {
        noteId: 1,
        html,
        locked: false,
        debounceMs: 0,
        serverUploads: [
          { filename: 'img1.png', size: 20480, is_attachment: false },
          { filename: 'a.pdf', size: 12288, is_attachment: true }
        ]
      }
    })
    await flushPromises()

    const b = wrapper.vm.breakdown
    expect(b.htmlBytes).toBe(new Blob([html]).size)
    // img1.png (20480, 去重) + newimg.png (4096, 会话缓存) = 24576
    expect(b.imageBytes).toBe(24576)
    // a.pdf (12288, 服务端权威值且去重)
    expect(b.attachmentBytes).toBe(12288)
    expect(b.totalBytes).toBe(b.htmlBytes + 24576 + 12288)

    const title = wrapper.attributes('title') || ''
    expect(title).toContain('正文')
    expect(title).toContain('图片')
    expect(title).toContain('附件')
    wrapper.unmount()
  })

  it('加密未解锁时显示 — 且不触发父标签栏点击；正文接近上限时高亮 .is-warn', async () => {
    const parentClick = vi.fn()
    const Host = {
      components: { NoteSizeBadge },
      template: '<div class="parent" @click="onParent"><NoteSizeBadge :note-id="2" :html="html" :locked="locked" :max-note-content-kb="1" :debounce-ms="0" /></div>',
      props: ['html', 'locked'],
      setup() { return { onParent: parentClick } }
    }
    const wrapper = mount(Host, {
      props: { html: '<p>' + 'a'.repeat(900) + '</p>', locked: false }
    })
    await flushPromises()
    const badge = wrapper.find('.sn-note-size-badge')
    expect(badge.classes()).toContain('is-warn')
    await badge.trigger('click')
    expect(parentClick).not.toHaveBeenCalled()

    await wrapper.setProps({ locked: true })
    await flushPromises()
    expect(badge.text()).toBe('—')
    expect(badge.classes()).toContain('is-locked')
    wrapper.unmount()
  })
})

describe('sanitizeNoteHtml — 2.7.8-3 视频平铺属性白名单', () => {
  it('保留合法 data-attachment-display 与 data-attachment-width（180~2400），剥离非法值', () => {
    const valid = '<p><span data-type="attachment" data-attachment-src="/uploads/v1.mp4" data-attachment-name="v1.mp4" data-attachment-size="100" data-attachment-ext=".mp4" data-attachment-mime="video/mp4" data-attachment-display="block" data-attachment-width="560">v1.mp4</span></p>'
    const out = sanitizeNoteHtml(valid)
    expect(out).toContain('data-attachment-display="block"')
    expect(out).toContain('data-attachment-width="560"')

    const invalid = '<p><span data-type="attachment" data-attachment-src="/uploads/v1.mp4" data-attachment-name="v1.mp4" data-attachment-size="100" data-attachment-ext=".mp4" data-attachment-mime="video/mp4" data-attachment-display="evil" data-attachment-width="10px;alert(1)">v1.mp4</span></p>'
    const outInv = sanitizeNoteHtml(invalid)
    expect(outInv).not.toContain('data-attachment-display=')
    expect(outInv).not.toContain('data-attachment-width=')

    const outRange = sanitizeNoteHtml('<p><span data-type="attachment" data-attachment-src="/uploads/v1.mp4" data-attachment-name="v1.mp4" data-attachment-size="100" data-attachment-ext=".mp4" data-attachment-mime="video/mp4" data-attachment-width="9999">v1.mp4</span></p>')
    expect(outRange).not.toContain('data-attachment-width=')

    // 非视频附件不允许 block/width
    const nonVideo = sanitizeNoteHtml('<p><span data-type="attachment" data-attachment-src="/uploads/a.pdf" data-attachment-name="a.pdf" data-attachment-size="100" data-attachment-ext=".pdf" data-attachment-mime="application/pdf" data-attachment-display="block" data-attachment-width="560">a.pdf</span></p>')
    expect(nonVideo).not.toContain('data-attachment-display="block"')
    expect(nonVideo).not.toContain('data-attachment-width=')
  })
})

describe('AttachmentVideoCard & TiptapEditor — 视频默认平铺、倍速、全屏、原名下载、收起/展开与缩放', () => {
  const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})

  afterEach(() => {
    clickSpy.mockClear()
  })

  it('新插入 .mp4 默认平铺 (block)，存量无 display 属性默认胶囊 (inline)，支持双向切换与宽度持久化', async () => {
    expect(isVideoAttachmentExt('.mp4')).toBe(true)
    expect(isVideoAttachmentExt('.mov')).toBe(true)
    expect(isVideoAttachmentExt('.webm')).toBe(true)
    expect(isVideoAttachmentExt('.pdf')).toBe(false)

    // 存量无 data-attachment-display 默认胶囊
    const openPreviewSpy = vi.fn()
    const legacyHtml = '<p><span data-type="attachment" data-attachment-src="/uploads/old.mp4" data-attachment-name="旧视频.mp4" data-attachment-size="5000" data-attachment-ext=".mp4" data-attachment-mime="video/mp4">旧视频.mp4</span></p>'
    const wrapper = mount(TiptapEditor, {
      props: { modelValue: legacyHtml },
      global: { provide: { [ATTACHMENT_ACTIONS_KEY]: { openPreview: openPreviewSpy } } }
    })
    const ed = await waitEditorReady(wrapper)
    expect(wrapper.find('.sn-att-pill').exists()).toBe(true)
    expect(wrapper.find('.sn-vid-card').exists()).toBe(false)

    // 新插入视频默认平铺
    ed.commands.insertAttachment({
      url: '/uploads/newclip.mp4',
      original_name: '会议录像.mp4',
      size: 1048576,
      ext: '.mp4',
      mime_type: 'video/mp4'
    })
    await flushPromises()
    expect(ed.getHTML()).toContain('data-attachment-display="block"')
    expect(wrapper.find('.sn-vid-card').exists()).toBe(true)

    // 点击 ⋮ → 收起为胶囊（绝不冒泡触发只读预览弹层）
    await wrapper.find('.sn-vid-more-btn').trigger('click')
    await flushPromises()
    const collapseBtn = wrapper.findAll('.sn-vid-more-menu .sn-ctx-item').find((b) => b.text().includes('收起为胶囊'))
    expect(collapseBtn).toBeTruthy()
    await collapseBtn.trigger('click')
    await flushPromises()
    expect(wrapper.find('.sn-vid-card').exists()).toBe(false)
    expect(ed.getHTML()).not.toContain('data-attachment-display="block"')
    expect(openPreviewSpy).not.toHaveBeenCalled()

    // 尺寸预设持久化 width
    ed.commands.insertAttachment({
      url: '/uploads/sized.mp4',
      original_name: 'sized.mp4',
      size: 2048,
      ext: '.mp4',
      mime_type: 'video/mp4'
    })
    await flushPromises()
    await wrapper.find('.sn-vid-more-btn').trigger('click')
    await flushPromises()
    const smallPreset = wrapper.findAll('.sn-vid-more-menu .sn-ctx-item').find((b) => b.text().includes('360px'))
    await smallPreset.trigger('click')
    await flushPromises()
    expect(ed.getHTML()).toContain('data-attachment-width="360"')

    wrapper.unmount()
  })

  it('平铺卡片支持 1X/1.5X/2X/3X 倍速、全屏、原文件名下载与编码降级', async () => {
    const wrapper = mount(AttachmentVideoCard, {
      props: {
        meta: {
          src: '/uploads/uuid-demo.mp4',
          name: '产品演示原名.mp4',
          size: 3145728,
          ext: '.mp4',
          mime: 'video/mp4',
          display: 'block',
          width: 560
        }
      }
    })
    await flushPromises()

    const videoEl = wrapper.find('video').element
    expect(videoEl.getAttribute('controlsList')).toContain('nodownload')
    expect(videoEl.getAttribute('controlsList')).toContain('noplaybackrate')
    expect(videoEl.getAttribute('controlsList')).toContain('nofullscreen')

    // 切换倍速至 3X
    await wrapper.find('.sn-vid-speed-btn').trigger('click')
    await wrapper.find('button[data-speed="3"]').trigger('click')
    expect(videoEl.playbackRate).toBe(3)
    expect(wrapper.find('.sn-vid-speed-btn').text()).toContain('3X')

    // loadedmetadata 后保持 3X
    videoEl.dispatchEvent(new Event('loadedmetadata'))
    expect(videoEl.playbackRate).toBe(3)

    // 全屏请求作用在卡片容器
    const cardEl = wrapper.find('.sn-vid-card').element
    const reqFs = vi.fn().mockResolvedValue(undefined)
    cardEl.requestFullscreen = reqFs
    await wrapper.find('.sn-vid-fs-btn').trigger('click')
    expect(reqFs).toHaveBeenCalledTimes(1)

    // 下载按钮使用 ?download=1 且原文件名
    const appendSpy = vi.spyOn(document.body, 'appendChild')
    await wrapper.find('.sn-vid-dl-btn').trigger('click')
    const anchor = appendSpy.mock.calls.map((c) => c[0]).find((n) => n?.tagName === 'A')
    expect(anchor?.getAttribute('href')).toBe('/uploads/uuid-demo.mp4?download=1')
    expect(anchor?.getAttribute('download')).toBe('产品演示原名.mp4')
    appendSpy.mockRestore()

    // 编码错误降级显示「下载查看」
    await wrapper.find('video').trigger('error')
    expect(wrapper.find('.sn-vid-error').exists()).toBe(true)
    expect(wrapper.find('.sn-vid-error-dl').text()).toContain('下载查看')

    wrapper.unmount()
  })

  it('多视频互斥播放与阅读态水合支持倍速', () => {
    const host = document.createElement('div')
    host.innerHTML = '<span data-type="attachment" data-attachment-src="/uploads/r1.mp4" data-attachment-name="r1.mp4" data-attachment-size="100" data-attachment-ext=".mp4" data-attachment-mime="video/mp4" data-attachment-display="block">r1.mp4</span>'
    document.body.appendChild(host)
    hydrateAttachmentCapsules(host, { mode: 'view' })

    const v1 = host.querySelector('video')
    expect(v1).not.toBeNull()
    host.querySelector('.sn-vid-speed-btn').click()
    host.querySelector('button[data-speed="2"]').click()
    expect(v1.playbackRate).toBe(2)

    const v2 = document.createElement('video')
    const pauseSpy = vi.fn()
    Object.defineProperty(v2, 'paused', { value: false, configurable: true })
    v2.pause = pauseSpy
    document.body.appendChild(v2)
    pauseOtherVideos(v1)
    expect(pauseSpy).toHaveBeenCalledTimes(1)

    v2.remove()
    host.remove()
  })

  it('PreviewMedia.vue 视频预览同样支持 1X/1.5X/2X/3X 倍速切换', async () => {
    const wrapper = mount(PreviewMedia, {
      props: {
        attachment: {
          src: '/uploads/prev.mp4',
          name: 'prev.mp4',
          size: 1024,
          ext: '.mp4',
          mime: 'video/mp4'
        }
      }
    })
    await flushPromises()
    await wrapper.find('button[data-speed="1.5"]').trigger('click')
    expect(wrapper.find('video').element.playbackRate).toBe(1.5)
    await wrapper.find('button[data-speed="3"]').trigger('click')
    expect(wrapper.find('video').element.playbackRate).toBe(3)
    wrapper.unmount()
  })
})

describe('ShareView.vue & notePoster.js — 平铺视频联动（2.7.8-4）', () => {
  it('ShareView 遇到平铺视频渲染平铺播放器与受控分享媒体地址，隐藏 ⋮ 更多按钮', async () => {
    const wrapper = mount(ShareView)
    await flushPromises()
    await flushPromises()
    const video = wrapper.find('video')
    expect(video.exists()).toBe(true)
    expect(video.attributes('src')).toContain('/api/share/')
    expect(wrapper.find('.sn-vid-card').exists()).toBe(true)
    expect(wrapper.find('.sn-vid-dl-btn').exists()).toBe(true)
    expect(wrapper.find('.sn-vid-more-btn').exists()).toBe(false)
    wrapper.unmount()
  })

  it('notePoster 将平铺视频静态化为占位卡（无黑框 <video>、无操作按钮）', () => {
    const html = '<p><span data-type="attachment" data-attachment-src="/uploads/v.mp4" data-attachment-name="演示.mp4" data-attachment-size="2097152" data-attachment-ext=".mp4" data-attachment-mime="video/mp4" data-attachment-display="block" data-attachment-width="560">演示.mp4</span></p>'
    const el = buildPosterElement({ title: '视频长图', html })
    expect(el.querySelector('video')).toBeNull()
    expect(el.querySelector('.sn-vid-bar')).toBeNull()
    const card = el.querySelector('.poster-video-card')
    expect(card).not.toBeNull()
    expect(card.querySelector('.poster-vid-name')?.textContent).toBe('演示.mp4')
    expect(card.querySelector('.poster-vid-sub')?.textContent).toContain('2.0 MB')
  })
})
