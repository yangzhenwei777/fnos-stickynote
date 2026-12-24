<template>
  <!-- v21.179 图片查看器（原 NoteImagePreview 全量重写）：对标 sspai 图片交互——
       点击弹原图 / 滚轮锚点缩放 / 拖拽平移 / 左右旋转 / 下载 / 缩略图条开关 /
       ←→ 切换 / Esc·点空白·按钮关闭。查看态与编辑内预览共用。
       （1.0.219：编辑内预览此前无放大能力，用户 218 内测实机反馈后补齐。） -->
  <Teleport to="body">
    <div
      v-if="visible && current"
      ref="root"
      class="image-viewer"
      tabindex="-1"
      @keydown.esc="close"
      @keydown.left.prevent="prev"
      @keydown.right.prevent="next"
    >
      <!-- 主图舞台：滚轮缩放 + 双指捏合 + 双击放大/还原 + 拖拽平移 + 点击空白关闭 -->
      <div
        ref="stage"
        class="iv-stage"
        :class="{ dragging }"
        @wheel.prevent="onWheel"
        @pointerdown="onPointerDown"
        @pointermove="onPointerMove"
        @pointerup="onPointerUp"
        @pointercancel="onPointerUp"
        @touchstart="onTouchStart"
        @touchmove="onTouchMove"
        @touchend="onTouchEnd"
        @touchcancel="onTouchEnd"
        @click="onStageClick"
      >
        <img
          ref="imgEl"
          :src="current"
          class="iv-img"
          :style="imgStyle"
          draggable="false"
          alt="图片预览"
          @load="onImgLoad"
          @dblclick.stop="toggleZoom"
        >
      </div>

      <!-- 右上角工具栏：缩小 / 放大 / 复位 / 左旋 / 右旋 / 下载 / 缩略图开关 / 关闭 -->
      <div class="iv-toolbar">
        <button
          type="button"
          class="iv-btn iv-zoom-out"
          aria-label="缩小图片"
          title="缩小"
          @click="zoomOut"
        >
          <svg
            viewBox="0 0 24 24"
            width="18"
            height="18"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          ><circle
            cx="11"
            cy="11"
            r="8"
          /><line
            x1="21"
            y1="21"
            x2="16.65"
            y2="16.65"
          /><line
            x1="8"
            y1="11"
            x2="14"
            y2="11"
          /></svg>
        </button>
        <button
          type="button"
          class="iv-btn iv-zoom-in"
          aria-label="放大图片"
          title="放大"
          @click="zoomIn"
        >
          <svg
            viewBox="0 0 24 24"
            width="18"
            height="18"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          ><circle
            cx="11"
            cy="11"
            r="8"
          /><line
            x1="21"
            y1="21"
            x2="16.65"
            y2="16.65"
          /><line
            x1="11"
            y1="8"
            x2="11"
            y2="14"
          /><line
            x1="8"
            y1="11"
            x2="14"
            y2="11"
          /></svg>
        </button>
        <button
          type="button"
          class="iv-btn iv-zoom-reset"
          aria-label="原图比例 / 适屏切换"
          title="原图 1:1 / 适屏"
          @click="toggleNativeSize"
        >
          <span class="iv-reset-txt">1:1</span>
        </button>
        <button
          type="button"
          class="iv-btn"
          aria-label="向左旋转"
          title="向左旋转"
          @click="rotateLeft"
        >
          <el-icon :size="18">
            <RefreshLeft />
          </el-icon>
        </button>
        <button
          class="iv-btn"
          aria-label="向右旋转"
          title="向右旋转"
          @click="rotateRight"
        >
          <el-icon :size="18">
            <RefreshRight />
          </el-icon>
        </button>
        <button
          class="iv-btn"
          aria-label="下载图片"
          title="下载图片"
          @click="download"
        >
          <el-icon :size="18">
            <Download />
          </el-icon>
        </button>
        <button
          v-if="list.length > 1"
          class="iv-btn"
          :class="{ 'is-active': showThumbs }"
          aria-label="切换缩略图"
          title="切换缩略图"
          @click="showThumbs = !showThumbs"
        >
          <el-icon :size="18">
            <Grid />
          </el-icon>
        </button>
        <button
          class="iv-btn"
          aria-label="关闭预览"
          title="关闭预览"
          @click="close"
        >
          <el-icon :size="18">
            <Close />
          </el-icon>
        </button>
      </div>

      <!-- 左右切换（多图时） -->
      <template v-if="list.length > 1">
        <button
          class="iv-nav iv-nav-prev"
          aria-label="上一张"
          @click="prev"
        >
          <el-icon :size="26">
            <ArrowLeftBold />
          </el-icon>
        </button>
        <button
          class="iv-nav iv-nav-next"
          aria-label="下一张"
          @click="next"
        >
          <el-icon :size="26">
            <ArrowRightBold />
          </el-icon>
        </button>
      </template>

      <!-- 底部缩略图条：文档全部图片横向列表，点击切换、当前高亮（可开关） -->
      <div
        v-if="list.length > 1 && showThumbs"
        class="iv-thumbs"
      >
        <img
          v-for="(u, i) in list"
          :key="i"
          ref="thumbEls"
          :src="u"
          class="iv-thumb"
          :class="{ 'is-active': i === index }"
          draggable="false"
          alt="缩略图"
          @click="setIndex(i)"
        >
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, watch, nextTick, onBeforeUnmount } from 'vue'
import {
  RefreshLeft, RefreshRight, Download, Grid, Close, ArrowLeftBold, ArrowRightBold
} from '@element-plus/icons-vue'

