<template>
  <!-- v2.7.5-2 快捷键说明浮层：沿用 .sn-ctx-menu 视觉风格、单列无滚动条、双列（功能说明-快捷键）、支持鼠标拖拽、仅手动点 X 关闭 -->
  <Teleport to="body">
    <div
      v-if="visible"
      ref="panelRef"
      class="sn-ctx-menu sn-shortcuts-panel"
      :class="{ dragging }"
      :style="panelStyle"
      role="dialog"
      aria-label="快捷键说明"
      aria-modal="false"
    >
      <div
        class="sn-sp-header"
        title="按住拖动位置"
        @mousedown="onDragStart"
      >
        <span class="sn-sp-title">快捷键说明</span>
        <button
          type="button"
          class="sn-sp-close"
          title="关闭"
          aria-label="关闭快捷键说明"
          @mousedown.stop
          @click="emit('close')"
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
        </button>
      </div>
      <div class="sn-ctx-divider" />
      <div class="sn-sp-body">
        <template
          v-for="(group, gi) in SHORTCUT_GROUPS"
          :key="group.id"
        >
          <div
            v-if="gi > 0"
            class="sn-ctx-divider"
          />
          <div
            v-for="item in group.items"
            :key="item.label"
            class="sn-sp-row"
          >
            <span class="sn-sp-desc">{{ item.label }}</span>
            <span class="sn-sp-kbd">{{ item.keys }}</span>
          </div>
        </template>
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, watch, nextTick, onBeforeUnmount } from 'vue'

const SHORTCUT_GROUPS = [
  {
    id: 'general',
    items: [
      { label: '保存笔记', keys: 'Ctrl+S' },
      { label: '撤销', keys: 'Ctrl+Z' },
      { label: '恢复', keys: 'Ctrl+Y / Ctrl+Shift+Z' },
      { label: '查找', keys: 'Ctrl+F' },
      { label: '查找和替换', keys: 'Ctrl+H' }
    ]
  },
  {
    id: 'inline',
    items: [
      { label: '粗体', keys: 'Ctrl+B' },
      { label: '斜体', keys: 'Ctrl+I' },
      { label: '下划线', keys: 'Ctrl+U' },
      { label: '删除线', keys: 'Ctrl+Shift+S' }
    ]
  },
  {
    id: 'paragraph',
    items: [
      { label: '正文', keys: 'Ctrl+Alt+0' },
      { label: '标题 1 / 2 / 3', keys: 'Ctrl+Alt+1 / 2 / 3' },
      { label: '左 / 居中 / 右对齐', keys: 'Ctrl+Shift+L / E / R' },
      { label: '增加 / 减少缩进', keys: 'Tab / Shift+Tab' }
    ]
  },
  {
    id: 'blocks',
    items: [
      { label: '项目符号', keys: 'Ctrl+Shift+8' },
      { label: '编号列表', keys: 'Ctrl+Shift+7' },
      { label: '任务清单', keys: 'Ctrl+Shift+9' },
      { label: '引用块', keys: 'Ctrl+Shift+B' },
      { label: '代码块', keys: 'Ctrl+Alt+C' }
    ]
  },
  {
    id: 'quick',
    items: [
      { label: '斜杠快捷插入', keys: '行首输入 /' },
      { label: '多选文本', keys: 'Ctrl+拖选 / 双击' },
      { label: '粘贴为纯文本', keys: 'Ctrl+Shift+V' },
      { label: '粘贴/拖拽上传附件', keys: 'Ctrl+V / 拖拽文件' }
    ]
  }
]

const props = defineProps({
  visible: { type: Boolean, default: false }
})

const emit = defineEmits(['close'])

const panelRef = ref(null)
const pos = ref({ left: 0, top: 88 })
const hasPositioned = ref(false)
const dragging = ref(false)

let dragStartX = 0
let dragStartY = 0
let dragOriginLeft = 0
let dragOriginTop = 0

