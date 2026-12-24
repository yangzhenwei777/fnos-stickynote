<template>
  <div
    ref="cardRef"
    class="sn-vid-card"
    :class="{ 'is-selected': selected, 'is-fullscreen': isFullscreen }"
    :style="cardStyle"
    contenteditable="false"
    @click.stop
  >
    <div class="sn-vid-stage">
      <video
        v-show="!videoError"
        ref="videoRef"
        class="sn-vid-el"
        preload="metadata"
        controls
        controlsList="nodownload noplaybackrate nofullscreen"
        playsinline
        :src="previewUrl"
        @loadedmetadata="applyPlaybackRate"
        @play="onVideoPlay"
        @error="videoError = true"
      />

      <div
        v-if="videoError"
        class="sn-vid-error"
      >
        <div class="sn-vid-error-msg">
          当前环境暂不支持直接播放该视频编码
        </div>
        <button
          type="button"
          class="sn-vid-error-dl"
          @mousedown.prevent.stop
          @click.stop="onDownload"
        >
          下载查看
        </button>
      </div>

      <!-- 右上角半透明悬浮控制条（菜单置于 card 内部，确保全屏 Top Layer 下依然可见可用） -->
      <div
        class="sn-vid-bar"
        @mousedown.stop
        @click.stop
      >
        <div class="sn-vid-speed-wrap">
          <button
            type="button"
            class="sn-vid-btn sn-vid-speed-btn"
            title="播放倍速"
            aria-label="播放倍速"
            @mousedown.prevent.stop
            @click.stop="toggleSpeedMenu"
          >
            {{ currentRate }}X ▾
          </button>
          <div
            v-if="speedMenuOpen"
            class="sn-vid-speed-menu"
            role="menu"
          >
            <button
              v-for="rate in VIDEO_SPEED_OPTIONS"
              :key="rate"
              type="button"
              class="sn-vid-speed-opt"
              :class="{ 'is-active': currentRate === rate }"
              :data-speed="String(rate)"
              role="menuitem"
              @mousedown.prevent.stop
              @click.stop="selectSpeed(rate)"
            >
              {{ rate }}X
            </button>
          </div>
        </div>

        <button
          type="button"
          class="sn-vid-btn sn-vid-fs-btn"
          :title="isFullscreen ? '退出全屏' : '全屏播放'"
          :aria-label="isFullscreen ? '退出全屏' : '全屏播放'"
          @mousedown.prevent.stop
          @click.stop="toggleFullscreen"
        >
          <span v-html="isFullscreen ? ATTACHMENT_ACTION_ICONS.exitFullscreen : ATTACHMENT_ACTION_ICONS.fullscreen" />
        </button>

        <button
          type="button"
          class="sn-vid-btn sn-vid-dl-btn"
          :title="`下载 ${meta.name}`"
          :aria-label="`下载 ${meta.name}`"
          @mousedown.prevent.stop
          @click.stop="onDownload"
        >
          <span v-html="ATTACHMENT_ACTION_ICONS.download" />
        </button>

        <div class="sn-vid-speed-wrap">
          <button
            type="button"
            class="sn-vid-btn sn-vid-more-btn"
            title="更多操作"
            :aria-label="`${meta.name} 更多操作`"
            @mousedown.prevent.stop
            @click.stop="toggleMoreMenu"
          >
            <span v-html="ATTACHMENT_ACTION_ICONS.more" />
          </button>
          <div
            v-if="moreMenuOpen"
            class="sn-ctx-menu sn-vid-more-menu"
            role="menu"
            @mousedown.stop
            @click.stop
          >
            <button
              type="button"
              class="sn-ctx-item"
              role="menuitem"
              @click="emitCommand('collapse')"
            >
              收起为胶囊
            </button>
            <button
              type="button"
              class="sn-ctx-item"
              role="menuitem"
              @click="emitCommand('preview')"
            >
              打开预览
            </button>
            <div class="sn-ctx-divider" />
            <button
              type="button"
              class="sn-ctx-item"
              role="menuitem"
              @click="applySizePreset(360)"
            >
              尺寸：小 (360px)
            </button>
            <button
              type="button"
              class="sn-ctx-item"
              role="menuitem"
              @click="applySizePreset(560)"
            >
              尺寸：中 (560px)
            </button>
            <button
              type="button"
              class="sn-ctx-item"
              role="menuitem"
              @click="applySizePreset(null)"
            >
              尺寸：自适应 (100%)
            </button>
            <div class="sn-ctx-divider" />
            <button
              type="button"
              class="sn-ctx-item"
              role="menuitem"
              @click="emitCommand('copy-name')"
            >
              复制文件名
            </button>
            <button
              type="button"
              class="sn-ctx-item"
              role="menuitem"
              @click="emitCommand('copy-link')"
            >
              复制附件链接
            </button>
            <button
              type="button"
              class="sn-ctx-item"
              role="menuitem"
              @click="emitCommand('details')"
            >
              文件详情
            </button>
            <div class="sn-ctx-divider" />
            <button
              type="button"
              class="sn-ctx-item"
              role="menuitem"
              @click="emitCommand('remove-ref')"
            >
              移除附件引用
            </button>
            <button
              type="button"
              class="sn-ctx-item danger"
              role="menuitem"
              @click="emitCommand('delete-permanent')"
            >
              永久删除附件
            </button>
          </div>
        </div>
      </div>
    </div>

    <div class="sn-vid-foot">
      <span
        class="sn-vid-name"
        :title="meta.name"
      >{{ meta.name }}</span>
      <span class="sn-vid-size">{{ formattedSize }}</span>
    </div>

    <!-- 编辑态右下角拖拽缩放手柄（沿用 ResizableImage 交互模式） -->
    <span
      v-if="editable"
      class="sn-vid-resize-handle"
      title="拖拽调整视频宽度"
      aria-label="拖拽调整视频宽度"
      @mousedown.prevent.stop="onResizeMouseDown"
      @touchstart.prevent.stop="onResizeTouchStart"
    />
  </div>
