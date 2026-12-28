<template>
  <Teleport to="body">
    <template v-if="visible && note">
      <!-- 移动端底部抽屉式 Action Sheet -->
      <div
        v-if="mode === 'sheet'"
        class="sn-sheet-backdrop"
        @click.self="$emit('close')"
      >
        <div
          class="sn-sheet-panel"
          role="menu"
        >
          <div class="sn-sheet-header">
            <span class="sn-sheet-title">{{ note.title || '无标题' }}</span>
          </div>
          <div class="sn-sheet-body">
            <button
              v-for="item in menuItems"
              :key="item.cmd"
              type="button"
              class="sn-sheet-item"
              :class="{ danger: item.danger, divided: item.divided }"
              :disabled="item.disabled"
              :title="item.title || ''"
              @click="choose(item)"
            >
              <span class="sn-item-icon">
                <svg
                  v-if="item.pinIcon"
                  viewBox="0 0 24 24"
                  width="16"
                  height="16"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="2"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                >
                  <path d="M12 17v5" />
                  <path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16h14v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z" />
                </svg>
                <svg
                  v-else-if="item.mindmapIcon"
                  viewBox="0 0 24 24"
                  width="16"
                  height="16"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="2"
                  stroke-linecap="round"
                  stroke-linejoin="round"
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
                <el-icon v-else><component :is="item.icon" /></el-icon>
              </span>
              <span>{{ item.label }}</span>
            </button>
          </div>
          <button
            type="button"
            class="sn-sheet-cancel"
            @click="$emit('close')"
          >
            取消
          </button>
        </div>
      </div>

      <!-- PC 端右键 / 三个点悬浮菜单 -->
      <div
        v-else
        ref="menuRef"
        class="sn-ctx-menu sn-note-ctx-menu"
        :style="menuStyle"
        role="menu"
        @contextmenu.prevent
      >
        <template
          v-for="(item, idx) in menuItems"
          :key="item.cmd"
        >
          <div
            v-if="idx > 0 && item.divided"
            class="sn-ctx-divider"
          />
          <button
            type="button"
            class="sn-ctx-item"
            :class="{ danger: item.danger }"
            :disabled="item.disabled"
            :title="item.title || ''"
            @click="choose(item)"
          >
            <span class="sn-item-icon">
              <svg
                v-if="item.pinIcon"
                viewBox="0 0 24 24"
                width="14"
                height="14"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
              >
                <path d="M12 17v5" />
                <path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16h14v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z" />
              </svg>
              <svg
                v-else-if="item.mindmapIcon"
                viewBox="0 0 24 24"
                width="14"
                height="14"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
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
              <el-icon v-else><component :is="item.icon" /></el-icon>
            </span>
            <span>{{ item.label }}</span>
          </button>
        </template>
      </div>
    </template>
  </Teleport>
</template>

<script setup>
import { ref, computed, watch, nextTick, onUnmounted } from 'vue'
import {
  Lock, Unlock, FolderOpened, CopyDocument, Clock, Delete, Download, Picture, Share
} from '@element-plus/icons-vue'
import { IS_DESKTOP } from '@/api/local/transport'
import { registerActiveMenu, unregisterActiveMenu } from '@/utils/activeMenu'

const props = defineProps({
  visible: { type: Boolean, default: false },
  mode: { type: String, default: 'context' }, // 'context' | 'sheet'
  x: { type: Number, default: 0 },
  y: { type: Number, default: 0 },
  align: { type: String, default: 'left' }, // 'left' | 'right'
  triggerEl: { type: Object, default: null },
  note: { type: Object, default: null },
  unlocked: { type: Boolean, default: false }
})

const emit = defineEmits(['close', 'command'])
const menuRef = ref(null)
const pos = ref({ left: 0, top: 0 })

const menuStyle = computed(() => ({
  left: pos.value.left + 'px',
  top: pos.value.top + 'px'
}))

function closeSelf() {
  emit('close')
}

// 固定菜单顺序：加密/解密 → 置顶/取消置顶 → 移动到 → 复制到 → 历史版本 → 删除 → 下载 → 导出长图 → 分享链接
// v2.7.1-2：加密且未解锁时展示【解密】与【置顶/取消置顶】（无需解密即可置顶），
// 列表右键菜单与笔记预览/编辑页三个点菜单统一复用本组件。
const menuItems = computed(() => {
  const n = props.note
  if (!n) return []
  const items = [
    n.is_encrypted
      ? { cmd: 'decrypt', label: '解密', icon: Unlock, divided: false }
      : { cmd: 'encrypt', label: '加密', icon: Lock, divided: false },
    { cmd: 'pin', label: n.is_pinned ? '取消置顶' : '置顶', pinIcon: true, divided: true }
  ]
  if (n.is_encrypted && !props.unlocked) {
    return items
  }
  items.push(
    { cmd: 'move', label: '移动到', icon: FolderOpened, divided: true },
    { cmd: 'copy', label: '复制到', icon: CopyDocument, divided: true }
  )
  if (!IS_DESKTOP) {
    items.push({
      cmd: 'history',
      label: '历史版本',
      icon: Clock,
      divided: true,
      disabled: !!n.is_encrypted,
      title: n.is_encrypted ? '解密后可用' : ''
    })
  }
  items.push(
    { cmd: 'delete', label: '删除', icon: Delete, danger: true, divided: true },
    { cmd: 'mindmap', label: '思维导图', mindmapIcon: true, divided: true },
    { cmd: 'download', label: '下载', icon: Download, divided: true },
    { cmd: 'export-image', label: '导出长图', icon: Picture, divided: true },
    {
      cmd: 'share',
      label: '分享链接',
      icon: Share,
      divided: true,
      disabled: !!n.is_encrypted,
      title: n.is_encrypted ? '解密后可用' : ''
    }
  )
  return items
})

