<template>
  <div class="share-page">
    <main
      class="share-main"
      :class="{ 'is-wide': isWideMode }"
    >
      <div
        v-if="loading"
        class="share-state"
      >
        加载中…
      </div>
      <div
        v-else-if="error"
        class="share-state"
      >
        {{ error }}
      </div>
      <template v-else>
        <h1 class="share-title">
          {{ note.title || '无标题' }}
        </h1>
        <div
          class="share-body"
          :class="{ 'is-wide': isWideMode }"
        >
          <article
            ref="shareContentRef"
            class="share-content"
            @click="handleContentClick"
            v-html="sanitizedContent"
          />
          <NoteOutlineAside
            v-if="shareOutline.length >= 2"
            class="share-outline"
            :class="{ 'is-wide': isWideMode }"
            :items="shareOutline"
            :scrolling="outlineScrolling"
            @wheel="onOutlineWheel"
            @scroll="onOutlineScroll"
            @select="scrollToOutlineHeading"
            @open-mindmap="openMindmapDialog"
          />
        </div>
      </template>
    </main>
    <footer class="share-footer">
      由 Sticky note 分享 · 只读
    </footer>

    <button
      v-if="!loading && !error"
      type="button"
      class="share-width-toggle"
      :class="{ active: isWideMode }"
      :aria-pressed="isWideMode ? 'true' : 'false'"
      :title="isWideMode ? '切换为标准宽度 (1040px)' : '切换为加宽宽度 (1280px)'"
      @click="toggleWideMode"
    >
      <svg
        v-if="!isWideMode"
        viewBox="0 0 24 24"
        width="14"
        height="14"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <polyline points="15 3 21 3 21 9" />
        <polyline points="9 21 3 21 3 15" />
        <line
          x1="21"
          y1="3"
          x2="14"
          y2="10"
        />
        <line
          x1="3"
          y1="21"
          x2="10"
          y2="14"
        />
      </svg>
      <svg
        v-else
        viewBox="0 0 24 24"
        width="14"
        height="14"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <polyline points="4 14 10 14 10 20" />
        <polyline points="20 10 14 10 14 4" />
        <line
          x1="14"
          y1="10"
          x2="21"
          y2="3"
        />
        <line
          x1="3"
          y1="21"
          x2="10"
          y2="14"
        />
      </svg>
      <span>{{ isWideMode ? '标准宽' : '加宽' }}</span>
    </button>

    <NoteImagePreview
      v-model:visible="imgPreviewVisible"
      v-model:index="imgPreviewIndex"
      :list="imgPreviewList"
      :title="note?.title || ''"
    />

    <NoteMindmapDialog
      v-model="mindmapDialogVisible"
      :note-id="shareToken ? `share:${shareToken}` : ''"
      :sync-remote="false"
      :note-title="note?.title || ''"
      :note-html="sanitizedContent"
      @locate="scrollToMindmapHeading"
    />
  </div>
</template>

