<template>
  <!-- 单一持久 <node-view-wrapper> 根节点：确保 ProseMirror 持有的 nodeView.dom 在平铺↔胶囊切换时永不被替换 -->
  <node-view-wrapper
    as="span"
    :class="isVideoTiled ? 'sn-att-video-node-wrap' : ['sn-att-node-wrap', 'sn-att-pill', { 'is-selected': selected }]"
    :data-att-cat="category"
    data-type="attachment"
    :data-attachment-src="meta.src"
    :data-attachment-name="meta.name"
    :data-attachment-size="String(meta.size)"
    :data-attachment-ext="meta.ext"
    :data-attachment-mime="meta.mime"
    :data-attachment-display="isVideoTiled ? 'block' : undefined"
    :data-attachment-width="isVideoTiled && meta.width ? String(meta.width) : undefined"
    :role="isVideoTiled ? undefined : 'button'"
    :tabindex="isVideoTiled ? undefined : 0"
    :title="isVideoTiled ? undefined : `${meta.name} (${formattedSize}) — 点击预览`"
    contenteditable="false"
    @click="onWrapperClick"
    @keydown.enter="onWrapperKeydown"
    @keydown.space="onWrapperKeydown"
  >
    <!-- 视频平铺播放模式（display === 'block'） -->
    <AttachmentVideoCard
      v-if="isVideoTiled"
      :meta="meta"
      :selected="selected"
      :editable="true"
      @action="runAction"
      @resize="onVideoResize"
    />

    <!-- 紧凑单行胶囊模式（固定 26px 高，不撑高 32px 行盒） -->
    <template v-else>
      <span
        class="sn-att-icon"
        v-html="iconSvg"
      />
      <span class="sn-att-name">{{ meta.name }}</span>
      <span class="sn-att-meta">· {{ formattedSize }}</span>
      <button
        type="button"
        class="sn-att-btn sn-att-dl"
        title="下载附件"
        :aria-label="`下载 ${meta.name}`"
        @mousedown.prevent.stop
        @click.stop="onDownload"
      >
        <span v-html="ATTACHMENT_ACTION_ICONS.download" />
      </button>
      <button
        ref="moreBtnRef"
        type="button"
        class="sn-att-btn sn-att-more"
        title="更多操作"
        :aria-label="`${meta.name} 更多操作`"
        @mousedown.prevent.stop
        @click.stop="toggleMenu"
      >
        <span v-html="ATTACHMENT_ACTION_ICONS.more" />
      </button>

      <Teleport to="body">
        <div
          v-if="menuOpen"
          ref="menuRef"
          class="sn-ctx-menu sn-att-ctx-menu"
          :style="menuStyle"
          role="menu"
          @mousedown.stop
        >
          <button
            v-if="isVideo"
            type="button"
            class="sn-ctx-item"
            role="menuitem"
            @click="runAction('expand')"
          >
            平铺展示
          </button>
          <button
            type="button"
            class="sn-ctx-item"
            role="menuitem"
            @click="runAction('preview')"
          >
            打开预览
          </button>
          <button
            type="button"
            class="sn-ctx-item"
            role="menuitem"
            @click="runAction('copy-name')"
          >
            复制文件名
          </button>
          <button
            type="button"
            class="sn-ctx-item"
            role="menuitem"
            @click="runAction('copy-link')"
          >
            复制附件链接
          </button>
          <button
            type="button"
            class="sn-ctx-item"
            role="menuitem"
            @click="runAction('details')"
          >
            文件详情
          </button>
          <div class="sn-ctx-divider" />
          <button
            type="button"
            class="sn-ctx-item"
            role="menuitem"
            @click="runAction('remove-ref')"
          >
            移除附件引用
          </button>
          <button
            type="button"
            class="sn-ctx-item danger"
            role="menuitem"
            @click="runAction('delete-permanent')"
          >
            永久删除附件
          </button>
        </div>
      </Teleport>
    </template>
  </node-view-wrapper>
</template>

<script setup>
import { ref, computed, inject, onBeforeUnmount } from 'vue'
import { NodeViewWrapper, nodeViewProps } from '@tiptap/vue-3'
import AttachmentVideoCard from './AttachmentVideoCard.vue'
import {
  normalizeAttachmentMeta,
  normalizeAttachmentWidth,
  isVideoAttachmentExt,
  formatAttachmentSize,
  getAttachmentCategory,
  getAttachmentIconSvg,
  getAttachmentTypeLabel,
  toAttachmentDownloadUrl,
  triggerAttachmentDownload,
  ATTACHMENT_ACTION_ICONS
} from '@/utils/attachments'
import { ATTACHMENT_ACTIONS_KEY } from '@/composables/useAttachmentUploadQueue'
import { message } from '@/utils/message'

const props = defineProps(nodeViewProps)
const actions = inject(ATTACHMENT_ACTIONS_KEY, null)

