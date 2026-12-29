<template>
  <Teleport to="body">
    <div
      v-if="visible && normalized"
      ref="backdropRef"
      class="sn-preview-backdrop"
      role="dialog"
      aria-modal="true"
      :aria-label="`附件只读预览：${normalized.name}`"
      tabindex="-1"
      @keydown.esc.prevent="close"
      @click.self="close"
    >
      <div
        class="sn-preview-modal"
        :class="{ 'is-fullscreen': isFullscreen }"
      >
        <header class="sn-prev-header">
          <div class="sn-prev-title-group">
            <span
              class="sn-prev-type-ic"
              :data-att-cat="category"
              v-html="iconSvg"
            />
            <span
              class="sn-prev-filename"
              :title="normalized.name"
            >{{ normalized.name }}</span>
            <span class="sn-prev-meta">{{ typeLabel }} · {{ formattedSize }}</span>
          </div>
          <div class="sn-prev-actions">
            <button
              type="button"
              class="sn-prev-act-btn is-primary"
              title="下载原文件"
              aria-label="下载原文件"
              @click="downloadCurrent"
            >
              <span v-html="ATTACHMENT_ACTION_ICONS.download" />
              <span>下载</span>
            </button>
            <button
              type="button"
              class="sn-prev-act-btn sn-prev-fs-btn"
              :title="isFullscreen ? '退出全屏' : '全屏查看'"
              :aria-label="isFullscreen ? '退出全屏' : '全屏查看'"
              @click="isFullscreen = !isFullscreen"
            >
              {{ isFullscreen ? '还原' : '全屏' }}
            </button>
            <button
              type="button"
              class="sn-prev-act-btn"
              title="关闭 (Esc)"
              aria-label="关闭预览"
              @click="close"
            >
              关闭
            </button>
          </div>
        </header>

        <main class="sn-prev-body">
          <PreviewFallback
            v-if="viewerKind === 'fallback' || fallbackReason"
            :attachment="normalized"
            :reason="fallbackReason"
            @download="downloadCurrent"
          />
          <component
            :is="activeViewerComponent"
            v-else
            :attachment="normalized"
            :create-blob-url="createTrackedBlobUrl"
            @fallback="onViewerFallback"
          />
        </main>
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, watch, nextTick, defineAsyncComponent, onBeforeUnmount } from 'vue'
import {
  normalizeAttachmentMeta,
  getAttachmentCategory,
  getAttachmentIconSvg,
  getAttachmentTypeLabel,
  formatAttachmentSize,
  triggerAttachmentDownload,
  ATTACHMENT_ACTION_ICONS
} from '@/utils/attachments'
import PreviewFallback from './PreviewFallback.vue'

const PreviewPdf = defineAsyncComponent(() => import('./PreviewPdf.vue'))
const PreviewTextCode = defineAsyncComponent(() => import('./PreviewTextCode.vue'))
const PreviewMedia = defineAsyncComponent(() => import('./PreviewMedia.vue'))
const PreviewOfficeZip = defineAsyncComponent(() => import('./PreviewOfficeZip.vue'))

const props = defineProps({
  visible: { type: Boolean, default: false },
  attachment: { type: Object, default: null }
})

const emit = defineEmits(['update:visible', 'close'])

const backdropRef = ref(null)
const isFullscreen = ref(false)
const fallbackReason = ref('')
const trackedBlobUrls = new Set()

const normalized = computed(() => {
  if (!props.attachment) return null
  const m = normalizeAttachmentMeta(props.attachment)
  return m.src ? m : null
})

const category = computed(() => getAttachmentCategory(normalized.value?.ext))
const iconSvg = computed(() => getAttachmentIconSvg(normalized.value?.ext))
const typeLabel = computed(() => getAttachmentTypeLabel(normalized.value?.ext))
const formattedSize = computed(() => formatAttachmentSize(normalized.value?.size))

const viewerKind = computed(() => {
  const ext = (normalized.value?.ext || '').toLowerCase()
  if (ext === '.pdf') return 'pdf'
  if (['.txt', '.csv', '.log', '.md', '.json', '.xml', '.yaml', '.yml'].includes(ext)) return 'text'
  if (['.mp3', '.wav', '.m4a', '.mp4', '.mov', '.webm', '.jpg', '.jpeg', '.png', '.gif', '.webp', '.apng'].includes(ext)) {
    return 'media'
  }
  if (['.docx', '.xlsx', '.pptx', '.zip'].includes(ext)) return 'office'
  return 'fallback'
})

const activeViewerComponent = computed(() => {
  if (viewerKind.value === 'pdf') return PreviewPdf
  if (viewerKind.value === 'text') return PreviewTextCode
  if (viewerKind.value === 'media') return PreviewMedia
  if (viewerKind.value === 'office') return PreviewOfficeZip
  return PreviewFallback
})

function createTrackedBlobUrl(blob) {
  if (!blob || typeof URL === 'undefined' || typeof URL.createObjectURL !== 'function') return ''
  const url = URL.createObjectURL(blob)
  trackedBlobUrls.add(url)
  return url
}

