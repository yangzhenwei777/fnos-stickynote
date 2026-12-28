<template>
  <Teleport to="body">
    <div
      v-if="visible"
      ref="menuRef"
      class="sn-ctx-menu sn-user-ctx-menu"
      :style="menuStyle"
      role="menu"
      @contextmenu.prevent
    >
      <button
        class="sn-ctx-item"
        type="button"
        @click="choose('profile')"
      >
        <span class="sn-item-icon"><el-icon><User /></el-icon></span>
        <span>个人中心</span>
      </button>
      <template v-if="user?.role === 'admin' && !isDesktop">
        <button
          class="sn-ctx-item"
          type="button"
          @click="choose('admin-users')"
        >
          <span class="sn-item-icon"><el-icon><UserFilled /></el-icon></span>
          <span>用户管理</span>
        </button>
        <button
          class="sn-ctx-item"
          type="button"
          @click="choose('admin-configs')"
        >
          <span class="sn-item-icon"><el-icon><Setting /></el-icon></span>
          <span>系统配置</span>
        </button>
        <button
          class="sn-ctx-item"
          type="button"
          @click="choose('admin-backup')"
        >
          <span class="sn-item-icon"><el-icon><FolderOpened /></el-icon></span>
          <span>系统备份</span>
        </button>
        <button
          class="sn-ctx-item"
          type="button"
          @click="choose('admin-logs')"
        >
          <span class="sn-item-icon"><el-icon><Document /></el-icon></span>
          <span>操作日志</span>
        </button>
      </template>
      <button
        class="sn-ctx-item"
        type="button"
        @click="choose('lock-window')"
      >
        <span class="sn-item-icon"><el-icon><Lock /></el-icon></span>
        <span>锁定窗口</span>
      </button>
      <button
        class="sn-ctx-item"
        type="button"
        @click="choose('about')"
      >
        <span class="sn-item-icon">
          <svg
            viewBox="0 0 24 24"
            width="15"
            height="15"
            fill="none"
            stroke="currentColor"
            stroke-width="1.9"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <circle
              cx="12"
              cy="12"
              r="9.5"
            />
            <circle
              cx="12"
              cy="8"
              r="1"
              fill="currentColor"
              stroke="none"
            />
            <line
              x1="12"
              y1="11.5"
              x2="12"
              y2="16.5"
            />
          </svg>
        </span>
        <span>关于</span>
      </button>
      <div class="sn-ctx-divider" />
      <button
        class="sn-ctx-item"
        type="button"
        @click="choose('logout')"
      >
        <span class="sn-item-icon"><el-icon><SwitchButton /></el-icon></span>
        <span>退出登录</span>
      </button>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, watch, nextTick, onUnmounted } from 'vue'
import {
  User, UserFilled, Setting, FolderOpened, Document, SwitchButton, Lock
} from '@element-plus/icons-vue'
import { registerActiveMenu, unregisterActiveMenu } from '@/utils/activeMenu'

const props = defineProps({
  visible: { type: Boolean, default: false },
  placement: { type: String, default: 'top-start' }, // 'top-start' | 'right-start'
  triggerEl: { type: Object, default: null },
  user: { type: Object, default: null },
  isDesktop: { type: Boolean, default: false }
})

const emit = defineEmits(['close', 'command'])
const menuRef = ref(null)
const pos = ref({ left: 8, top: 8 })

const menuStyle = computed(() => ({
  left: pos.value.left + 'px',
  top: pos.value.top + 'px'
}))

function closeSelf() {
  emit('close')
}

async function updatePosition() {
  await nextTick()
  const el = menuRef.value
  const tr = props.triggerEl?.getBoundingClientRect?.()
  if (!el || !tr) return
  const rect = el.getBoundingClientRect()
  const vw = window.innerWidth
  const vh = window.innerHeight
  let left = tr.left
  let top = tr.top - rect.height - 6
  if (props.placement === 'right-start') {
    left = tr.right + 8
    top = tr.bottom - rect.height
  }
  if (left + rect.width > vw - 8) left = Math.max(8, vw - rect.width - 8)
  if (left < 8) left = 8
  if (top + rect.height > vh - 8) top = Math.max(8, vh - rect.height - 8)
  if (top < 8) top = 8
  pos.value = { left, top }
}

function choose(cmd) {
  emit('close')
  emit('command', cmd)
}

function onGlobalDismiss(e) {
  if (!props.visible) return
  if (e.type === 'keydown' && e.key !== 'Escape') return
  if (e.type === 'mousedown') {
    if (menuRef.value?.contains(e.target)) return
    if (e.button === 0 && props.triggerEl?.contains?.(e.target)) return
  }
  if (e.type === 'contextmenu' && menuRef.value?.contains(e.target)) return
  emit('close')
}

function attach() {
  window.addEventListener('mousedown', onGlobalDismiss, true)
  window.addEventListener('contextmenu', onGlobalDismiss, true)
  window.addEventListener('keydown', onGlobalDismiss, true)
  window.addEventListener('resize', onGlobalDismiss)
  window.addEventListener('scroll', onGlobalDismiss, true)
}

function detach() {
  window.removeEventListener('mousedown', onGlobalDismiss, true)
  window.removeEventListener('contextmenu', onGlobalDismiss, true)
  window.removeEventListener('keydown', onGlobalDismiss, true)
  window.removeEventListener('resize', onGlobalDismiss)
  window.removeEventListener('scroll', onGlobalDismiss, true)
}

watch(() => [props.visible, props.placement], ([vis]) => {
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