</template>

<script setup>
import { ref, computed, watch, onMounted, onBeforeUnmount } from 'vue'
import {
  VIDEO_SPEED_OPTIONS,
  VIDEO_WIDTH_MIN,
  VIDEO_WIDTH_MAX,
  ATTACHMENT_ACTION_ICONS,
  formatAttachmentSize,
  toAttachmentPreviewUrl,
  triggerAttachmentDownload,
  pauseOtherVideos
} from '@/utils/attachments'

const props = defineProps({
  meta: { type: Object, required: true },
  selected: { type: Boolean, default: false },
  editable: { type: Boolean, default: true }
})

const emit = defineEmits(['action', 'resize'])

const cardRef = ref(null)
const videoRef = ref(null)
const currentRate = ref(1)
const speedMenuOpen = ref(false)
const moreMenuOpen = ref(false)
const isFullscreen = ref(false)
const videoError = ref(false)
const liveWidth = ref(props.meta?.width || null)

const previewUrl = computed(() => toAttachmentPreviewUrl(props.meta?.src))
const formattedSize = computed(() => formatAttachmentSize(props.meta?.size))

const cardStyle = computed(() => {
  if (isFullscreen.value) return undefined
  const w = liveWidth.value
  return w ? { width: `${w}px` } : undefined
})

watch(() => props.meta?.width, (w) => {
  liveWidth.value = w || null
})

watch(() => props.meta?.src, () => {
  videoError.value = false
})

function applyPlaybackRate() {
  const v = videoRef.value
  if (!v) return
  try { v.playbackRate = currentRate.value } catch { /* ignore */ }
}

function onVideoPlay() {
  applyPlaybackRate()
  pauseOtherVideos(videoRef.value)
}

function selectSpeed(rate) {
  currentRate.value = rate
  applyPlaybackRate()
  speedMenuOpen.value = false
}

function toggleSpeedMenu() {
  moreMenuOpen.value = false
  speedMenuOpen.value = !speedMenuOpen.value
}

function toggleMoreMenu() {
  speedMenuOpen.value = false
  moreMenuOpen.value = !moreMenuOpen.value
}

function closePopups() {
  speedMenuOpen.value = false
  moreMenuOpen.value = false
}

function onDownload() {
  triggerAttachmentDownload(props.meta.src, props.meta.name)
}

function emitCommand(cmd) {
  closePopups()
  emit('action', cmd)
}

