<template>
  <div class="sn-prev-text">
    <div class="sn-pt-bar">
      <div class="sn-pt-left">
        <span class="sn-pt-stat">{{ lines.length }} 行</span>
        <template v-if="isMarkdown">
          <button
            type="button"
            class="sn-pt-tab"
            :class="{ active: !showRaw }"
            @click="showRaw = false"
          >
            渲染视图
          </button>
          <button
            type="button"
            class="sn-pt-tab"
            :class="{ active: showRaw }"
            @click="showRaw = true"
          >
            源码
          </button>
        </template>
      </div>
      <button
        type="button"
        class="sn-pt-copy"
        :disabled="loading"
        @click="copyContent"
      >
        {{ copied ? '已复制' : '复制内容' }}
      </button>
    </div>

    <div
      v-if="loading"
      class="sn-pt-loading"
    >
      正在加载文本内容…
    </div>

    <div
      v-else-if="isMarkdown && !showRaw"
      class="sn-pt-markdown"
      v-html="renderedMarkdown"
    />

    <div
      v-else-if="isCode && highlightedLines.length"
      class="sn-pt-code-scroll"
    >
      <table class="sn-pt-lines">
        <tbody>
          <tr
            v-for="(lineHtml, idx) in highlightedLines"
            :key="idx"
          >
            <td class="sn-pt-ln">
              {{ idx + 1 }}
            </td>
            <td class="sn-pt-code">
              <span v-html="lineHtml || ' '" />
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div
      v-else
      class="sn-pt-code-scroll"
    >
      <table class="sn-pt-lines">
        <tbody>
          <tr
            v-for="(line, idx) in lines"
            :key="idx"
          >
            <td class="sn-pt-ln">
              {{ idx + 1 }}
            </td>
            <td class="sn-pt-code">
              {{ line }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, watch, onBeforeUnmount } from 'vue'
import DOMPurify from 'dompurify'
import { fetchAttachmentText } from '@/api/attachments'
import { message } from '@/utils/message'

const MAX_TEXT_PREVIEW_BYTES = 5 * 1024 * 1024

const props = defineProps({
  attachment: { type: Object, required: true }
})

const emit = defineEmits(['fallback'])

const loading = ref(true)
const rawText = ref('')
const formattedText = ref('')
const renderedMarkdown = ref('')
const highlightedLines = ref([])
const showRaw = ref(false)
const copied = ref(false)

let abortCtrl = null
let copyTimer = null
let mdPurify = null

const ext = computed(() => (props.attachment?.ext || '').toLowerCase())
const isMarkdown = computed(() => ext.value === '.md')
const isCode = computed(() => ['.json', '.xml', '.yaml', '.yml'].includes(ext.value))

const lines = computed(() => {
  const txt = formattedText.value || rawText.value
  return txt ? txt.split(/\r?\n/) : ['']
})

function getMarkdownPurify() {
  if (mdPurify) return mdPurify
  const inst = typeof window !== 'undefined' && typeof DOMPurify === 'function'
    ? DOMPurify(window)
    : DOMPurify
  inst.addHook('afterSanitizeAttributes', (node) => {
    if (node.tagName === 'A' && node.getAttribute('href')) {
      node.setAttribute('target', '_blank')
      node.setAttribute('rel', 'noopener noreferrer')
    }
    if (node.tagName === 'IMG') {
      const src = (node.getAttribute('src') || '').trim()
      if (!src.startsWith('/uploads/')) node.remove()
    }
  })
  mdPurify = inst
  return mdPurify
}