async function updatePosition() {
  if (props.mode !== 'context') return
  pos.value = { left: props.x, top: props.y }
  await nextTick()
  const el = menuRef.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  const vw = window.innerWidth
  const vh = window.innerHeight
  let left = props.align === 'right' ? props.x - rect.width : props.x
  let top = props.y
  if (left + rect.width > vw - 8) left = Math.max(8, vw - rect.width - 8)
  if (left < 8) left = 8
  if (top + rect.height > vh - 8) top = Math.max(8, vh - rect.height - 8)
  pos.value = { left, top }
}

function choose(item) {
  if (item.disabled) return
  const target = props.note
  emit('close')
  if (target) emit('command', item.cmd, target)
}

function onGlobalDismiss(e) {
  if (!props.visible) return
  if (e.type === 'keydown' && e.key !== 'Escape') return
  if (props.mode === 'context') {
    if (e.type === 'mousedown') {
      if (menuRef.value?.contains(e.target)) return
      if (e.button === 0 && props.triggerEl?.contains?.(e.target)) return
    }
    if (e.type === 'contextmenu' && menuRef.value?.contains(e.target)) return
    emit('close')
  } else if (e.type === 'keydown') {
    emit('close')
  }
}

function attach() {
  window.addEventListener('mousedown', onGlobalDismiss, true)
  window.addEventListener('contextmenu', onGlobalDismiss, true)
  window.addEventListener('keydown', onGlobalDismiss, true)
  window.addEventListener('resize', onGlobalDismiss)
  if (props.mode === 'context') {
    window.addEventListener('scroll', onGlobalDismiss, true)
  }
}

function detach() {
  window.removeEventListener('mousedown', onGlobalDismiss, true)
  window.removeEventListener('contextmenu', onGlobalDismiss, true)
  window.removeEventListener('keydown', onGlobalDismiss, true)
  window.removeEventListener('resize', onGlobalDismiss)
  window.removeEventListener('scroll', onGlobalDismiss, true)
}

watch(() => [props.visible, props.x, props.y, props.mode, props.align], ([vis]) => {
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

<style scoped>
/* PC 端悬浮菜单共用 styles/ctx-menu.css 的 .sn-ctx-menu；此处保留笔记菜单分隔线紧凑边距与移动端 Action Sheet 样式 */
.sn-note-ctx-menu .sn-ctx-divider {
  margin: 3px 6px;
}

/* 移动端底部 Action Sheet */
.sn-sheet-backdrop {
  position: fixed;
  inset: 0;
  z-index: 3300;
  background: rgba(15, 23, 42, 0.45);
  display: flex;
  align-items: flex-end;
  justify-content: center;
}

.sn-sheet-panel {
  width: 100%;
  max-width: 520px;
  background: var(--bg-primary, #fff);
  border-radius: 16px 16px 0 0;
  padding: 12px 12px calc(12px + env(safe-area-inset-bottom, 0px));
  box-shadow: 0 -8px 30px rgba(0, 0, 0, 0.16);
  max-height: 82vh;
  display: flex;
  flex-direction: column;
}

.sn-sheet-header {
  padding: 6px 8px 10px;
  border-bottom: 1px solid var(--border-light, #e5e7eb);
  text-align: center;
}

.sn-sheet-title {
  display: block;
  font-size: 14px;
  font-weight: 600;
  color: var(--text-secondary, #4b5563);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sn-sheet-body {
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  padding: 4px 0;
}

.sn-sheet-item {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 12px 14px;
  border: none;
  background: transparent;
  color: var(--el-text-color-regular, var(--text-secondary, #475569));
  font-size: 15px;
  text-align: left;
  border-radius: 10px;
  cursor: pointer;
}

.sn-sheet-item.divided {
  border-top: 1px solid var(--border-light, #f1f5f9);
}

.sn-sheet-item:active:not(:disabled) {
  background: var(--bg-hover, #f3f4f6);
}

.sn-sheet-item:disabled {
  opacity: 0.4;
}

.sn-sheet-item.danger {
  color: var(--danger-text-color, var(--el-color-danger, #dc2626));
}

.sn-sheet-item.danger:active:not(:disabled) {
  background: rgba(220, 38, 38, 0.08);
}

.sn-sheet-cancel {
  margin-top: 8px;
  width: 100%;
  padding: 12px;
  border: none;
  border-radius: 10px;
  background: var(--bg-secondary, #f3f4f6);
  color: var(--el-text-color-regular, var(--text-secondary, #475569));
  font-size: 15px;
  font-weight: 500;
  cursor: pointer;
}
</style>
