<template>
  <div class="sn-prev-office">
    <div
      v-if="loading"
      class="sn-po-loading"
    >
      正在解析文档结构…
    </div>

    <!-- DOCX 只读渲染 -->
    <div
      v-else-if="parsed?.type === 'docx'"
      class="sn-po-docx"
    >
      <div
        v-if="parsed.truncated"
        class="sn-po-banner"
      >
        文档较长，仅展示前 3000 个段落/表格块，完整内容请下载查看。
      </div>
      <div
        v-if="!parsed.blocks.length"
        class="sn-po-empty"
      >
        文档暂无可显示的文字内容。
      </div>
      <template
        v-for="(blk, bi) in parsed.blocks"
        :key="bi"
      >
        <component
          :is="'h' + blk.level"
          v-if="blk.kind === 'heading'"
          class="sn-po-heading"
        >
          <span
            v-for="(r, ri) in blk.runs"
            :key="ri"
            :class="{ 'is-b': r.bold, 'is-i': r.italic, 'is-u': r.underline }"
          >{{ r.text }}</span>
        </component>
        <p
          v-else-if="blk.kind === 'paragraph' || blk.kind === 'list-item'"
          class="sn-po-p"
          :class="{ 'is-li': blk.kind === 'list-item' }"
        >
          <span
            v-for="(r, ri) in blk.runs"
            :key="ri"
            :class="{ 'is-b': r.bold, 'is-i': r.italic, 'is-u': r.underline }"
          >{{ r.text }}</span>
        </p>
        <div
          v-else-if="blk.kind === 'table'"
          class="sn-po-tbl-wrap"
        >
          <table class="sn-po-tbl">
            <tbody>
              <tr
                v-for="(row, ri) in blk.rows"
                :key="ri"
              >
                <td
                  v-for="(cell, ci) in row"
                  :key="ci"
                >
                  {{ cell }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
    </div>

    <!-- XLSX 只读表格渲染（绝不执行公式） -->
    <div
      v-else-if="parsed?.type === 'xlsx'"
      class="sn-po-xlsx"
    >
      <div class="sn-po-xlsx-bar">
        <div class="sn-po-tabs">
          <button
            v-for="(s, idx) in parsed.sheets"
            :key="idx"
            type="button"
            class="sn-po-tab"
            :class="{ active: activeSheet === idx }"
            @click="activeSheet = idx"
          >
            {{ s.name }}
          </button>
        </div>
        <span class="sn-po-hint">只读缓存值（不执行公式与宏）</span>
      </div>
      <div
        v-if="currentSheet?.truncatedRows || currentSheet?.truncatedCols || parsed.truncatedSheets"
        class="sn-po-banner"
      >
        表格超出在线预览上限（最多 20 表 × 2000 行 × 100 列），已自动截断展示。
      </div>
      <div class="sn-po-xlsx-scroll">
        <div
          v-if="!currentSheet?.rows?.length"
          class="sn-po-empty"
        >
          当前工作表为空。
        </div>
        <table
          v-else
          class="sn-po-sheet-tbl"
        >
          <tbody>
            <tr
              v-for="(row, ri) in currentSheet.rows"
              :key="ri"
            >
              <td class="sn-po-rownum">
                {{ ri + 1 }}
              </td>
              <td
                v-for="(cell, ci) in row"
                :key="ci"
              >
                {{ cell }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- PPTX 只读幻灯片卡片 -->
    <div
      v-else-if="parsed?.type === 'pptx'"
      class="sn-po-pptx"
    >
      <div
        v-if="parsed.truncatedSlides"
        class="sn-po-banner"
      >
        演示文稿超过 200 页，仅展示前 200 页纯文本大纲。
      </div>
      <div
        v-for="slide in parsed.slides"
        :key="slide.index"
        class="sn-po-slide"
      >
        <div class="sn-po-slide-idx">
          第 {{ slide.index }} 页
        </div>
        <p
          v-for="(txt, ti) in slide.texts"
          :key="ti"
          class="sn-po-slide-p"
          :class="{ 'is-title': ti === 0 }"
        >
          {{ txt }}
        </p>
        <div
          v-if="!slide.texts.length"
          class="sn-po-slide-empty"
        >
          （该页无文字内容）
        </div>
      </div>
    </div>

    <!-- ZIP 只读目录树 -->
    <div
      v-else-if="parsed?.type === 'zip'"
      class="sn-po-zip"
    >
      <div class="sn-po-zip-summary">
        共 {{ parsed.totalEntries }} 项 · 解压后约 {{ formatAttachmentSize(parsed.totalUncompressed) }}（只读目录树）
      </div>
      <div class="sn-po-zip-list">
        <div
          v-for="(entry, ei) in parsed.entries"
          :key="ei"
          class="sn-po-zip-row"
          :style="{ paddingLeft: `${14 + Math.min(entry.depth, 8) * 18}px` }"
        >
          <span class="sn-po-zip-kind">{{ entry.isDir ? '目录' : '文件' }}</span>
          <span
            class="sn-po-zip-path"
            :title="entry.cleanPath"
          >{{ entry.cleanPath || entry.path }}</span>
          <span class="sn-po-zip-size">{{ entry.isDir ? '-' : formatAttachmentSize(entry.size) }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, watch, onBeforeUnmount } from 'vue'
import { fetchAttachmentArrayBuffer } from '@/api/attachments'
import { parseOfficeOrZip, OFFICE_LIMITS } from '@/utils/officeParser'
import { formatAttachmentSize } from '@/utils/attachments'

const props = defineProps({
  attachment: { type: Object, required: true }
})

const emit = defineEmits(['fallback'])

const loading = ref(true)
const parsed = ref(null)
const activeSheet = ref(0)
let abortCtrl = null

const currentSheet = computed(() => {
  if (parsed.value?.type !== 'xlsx') return null
  return parsed.value.sheets?.[activeSheet.value] || null
})

async function loadDocument() {
  if (abortCtrl) abortCtrl.abort()
  abortCtrl = new AbortController()
  loading.value = true
  parsed.value = null
  activeSheet.value = 0

  try {
    const buf = await fetchAttachmentArrayBuffer(props.attachment.src, {
      signal: abortCtrl.signal,
      maxBytes: OFFICE_LIMITS.MAX_ARCHIVE_BYTES
    })
    parsed.value = await parseOfficeOrZip(props.attachment.ext, buf)
  } catch (err) {
    if (err?.name === 'AbortError') return
    emit('fallback', err?.message || '文档解析失败，请下载原文件到本地查看。')
  } finally {
    loading.value = false
  }
}

watch(() => props.attachment?.src, loadDocument, { immediate: true })

onBeforeUnmount(() => {
  if (abortCtrl) abortCtrl.abort()
})
</script>

<style scoped>
.sn-prev-office {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--bg-primary, #ffffff);
  overflow: hidden;
}

.sn-po-loading,
.sn-po-empty {
  padding: 40px 24px;
  text-align: center;
  font-size: 13.5px;
  color: var(--text-muted, #5b6b82);
}

.sn-po-banner {
  padding: 7px 16px;
  font-size: 12px;
  color: var(--warning-color, #b45309);
  background: var(--bg-secondary, #f6f8fd);
  border-bottom: 1px solid var(--border-color, #e6ecf4);
  flex-shrink: 0;
}

.sn-po-docx {
  flex: 1;
  overflow: auto;
  padding: 20px 28px;
  line-height: 1.8;
  font-size: 15px;
  color: var(--text-primary, #0f172a);
}

.sn-po-heading {
  margin: 1em 0 0.45em;
  line-height: 1.4;
}

.sn-po-p {
  margin: 0.45em 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.sn-po-p.is-li {
  padding-left: 1.2em;
  position: relative;
}

.sn-po-p.is-li::before {
  content: '•';
  position: absolute;
  left: 0.3em;
  color: var(--text-muted, #5b6b82);
}

.is-b { font-weight: 600; }
.is-i { font-style: italic; }
.is-u { text-decoration: underline; }

.sn-po-tbl-wrap {
  overflow-x: auto;
  margin: 10px 0;
}

.sn-po-tbl,
.sn-po-sheet-tbl {
  border-collapse: collapse;
  font-size: 13px;
}

.sn-po-tbl {
  width: 100%;
}

.sn-po-tbl td,
.sn-po-sheet-tbl td {
  border: 1px solid var(--border-color, #e6ecf4);
  padding: 5px 10px;
  vertical-align: top;
  white-space: pre-wrap;
  max-width: 360px;
  overflow-wrap: anywhere;
}

.sn-po-xlsx {
  height: 100%;
  display: flex;
  flex-direction: column;
}

.sn-po-xlsx-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 14px;
  background: var(--bg-secondary, #f6f8fd);
  border-bottom: 1px solid var(--border-color, #e6ecf4);
  flex-shrink: 0;
}

.sn-po-tabs {
  display: flex;
  align-items: center;
  gap: 6px;
  overflow-x: auto;
}

.sn-po-tab {
  height: 26px;
  padding: 0 10px;
  border: 1px solid var(--border-color, #e6ecf4);
  border-radius: 5px;
  background: var(--bg-primary, #ffffff);
  color: var(--text-secondary, #475569);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
}

.sn-po-tab.active {
  background: var(--primary-tint, #e3ecff);
  border-color: var(--primary-color, #2563eb);
  color: var(--primary-ink, #1d4ed8);
  font-weight: 600;
}

.sn-po-hint {
  font-size: 11.5px;
  color: var(--text-muted, #5b6b82);
  white-space: nowrap;
}

.sn-po-xlsx-scroll {
  flex: 1;
  overflow: auto;
  padding: 8px;
}

.sn-po-rownum {
  background: var(--bg-secondary, #f6f8fd);
  color: var(--text-muted, #5b6b82);
  text-align: right;
  user-select: none;
  min-width: 36px;
}

.sn-po-pptx {
  flex: 1;
  overflow: auto;
  padding: 16px 20px;
  background: var(--bg-secondary, #f6f8fd);
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.sn-po-slide {
  padding: 18px 22px;
  border-radius: 10px;
  background: var(--bg-primary, #ffffff);
  border: 1px solid var(--border-color, #e6ecf4);
}

.sn-po-slide-idx {
  font-size: 12px;
  font-weight: 600;
  color: var(--primary-color, #2563eb);
  margin-bottom: 8px;
}

.sn-po-slide-p {
  margin: 4px 0;
  font-size: 14px;
  line-height: 1.65;
  color: var(--text-primary, #0f172a);
}

.sn-po-slide-p.is-title {
  font-size: 16px;
  font-weight: 600;
}

.sn-po-slide-empty {
  font-size: 12.5px;
  color: var(--text-muted, #5b6b82);
}

.sn-po-zip {
  height: 100%;
  display: flex;
  flex-direction: column;
}

.sn-po-zip-summary {
  padding: 9px 16px;
  font-size: 12.5px;
  color: var(--text-secondary, #475569);
  background: var(--bg-secondary, #f6f8fd);
  border-bottom: 1px solid var(--border-color, #e6ecf4);
  flex-shrink: 0;
}

.sn-po-zip-list {
  flex: 1;
  overflow: auto;
  padding: 6px 0;
}

.sn-po-zip-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 16px;
  font-size: 13px;
  border-bottom: 1px solid var(--border-light, #eef2f8);
}

.sn-po-zip-kind {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--bg-tertiary, #eef2f8);
  color: var(--text-secondary, #475569);
  flex: 0 0 auto;
}

.sn-po-zip-path {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-primary, #0f172a);
  font-family: var(--font-code, monospace);
  font-size: 12.5px;
}

.sn-po-zip-size {
  flex: 0 0 auto;
  font-size: 12px;
  color: var(--text-muted, #5b6b82);
}
</style>
