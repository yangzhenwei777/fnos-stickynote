<template>
  <span
    class="sn-note-size-badge"
    :class="{ 'is-locked': locked, 'is-warn': !locked && isNearLimit }"
    :title="tooltipText"
    role="status"
    aria-label="笔记总大小"
    @click.stop
    @keydown.stop
  >
    {{ displayText }}
  </span>
</template>

<script setup>
import { ref, computed, watch, onBeforeUnmount } from 'vue'
import {
  extractAttachmentsFromHtml,
  extractImageFilenamesFromHtml,
  formatAttachmentSize,
  getSessionUploadSize
} from '@/utils/attachments'

const props = defineProps({
  noteId: { type: [Number, String], default: null },
  html: { type: String, default: '' },
  locked: { type: Boolean, default: false },
  /** 服务端返回的当前笔记全部上传记录（含图片 is_attachment=false 与附件 is_attachment=true） */
  serverUploads: { type: Array, default: () => [] },
  /** 单篇笔记正文大小上限（KB），接近 80% 时显示琥珀色提醒 */
  maxNoteContentKb: { type: Number, default: 1024 },
  /** 编辑态防抖毫秒数 */
  debounceMs: { type: Number, default: 300 }
})

const effectiveHtml = ref(props.html || '')
let debounceTimer = null

function clearTimer() {
  if (debounceTimer) {
    clearTimeout(debounceTimer)
    debounceTimer = null
  }
}

// 切换笔记立即更新，同笔记编辑中做 ~300ms 防抖避免逐键重算 Blob + DOMParser
watch(
  () => props.noteId,
  () => {
    clearTimer()
    effectiveHtml.value = props.html || ''
  }
)

watch(
  () => props.html,
  (val) => {
    const next = val || ''
    if (!props.debounceMs || props.debounceMs <= 0) {
      effectiveHtml.value = next
      return
    }
    clearTimer()
    debounceTimer = setTimeout(() => {
      debounceTimer = null
      effectiveHtml.value = next
    }, props.debounceMs)
  }
)

onBeforeUnmount(clearTimer)

const serverSizeByFilename = computed(() => {
  const map = new Map()
  for (const item of props.serverUploads || []) {
    const fn = item?.filename
    const sz = Number(item?.size)
    if (fn && Number.isFinite(sz) && sz >= 0) {
      map.set(fn, Math.floor(sz))
    }
  }
  return map
})

const breakdown = computed(() => {
  if (props.locked) {
    return { htmlBytes: 0, imageBytes: 0, attachmentBytes: 0, totalBytes: 0 }
  }
  const html = effectiveHtml.value || ''
  const htmlBytes = html
    ? (typeof Blob !== 'undefined' ? new Blob([html]).size : new TextEncoder().encode(html).length)
    : 0

  const sizeMap = serverSizeByFilename.value

  // 去重统计图片体积（优先服务端权威大小，其次会话内刚上传大小）
  let imageBytes = 0
  const imageFilenames = extractImageFilenamesFromHtml(html)
  for (const fn of imageFilenames) {
    const sz = sizeMap.get(fn) ?? getSessionUploadSize(fn) ?? 0
    imageBytes += sz
  }

  // 去重统计非图片附件体积（优先服务端权威大小，其次会话内上传大小，兜底胶囊 data-attachment-size）
  let attachmentBytes = 0
  const attachments = extractAttachmentsFromHtml(html)
  for (const att of attachments) {
    const fn = att.filename
    const sz = (fn ? (sizeMap.get(fn) ?? getSessionUploadSize(fn)) : undefined) ?? att.size ?? 0
    attachmentBytes += sz
  }

  return {
    htmlBytes,
    imageBytes,
    attachmentBytes,
    totalBytes: htmlBytes + imageBytes + attachmentBytes
  }
})

const isNearLimit = computed(() => {
  const limitKb = Number(props.maxNoteContentKb)
  if (!Number.isFinite(limitKb) || limitKb <= 0) return false
  return breakdown.value.htmlBytes >= limitKb * 1024 * 0.8
})

const displayText = computed(() => {
  if (props.locked) return '—'
  return formatAttachmentSize(breakdown.value.totalBytes)
})

const tooltipText = computed(() => {
  if (props.locked) return '加密笔记未解锁，暂无法统计大小'
  const b = breakdown.value
  return `正文 ${formatAttachmentSize(b.htmlBytes)} · 图片 ${formatAttachmentSize(b.imageBytes)} · 附件 ${formatAttachmentSize(b.attachmentBytes)}`
})

defineExpose({ breakdown, displayText, tooltipText, isNearLimit })
</script>

<style scoped>
.sn-note-size-badge {
  margin-left: auto;
  flex-shrink: 0;
  white-space: nowrap;
  font-size: 12px;
  line-height: 1.4;
  color: var(--text-muted, #5b6b82);
  padding: 1px 6px;
  border-radius: 4px;
  cursor: default;
  user-select: none;
  font-variant-numeric: tabular-nums;
}

.sn-note-size-badge.is-locked {
  opacity: 0.7;
}

.sn-note-size-badge.is-warn {
  color: var(--warning-color, #d97706);
  background: rgba(245, 158, 11, 0.12);
  font-weight: 500;
}
</style>
