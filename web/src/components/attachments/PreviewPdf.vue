<template>
  <div class="sn-prev-pdf">
    <div class="sn-pdf-bar">
      <div class="sn-pdf-group">
        <button
          type="button"
          class="sn-pdf-btn"
          :disabled="pageNum <= 1 || loading"
          @click="goPage(pageNum - 1)"
        >
          上一页
        </button>
        <span class="sn-pdf-page">{{ pageNum }} / {{ pageCount || '-' }}</span>
        <button
          type="button"
          class="sn-pdf-btn"
          :disabled="pageNum >= pageCount || loading"
          @click="goPage(pageNum + 1)"
        >
          下一页
        </button>
      </div>
      <div class="sn-pdf-group">
        <button
          type="button"
          class="sn-pdf-btn"
          :disabled="scale <= 0.5 || loading"
          @click="setScale(scale - 0.2)"
        >
          -
        </button>
        <span class="sn-pdf-zoom">{{ Math.round(scale * 100) }}%</span>
        <button
          type="button"
          class="sn-pdf-btn"
          :disabled="scale >= 3 || loading"
          @click="setScale(scale + 0.2)"
        >
          +
        </button>
        <button
          type="button"
          class="sn-pdf-btn"
          :disabled="loading"
          @click="setScale(1.1)"
        >
          重置
        </button>
      </div>
    </div>

    <div
      v-if="notice"
      class="sn-pdf-notice"
    >
      {{ notice }}
    </div>

    <div
      ref="stageRef"
      class="sn-pdf-stage"
    >
      <div
        v-if="loading"
        class="sn-pdf-loading"
      >
        正在渲染 PDF 文档…
      </div>
      <canvas
        v-show="!loading"
        ref="canvasRef"
        class="sn-pdf-canvas"
      />
    </div>
  </div>
</template>

<script setup>
import { ref, watch, onBeforeUnmount, nextTick } from 'vue'
import { fetchAttachmentArrayBuffer } from '@/api/attachments'

const MAX_PDF_PREVIEW_BYTES = 50 * 1024 * 1024

const props = defineProps({
  attachment: { type: Object, required: true }
})

const emit = defineEmits(['fallback'])

const stageRef = ref(null)
const canvasRef = ref(null)
const loading = ref(true)
const pageNum = ref(1)
const pageCount = ref(0)
const scale = ref(1.1)
const notice = ref('若个别中文字体显示缺失，可点击右上角下载原文件查看。')

let pdfDoc = null
let renderTask = null
let abortCtrl = null

async function cleanupPdf() {
  if (renderTask) {
    try { renderTask.cancel() } catch { /* ignore */ }
    renderTask = null
  }
  if (pdfDoc) {
    try { await pdfDoc.destroy() } catch { /* ignore */ }
    pdfDoc = null
  }
}

async function renderCurrentPage() {
  if (!pdfDoc || !canvasRef.value) return
  if (renderTask) {
    try { renderTask.cancel() } catch { /* ignore */ }
    renderTask = null
  }
  try {
    const page = await pdfDoc.getPage(pageNum.value)
    const viewport = page.getViewport({ scale: scale.value })
    const canvas = canvasRef.value
    const ctx = canvas.getContext('2d')
    if (!ctx) return
    const dpr = Math.min(window.devicePixelRatio || 1, 2)
    canvas.width = Math.floor(viewport.width * dpr)
    canvas.height = Math.floor(viewport.height * dpr)
    canvas.style.width = `${Math.floor(viewport.width)}px`
    canvas.style.height = `${Math.floor(viewport.height)}px`
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
    renderTask = page.render({ canvasContext: ctx, viewport })
    await renderTask.promise
    renderTask = null
  } catch (err) {
    if (err?.name === 'RenderingCancelledException') return
    emit('fallback', 'PDF 页面渲染异常，请下载原文件查看。')
  }
}