const props = defineProps({
  visible: { type: Boolean, default: false },
  list: { type: Array, default: () => [] },
  index: { type: Number, default: 0 },
  title: { type: String, default: '' },
})
const emit = defineEmits(['update:visible', 'update:index'])

const root = ref(null)
const stage = ref(null)
const imgEl = ref(null)
const thumbEls = ref([])

const current = computed(() => props.list[props.index] || '')

// 变换状态：scale=1 即「适屏（contain）」基准；rotate 仅 90° 倍数；tx/ty 为平移像素
// 2.7.8-7 高清原图渲染：获取 naturalWidth/naturalHeight 后直接按真实像素宽高绘制（baseW*scale × baseH*scale），
// 仅用 transform 做平移与旋转，彻底消除 GPU 低清纹理拉伸模糊（与新标签页打开原图同等清晰）。
const scale = ref(1)
const rotate = ref(0)
const tx = ref(0)
const ty = ref(0)
const showThumbs = ref(true)
const dragging = ref(false)
const naturalW = ref(0)
const naturalH = ref(0)
const baseW = ref(0)
const baseH = ref(0)

const MIN_SCALE = 0.2
const BASE_MAX_SCALE = 5

const maxScale = computed(() => {
  if (naturalW.value > 0 && baseW.value > 0) {
    const nativeRatio = naturalW.value / baseW.value
    return Math.max(BASE_MAX_SCALE, Math.ceil(nativeRatio * 2))
  }
  return BASE_MAX_SCALE
})

function computeFitBase () {
  const nw = naturalW.value
  const nh = naturalH.value
  if (!nw || !nh) {
    baseW.value = 0
    baseH.value = 0
    return
  }
  const st = stage.value
  let availW = typeof window !== 'undefined' ? Math.max(240, window.innerWidth - 176) : nw
  let availH = typeof window !== 'undefined' ? Math.max(200, window.innerHeight - 128) : nh
  if (st && st.clientWidth > 0 && st.clientHeight > 0) {
    const cs = typeof window !== 'undefined' ? window.getComputedStyle(st) : null
    const padX = cs ? (parseFloat(cs.paddingLeft) || 0) + (parseFloat(cs.paddingRight) || 0) : 0
    const padY = cs ? (parseFloat(cs.paddingTop) || 0) + (parseFloat(cs.paddingBottom) || 0) : 0
    availW = Math.max(120, st.clientWidth - padX)
    availH = Math.max(120, st.clientHeight - padY)
  }
  const fit = Math.min(1, availW / nw, availH / nh)
  baseW.value = Math.max(1, Math.round(nw * fit))
  baseH.value = Math.max(1, Math.round(nh * fit))
}

