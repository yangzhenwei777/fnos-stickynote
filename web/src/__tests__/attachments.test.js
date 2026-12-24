import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import {
  ALLOWED_ATTACHMENT_EXTS,
  isAllowedAttachmentExt,
  isAllowedAttachmentFile,
  classifyUploadFiles,
  formatAttachmentSize,
  buildAttachmentCapsuleHtml,
  extractAttachmentsFromHtml,
  removeAttachmentRefsFromHtml,
  toAttachmentDownloadUrl,
  toAttachmentPreviewUrl,
  isValidAttachmentSrc
} from '@/utils/attachments'
import { sanitizeNoteHtml } from '@/utils/sanitize'
import { useAttachmentUploadQueue } from '@/composables/useAttachmentUploadQueue'

describe('attachments.js — 白名单校验与胶囊工具', () => {
  it('放行白名单内全部非图片附件后缀', () => {
    const mustAllow = [
      '.pdf', '.doc', '.docx', '.xls', '.xlsx', '.ppt', '.pptx',
      '.txt', '.md', '.csv', '.json', '.xml', '.yaml', '.yml', '.log',
      '.zip', '.7z', '.rar',
      '.mp3', '.wav', '.m4a', '.mp4', '.mov', '.webm'
    ]
    for (const ext of mustAllow) {
      expect(isAllowedAttachmentExt(ext)).toBe(true)
      expect(ALLOWED_ATTACHMENT_EXTS).toContain(ext)
      expect(isAllowedAttachmentFile(new File(['x'], `demo${ext}`))).toBe(true)
    }
  })

  it('严格拒绝 .svg / .html / 脚本 / 可执行 / 带宏 Office 文件', () => {
    const mustReject = [
      'evil.svg', 'page.html', 'page.htm', 'app.js', 'mod.mjs', 'style.css',
      'run.exe', 'script.bat', 'cmd.cmd', 'install.sh', 'pkg.msi', 'app.apk',
      'macro.docm', 'macro.xlsm', 'macro.pptm', 'noext'
    ]
    for (const name of mustReject) {
      expect(isAllowedAttachmentFile(new File(['x'], name))).toBe(false)
    }
    // 即使改后缀名，危险 MIME 也必须拦截
    expect(isAllowedAttachmentFile(new File(['<svg/>'], 'fake.pdf', { type: 'image/svg+xml' }))).toBe(false)
    expect(isAllowedAttachmentFile(new File(['<html/>'], 'fake.txt', { type: 'text/html' }))).toBe(false)
  })

  it('classifyUploadFiles 精准分流图片、白名单附件与危险文件', () => {
    const files = [
      new File(['img'], 'photo.png', { type: 'image/png' }),
      new File(['pdf'], 'spec.pdf', { type: 'application/pdf' }),
      new File(['svg'], 'icon.svg', { type: 'image/svg+xml' }),
      new File(['exe'], 'tool.exe', { type: 'application/octet-stream' })
    ]
    const res = classifyUploadFiles(files)
    expect(res.images.map((f) => f.name)).toEqual(['photo.png'])
    expect(res.attachments.map((f) => f.name)).toEqual(['spec.pdf'])
    expect(res.rejected.map((r) => r.file.name)).toEqual(['icon.svg', 'tool.exe'])
  })

  it('胶囊 HTML 构建、提取与移除引用闭环一致', () => {
    const html = buildAttachmentCapsuleHtml({
      url: '/uploads/abc-123.pdf',
      original_name: '需求评审.pdf',
      size: 20480,
      ext: '.pdf',
      mime_type: 'application/pdf'
    })
    expect(html).toContain('data-type="attachment"')
    expect(html).toContain('data-attachment-src="/uploads/abc-123.pdf"')
    expect(html).toContain('data-attachment-name="需求评审.pdf"')
    expect(html).toContain('data-attachment-size="20480"')
    expect(html).toContain('data-attachment-ext=".pdf"')
    expect(html).toContain('data-attachment-mime="application/pdf"')

    const wrapped = `<p>正文 ${html} 尾部</p>`
    const extracted = extractAttachmentsFromHtml(wrapped)
    expect(extracted).toHaveLength(1)
    expect(extracted[0].filename).toBe('abc-123.pdf')
    expect(extracted[0].size).toBe(20480)

    const removed = removeAttachmentRefsFromHtml(wrapped, 'abc-123.pdf')
    expect(removed).not.toContain('data-type="attachment"')
    expect(removed).toContain('正文')
    expect(removed).toContain('尾部')
  })

  it('下载/预览 URL 与大小格式化正确', () => {
    expect(toAttachmentDownloadUrl('/uploads/x.pdf')).toBe('/uploads/x.pdf?download=1')
    expect(toAttachmentPreviewUrl('/uploads/x.pdf')).toBe('/uploads/x.pdf?preview=1')
    expect(isValidAttachmentSrc('/uploads/x.pdf')).toBe(true)
    expect(isValidAttachmentSrc('/uploads/x.svg')).toBe(false)
    expect(isValidAttachmentSrc('https://evil.test/x.pdf')).toBe(false)
    expect(formatAttachmentSize(512)).toBe('512 B')
    expect(formatAttachmentSize(1536)).toBe('1.5 KB')
    expect(formatAttachmentSize(2 * 1024 * 1024)).toBe('2.0 MB')
  })
})