async function loadPdf() {
  if (abortCtrl) abortCtrl.abort()
  abortCtrl = new AbortController()
  await cleanupPdf()
  loading.value = true
  pageNum.value = 1
  pageCount.value = 0

  try {
    const buf = await fetchAttachmentArrayBuffer(props.attachment.src, {
      signal: abortCtrl.signal,
      maxBytes: MAX_PDF_PREVIEW_BYTES
    })
    const [pdfjs, workerMod] = await Promise.all([
      import('pdfjs-dist/legacy/build/pdf.mjs'),
      import('pdfjs-dist/legacy/build/pdf.worker.min.mjs?url')
    ])
    if (pdfjs.GlobalWorkerOptions && workerMod?.default) {
      pdfjs.GlobalWorkerOptions.workerSrc = workerMod.default
    }
    const loadingTask = pdfjs.getDocument({
      data: new Uint8Array(buf),
      useWorkerFetch: false,
      isEvalSupported: false
    })
    pdfDoc = await loadingTask.promise
    pageCount.value = pdfDoc.numPages || 1
    loading.value = false
    await nextTick()
    await renderCurrentPage()
  } catch (err) {
    if (err?.name === 'AbortError') return
    if (err?.name === 'PasswordException') {
      emit('fallback', '该 PDF 受密码保护，暂不支持在线预览，请下载后打开。')
      return
    }
    emit('fallback', err?.message || 'PDF 加载失败（可能文件已损坏或运行环境受限），请下载原文件查看。')
  } finally {
    loading.value = false
  }
}

function goPage(next) {
  if (next < 1 || next > pageCount.value) return
  pageNum.value = next
  renderCurrentPage()
}

function setScale(next) {
  scale.value = Math.max(0.5, Math.min(3, Number(next.toFixed(2))))
  renderCurrentPage()
}

watch(() => props.attachment?.src, loadPdf, { immediate: true })

onBeforeUnmount(() => {
  if (abortCtrl) abortCtrl.abort()
  cleanupPdf()
})
</script>

<style scoped>
.sn-prev-pdf {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--bg-secondary, #f6f8fd);
}

.sn-pdf-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  padding: 8px 16px;
  background: var(--bg-primary, #ffffff);
  border-bottom: 1px solid var(--border-color, #e6ecf4);
  flex-shrink: 0;
}

.sn-pdf-group {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.sn-pdf-btn {
  min-height: 28px;
  height: auto;
  padding: 4px 10px;
  line-height: 1.25;
  white-space: nowrap;
  border: 1px solid var(--border-color, #e6ecf4);
  border-radius: 5px;
  background: var(--bg-primary, #ffffff);
  color: var(--text-primary, #0f172a);
  font-size: 12.5px;
  cursor: pointer;
}

.sn-pdf-btn:hover:not(:disabled) {
  border-color: var(--primary-color, #2563eb);
  color: var(--primary-color, #2563eb);
}

.sn-pdf-btn:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}

.sn-pdf-page,
.sn-pdf-zoom {
  min-width: 54px;
  text-align: center;
  font-size: 12.5px;
  color: var(--text-secondary, #475569);
}

.sn-pdf-notice {
  padding: 5px 16px;
  font-size: 12px;
  color: var(--text-muted, #5b6b82);
  background: var(--bg-secondary, #f6f8fd);
  border-bottom: 1px solid var(--border-light, #eef2f8);
  flex-shrink: 0;
}

.sn-pdf-stage {
  flex: 1;
  overflow: auto;
  display: flex;
  justify-content: center;
  align-items: flex-start;
  padding: 16px;
}

.sn-pdf-loading {
  margin: auto;
  font-size: 13.5px;
  color: var(--text-muted, #5b6b82);
}

.sn-pdf-canvas {
  background: #ffffff;
  box-shadow: 0 4px 18px rgba(15, 23, 42, 0.14);
  border-radius: 2px;
}
</style>
