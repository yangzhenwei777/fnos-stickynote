<template>
  <!-- v2.7.2 表格内右键中文编辑菜单（参考 Joplin 形态，复用 .sn-ctx-menu 视觉体系，不含删除表格） -->
  <Teleport to="body">
    <div
      v-if="visible && context"
      ref="menuRef"
      class="sn-ctx-menu sn-table-ctx-menu"
      :style="menuStyle"
      role="menu"
      @mousedown.prevent
      @contextmenu.prevent
    >
      <button
        type="button"
        class="sn-ctx-item"
        @click="choose('rowBefore')"
      >
        <span
          class="sn-item-icon"
          aria-hidden="true"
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
          ><line
            x1="5"
            y1="5"
            x2="19"
            y2="5"
          /><line
            x1="12"
            y1="9"
            x2="12"
            y2="19"
          /><polyline points="8 13 12 9 16 13" /></svg>
        </span>
        <span>上方插入行</span>
      </button>
      <button
        type="button"
        class="sn-ctx-item"
        @click="choose('rowAfter')"
      >
        <span
          class="sn-item-icon"
          aria-hidden="true"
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
          ><line
            x1="5"
            y1="19"
            x2="19"
            y2="19"
          /><line
            x1="12"
            y1="5"
            x2="12"
            y2="15"
          /><polyline points="8 11 12 15 16 11" /></svg>
        </span>
        <span>下方插入行</span>
      </button>
      <button
        type="button"
        class="sn-ctx-item"
        @click="choose('colBefore')"
      >
        <span
          class="sn-item-icon"
          aria-hidden="true"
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
          ><line
            x1="5"
            y1="5"
            x2="5"
            y2="19"
          /><line
            x1="9"
            y1="12"
            x2="19"
            y2="12"
          /><polyline points="13 8 9 12 13 16" /></svg>
        </span>
        <span>左侧插入列</span>
      </button>
      <button
        type="button"
        class="sn-ctx-item"
        @click="choose('colAfter')"
      >
        <span
          class="sn-item-icon"
          aria-hidden="true"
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
          ><line
            x1="19"
            y1="5"
            x2="19"
            y2="19"
          /><line
            x1="5"
            y1="12"
            x2="15"
            y2="12"
          /><polyline points="11 8 15 12 11 16" /></svg>
        </span>
        <span>右侧插入列</span>
      </button>

      <template v-if="context.canMergeCells || context.canSplitCell">
        <div class="sn-ctx-divider" />
        <button
          v-if="context.canMergeCells"
          type="button"
          class="sn-ctx-item"
          @click="choose('mergeCells')"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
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
            ><rect
              x="3"
              y="4"
              width="18"
              height="16"
              rx="2"
            /><polyline points="8 9 11 12 8 15" /><polyline points="16 9 13 12 16 15" /></svg>
          </span>
          <span>合并单元格</span>
        </button>
        <button
          v-if="context.canSplitCell"
          type="button"
          class="sn-ctx-item"
          @click="choose('splitCell')"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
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
            ><rect
              x="3"
              y="4"
              width="18"
              height="16"
              rx="2"
            /><line
              x1="12"
              y1="4"
              x2="12"
              y2="20"
            /><polyline points="9 9 6 12 9 15" /><polyline points="15 9 18 12 15 15" /></svg>
          </span>
          <span>解除合并</span>
        </button>
      </template>

      <template v-if="hasMoveActions">
        <div class="sn-ctx-divider" />
        <button
          v-if="context.canMoveRowUp"
          type="button"
          class="sn-ctx-item"
          @click="choose('moveRowUp')"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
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
            ><line
              x1="12"
              y1="19"
              x2="12"
              y2="5"
            /><polyline points="7 10 12 5 17 10" /></svg>
          </span>
          <span>上移行</span>
        </button>
        <button
          v-if="context.canMoveRowDown"
          type="button"
          class="sn-ctx-item"
          @click="choose('moveRowDown')"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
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
            ><line
              x1="12"
              y1="5"
              x2="12"
              y2="19"
            /><polyline points="7 14 12 19 17 14" /></svg>
          </span>
          <span>下移行</span>
        </button>
        <button
          v-if="context.canMoveColLeft"
          type="button"
          class="sn-ctx-item"
          @click="choose('moveColLeft')"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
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
            ><line
              x1="19"
              y1="12"
              x2="5"
              y2="12"
            /><polyline points="10 7 5 12 10 17" /></svg>
          </span>
          <span>左移列</span>
        </button>
        <button
          v-if="context.canMoveColRight"
          type="button"
          class="sn-ctx-item"
          @click="choose('moveColRight')"
        >
          <span
            class="sn-item-icon"
            aria-hidden="true"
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
            ><line
              x1="5"
              y1="12"
              x2="19"
              y2="12"
            /><polyline points="14 7 19 12 14 17" /></svg>
          </span>
          <span>右移列</span>
        </button>
      </template>

      <div class="sn-ctx-divider" />
      <div
        class="sn-table-width-row"
        role="group"
        aria-label="表格宽度"
      >
        <span class="sn-table-width-label">表格宽度</span>
        <div class="sn-table-width-pills">
          <button
            v-for="preset in widthPresets"
            :key="preset"
            type="button"
            class="sn-table-width-pill"
            :class="{ active: isWidthActive(preset) }"
            :disabled="preset < (context.minTableWidth || 25)"
            @click="choose('width:' + preset)"
          >
            {{ preset }}%
          </button>
        </div>
      </div>

      <div
        class="sn-table-height-row"
        role="group"
        aria-label="表格高度"
      >
        <div class="sn-table-height-header">
          <span class="sn-table-width-label">表格高度</span>
          <span class="sn-table-height-current">{{ rowHeightLabel }}</span>
        </div>
        <div class="sn-table-height-grid">
          <button
            type="button"
            class="sn-table-height-btn"
            :class="{ active: isHeightDefault }"
            @click="choose('height:default')"
          >
            默认高度
          </button>
          <button
            type="button"
            class="sn-table-height-btn"
            :disabled="context.canIncreaseRowHeight === false"
            @click="choose('height:inc')"
          >
            增加高度
          </button>
          <button
            type="button"
            class="sn-table-height-btn"
            :disabled="context.canDecreaseRowHeight === false"
            @click="choose('height:dec')"
          >
            减少高度
          </button>
          <button
            type="button"
            class="sn-table-height-btn"
            @click="choose('height:custom')"
          >
            自定义高度
          </button>
        </div>
      </div>

      <div class="sn-ctx-divider" />
      <button
        type="button"
        class="sn-ctx-item danger"
        @click="choose('deleteRow')"
      >
        <span
          class="sn-item-icon"
          aria-hidden="true"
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
          ><line
            x1="18"
            y1="6"
            x2="6"
            y2="18"
          /><line
            x1="6"
            y1="6"
            x2="18"
            y2="18"
          /></svg>
        </span>
        <span>删除行</span>
      </button>
      <button
        type="button"
        class="sn-ctx-item danger"
        @click="choose('deleteCol')"
      >
        <span
          class="sn-item-icon"
          aria-hidden="true"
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
          ><line
            x1="18"
            y1="6"
            x2="6"
            y2="18"
          /><line
            x1="6"
            y1="6"
            x2="18"
            y2="18"
          /></svg>
        </span>
        <span>删除列</span>
      </button>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, watch, nextTick, onUnmounted } from 'vue'