function revokeAllBlobUrls() {
  if (typeof URL === 'undefined' || typeof URL.revokeObjectURL !== 'function') {
    trackedBlobUrls.clear()
    return
  }
  for (const url of trackedBlobUrls) {
    try { URL.revokeObjectURL(url) } catch { /* ignore */ }
  }
  trackedBlobUrls.clear()
}

let prevBodyOverflow = ''
let bodyLocked = false
let escListenerAttached = false

function onWindowKeydown(e) {
  if (e.key !== 'Escape' || !props.visible || !normalized.value) return
  e.preventDefault()
  e.stopPropagation()
  close()
}

function attachEscListener() {
  if (escListenerAttached || typeof window === 'undefined') return
  window.addEventListener('keydown', onWindowKeydown, true)
  escListenerAttached = true
}

function detachEscListener() {
  if (!escListenerAttached || typeof window === 'undefined') return
  window.removeEventListener('keydown', onWindowKeydown, true)
  escListenerAttached = false
}

function lockBody() {
  if (bodyLocked || typeof document === 'undefined') return
  prevBodyOverflow = document.body.style.overflow
  document.body.style.overflow = 'hidden'
  bodyLocked = true
}

function releaseBody() {
  if (!bodyLocked || typeof document === 'undefined') return
  document.body.style.overflow = prevBodyOverflow || ''
  bodyLocked = false
}

function close() {
  detachEscListener()
  revokeAllBlobUrls()
  emit('update:visible', false)
  emit('close')
}

function downloadCurrent() {
  if (!normalized.value) return
  triggerAttachmentDownload(normalized.value.src, normalized.value.name)
}

function onViewerFallback(reason) {
  fallbackReason.value = String(reason || '在线预览失败，请下载原文件查看。')
}

watch(
  () => [props.visible, normalized.value?.src],
  async ([vis]) => {
    fallbackReason.value = ''
    revokeAllBlobUrls()
    if (vis && normalized.value) {
      isFullscreen.value = false
      lockBody()
      attachEscListener()
      await nextTick()
      backdropRef.value?.focus()
    } else {
      detachEscListener()
      releaseBody()
    }
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  detachEscListener()
  revokeAllBlobUrls()
  releaseBody()
})

defineExpose({ createTrackedBlobUrl, revokeAllBlobUrls, trackedBlobUrls, close })
</script>

<style scoped>
.sn-preview-backdrop {
  position: fixed;
  inset: 0;
  z-index: 3100;
  background: rgba(15, 23, 42, 0.62);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  outline: none;
}

.sn-preview-modal {
  width: min(1100px, 96vw);
  height: min(88dvh, 900px);
  background: var(--bg-primary, #ffffff);
  border: 1px solid var(--border-color, #e6ecf4);
  border-radius: 12px;
  box-shadow: 0 20px 50px rgba(15, 23, 42, 0.28);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.sn-preview-modal.is-fullscreen {
  width: 100vw;
  height: 100dvh;
  border-radius: 0;
  border: none;
}

.sn-prev-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 16px;
  background: var(--bg-primary, #ffffff);
  border-bottom: 1px solid var(--border-color, #e6ecf4);
  flex-shrink: 0;
}

.sn-prev-title-group {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: 1 1 auto;
}

.sn-prev-type-ic {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 6px;
  background: var(--bg-secondary, #f6f8fd);
  color: var(--text-secondary, #475569);
  flex: 0 0 auto;
}

.sn-prev-filename {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-primary, #0f172a);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sn-prev-meta {
  font-size: 12px;
  color: var(--text-muted, #5b6b82);
  flex: 0 0 auto;
  white-space: nowrap;
}

.sn-prev-actions {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex: 0 0 auto;
}

.sn-prev-act-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-height: 30px;
  height: auto;
  padding: 4px 11px;
  line-height: 1.25;
  white-space: nowrap;
  border: 1px solid var(--border-color, #e6ecf4);
  border-radius: 6px;
  background: var(--bg-primary, #ffffff);
  color: var(--text-primary, #0f172a);
  font-size: 12.5px;
  cursor: pointer;
  transition: background-color 0.14s, border-color 0.14s, color 0.14s;
}

.sn-prev-act-btn:hover {
  background: var(--bg-hover, #ebf0f9);
}

.sn-prev-act-btn.is-primary {
  background: var(--primary-color, #2563eb);
  border-color: var(--primary-color, #2563eb);
  color: #ffffff;
}

.sn-prev-act-btn.is-primary:hover {
  background: var(--primary-hover, #1d4ed8);
}

.sn-prev-body {
  flex: 1;
  min-height: 0;
  overflow: hidden;
}

@media (max-width: 768px) {
  .sn-preview-backdrop {
    padding: 0;
  }

  .sn-preview-modal {
    width: 100vw;
    height: 100dvh;
    border-radius: 0;
    border: none;
    padding-top: env(safe-area-inset-top, 0px);
    padding-bottom: env(safe-area-inset-bottom, 0px);
  }

  .sn-prev-fs-btn,
  .sn-prev-meta {
    display: none;
  }
}
</style>
