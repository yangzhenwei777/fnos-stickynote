<template>
  <aside
    class="note-outline"
    :class="{
      'is-scrolling': scrolling,
      'is-collapsed': isCollapsed,
      'is-editor-mode': !collapsible
    }"
    aria-label="文章大纲"
    @wheel="$emit('wheel', $event)"
    @scroll.passive="$emit('scroll', $event)"
  >
    <div class="note-outline-header">
      <template v-if="!isCollapsed">
        <div class="note-outline-title">
          大纲
        </div>
        <div class="note-outline-actions">
          <button
            type="button"
            class="note-outline-mindmap-btn"
            title="以思维导图预览"
            aria-label="以思维导图预览"
            @click="$emit('open-mindmap')"
          >
            <svg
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
              <rect
                x="2"
                y="9"
                width="6"
                height="6"
                rx="1.5"
              />
              <rect
                x="16"
                y="3"
                width="6"
                height="5"
                rx="1.5"
              />
              <rect
                x="16"
                y="16"
                width="6"
                height="5"
                rx="1.5"
              />
              <path d="M8 12h4v-6.5h4" />
              <path d="M12 12v6.5h4" />
            </svg>
            <span>导图</span>
          </button>
          <button
            v-if="collapsible"
            type="button"
            class="note-outline-toggle-btn"
            title="收起大纲"
            aria-label="收起大纲"
            @click="toggleCollapsed"
          >
            收起
          </button>
        </div>
      </template>
      <button
        v-else
        type="button"
        class="note-outline-toggle-btn is-expand"
        title="展开大纲"
        aria-label="展开大纲"
        @click="toggleCollapsed"
      >
        展开
      </button>
    </div>
    <template v-if="!isCollapsed">
      <template v-if="items.length">
        <button
          v-for="(item, i) in items"
          :key="i"
          type="button"
          class="note-outline-item"
          :class="'level-' + item.level"
          @click="$emit('select', i)"
        >
          {{ item.text }}
        </button>
      </template>
      <div
        v-else-if="emptyText"
        class="note-outline-empty"
      >
        {{ emptyText }}
      </div>
    </template>
  </aside>
</template>

<script setup>
import { ref, computed } from 'vue'

const OUTLINE_COLLAPSED_KEY = 'sn_outline_collapsed'

function readStoredCollapsed() {
  try {
    return localStorage.getItem(OUTLINE_COLLAPSED_KEY) === '1'
  } catch {
    return false
  }
}

const props = defineProps({
  items: { type: Array, default: () => [] },
  scrolling: { type: Boolean, default: false },
  collapsible: { type: Boolean, default: true },
  emptyText: { type: String, default: '' }
})

defineEmits(['select', 'open-mindmap', 'wheel', 'scroll'])

const collapsed = ref(readStoredCollapsed())
const isCollapsed = computed(() => props.collapsible && collapsed.value)

function toggleCollapsed() {
  if (!props.collapsible) return
  collapsed.value = !collapsed.value
  try {
    localStorage.setItem(OUTLINE_COLLAPSED_KEY, collapsed.value ? '1' : '0')
  } catch { /* ignore */ }
}
</script>

<style scoped>
.note-outline {
  flex: 0 0 190px;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-gutter: stable;
  padding: 4px 0 24px 12px;
  border-left: 1px solid var(--border-color);
  scrollbar-color: transparent transparent;
  transition: flex-basis 0.16s ease;
}

.note-outline.is-collapsed {
  position: absolute;
  top: 4px;
  right: 0;
  z-index: 6;
  flex: 0 0 0;
  width: auto;
  overflow: visible;
  scrollbar-gutter: auto;
  padding: 0;
  border-left: none;
  background: transparent;
}

.note-outline.is-editor-mode {
  padding: 12px 16px 24px 12px;
}

.note-outline::-webkit-scrollbar-thumb {
  border: 2px solid transparent;
  background: transparent;
  background-clip: padding-box;
}

.note-outline.is-scrolling {
  scrollbar-color: var(--scroll-thumb) transparent;
}

.note-outline.is-scrolling::-webkit-scrollbar-thumb {
  border: 2px solid transparent;
  background: var(--scroll-thumb);
  background-clip: padding-box;
}

.note-outline-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  margin-bottom: 6px;
}

.note-outline.is-collapsed .note-outline-header {
  justify-content: center;
  margin-bottom: 0;
}

.note-outline-actions {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.note-outline-title {
  margin-bottom: 0;
  font-size: 12px;
  letter-spacing: 0.04em;
  color: var(--text-muted);
}

.note-outline-item {
  display: block;
  width: 100%;
  padding: 4px 0;
  border: none;
  background: none;
  color: var(--text-secondary);
  font-size: 13px;
  line-height: 1.45;
  text-align: left;
  cursor: pointer;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.note-outline-item:hover {
  color: var(--primary-color);
}

.note-outline-item.level-1 {
  padding-left: 0;
  color: var(--text-primary);
  font-weight: 600;
}

.note-outline-item.level-2 {
  padding-left: 10px;
}

.note-outline-item.level-3 {
  padding-left: 20px;
}

.note-outline-mindmap-btn {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  border: 1px solid var(--border-color);
  background: var(--bg-primary);
  color: var(--text-secondary);
  font-size: 11.5px;
  line-height: 1;
  padding: 4px 7px;
  border-radius: 6px;
  cursor: pointer;
  flex-shrink: 0;
  transition: color 0.15s, border-color 0.15s, background-color 0.15s;
}

.note-outline-mindmap-btn:hover {
  color: var(--primary-color);
  border-color: var(--primary-color);
  background: var(--primary-tint);
}

.note-outline-toggle-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--border-color);
  background: var(--bg-primary);
  color: var(--text-secondary);
  font-size: 11.5px;
  line-height: 1;
  padding: 4px 7px;
  border-radius: 6px;
  cursor: pointer;
  flex-shrink: 0;
  white-space: nowrap;
  transition: color 0.15s, border-color 0.15s, background-color 0.15s;
}

.note-outline-toggle-btn:hover {
  color: var(--primary-color);
  border-color: var(--primary-color);
  background: var(--primary-tint);
}

.note-outline-toggle-btn.is-expand {
  padding: 4px 8px;
  box-shadow: 0 2px 8px rgba(15, 23, 42, 0.12);
}

.note-outline-empty {
  padding: 10px 2px;
  font-size: 12px;
  line-height: 1.55;
  color: var(--text-muted);
}

@media (max-width: 1100px) {
  .note-outline:not(.is-editor-mode) {
    display: none;
  }
}

@media (max-width: 768px) {
  .note-outline {
    display: none;
  }
}
</style>
