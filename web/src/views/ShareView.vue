<template>
  <div class="share-page">
    <main class="share-main">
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
        <article
          ref="shareContentRef"
          class="share-content"
          @click="handleContentClick"
          v-html="sanitizedContent"
        />
      </template>
    </main>
    <footer class="share-footer">
      由 Sticky note 分享 · 只读
    </footer>

    <NoteImagePreview
      v-model:visible="imgPreviewVisible"
      v-model:index="imgPreviewIndex"
      :list="imgPreviewList"
      :title="note?.title || ''"
    />
  </div>
</template>

<script setup>
import { ref, computed, watch, nextTick, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import '@/styles/attachment-capsule.css'
import NoteImagePreview from '@/components/NoteImagePreview.vue'
import { getSharedNote } from '@/api/share'
import { detectBase } from '@/utils/appBase'
import { sanitizeNoteHtml } from '@/utils/sanitize'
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
  max-width: 760px;
  margin: 0 auto;
  padding: 40px 24px 64px;
  box-sizing: border-box;
}

.share-title {
  margin: 0 0 24px;
  font-size: 30px;
  line-height: 1.35;
  font-weight: 600;
  word-break: break-word;
}

.share-content {
  line-height: 2;
  font-size: 16px;
  overflow-wrap: anywhere;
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

.share-content :deep(th),
.share-content :deep(td) {
  border: 1px solid var(--border-color);
  padding: 8px 12px;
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

@media (max-width: 640px) {
  .share-main {
    padding: 24px 16px 48px;
  }

  .share-title {
    font-size: 24px;
  }
}
</style>
