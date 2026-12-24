<template>
  <Teleport to="body">
    <section
      v-if="tasks.length > 0"
      class="sn-upload-queue"
      :class="{ 'is-collapsed': collapsed }"
      role="region"
      aria-label="附件上传队列"
    >
      <header class="sn-uq-header">
        <div class="sn-uq-title">
          <span
            class="sn-uq-head-ic"
            v-html="ATTACHMENT_ACTION_ICONS.paperclip"
          />
          <span>附件上传（{{ completedCount }}/{{ totalCount }}）</span>
        </div>
        <div class="sn-uq-actions">
          <button
            v-if="hasFinished"
            type="button"
            class="sn-uq-icon-btn"
            title="清空已完成"
            aria-label="清空已完成"
            @click="$emit('clear-finished')"
          >
            清空
          </button>
          <button
            type="button"
            class="sn-uq-icon-btn"
            :title="collapsed ? '展开队列' : '收起队列'"
            :aria-label="collapsed ? '展开队列' : '收起队列'"
            @click="$emit('update:collapsed', !collapsed)"
          >
            {{ collapsed ? '展开' : '收起' }}
          </button>
        </div>
      </header>

      <div
        v-show="!collapsed"
        class="sn-uq-list"
      >
        <div
          v-for="item in tasks"
          :key="item.id"
          class="sn-uq-item"
          :class="'is-' + item.status"
        >
          <span
            class="sn-uq-file-ic"
            v-html="getAttachmentIconSvg(item.ext)"
          />
          <div class="sn-uq-main">
            <div class="sn-uq-row">
              <span
                class="sn-uq-name"
                :title="item.name"
              >{{ item.name }}</span>
              <span class="sn-uq-size">{{ formatAttachmentSize(item.size) }}</span>
            </div>

            <div
              v-if="item.status === 'uploading' || item.status === 'queued'"
              class="sn-uq-progress-track"
            >
              <div
                class="sn-uq-progress-bar"
                :style="{ width: `${item.progress}%` }"
              />
            </div>

            <div class="sn-uq-status-row">
              <span
                v-if="item.status === 'queued'"
                class="sn-uq-status"
              >等待上传…</span>
              <span
                v-else-if="item.status === 'uploading'"
                class="sn-uq-status"
              >上传中 {{ item.progress }}%</span>
              <span
                v-else-if="item.status === 'done'"
                class="sn-uq-status is-ok"
              >已插入当前笔记</span>
              <span
                v-else-if="item.status === 'switched'"
                class="sn-uq-status is-warn"
              >已上传（已切换笔记，未插入）</span>
              <span
                v-else-if="item.status === 'cancelled'"
                class="sn-uq-status"
              >已取消</span>
              <span
                v-else-if="item.status === 'error'"
                class="sn-uq-status is-err"
                :title="item.error"
              >{{ item.error || '上传失败' }}</span>

              <div class="sn-uq-item-ops">
                <button
                  v-if="item.status === 'queued' || item.status === 'uploading'"
                  type="button"
                  class="sn-uq-op-btn"
                  @click="$emit('cancel', item.id)"
                >
                  取消
                </button>
                <button
                  v-if="item.status === 'error' || item.status === 'cancelled'"
                  type="button"
                  class="sn-uq-op-btn is-primary"
                  @click="$emit('retry', item.id)"
                >
                  重试
                </button>
                <button
                  v-if="item.status === 'switched' && item.result"
                  type="button"
                  class="sn-uq-op-btn is-primary"
                  @click="$emit('copy-link', item)"
                >
                  复制链接
                </button>
                <button
                  v-if="item.status !== 'uploading'"
                  type="button"
                  class="sn-uq-op-btn"
                  aria-label="移除该记录"
                  @click="$emit('remove', item.id)"
                >
                  移除
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  </Teleport>
</template>

<script setup>
import { computed } from 'vue'
import {
  ATTACHMENT_ACTION_ICONS,
  getAttachmentIconSvg,
  formatAttachmentSize
} from '@/utils/attachments'