function onImgLoad (e) {
  const el = e?.target || imgEl.value
  if (!el) return
  naturalW.value = el.naturalWidth || 0
  naturalH.value = el.naturalHeight || 0
  computeFitBase()
}

const imgStyle = computed(() => {
  if (baseW.value > 0 && baseH.value > 0) {
    return {
      width: `${Math.max(1, Math.round(baseW.value * scale.value))}px`,
      height: `${Math.max(1, Math.round(baseH.value * scale.value))}px`,
      maxWidth: 'none',
      maxHeight: 'none',
      transform: `translate(${tx.value}px, ${ty.value}px) rotate(${rotate.value}deg)`
    }
  }
  return {
    transform: `translate(${tx.value}px, ${ty.value}px) rotate(${rotate.value}deg) scale(${scale.value})`
  }
})

function resetTransform () {
  scale.value = 1
  rotate.value = 0
  tx.value = 0
  ty.value = 0
}

function toggleNativeSize () {
  if (naturalW.value > 0 && baseW.value > 0) {
    const nativeScale = Math.max(1, naturalW.value / baseW.value)
    if (nativeScale > 1.05 && Math.abs(scale.value - nativeScale) > 0.08) {
      scale.value = Math.min(maxScale.value, Math.round(nativeScale * 100) / 100)
      tx.value = 0
      ty.value = 0
      return
    }
  }
  resetTransform()
}

function close () {
  emit('update:visible', false)
}

function setIndex (i) {
  if (i === props.index || i < 0 || i >= props.list.length) return
  emit('update:index', i)
}

function prev () {
  if (props.list.length < 2) return
  setIndex((props.index - 1 + props.list.length) % props.list.length)
}

function next () {
  if (props.list.length < 2) return
  setIndex((props.index + 1) % props.list.length)
}

function scrollThumbIntoView () {
  const el = thumbEls.value?.[props.index]
  el?.scrollIntoView?.({ inline: 'center', block: 'nearest', behavior: 'smooth' })
}

// 打开：重置状态 + 锁定 body 滚动（同步段，不依赖 DOM）；焦点与缩略图定位等 nextTick
let bodyOverflowBak = ''
let bodyLocked = false
function lockBody () {
  if (bodyLocked) return
  bodyOverflowBak = document.body.style.overflow
  document.body.style.overflow = 'hidden'
  bodyLocked = true
}
function releaseBody () {
  if (bodyLocked) {
    document.body.style.overflow = bodyOverflowBak || ''
    bodyLocked = false
  }
}

watch(() => props.visible, async (v) => {
  if (v) {
    resetTransform()
    showThumbs.value = true
    lockBody()
    await nextTick()
    root.value?.focus()
    scrollThumbIntoView()
    if (imgEl.value?.complete && imgEl.value?.naturalWidth > 0) {
      onImgLoad({ target: imgEl.value })
    }
  } else {
    releaseBody()
  }
})

onBeforeUnmount(releaseBody)

// 切图：重置变换 + 清空旧尺寸等待新图 @load + 缩略图居中 + 预加载下一张
watch(() => props.index, () => {
  naturalW.value = 0
  naturalH.value = 0
  baseW.value = 0
  baseH.value = 0
  resetTransform()
  nextTick(scrollThumbIntoView)
  const nl = props.list[(props.index + 1) % props.list.length]
  if (nl && nl !== current.value && typeof Image !== 'undefined') {
    const im = new Image()
    im.src = nl
  }
})

// ---- 滚轮缩放：以鼠标位置为锚 ----
// t' = t + (1-k)·(M - C - t)，k = s'/s —— 旋转矩阵与各向同性缩放可交换，任意旋转角下成立
function onWheel (e) {
  if (!current.value) return
  const factor = Math.exp(-e.deltaY * 0.0015)
  const ns = Math.min(maxScale.value, Math.max(MIN_SCALE, scale.value * factor))
  if (ns === scale.value) return
  const st = stage.value
  const k = ns / scale.value
  if (st) {
    const rect = st.getBoundingClientRect()
    const cx = rect.left + rect.width / 2
    const cy = rect.top + rect.height / 2
    const ux = e.clientX - cx - tx.value
    const uy = e.clientY - cy - ty.value
    tx.value += (1 - k) * ux
    ty.value += (1 - k) * uy
  }
  scale.value = ns
}