import { registerActiveMenu, unregisterActiveMenu } from '@/utils/activeMenu'
import { TABLE_WIDTH_PRESETS } from './tablePctView'

const props = defineProps({
  visible: { type: Boolean, default: false },
  x: { type: Number, default: 0 },
  y: { type: Number, default: 0 },
  context: { type: Object, default: null }
})

const emit = defineEmits(['close', 'command'])
const widthPresets = TABLE_WIDTH_PRESETS
const menuRef = ref(null)
const pos = ref({ left: 0, top: 0 })

function isWidthActive (preset) {
  const cur = props.context?.tableWidth || 100
  return Math.abs(cur - preset) <= 2
}

const isHeightDefault = computed(() => {
  const mode = props.context?.rowHeightMode
  return !mode || mode === 'default'
})

const rowHeightLabel = computed(() => {
  const c = props.context
  if (!c) return '默认'
  if (c.rowHeightMode === 'uniform' && c.rowHeight) return `${c.rowHeight}px`
  if (c.rowHeightMode === 'mixed') return '混合'
  return '默认'
})

const hasMoveActions = computed(() => {
  const c = props.context
  if (!c) return false
  return !!(c.canMoveRowUp || c.canMoveRowDown || c.canMoveColLeft || c.canMoveColRight)
})

