<template>
  <div class="sn-prev-fallback">
    <div
      class="sn-pf-icon"
      :data-att-cat="category"
      v-html="iconSvg"
    />
    <h3
      class="sn-pf-name"
      :title="attachment.name"
    >
      {{ attachment.name }}
    </h3>
    <div class="sn-pf-meta">
      <span class="sn-pf-badge">{{ typeLabel }}</span>
      <span>{{ formattedSize }}</span>
      <span
        v-if="attachment.mime"
        class="sn-pf-mime"
      >{{ attachment.mime }}</span>
    </div>
    <p class="sn-pf-reason">
      {{ reason || '当前格式暂不支持在线只读预览，请下载原文件到本地查看。' }}
    </p>
    <el-button
      type="primary"
      class="sn-pf-download-btn"
      @click="$emit('download')"
    >
      <span
        class="sn-pf-btn-ic"
        v-html="ATTACHMENT_ACTION_ICONS.download"
      />
      <span>下载原文件</span>
    </el-button>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import {
  getAttachmentCategory,
  getAttachmentIconSvg,
  getAttachmentTypeLabel,
  formatAttachmentSize,
  ATTACHMENT_ACTION_ICONS
} from '@/utils/attachments'

const props = defineProps({
  attachment: { type: Object, required: true },
  reason: { type: String, default: '' }
})

defineEmits(['download'])

const category = computed(() => getAttachmentCategory(props.attachment?.ext))
const iconSvg = computed(() => getAttachmentIconSvg(props.attachment?.ext))
const typeLabel = computed(() => getAttachmentTypeLabel(props.attachment?.ext))
const formattedSize = computed(() => formatAttachmentSize(props.attachment?.size))
</script>

<style scoped>
.sn-prev-fallback {
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 32px 24px;
  text-align: center;
  gap: 12px;
}

.sn-pf-icon {
  width: 60px;
  height: 60px;
  border-radius: 14px;
  background: var(--bg-secondary, #f6f8fd);
  border: 1px solid var(--border-color, #e6ecf4);
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-secondary, #475569);
}

.sn-pf-icon :deep(svg) {
  width: 30px;
  height: 30px;
}

.sn-pf-name {
  margin: 0;
  max-width: min(520px, 90%);
  font-size: 16px;
  font-weight: 600;
  color: var(--text-primary, #0f172a);
  word-break: break-all;
}

.sn-pf-meta {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 12.5px;
  color: var(--text-muted, #5b6b82);
}

.sn-pf-badge {
  padding: 2px 8px;
  border-radius: 4px;
  background: var(--bg-tertiary, #eef2f8);
  color: var(--text-secondary, #475569);
  font-weight: 600;
  font-size: 11.5px;
}

.sn-pf-mime {
  font-family: var(--font-code, monospace);
  font-size: 11.5px;
}

.sn-pf-reason {
  margin: 4px 0 8px;
  max-width: 460px;
  font-size: 13.5px;
  line-height: 1.6;
  color: var(--text-secondary, #475569);
}

.sn-pf-download-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.sn-pf-btn-ic {
  display: inline-flex;
  align-items: center;
  margin-right: 4px;
}
</style>