// ---- 拖拽平移（pointer capture；位移阈值判定「拖拽 vs 点击」） ----
let dragStart = null
let moved = false
let lastDragMoved = false

function onPointerDown (e) {
  if (e.button !== 0 || !current.value) return
  dragStart = { x: e.clientX, y: e.clientY, tx: tx.value, ty: ty.value }
  moved = false
  dragging.value = true
  try { stage.value?.setPointerCapture(e.pointerId) } catch { /* WebView2/旧内核兜底：无 capture 也可拖 */ }
}

function onPointerMove (e) {
  if (!dragStart) return
  const dx = e.clientX - dragStart.x
  const dy = e.clientY - dragStart.y
  if (!moved && (Math.abs(dx) > 4 || Math.abs(dy) > 4)) moved = true
  if (moved) {
    tx.value = dragStart.tx + dx
    ty.value = dragStart.ty + dy
  }
}

function onPointerUp (e) {
  if (!dragStart) return
  try { stage.value?.releasePointerCapture(e.pointerId) } catch { /* 同上 */ }
  lastDragMoved = moved
  dragStart = null
  dragging.value = false
}

// 点击：拖拽过不关闭；点图片不关闭；点空白关闭
function onStageClick (e) {
  if (lastDragMoved) { lastDragMoved = false; return }
  if (e.target?.closest?.('.iv-img')) return
  close()
}

// ---- 按钮缩放 + 双击放大/还原 + 移动端双指捏合缩放（兼容无滚轮触控板/平板/微信等内置浏览器） ----
function zoomIn () {
  if (!current.value) return
  scale.value = Math.min(maxScale.value, Math.round(scale.value * 1.25 * 100) / 100)
}

function zoomOut () {
  if (!current.value) return
  scale.value = Math.max(MIN_SCALE, Math.round((scale.value / 1.25) * 100) / 100)
}

function toggleZoom () {
  if (!current.value) return
  if (Math.abs(scale.value - 1) > 0.05) {
    scale.value = 1
    tx.value = 0
    ty.value = 0
  } else {
    const target = naturalW.value > 0 && baseW.value > 0
      ? Math.max(2, Math.round((naturalW.value / baseW.value) * 100) / 100)
      : 2
    scale.value = Math.min(maxScale.value, target)
  }
}

let pinchStartDist = 0
let pinchStartScale = 1

function touchDist (touches) {
  const dx = touches[0].clientX - touches[1].clientX
  const dy = touches[0].clientY - touches[1].clientY
  return Math.hypot(dx, dy)
}

function onTouchStart (e) {
  if (e.touches && e.touches.length === 2) {
    dragStart = null
    dragging.value = false
    pinchStartDist = touchDist(e.touches)
    pinchStartScale = scale.value
  }
}

function onTouchMove (e) {
  if (e.touches && e.touches.length === 2 && pinchStartDist > 0) {
    e.preventDefault()
    const d = touchDist(e.touches)
    if (d > 0) {
      scale.value = Math.min(maxScale.value, Math.max(MIN_SCALE, pinchStartScale * (d / pinchStartDist)))
    }
  }
}

function onTouchEnd (e) {
  if (!e.touches || e.touches.length < 2) {
    pinchStartDist = 0
  }
}

// ---- 旋转：90° 步进；旋转后重置平移，超出舞台则自动缩到适屏 ----
function rotateLeft () { applyRotate((rotate.value + 270) % 360) }
function rotateRight () { applyRotate((rotate.value + 90) % 360) }

function applyRotate (r) {
  rotate.value = r
  tx.value = 0
  ty.value = 0
  const st = stage.value
  const img = imgEl.value
  if (!st || !img) return
  const w = img.offsetWidth
  const h = img.offsetHeight
  if (!w || !h) return
  // 90°/270° 时视觉包围盒宽高互换
  const rw = r % 180 === 0 ? w : h
  const rh = r % 180 === 0 ? h : w
  const fit = Math.min(st.clientWidth / rw, st.clientHeight / rh)
  if (fit < scale.value) scale.value = Math.max(MIN_SCALE, fit)
}

