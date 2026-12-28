<template>
  <div
    ref="wrapRef"
    class="nl-more-wrap"
  >
    <button
      type="button"
      class="nl-more-trigger"
      title="更多操作"
      aria-label="更多操作"
      aria-haspopup="menu"
      :aria-expanded="open ? 'true' : 'false'"
      @click.stop="toggle"
    >
      <svg
        viewBox="0 0 24 24"
        width="16"
        height="16"
        fill="currentColor"
        aria-hidden="true"
      >
        <circle
          cx="5"
          cy="12"
          r="1.8"
        />
        <circle
          cx="12"
          cy="12"
          r="1.8"
        />
        <circle
          cx="19"
          cy="12"
          r="1.8"
        />
      </svg>
    </button>
    <div
      v-if="open"
      class="nl-more-popover"
      role="menu"
      @click.stop
    >
      <button
        type="button"
        class="nl-more-item"
        role="menuitem"
        @click="choose('import')"
      >
        <el-icon><Upload /></el-icon>
        <span>导入笔记</span>
      </button>
      <button
        type="button"
        class="nl-more-item"
        role="menuitem"
        @click="choose('toggle-batch')"
      >
        <el-icon><Tickets /></el-icon>
        <span>{{ batchMode ? '取消批量' : '批量管理' }}</span>
      </button>
      <button
        type="button"
        class="nl-more-item"
        role="menuitem"
        :disabled="exportingAll"
        @click="choose('export-all')"
      >
        <el-icon><Download /></el-icon>
        <span>{{ exportingAll ? '导出中…' : '导出全部' }}</span>
      </button>
    </div>
  </div>
</template>

<script setup>
import { ref, watch, onBeforeUnmount } from 'vue'
import { Upload, Tickets, Download } from '@element-plus/icons-vue'

defineProps({
  batchMode: { type: Boolean, default: false },
  exportingAll: { type: Boolean, default: false }
})

const emit = defineEmits(['import', 'toggle-batch', 'export-all'])
const wrapRef = ref(null)
const open = ref(false)

function toggle() {
  open.value = !open.value
}

function close() {
  open.value = false
}

function choose(ev) {
  close()
  emit(ev)
}

function onOutside(e) {
  if (!open.value) return
  if (e.type === 'keydown' && e.key !== 'Escape') return
  if (e.type === 'mousedown' && wrapRef.value?.contains(e.target)) return
  close()
}

watch(open, (val) => {
  if (val) {
    document.addEventListener('mousedown', onOutside, true)
    document.addEventListener('keydown', onOutside, true)
  } else {
    document.removeEventListener('mousedown', onOutside, true)
    document.removeEventListener('keydown', onOutside, true)
  }
})

onBeforeUnmount(() => {
  document.removeEventListener('mousedown', onOutside, true)
  document.removeEventListener('keydown', onOutside, true)
})
</script>

<style scoped>
.nl-more-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
}

.nl-more-trigger {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  padding: 0;
  border: 1px solid var(--border-color);
  border-radius: var(--radius-md);
  background: var(--bg-primary);
  color: var(--text-secondary);
  cursor: pointer;
}

.nl-more-trigger:active {
  background: var(--bg-tertiary);
}

.nl-more-popover {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  z-index: 120;
  min-width: 132px;
  padding: 4px;
  border-radius: 10px;
  background: var(--bg-primary);
  border: 1px solid var(--border-color);
  box-shadow: 0 10px 28px rgb(0 0 0 / 16%);
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.nl-more-item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 8px 10px;
  border: none;
  border-radius: 7px;
  background: transparent;
  color: var(--text-primary);
  font-size: 13px;
  text-align: left;
  cursor: pointer;
  white-space: nowrap;
}

.nl-more-item:hover:not(:disabled) {
  background: var(--bg-hover, var(--bg-tertiary));
}

.nl-more-item:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
</style>