function escapeHtml(s) {
  return String(s || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
}

function hastToHtml(node) {
  if (!node) return ''
  if (node.type === 'text') return escapeHtml(node.value || '')
  if (node.type === 'element') {
    const cls = Array.isArray(node.properties?.className)
      ? node.properties.className.filter((c) => /^hljs-[a-z0-9_-]+$/i.test(c)).join(' ')
      : ''
    const inner = (node.children || []).map(hastToHtml).join('')
    return cls ? `<span class="${cls}">${inner}</span>` : inner
  }
  if (Array.isArray(node.children)) {
    return node.children.map(hastToHtml).join('')
  }
  return ''
}

function langForExt(e) {
  if (e === '.json') return 'json'
  if (e === '.xml') return 'xml'
  if (e === '.yaml' || e === '.yml') return 'yaml'
  return ''
}

async function loadText() {
  if (abortCtrl) abortCtrl.abort()
  abortCtrl = new AbortController()
  loading.value = true
  rawText.value = ''
  formattedText.value = ''
  renderedMarkdown.value = ''
  highlightedLines.value = []
  showRaw.value = false

  try {
    const text = await fetchAttachmentText(props.attachment.src, {
      signal: abortCtrl.signal,
      maxBytes: MAX_TEXT_PREVIEW_BYTES
    })
    rawText.value = text
    let display = text
    if (ext.value === '.json') {
      try {
        display = JSON.stringify(JSON.parse(text), null, 2)
      } catch {
        display = text
      }
    }
    formattedText.value = display

    if (isMarkdown.value) {
      const { marked } = await import('marked')
      const dirtyHtml = marked.parse(text, { async: false, gfm: true, breaks: true })
      renderedMarkdown.value = getMarkdownPurify().sanitize(String(dirtyHtml || ''), {
        ALLOWED_TAGS: [
          'p', 'br', 'hr', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6',
          'strong', 'b', 'em', 'i', 'u', 's', 'del', 'code', 'pre',
          'blockquote', 'ul', 'ol', 'li', 'table', 'thead', 'tbody',
          'tr', 'th', 'td', 'a', 'img', 'span', 'input'
        ],
        ALLOWED_ATTR: ['href', 'src', 'alt', 'title', 'target', 'rel', 'type', 'checked', 'disabled'],
        ALLOWED_URI_REGEXP: /^(?:(?:https?|mailto):|\/uploads\/|#)/i
      })
    } else if (isCode.value && display.length <= 400_000) {
      try {
        const { lowlight } = await import('lowlight/lib/common.js')
        const lang = langForExt(ext.value)
        const tree = lang && lowlight.registered(lang)
          ? lowlight.highlight(lang, display)
          : lowlight.highlightAuto(display)
        const html = hastToHtml(tree)
        highlightedLines.value = html.split(/\r?\n/)
      } catch {
        highlightedLines.value = []
      }
    }
  } catch (err) {
    if (err?.name === 'AbortError') return
    emit('fallback', err?.message || '文本附件加载失败，请下载原文件查看。')
  } finally {
    loading.value = false
  }
}

async function copyContent() {
  const txt = formattedText.value || rawText.value
  try {
    if (navigator?.clipboard?.writeText) {
      await navigator.clipboard.writeText(txt)
      copied.value = true
      if (copyTimer) clearTimeout(copyTimer)
      copyTimer = setTimeout(() => { copied.value = false }, 1800)
      message.success('内容已复制')
      return
    }
  } catch { /* ignore */ }
  message.warning('当前环境限制写入剪贴板，请手动选中复制')
}

watch(() => props.attachment?.src, loadText, { immediate: true })

onBeforeUnmount(() => {
  if (abortCtrl) abortCtrl.abort()
  if (copyTimer) clearTimeout(copyTimer)
})
</script>

<style scoped>
.sn-prev-text {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--bg-primary, #ffffff);
}

.sn-pt-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 16px;
  border-bottom: 1px solid var(--border-color, #e6ecf4);
  background: var(--bg-secondary, #f6f8fd);
  flex-shrink: 0;
}

.sn-pt-left {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.sn-pt-stat {
  font-size: 12px;
  color: var(--text-muted, #5b6b82);
}

.sn-pt-tab,
.sn-pt-copy {
  min-height: 26px;
  height: auto;
  padding: 3px 10px;
  line-height: 1.25;
  white-space: nowrap;
  border: 1px solid var(--border-color, #e6ecf4);
  border-radius: 5px;
  background: var(--bg-primary, #ffffff);
  color: var(--text-secondary, #475569);
  font-size: 12px;
  cursor: pointer;
}

.sn-pt-tab.active {
  background: var(--primary-tint, #e3ecff);
  border-color: var(--primary-color, #2563eb);
  color: var(--primary-ink, #1d4ed8);
  font-weight: 500;
}

.sn-pt-copy:hover,
.sn-pt-tab:hover {
  border-color: var(--primary-color, #2563eb);
  color: var(--primary-color, #2563eb);
}

.sn-pt-loading {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 13.5px;
  color: var(--text-muted, #5b6b82);
}

.sn-pt-code-scroll {
  flex: 1;
  overflow: auto;
  padding: 8px 0;
}

.sn-pt-lines {
  width: 100%;
  border-collapse: collapse;
  font-family: var(--font-code, monospace);
  font-size: 13px;
  line-height: 1.6;
}

.sn-pt-ln {
  width: 1%;
  min-width: 44px;
  padding: 0 12px 0 10px;
  text-align: right;
  color: var(--text-muted, #5b6b82);
  user-select: none;
  vertical-align: top;
  border-right: 1px solid var(--border-light, #eef2f8);
}

.sn-pt-code {
  padding: 0 16px;
  white-space: pre;
  color: var(--text-primary, #0f172a);
}

.sn-pt-code :deep(.hljs-keyword),
.sn-pt-code :deep(.hljs-literal) { color: #cf222e; }
.sn-pt-code :deep(.hljs-attr),
.sn-pt-code :deep(.hljs-attribute),
.sn-pt-code :deep(.hljs-name) { color: #0550ae; }
.sn-pt-code :deep(.hljs-string) { color: #0a3069; }
.sn-pt-code :deep(.hljs-number) { color: #0550ae; }
.sn-pt-code :deep(.hljs-comment) { color: #6e7781; font-style: italic; }

html[data-theme='dark'] .sn-pt-code :deep(.hljs-keyword),
html[data-theme='dark'] .sn-pt-code :deep(.hljs-literal) { color: #ff7b72; }
html[data-theme='dark'] .sn-pt-code :deep(.hljs-attr),
html[data-theme='dark'] .sn-pt-code :deep(.hljs-attribute),
html[data-theme='dark'] .sn-pt-code :deep(.hljs-name) { color: #79c0ff; }
html[data-theme='dark'] .sn-pt-code :deep(.hljs-string) { color: #a5d6ff; }
html[data-theme='dark'] .sn-pt-code :deep(.hljs-number) { color: #79c0ff; }
html[data-theme='dark'] .sn-pt-code :deep(.hljs-comment) { color: #8b949e; }

.sn-pt-markdown {
  flex: 1;
  overflow: auto;
  padding: 20px 28px;
  font-size: 15px;
  line-height: 1.8;
  color: var(--text-primary, #0f172a);
  overflow-wrap: anywhere;
}

.sn-pt-markdown :deep(h1),
.sn-pt-markdown :deep(h2),
.sn-pt-markdown :deep(h3) {
  margin: 1em 0 0.5em;
  line-height: 1.4;
}

.sn-pt-markdown :deep(p) {
  margin: 0.5em 0;
}

.sn-pt-markdown :deep(pre) {
  padding: 12px 14px;
  border-radius: 8px;
  background: var(--bg-secondary, #f6f8fd);
  border: 1px solid var(--border-color, #e6ecf4);
  overflow-x: auto;
  font-family: var(--font-code, monospace);
  font-size: 13px;
}

.sn-pt-markdown :deep(code) {
  font-family: var(--font-code, monospace);
  font-size: 0.9em;
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--bg-tertiary, #eef2f8);
}

.sn-pt-markdown :deep(pre code) {
  padding: 0;
  background: transparent;
}

.sn-pt-markdown :deep(table) {
  border-collapse: collapse;
  width: 100%;
  margin: 12px 0;
}

.sn-pt-markdown :deep(th),
.sn-pt-markdown :deep(td) {
  border: 1px solid var(--border-color, #e6ecf4);
  padding: 6px 10px;
}

.sn-pt-markdown :deep(blockquote) {
  margin: 0.8em 0;
  padding-left: 12px;
  border-left: 3px solid var(--primary-color, #2563eb);
  color: var(--text-secondary, #475569);
}
</style>