// ---- 下载（同源直下；文件名 = 笔记标题-序号.扩展名） ----
function download () {
  const url = current.value
  if (!url) return
  const ext = /\.([a-zA-Z0-9]+)(?:[?#]|$)/.exec(url)?.[1] || 'png'
  const safeTitle = (props.title || '图片').replace(/[\\/:*?"<>|\s]+/g, '_').slice(0, 40)
  const a = document.createElement('a')
  a.href = url
  a.download = `${safeTitle}-${props.index + 1}.${ext}`
  document.body.appendChild(a)
  a.click()
  a.remove()
}

// 供组件测试断言（生产代码勿依赖）
defineExpose({ scale, rotate, tx, ty, showThumbs, baseW, baseH, zoomIn, zoomOut, toggleZoom, toggleNativeSize, resetTransform })
</script>

<style scoped>
.image-viewer {
  position: fixed;
  inset: 0;
  width: 100vw;
  height: 100vh;
  height: 100dvh;
  z-index: 3000;
  background: rgba(0, 0, 0, 0.92);
  outline: none;
  user-select: none;
  overflow: hidden;
}

/* 主图舞台 */
.iv-stage {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 64px 88px;
  cursor: zoom-out;
  touch-action: none;
}
.iv-stage.dragging { cursor: grabbing; }

.iv-img {
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
  cursor: grab;
  border-radius: 4px;
  transform-origin: center center;
  -webkit-user-drag: none;
  user-select: none;
}
.iv-stage.dragging .iv-img { cursor: grabbing; }

/* 右上角工具栏 */
.iv-toolbar {
  position: absolute;
  top: 16px;
  right: 20px;
  display: flex;
  gap: 10px;
  z-index: 2;
}
.iv-btn {
  width: 40px;
  height: 40px;
  padding: 0;
  border: none;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.14);
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: background 0.15s ease;
}
.iv-btn:hover { background: rgba(255, 255, 255, 0.3); }
.iv-btn.is-active { background: rgba(255, 255, 255, 0.34); }
.iv-reset-txt { font-size: 12px; font-weight: 600; letter-spacing: -0.02em; }

/* 左右切换 */
.iv-nav {
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
  width: 48px;
  height: 48px;
  padding: 0;
  border: none;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.12);
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  z-index: 2;
  transition: background 0.15s ease;
}
.iv-nav:hover { background: rgba(255, 255, 255, 0.3); }
.iv-nav-prev { left: 20px; }
.iv-nav-next { right: 20px; }

/* 底部缩略图条 */
.iv-thumbs {
  position: absolute;
  left: 50%;
  bottom: 16px;
  transform: translateX(-50%);
  max-width: min(92vw, 900px);
  display: flex;
  gap: 8px;
  padding: 8px 10px;
  background: rgba(0, 0, 0, 0.55);
  border-radius: 10px;
  overflow-x: auto;
  z-index: 2;
}
.iv-thumb {
  width: 64px;
  height: 64px;
  object-fit: cover;
  border-radius: 6px;
  border: 2px solid transparent;
  opacity: 0.55;
  cursor: pointer;
  flex: 0 0 auto;
  transition: opacity 0.15s ease, border-color 0.15s ease;
}
.iv-thumb:hover { opacity: 0.85; }
.iv-thumb.is-active { opacity: 1; border-color: #fff; }

/* 窄屏适配 */
@media (max-width: 640px) {
  .iv-stage { padding: 56px 12px; }
  .iv-toolbar { top: 10px; right: 10px; gap: 6px; }
  .iv-btn { width: 36px; height: 36px; }
  .iv-nav { width: 40px; height: 40px; }
  .iv-nav-prev { left: 8px; }
  .iv-nav-next { right: 8px; }
  .iv-thumbs { max-width: 94vw; bottom: 10px; gap: 6px; }
  .iv-thumb { width: 48px; height: 48px; }
}
</style>