const panelStyle = computed(() => ({
  left: `${pos.value.left}px`,
  top: `${pos.value.top}px`
}))

function clampPosition (left, top) {
  const vw = window.innerWidth || 1024
  const vh = window.innerHeight || 768
  const el = panelRef.value
  const w = el ? el.offsetWidth : 284
  const h = el ? el.offsetHeight : 540
  const maxLeft = w + 16 <= vw ? vw - w - 8 : vw - 80
  const maxTop = h + 16 <= vh ? vh - h - 8 : vh - 44
  return {
    left: Math.round(Math.max(8, Math.min(left, Math.max(8, maxLeft)))),
    top: Math.round(Math.max(8, Math.min(top, Math.max(8, maxTop))))
  }
}

function initPosition () {
  const vw = window.innerWidth || 1024
  const el = panelRef.value
  const w = el ? el.offsetWidth : 284
  if (!hasPositioned.value) {
    pos.value = clampPosition(vw - w - 24, 88)
    hasPositioned.value = true
  } else {
    pos.value = clampPosition(pos.value.left, pos.value.top)
  }
}

function onDragMove (e) {
  if (!dragging.value) return
  pos.value = clampPosition(
    dragOriginLeft + (e.clientX - dragStartX),
    dragOriginTop + (e.clientY - dragStartY)
  )
}

function onDragEnd () {
  if (!dragging.value) return
  dragging.value = false
  window.removeEventListener('mousemove', onDragMove)
  window.removeEventListener('mouseup', onDragEnd)
}

function onDragStart (e) {
  if (e.button !== 0) return
  e.preventDefault()
  dragging.value = true
  dragStartX = e.clientX
  dragStartY = e.clientY
  dragOriginLeft = pos.value.left
  dragOriginTop = pos.value.top
  window.addEventListener('mousemove', onDragMove)
  window.addEventListener('mouseup', onDragEnd)
}

function onWindowResize () {
  if (!props.visible) return
  pos.value = clampPosition(pos.value.left, pos.value.top)
}

watch(
  () => props.visible,
  async (vis) => {
    if (vis) {
      await nextTick()
      initPosition()
      window.addEventListener('resize', onWindowResize)
    } else {
      onDragEnd()
      window.removeEventListener('resize', onWindowResize)
    }
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  onDragEnd()
  window.removeEventListener('resize', onWindowResize)
})
</script>

<style scoped>
.sn-shortcuts-panel {
  z-index: 3250;
  min-width: 276px;
  padding: 5px;
  overflow: visible;
  user-select: none;
}

.sn-sp-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 4px 6px 4px 10px;
  border-radius: 6px;
  cursor: grab;
}

.sn-shortcuts-panel.dragging .sn-sp-header {
  cursor: grabbing;
}

.sn-sp-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary, #0f172a);
  line-height: 1.3;
}

.sn-sp-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--text-muted, #94a3b8);
  cursor: pointer;
  transition: background-color 0.12s, color 0.12s;
}

.sn-sp-close:hover {
  background: var(--bg-hover, #f3f4f6);
  color: var(--text-primary, #0f172a);
}

.sn-sp-body {
  display: flex;
  flex-direction: column;
  gap: 0;
  overflow: visible;
}

.sn-sp-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  padding: 3px 10px;
  border-radius: 5px;
  font-size: 12.5px;
  line-height: 1.35;
  transition: background-color 0.12s;
}

.sn-sp-row:hover {
  background: var(--bg-hover, #f3f4f6);
}

.sn-sp-desc {
  color: var(--el-text-color-regular, var(--text-secondary, #475569));
  white-space: nowrap;
}

.sn-sp-kbd {
  font-size: 11px;
  font-family: var(--font-code, ui-monospace, SFMono-Regular, Menlo, monospace);
  color: var(--text-muted, #94a3b8);
  white-space: nowrap;
  text-align: right;
}
</style>