<script setup>
import { ref, computed, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import '@/styles/attachment-capsule.css'
import NoteImagePreview from '@/components/NoteImagePreview.vue'
import NoteOutlineAside from '@/components/NoteOutlineAside.vue'
import NoteMindmapDialog from '@/components/NoteMindmapDialog.vue'
import { getSharedNote } from '@/api/share'
import { detectBase } from '@/utils/appBase'
import { sanitizeNoteHtml } from '@/utils/sanitize'
import { extractNoteOutline, shouldBlockOutlineWheel } from '@/composables/useNoteOutline'
import { hasMindmapOutline } from '@/utils/mindmapTree'
import { message } from '@/utils/message'
import {
  hydrateAttachmentCapsules,
  extractFilenameFromUploadUrl,
  sanitizeAttachmentName
} from '@/utils/attachments'

const route = useRoute()
const shareContentRef = ref(null)
const loading = ref(true)
const error = ref('')
const note = ref(null)
const imgPreviewVisible = ref(false)
const imgPreviewList = ref([])
const imgPreviewIndex = ref(0)

const SHARE_WIDTH_KEY = 'sn_share_wide'
function readStoredWideMode() {
  try {
    return localStorage.getItem(SHARE_WIDTH_KEY) === '1'
  } catch {
    return false
  }
}
const isWideMode = ref(readStoredWideMode())
function toggleWideMode() {
  isWideMode.value = !isWideMode.value
  try {
    localStorage.setItem(SHARE_WIDTH_KEY, isWideMode.value ? '1' : '0')
  } catch { /* ignore */ }
}

function handleContentClick(ev) {
  const target = ev.target
  if (!target || target.tagName !== 'IMG') return
  if (target.closest?.('.sn-att-pill, .sn-vid-card')) return
  const root = shareContentRef.value
  if (!root) return
  const imgs = Array.from(root.querySelectorAll('img')).filter((el) => !el.closest('.sn-att-pill, .sn-vid-card'))
  const urls = imgs.map((el) => el.getAttribute('src') || '').filter(Boolean)
  if (!urls.length) return
  const idx = imgs.indexOf(target)
  imgPreviewList.value = urls
  imgPreviewIndex.value = idx >= 0 ? idx : 0
  imgPreviewVisible.value = true
}

const shareToken = computed(() => String(route.query.t || '').trim())

function buildShareUploadUrl(src, query = '') {
  const filename = extractFilenameFromUploadUrl(src)
  if (!filename || !shareToken.value) return ''
  const base = detectBase()
  const path = `${base}/api/share/${encodeURIComponent(shareToken.value)}/files/${encodeURIComponent(filename)}`
  return query ? `${path}?${query}` : path
}

// 渲染前把正文内 <img src="[prefix]/uploads/..."> 重写为受控分享媒体端点 /api/share/:token/files/:name，
// 兼容站点根与 fnOS 网关子路径，彻底避免未登录访问 /uploads 返回 401
const sanitizedContent = computed(() => {
  const clean = sanitizeNoteHtml(note.value?.content || '')
  if (!clean || !shareToken.value) return clean
  const base = detectBase()
  const tok = encodeURIComponent(shareToken.value)
  return clean.replace(/(<img\b[^>]*?\bsrc=["'])(?:[^"'?#\s>]*?\/uploads\/([^"'?#\s>]+))(["'])/gi, (_m, p1, name, p4) => (
    `${p1}${base}/api/share/${tok}/files/${encodeURIComponent(name)}${p4}`
  ))
})

// v2.8.1-7：分享页右侧大纲 + 思维导图只读预览（与预览界面保持一致）
const shareOutline = computed(() => extractNoteOutline(sanitizedContent.value))
const outlineScrolling = ref(false)
let outlineScrollTimer = null
const mindmapDialogVisible = ref(false)

function onOutlineScroll() {
  outlineScrolling.value = true
  if (outlineScrollTimer) clearTimeout(outlineScrollTimer)
  outlineScrollTimer = setTimeout(() => {
    outlineScrolling.value = false
    outlineScrollTimer = null
  }, 3000)
}

function onOutlineWheel(e) {
  const el = e.currentTarget
  if (!el) return
  if (shouldBlockOutlineWheel(e.deltaY, el.scrollTop, el.clientHeight, el.scrollHeight)) {
    e.preventDefault()
  }
}

function scrollToOutlineHeading(index) {
  const root = shareContentRef.value
  if (!root) return
  const headings = root.querySelectorAll('h1, h2, h3')
  const target = headings[index]
  if (target) target.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

function openMindmapDialog() {
  if (!hasMindmapOutline(sanitizedContent.value)) {
    message.info('当前笔记暂无大纲标题', '添加标题（H1–H3）后即可生成思维导图')
    return
  }
  mindmapDialogVisible.value = true
}

function scrollToMindmapHeading(index) {
  const root = shareContentRef.value
  if (!root) return
  if (typeof index !== 'number' || index < 0) {
    window.scrollTo({ top: 0, behavior: 'smooth' })
    return
  }
  const headings = root.querySelectorAll('h1, h2, h3, h4, h5, h6')
  const target = headings[index]
  if (!target) return
  target.scrollIntoView({ behavior: 'smooth', block: 'start' })
  target.classList.remove('sn-heading-jump-flash')
  void target.offsetWidth
  target.classList.add('sn-heading-jump-flash')
  setTimeout(() => target.classList.remove('sn-heading-jump-flash'), 1600)
}

async function handleShareDownload(meta) {
  const checkUrl = buildShareUploadUrl(meta.src, 'download=1&check=1')
  const dlUrl = buildShareUploadUrl(meta.src, 'download=1')
  if (!checkUrl || !dlUrl) return
  try {
    const res = await fetch(checkUrl, { cache: 'no-store' })
    if (res.status === 403) {
      let msg = '此文档禁止下载附件。'
      try {
        const body = await res.json()
        if (body?.error) msg = body.error
      } catch { /* ignore */ }
      await ElMessageBox.alert(msg, '无法下载', {
        confirmButtonText: '知道了',
        type: 'warning'
      })
      return
    }
    if (!res.ok) {
      await ElMessageBox.alert('分享链接已失效或附件不存在。', '无法下载', {
        confirmButtonText: '知道了',
        type: 'warning'
      })
      return
    }
    const a = document.createElement('a')
    a.href = dlUrl
    a.download = sanitizeAttachmentName(meta.name || extractFilenameFromUploadUrl(meta.src), 'attachment')
    a.rel = 'noopener noreferrer'
    document.body.appendChild(a)
    a.click()
    a.remove()
  } catch {
    await ElMessageBox.alert('网络异常，无法检查附件下载权限，请稍后重试。', '下载失败', {
      confirmButtonText: '知道了',
      type: 'error'
    })
  }
}

function renderShareAttachments() {
  nextTick(() => {
    if (shareContentRef.value) {
      hydrateAttachmentCapsules(shareContentRef.value, {
        mode: 'share',
        resolvePreviewUrl: (src) => buildShareUploadUrl(src, 'preview=1'),
        onDownload: handleShareDownload
      })
    }
  })
}

watch(sanitizedContent, renderShareAttachments, { immediate: true })

onMounted(async () => {
  const token = shareToken.value
  if (!token) {
    error.value = '分享链接无效'
    loading.value = false
    return
  }
  try {
    const { data } = await getSharedNote(token)
    note.value = data
    document.title = `${data.title || '分享笔记'} · Sticky note`
  } catch (e) {
    error.value = e?.response?.status === 404
      ? '分享链接不存在、已过期或已撤销'
      : '加载分享内容失败，请稍后再试'
  } finally {
    loading.value = false
  }
})

onUnmounted(() => {
  if (outlineScrollTimer) {
    clearTimeout(outlineScrollTimer)
    outlineScrollTimer = null
  }
})
</script>

<style scoped>
.share-page {
  min-height: 100vh;
  background: var(--bg-primary);
  color: var(--text-primary);
  display: flex;
  flex-direction: column;
}

.share-main {
  flex: 1;
  width: 100%;
  max-width: 1040px;
  margin: 0 auto;
  padding: 40px 32px 64px;
  box-sizing: border-box;
  transition: max-width 0.2s ease;
}

.share-main.is-wide {
  max-width: 1280px;
}

.share-title {
  margin: 0 0 24px;
  font-size: 30px;
  line-height: 1.35;
  font-weight: 600;
  word-break: break-word;
}

.share-body {
  position: relative;
  display: flex;
  align-items: flex-start;
  gap: 24px;
}

.share-content {
  flex: 1 1 auto;
  min-width: 0;
  line-height: 2;
  font-size: 16px;
  overflow-wrap: anywhere;
}

.share-content :deep(.sn-heading-jump-flash) {
  border-radius: 6px;
  background: var(--primary-tint, rgb(37 99 235 / 14%));
  transition: background-color 0.35s ease;
}

/* v2.8.1-7：分享页右侧大纲随窗口滚动吸顶；收起态固定悬浮于原位且不占正文宽度 */
.share-outline {
  position: sticky;
  top: 24px;
  max-height: calc(100vh - 48px);
}

.share-outline.is-collapsed {
  position: fixed;
  top: 24px;
  right: max(32px, calc((100vw - 1040px) / 2 + 32px));
  z-index: 40;
}

.share-outline.is-collapsed.is-wide {
  right: max(32px, calc((100vw - 1280px) / 2 + 32px));
}

.share-content :deep(p) {
  margin: 0.5em 0;
}

.share-content :deep(p:empty) {
  min-height: 2em;
}

.share-content :deep(ul),
.share-content :deep(ol) {
  padding-left: 1.5em;
  margin: 0.5em 0;
}

.share-content :deep(li) {
  margin: 0.25em 0;
}

.share-content :deep(h1),
.share-content :deep(h2),
.share-content :deep(h3) {
  line-height: 1.4;
  margin: 1.2em 0 0.6em;
}

.share-content :deep(img) {
  max-width: 100%;
  height: auto;
  border-radius: 8px;
  cursor: zoom-in;
}

.share-content :deep(pre) {
  background: var(--bg-secondary);
  border: 1px solid var(--border-color);
  border-radius: 8px;
  padding: 16px;
  overflow-x: auto;
  font-family: var(--font-code, monospace);
}

.share-content :deep(table) {
  border-collapse: collapse;
  width: 100%;
  margin: 12px 0;
}

.share-content :deep(table[data-has-colwidth]) {
  table-layout: fixed;
}

.share-content :deep(table[data-has-colwidth] th),
.share-content :deep(table[data-has-colwidth] td) {
  overflow-wrap: anywhere;
}

.share-content :deep(th),
.share-content :deep(td) {
  border: 1px solid var(--border-color);
  padding: 8px 12px;
  text-align: left;
}

.share-content :deep(th) {
  background: var(--bg-secondary);
  font-weight: 600;
}

.share-content :deep(tr[style*="height"] > th),
.share-content :deep(tr[style*="height"] > td) {
  padding-top: 2px;
  padding-bottom: 2px;
  vertical-align: middle;
  box-sizing: border-box;
  line-height: 1.45;
}

.share-content :deep(tr[style*="height"] > th > p:first-of-type),
.share-content :deep(tr[style*="height"] > td > p:first-of-type) {
  margin-top: 0;
}

.share-content :deep(tr[style*="height"] > th > p:last-of-type),
.share-content :deep(tr[style*="height"] > td > p:last-of-type) {
  margin-bottom: 0;
}

.share-content :deep(blockquote) {
  border-left: 2px solid var(--primary-color);
  margin: 1em 0;
  padding: 2px 0 2px 14px;
  color: var(--text-secondary);
}

.share-state {
  padding: 80px 0;
  text-align: center;
  color: var(--text-muted);
}

.share-footer {
  padding: 16px 24px;
  border-top: 1px solid var(--border-color);
  text-align: center;
  font-size: 12px;
  color: var(--text-muted);
}

.share-width-toggle {
  position: fixed;
  right: 22px;
  bottom: 22px;
  z-index: 40;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 6px 11px;
  border-radius: 999px;
  border: 1px solid var(--border-color);
  background: var(--bg-primary);
  color: var(--text-secondary);
  font-size: 12px;
  line-height: 1;
  cursor: pointer;
  opacity: 0.72;
  box-shadow: 0 4px 14px rgb(0 0 0 / 8%);
  transition: opacity 0.15s, border-color 0.15s, color 0.15s, background-color 0.15s;
}

.share-width-toggle:hover,
.share-width-toggle.active {
  opacity: 1;
  border-color: var(--primary-color);
  color: var(--primary-color);
}

@media (max-width: 1279px) {
  .share-width-toggle {
    display: none;
  }
}

@media (max-width: 768px) {
  .share-content :deep(table) {
    width: 100% !important;
  }
}

@media (max-width: 640px) {
  .share-main {
    padding: 24px 16px 48px;
  }

  .share-title {
    font-size: 24px;
  }
}
</style>
