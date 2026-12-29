<template>
  <div class="sn-prev-media">
    <div
      v-if="mediaKind === 'audio'"
      class="sn-pm-audio-card"
    >
      <div
        class="sn-pm-audio-icon"
        v-html="iconSvg"
      />
      <div class="sn-pm-audio-name">
        {{ attachment.name }}
      </div>
      <audio
        class="sn-pm-audio"
        controls
        preload="metadata"
        :src="previewUrl"
        @error="onMediaError"
      />
    </div>

    <div
      v-else-if="mediaKind === 'video'"
      class="sn-pm-video-wrap"
    >
      <div class="sn-pm-video-bar">
        <span class="sn-pm-speed-label">倍速</span>
        <button
          v-for="rate in VIDEO_SPEED_OPTIONS"
          :key="rate"
          type="button"
          class="sn-pm-speed-btn"
          :class="{ 'is-active': playbackRate === rate }"
          :data-speed="String(rate)"
          @click="setPlaybackRate(rate)"
        >
          {{ rate }}X
        </button>
      </div>
      <div class="sn-pm-video-stage">
        <video
          ref="videoRef"
          class="sn-pm-video"
          controls
          controlsList="nodownload noplaybackrate"
          playsinline
          preload="metadata"
          :src="previewUrl"
          @loadedmetadata="applyPlaybackRate"
          @play="onVideoPlay"
          @error="onMediaError"
        />
      </div>
    </div>

    <div
      v-else
      class="sn-pm-image-wrap"
    >
      <div class="sn-pm-img-bar">
        <button
          type="button"
          class="sn-pm-btn"
          title="缩小"
          @click="zoomOut"
        >
          -
        </button>
        <span class="sn-pm-zoom-val">{{ Math.round(scale * 100) }}%</span>
        <button
          type="button"
          class="sn-pm-btn"
          title="放大"
          @click="zoomIn"
        >
          +
        </button>
        <button
          type="button"
          class="sn-pm-btn"
          title="适应窗口"
          @click="resetZoom"
        >
          适屏
        </button>
      </div>
      <div class="sn-pm-img-stage">
        <img
          :src="previewUrl"
          :alt="attachment.name"
          class="sn-pm-img"
          :class="{ 'is-fit': fitMode }"
          :style="fitMode ? undefined : { transform: `scale(${scale})` }"
          @error="onMediaError"
        >
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, watch } from 'vue'
import {
  VIDEO_SPEED_OPTIONS,
  getAttachmentCategory,
  getAttachmentIconSvg,
  toAttachmentPreviewUrl,
  pauseOtherVideos
} from '@/utils/attachments'

const props = defineProps({
  attachment: { type: Object, required: true }
})

const emit = defineEmits(['fallback'])

const videoRef = ref(null)
const playbackRate = ref(1)
const scale = ref(1)
const fitMode = ref(true)

const mediaKind = computed(() => getAttachmentCategory(props.attachment?.ext))
const iconSvg = computed(() => getAttachmentIconSvg(props.attachment?.ext))
const previewUrl = computed(() => toAttachmentPreviewUrl(props.attachment?.src))

watch(() => props.attachment?.src, () => {
  scale.value = 1
  fitMode.value = true
  playbackRate.value = 1
})

function applyPlaybackRate() {
  if (!videoRef.value) return
  try { videoRef.value.playbackRate = playbackRate.value } catch { /* ignore */ }
}

function setPlaybackRate(rate) {
  playbackRate.value = rate
  applyPlaybackRate()
}

function onVideoPlay() {
  applyPlaybackRate()
  pauseOtherVideos(videoRef.value)
}

function zoomIn() {
  fitMode.value = false
  scale.value = Math.min(4, Number((scale.value + 0.25).toFixed(2)))
}

function zoomOut() {
  fitMode.value = false
  scale.value = Math.max(0.25, Number((scale.value - 0.25).toFixed(2)))
}

function resetZoom() {
  scale.value = 1
  fitMode.value = true
}

function onMediaError() {
  const msg = mediaKind.value === 'image'
    ? '图片加载失败或格式不受浏览器支持，请下载原文件查看。'
    : '当前浏览器无法解码该音视频编码格式，请下载后使用本地播放器打开。'
  emit('fallback', msg)
}
</script>

<style scoped>
.sn-prev-media {
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  background: var(--bg-secondary, #f6f8fd);
  overflow: hidden;
}

.sn-pm-audio-card {
  width: min(480px, 92%);
  padding: 28px 24px;
  border-radius: 12px;
  background: var(--bg-primary, #ffffff);
  border: 1px solid var(--border-color, #e6ecf4);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 16px;
}

.sn-pm-audio-icon {
  width: 54px;
  height: 54px;
  border-radius: 50%;
  background: var(--primary-light, #eff5ff);
  color: var(--primary-color, #2563eb);
  display: flex;
  align-items: center;
  justify-content: center;
}

.sn-pm-audio-icon :deep(svg) {
  width: 26px;
  height: 26px;
}

.sn-pm-audio-name {
  font-size: 14px;
  font-weight: 600;
  color: var(--text-primary, #0f172a);
  text-align: center;
  word-break: break-all;
}

.sn-pm-audio {
  width: 100%;
}

.sn-pm-video-wrap {
  width: 100%;
  height: 100%;
  display: flex;
  flex-direction: column;
  background: #0b0f19;
}

.sn-pm-video-bar {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  padding: 8px 14px;
  background: rgba(15, 23, 42, 0.9);
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
  flex-shrink: 0;
}

.sn-pm-speed-label {
  font-size: 12px;
  color: #94a3b8;
  margin-right: 2px;
}

.sn-pm-speed-btn {
  height: 24px;
  padding: 0 8px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  border-radius: 5px;
  background: transparent;
  color: #e2e8f0;
  font-size: 12px;
  cursor: pointer;
}

.sn-pm-speed-btn:hover {
  background: rgba(255, 255, 255, 0.14);
}

.sn-pm-speed-btn.is-active {
  background: var(--primary-color, #2563eb);
  border-color: var(--primary-color, #2563eb);
  color: #ffffff;
  font-weight: 600;
}

.sn-pm-video-stage {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.sn-pm-video {
  max-width: 100%;
  max-height: 100%;
  border-radius: 6px;
  outline: none;
}

.sn-pm-image-wrap {
  width: 100%;
  height: 100%;
  display: flex;
  flex-direction: column;
}

.sn-pm-img-bar {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--border-color, #e6ecf4);
  background: var(--bg-primary, #ffffff);
  flex-shrink: 0;
}

.sn-pm-btn {
  min-width: 30px;
  min-height: 28px;
  height: auto;
  padding: 4px 8px;
  line-height: 1.25;
  white-space: nowrap;
  border: 1px solid var(--border-color, #e6ecf4);
  border-radius: 5px;
  background: var(--bg-primary, #ffffff);
  color: var(--text-primary, #0f172a);
  font-size: 12.5px;
  cursor: pointer;
}

.sn-pm-btn:hover {
  background: var(--bg-hover, #ebf0f9);
}

.sn-pm-zoom-val {
  min-width: 46px;
  text-align: center;
  font-size: 12px;
  color: var(--text-secondary, #475569);
}

.sn-pm-img-stage {
  flex: 1;
  overflow: auto;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.sn-pm-img {
  transform-origin: center center;
  transition: transform 0.12s ease;
  border-radius: 4px;
}

.sn-pm-img.is-fit {
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
}
</style>