function applySizePreset(widthPx) {
  closePopups()
  liveWidth.value = widthPx
  emit('resize', widthPx)
}

function syncFullscreenState() {
  const el = cardRef.value
  isFullscreen.value = Boolean(el && (document.fullscreenElement === el || document.webkitFullscreenElement === el))
}

async function toggleFullscreen() {
  closePopups()
  const el = cardRef.value
  const v = videoRef.value
  if (!el) return
  try {
    if (isFullscreen.value) {
      if (document.exitFullscreen) await document.exitFullscreen()
      else if (document.webkitExitFullscreen) document.webkitExitFullscreen()
      syncFullscreenState()
      return
    }
    if (el.requestFullscreen) {
      await el.requestFullscreen()
    } else if (el.webkitRequestFullscreen) {
      el.webkitRequestFullscreen()
    } else if (typeof v?.webkitEnterFullscreen === 'function') {
      v.webkitEnterFullscreen()
    }
    syncFullscreenState()
  } catch {
    try { v?.webkitEnterFullscreen?.() } catch { /* ignore */ }
  }
}

// ---- 拖拽缩放（与 ResizableImage 一致：最小 180px，最大父容器宽与 2400px 较小值）----
let startX = 0
let startW = 0
let maxW = VIDEO_WIDTH_MAX

function clampWidth(val) {
  return Math.round(Math.max(VIDEO_WIDTH_MIN, Math.min(val, Math.min(maxW, VIDEO_WIDTH_MAX))))
}

function applyDragMove(clientX) {
  liveWidth.value = clampWidth(startW + (clientX - startX))
}

function finishDrag() {
  document.removeEventListener('mousemove', onDragMouseMove)
  document.removeEventListener('mouseup', finishDrag)
  document.removeEventListener('touchmove', onDragTouchMove)
  document.removeEventListener('touchend', finishDrag)
  if (liveWidth.value) {
    emit('resize', liveWidth.value)
  }
}

function onDragMouseMove(e) {
  e.preventDefault()
  applyDragMove(e.clientX)
}

function onDragTouchMove(e) {
  if (e.touches[0]) applyDragMove(e.touches[0].clientX)
}

function beginDrag(clientX) {
  const el = cardRef.value
  if (!el) return
  startX = clientX
  startW = el.getBoundingClientRect().width || liveWidth.value || 560
  const editorHost = el.closest?.('.ProseMirror')
  const hostW = editorHost?.clientWidth || el.parentElement?.parentElement?.clientWidth || el.parentElement?.clientWidth || VIDEO_WIDTH_MAX
  maxW = Math.max(VIDEO_WIDTH_MIN, Math.min(hostW, VIDEO_WIDTH_MAX))
}

function onResizeMouseDown(e) {
  beginDrag(e.clientX)
  document.addEventListener('mousemove', onDragMouseMove)
  document.addEventListener('mouseup', finishDrag)
}

function onResizeTouchStart(e) {
  if (e.touches[0]) beginDrag(e.touches[0].clientX)
  document.addEventListener('touchmove', onDragTouchMove, { passive: false })
  document.addEventListener('touchend', finishDrag)
}

function onOutsideMousedown(e) {
  if (!speedMenuOpen.value && !moreMenuOpen.value) return
  if (cardRef.value?.contains(e.target)) return
  closePopups()
}

onMounted(() => {
  document.addEventListener('fullscreenchange', syncFullscreenState)
  document.addEventListener('mousedown', onOutsideMousedown, true)
})

onBeforeUnmount(() => {
  document.removeEventListener('fullscreenchange', syncFullscreenState)
  document.removeEventListener('mousedown', onOutsideMousedown, true)
  document.removeEventListener('mousemove', onDragMouseMove)
  document.removeEventListener('mouseup', finishDrag)
  document.removeEventListener('touchmove', onDragTouchMove)
  document.removeEventListener('touchend', finishDrag)
})

defineExpose({ currentRate, isFullscreen, selectSpeed, toggleFullscreen })
</script>

<style scoped>
.sn-vid-more-menu {
  position: absolute;
  top: calc(100% + 5px);
  right: 0;
  left: auto;
  z-index: 30;
  min-width: 164px;
}
</style>