const menuStyle = computed(() => ({
  left: pos.value.left + 'px',
  top: pos.value.top + 'px'
}))

function closeSelf () {
  emit('close')
}

async function updatePosition () {
  pos.value = { left: props.x, top: props.y }
  await nextTick()
  const el = menuRef.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  const vw = window.innerWidth
  const vh = window.innerHeight
  let left = props.x
  let top = props.y
  if (left + rect.width > vw - 8) left = Math.max(8, vw - rect.width - 8)
  if (left < 8) left = 8
  if (top + rect.height > vh - 8) top = Math.max(8, vh - rect.height - 8)
  pos.value = { left, top }
}

function choose (cmd) {
  emit('command', cmd)
  emit('close')
}

function onGlobalDismiss (e) {
  if (!props.visible) return
  if (e.type === 'keydown' && e.key !== 'Escape') return
  if (e.type === 'mousedown' && menuRef.value?.contains(e.target)) return
  if (e.type === 'contextmenu' && menuRef.value?.contains(e.target)) return
  emit('close')
}

function attach () {
  window.addEventListener('mousedown', onGlobalDismiss, true)
  window.addEventListener('contextmenu', onGlobalDismiss, true)
  window.addEventListener('keydown', onGlobalDismiss, true)
  window.addEventListener('resize', onGlobalDismiss)
  window.addEventListener('scroll', onGlobalDismiss, true)
}

function detach () {
  window.removeEventListener('mousedown', onGlobalDismiss, true)
  window.removeEventListener('contextmenu', onGlobalDismiss, true)
  window.removeEventListener('keydown', onGlobalDismiss, true)
  window.removeEventListener('resize', onGlobalDismiss)
  window.removeEventListener('scroll', onGlobalDismiss, true)
}

watch(() => [props.visible, props.x, props.y], ([vis]) => {
  if (vis) {
    registerActiveMenu(closeSelf)
    attach()
    updatePosition()
  } else {
    unregisterActiveMenu(closeSelf)
    detach()
  }
}, { immediate: true })

onUnmounted(() => {
  unregisterActiveMenu(closeSelf)
  detach()
})
</script>

<style>
.sn-table-ctx-menu .sn-table-width-row {
  padding: 6px 10px 4px;
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.sn-table-ctx-menu .sn-table-width-label {
  font-size: 11.5px;
  color: var(--text-secondary, #64748b);
  line-height: 1.2;
}

.sn-table-ctx-menu .sn-table-width-pills {
  display: flex;
  align-items: center;
  gap: 4px;
}

.sn-table-ctx-menu .sn-table-width-pill,
.sn-table-ctx-menu .sn-table-height-btn {
  flex: 1;
  border: 1px solid var(--border-color, #e2e8f0);
  background: var(--bg-primary, #fff);
  color: var(--text-primary, #334155);
  border-radius: 5px;
  padding: 3px 5px;
  font-size: 11.5px;
  line-height: 1.2;
  cursor: pointer;
  transition: background-color 0.15s, border-color 0.15s, color 0.15s;
}

.sn-table-ctx-menu .sn-table-width-pill:hover:not(:disabled),
.sn-table-ctx-menu .sn-table-height-btn:hover:not(:disabled) {
  border-color: var(--primary-color, #2563eb);
  color: var(--primary-color, #2563eb);
}

.sn-table-ctx-menu .sn-table-width-pill.active,
.sn-table-ctx-menu .sn-table-height-btn.active {
  background: var(--primary-color, #2563eb);
  border-color: var(--primary-color, #2563eb);
  color: #fff;
  font-weight: 500;
}

.sn-table-ctx-menu .sn-table-width-pill:disabled,
.sn-table-ctx-menu .sn-table-height-btn:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}

.sn-table-ctx-menu .sn-table-height-row {
  padding: 4px 10px 6px;
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.sn-table-ctx-menu .sn-table-height-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.sn-table-ctx-menu .sn-table-height-current {
  font-size: 11px;
  color: var(--text-muted, #94a3b8);
  font-variant-numeric: tabular-nums;
  line-height: 1.2;
}

.sn-table-ctx-menu .sn-table-height-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 4px;
}

.sn-table-ctx-menu .sn-table-height-btn {
  white-space: nowrap;
  padding: 4px 6px;
}
</style>