const props = defineProps({
  tasks: { type: Array, default: () => [] },
  collapsed: { type: Boolean, default: false }
})

defineEmits(['update:collapsed', 'cancel', 'retry', 'remove', 'clear-finished', 'copy-link'])

const totalCount = computed(() => props.tasks.length)
const completedCount = computed(() =>
  props.tasks.filter((t) => t.status === 'done' || t.status === 'switched').length
)
const hasFinished = computed(() =>
  props.tasks.some((t) => t.status !== 'queued' && t.status !== 'uploading')
)
</script>

<style scoped>
.sn-upload-queue {
  position: fixed;
  right: 20px;
  bottom: calc(44px + env(safe-area-inset-bottom, 0px));
  z-index: 2900;
  width: min(360px, calc(100vw - 24px));
  background: var(--bg-primary, #ffffff);
  border: 1px solid var(--border-color, #e6ecf4);
  border-radius: 10px;
  box-shadow: var(--shadow-float, 0 8px 24px rgba(15, 23, 42, 0.14));
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.sn-uq-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 9px 12px;
  background: var(--bg-secondary, #f6f8fd);
  border-bottom: 1px solid var(--border-color, #e6ecf4);
}

.sn-upload-queue.is-collapsed .sn-uq-header {
  border-bottom: none;
}

.sn-uq-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary, #0f172a);
}

.sn-uq-head-ic {
  display: inline-flex;
  color: var(--primary-color, #2563eb);
}

.sn-uq-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.sn-uq-icon-btn {
  border: none;
  background: transparent;
  color: var(--text-secondary, #475569);
  font-size: 12px;
  padding: 2px 6px;
  border-radius: 4px;
  cursor: pointer;
}

.sn-uq-icon-btn:hover {
  background: var(--bg-hover, #ebf0f9);
  color: var(--text-primary, #0f172a);
}

.sn-uq-list {
  max-height: min(44dvh, 320px);
  overflow-y: auto;
  padding: 6px 8px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.sn-uq-item {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 7px 8px;
  border-radius: 7px;
  background: var(--bg-secondary, #f6f8fd);
  border: 1px solid var(--border-light, #eef2f8);
}

.sn-uq-file-ic {
  display: inline-flex;
  margin-top: 2px;
  color: var(--text-secondary, #475569);
  flex: 0 0 auto;
}

.sn-uq-main {
  flex: 1 1 auto;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.sn-uq-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.sn-uq-name {
  font-size: 12.5px;
  font-weight: 500;
  color: var(--text-primary, #0f172a);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sn-uq-size {
  font-size: 11px;
  color: var(--text-muted, #5b6b82);
  flex: 0 0 auto;
}

.sn-uq-progress-track {
  height: 4px;
  border-radius: 999px;
  background: var(--border-color, #e6ecf4);
  overflow: hidden;
}

.sn-uq-progress-bar {
  height: 100%;
  background: var(--primary-color, #2563eb);
  transition: width 0.16s ease;
}

.sn-uq-status-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}

.sn-uq-status {
  font-size: 11.5px;
  color: var(--text-muted, #5b6b82);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sn-uq-status.is-ok {
  color: var(--success-color, #10b981);
}

.sn-uq-status.is-warn {
  color: var(--warning-color, #d97706);
}

.sn-uq-status.is-err {
  color: var(--danger-text-color, #dc2626);
}

.sn-uq-item-ops {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: 0 0 auto;
}

.sn-uq-op-btn {
  border: none;
  background: transparent;
  color: var(--text-secondary, #475569);
  font-size: 11.5px;
  padding: 2px 5px;
  border-radius: 4px;
  cursor: pointer;
}

.sn-uq-op-btn:hover {
  background: var(--bg-hover, #ebf0f9);
}

.sn-uq-op-btn.is-primary {
  color: var(--primary-color, #2563eb);
  font-weight: 500;
}

@media (max-width: 640px) {
  .sn-upload-queue {
    left: 12px;
    right: 12px;
    width: auto;
    bottom: calc(14px + env(safe-area-inset-bottom, 0px));
  }
}
</style>