describe('sanitizeNoteHtml — 附件胶囊保留与 XSS 剥离', () => {
  it('保留合法附件胶囊属性，且剥离内部注入脚本与多余事件/样式', () => {
    const dirty = '<p>前 <span data-type="attachment" data-attachment-src="/uploads/doc1.pdf" data-attachment-name="报告.pdf" data-attachment-size="1024" data-attachment-ext=".pdf" data-attachment-mime="application/pdf" onclick="alert(1)" style="position:fixed"><img src="x" onerror="alert(2)">报告.pdf</span> 后</p>'
    const out = sanitizeNoteHtml(dirty)
    expect(out).toContain('data-type="attachment"')
    expect(out).toContain('data-attachment-src="/uploads/doc1.pdf"')
    expect(out).toContain('data-attachment-name="报告.pdf"')
    expect(out).not.toContain('onclick')
    expect(out).not.toContain('onerror')
    expect(out).not.toContain('position:fixed')
    expect(out).not.toContain('<img')
  })

  it('拦截伪造外链、javascript:、路径穿越与 .svg 附件胶囊', () => {
    const cases = [
      '<span data-type="attachment" data-attachment-src="https://evil.com/a.pdf" data-attachment-name="a.pdf">a.pdf</span>',
      '<span data-type="attachment" data-attachment-src="javascript:alert(1)" data-attachment-name="a.pdf">a.pdf</span>',
      '<span data-type="attachment" data-attachment-src="/uploads/../etc/passwd" data-attachment-name="p">p</span>',
      '<span data-type="attachment" data-attachment-src="/uploads/xss.svg" data-attachment-name="xss.svg">xss.svg</span>',
      '<span data-type="attachment" data-attachment-src="/uploads/bad.html" data-attachment-name="bad.html">bad.html</span>'
    ]
    for (const html of cases) {
      const out = sanitizeNoteHtml(`<p>${html}</p>`)
      expect(out).not.toContain('data-type="attachment"')
    }
  })
})

describe('useAttachmentUploadQueue — 笔记切换守卫、取消与重试', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  it('同笔记完成时自动插入；切换笔记后完成绝不插入新笔记并标记 switched', async () => {
    let activeCtx = { noteId: 10, sessionGen: 1 }
    const inserted = []
    const pendingResolvers = []

    const queue = useAttachmentUploadQueue({
      concurrency: 2,
      getActiveContext: () => activeCtx,
      onInsertAttachment: (meta) => inserted.push(meta),
      uploader: (file, { onProgress }) => new Promise((resolve) => {
        onProgress?.(50)
        pendingResolvers.push(() => resolve({
          src: `/uploads/${file.name}`,
          url: `/uploads/${file.name}`,
          filename: file.name,
          name: file.name,
          size: file.size,
          ext: '.pdf',
          mime: 'application/pdf'
        }))
      })
    })

    queue.enqueueFiles([
      new File(['a'], 'first.pdf', { type: 'application/pdf' }),
      new File(['b'], 'second.pdf', { type: 'application/pdf' })
    ])
    expect(queue.tasks.value).toHaveLength(2)

    // 第一个在同笔记完成 → 自动插入
    pendingResolvers[0]()
    await vi.runAllTimersAsync()
    expect(inserted).toHaveLength(1)
    expect(inserted[0].name).toBe('first.pdf')
    expect(queue.tasks.value[0].status).toBe('done')

    // 切换笔记（noteId 改变）后第二个才完成 → 绝不插入，状态为 switched
    activeCtx = { noteId: 20, sessionGen: 2 }
    pendingResolvers[1]()
    await vi.runAllTimersAsync()
    expect(inserted).toHaveLength(1)
    expect(queue.tasks.value[1].status).toBe('switched')
    expect(queue.tasks.value[1].result?.src).toBe('/uploads/second.pdf')
  })

  it('支持失败原因展示、单条重试与进行中取消', async () => {
    let attempt = 0
    const inserted = []
    let cancelSignal = null

    const queue = useAttachmentUploadQueue({
      concurrency: 2,
      getActiveContext: () => ({ noteId: 1, sessionGen: 1 }),
      onInsertAttachment: (meta) => inserted.push(meta),
      uploader: (file, { signal }) => {
        if (file.name === 'abort.txt') {
          cancelSignal = signal
          return new Promise((_res, reject) => {
            signal.addEventListener('abort', () => {
              const e = new Error('canceled')
              e.name = 'CanceledError'
              reject(e)
            })
          })
        }
        attempt++
        if (attempt === 1) {
          return Promise.reject({ response: { data: { error: '附件超过大小上限' } } })
        }
        return Promise.resolve({
          src: '/uploads/ok.txt',
          url: '/uploads/ok.txt',
          filename: 'ok.txt',
          name: 'ok.txt',
          size: 10,
          ext: '.txt',
          mime: 'text/plain'
        })
      }
    })

    const [tFail, tCancel] = queue.enqueueFiles([
      new File(['hello'], 'ok.txt', { type: 'text/plain' }),
      new File(['wait'], 'abort.txt', { type: 'text/plain' })
    ])

    await Promise.resolve()
    await Promise.resolve()
    expect(tFail.status).toBe('error')
    expect(tFail.error).toBe('附件超过大小上限')

    // 取消进行中的任务
    queue.cancelTask(tCancel.id)
    expect(cancelSignal?.aborted).toBe(true)
    expect(tCancel.status).toBe('cancelled')

    // 重试失败任务
    queue.retryTask(tFail.id)
    await Promise.resolve()
    await Promise.resolve()
    expect(tFail.status).toBe('done')
    expect(inserted).toHaveLength(1)
  })
})