const meta = computed(() => normalizeAttachmentMeta(props.node?.attrs || {}))
const isVideo = computed(() => isVideoAttachmentExt(meta.value.ext))
const isVideoTiled = computed(() => isVideo.value && meta.value.display === 'block')
const category = computed(() => getAttachmentCategory(meta.value.ext))
const iconSvg = computed(() => getAttachmentIconSvg(meta.value.ext))
const formattedSize = computed(() => formatAttachmentSize(meta.value.size))

const moreBtnRef = ref(null)
const menuRef = ref(null)
const menuOpen = ref(false)
const menuPos = ref({ left: 0, top: 0 })

const menuStyle = computed(() => ({
  left: `${menuPos.value.left}px`,
  top: `${menuPos.value.top}px`
}))

function closeMenu() {
  if (!menuOpen.value) return
  menuOpen.value = false
  detachMenuListeners()
}

function onDocMousedown(e) {
  if (!menuOpen.value) return
  const t = e.target
  if (menuRef.value?.contains(t) || moreBtnRef.value?.contains(t)) return
  closeMenu()
}

function onDocKeydown(e) {
  if (e.key === 'Escape') closeMenu()
}

function attachMenuListeners() {
  document.addEventListener('mousedown', onDocMousedown, true)
  document.addEventListener('keydown', onDocKeydown, true)
  window.addEventListener('scroll', closeMenu, true)
}

function detachMenuListeners() {
  document.removeEventListener('mousedown', onDocMousedown, true)
  document.removeEventListener('keydown', onDocKeydown, true)
  window.removeEventListener('scroll', closeMenu, true)
}

onBeforeUnmount(detachMenuListeners)

function toggleMenu() {
  if (menuOpen.value) {
    closeMenu()
    return
  }
  const rect = moreBtnRef.value?.getBoundingClientRect()
  const vw = window.innerWidth || 1024
  const vh = window.innerHeight || 768
  const menuW = 168
  const menuH = isVideo.value ? 260 : 228
  const left = rect ? Math.min(Math.max(8, rect.right - menuW), vw - menuW - 8) : 16
  const top = rect
    ? (rect.bottom + menuH + 8 > vh ? Math.max(8, rect.top - menuH - 4) : rect.bottom + 4)
    : 16
  menuPos.value = { left: Math.round(left), top: Math.round(top) }
  menuOpen.value = true
  attachMenuListeners()
}

function openPreview() {
  if (typeof actions?.openPreview === 'function') {
    actions.openPreview(meta.value)
  } else {
    triggerAttachmentDownload(meta.value.src, meta.value.name)
  }
}

function onWrapperClick(e) {
  if (isVideoTiled.value) return
  if (!(e.target instanceof Element)) return
  if (e.currentTarget instanceof Element && !e.currentTarget.contains(e.target)) return
  if (e.target.closest('.sn-att-btn, .sn-vid-card, .sn-ctx-menu')) return
  openPreview()
}

function onWrapperKeydown(e) {
  if (isVideoTiled.value) return
  e.preventDefault()
  openPreview()
}

function onDownload() {
  triggerAttachmentDownload(meta.value.src, meta.value.name)
}

function onVideoResize(widthPx) {
  const safeW = widthPx === null ? null : normalizeAttachmentWidth(widthPx)
  props.updateAttributes?.({ width: safeW })
}

async function copyText(val, okMsg) {
  try {
    if (navigator?.clipboard?.writeText) {
      await navigator.clipboard.writeText(val)
      message.success(okMsg)
      return
    }
  } catch { /* fallback */ }
  message.info(val)
}

async function runAction(cmd) {
  closeMenu()
  const m = meta.value
  if (cmd === 'collapse') {
    props.updateAttributes?.({ display: 'inline' })
    return
  }
  if (cmd === 'expand') {
    props.updateAttributes?.({ display: 'block' })
    return
  }
  if (cmd === 'preview') {
    openPreview()
    return
  }
  if (cmd === 'copy-name') {
    await copyText(m.name, '文件名已复制')
    return
  }
  if (cmd === 'copy-link') {
    const dlUrl = toAttachmentDownloadUrl(m.src)
    const full = dlUrl.startsWith('/') && typeof window !== 'undefined'
      ? `${window.location.origin}${dlUrl}`
      : dlUrl
    await copyText(full, '附件链接已复制')
    return
  }
  if (cmd === 'details') {
    ElMessageBox.alert(
      `文件名：${m.name}\n类型：${getAttachmentTypeLabel(m.ext)} (${m.mime})\n大小：${formatAttachmentSize(m.size)}\n存储路径：${m.src}`,
      '附件详情',
      { confirmButtonText: '关闭' }
    ).catch(() => {})
    return
  }
  if (cmd === 'remove-ref') {
    props.deleteNode?.()
    message.info('已移除附件引用（文件仍保留在服务器）')
    return
  }
  if (cmd === 'delete-permanent') {
    if (typeof actions?.permanentDeleteAttachment === 'function') {
      const deleted = await actions.permanentDeleteAttachment(m)
      if (deleted) props.deleteNode?.()
    } else {
      props.deleteNode?.()
    }
  }
}
</script>
