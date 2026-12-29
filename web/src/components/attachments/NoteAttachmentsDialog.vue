<template>
  <el-dialog
    :model-value="modelValue"
    :title="`当前笔记附件（${attachments.length}）`"
    width="min(92vw, 660px)"
    append-to-body
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <div
      v-if="loading"
      class="sn-nad-state"
    >
      正在加载附件列表…
    </div>
    <div
      v-else-if="!attachments.length"
      class="sn-nad-state"
    >
      当前笔记暂无附件。可在编辑时点击工具栏「插入附件」或直接粘贴/拖拽文件上传。
    </div>
    <div
      v-else
      class="sn-nad-list"
    >
      <div
        v-for="item in attachments"
        :key="item.src || item.filename"
        class="sn-nad-row"
      >
        <span
          class="sn-nad-ic"
          :data-att-cat="getAttachmentCategory(item.ext)"
          v-html="getAttachmentIconSvg(item.ext)"
        />
        <div class="sn-nad-info">
          <div
            class="sn-nad-name"
            :title="item.name"
          >
            {{ item.name }}
          </div>
          <div class="sn-nad-meta">
            <span>{{ getAttachmentTypeLabel(item.ext) }}</span>
            <span>·</span>
            <span>{{ formatAttachmentSize(item.size) }}</span>
            <template v-if="item.ref_count > 1">
              <span>·</span>
              <span>共 {{ item.ref_count }} 篇笔记引用</span>
            </template>
          </div>
        </div>
        <div class="sn-nad-ops">
          <button
            type="button"
            class="sn-nad-btn"
            @click="$emit('preview', item)"
          >
            预览
          </button>
          <button
            type="button"
            class="sn-nad-btn"
            @click="$emit('download', item)"
          >
            下载
          </button>
          <button
            v-if="editable"
            type="button"
            class="sn-nad-btn"
            title="仅从当前笔记正文移除引用，不删除磁盘文件"
            @click="$emit('remove-ref', item)"
          >
            移除引用
          </button>
          <button
            v-if="editable"
            type="button"
            class="sn-nad-btn is-danger"
            title="永久删除附件文件并移除当前笔记引用"
            @click="$emit('delete-permanent', item)"
          >
            永久删除
          </button>
        </div>
      </div>
    </div>
  </el-dialog>

  <Teleport to="body">
    <div
      v-if="readMenu?.visible && readMenu.meta"
      class="sn-ctx-menu sn-att-ctx-menu sn-att-read-menu"
      :style="{ left: `${readMenu.left}px`, top: `${readMenu.top}px` }"
      role="menu"
      @mousedown.stop
    >
      <button
        v-if="editable && isVideoAttachmentExt(readMenu.meta.ext)"
        type="button"
        class="sn-ctx-item"
        role="menuitem"
        @click="$emit('menu-action', readMenu.meta.display === 'block' ? 'collapse' : 'expand')"
      >
        {{ readMenu.meta.display === 'block' ? '收起为胶囊' : '平铺展示' }}
      </button>
      <button
        type="button"
        class="sn-ctx-item"
        role="menuitem"
        @click="$emit('menu-action', 'preview')"
      >
        打开预览
      </button>
      <button
        type="button"
        class="sn-ctx-item"
        role="menuitem"
        @click="$emit('menu-action', 'copy-name')"
      >
        复制文件名
      </button>
      <button
        type="button"
        class="sn-ctx-item"
        role="menuitem"
        @click="$emit('menu-action', 'copy-link')"
      >
        复制附件链接
      </button>
      <button
        type="button"
        class="sn-ctx-item"
        role="menuitem"
        @click="$emit('menu-action', 'details')"
      >
        文件详情
      </button>
      <div class="sn-ctx-divider" />
      <button
        type="button"
        class="sn-ctx-item"
        role="menuitem"
        @click="$emit('menu-action', 'remove-ref')"
      >
        移除附件引用
      </button>
      <button
        type="button"
        class="sn-ctx-item danger"
        role="menuitem"
        @click="$emit('menu-action', 'delete-permanent')"
      >
        永久删除附件
      </button>
    </div>
  </Teleport>
</template>

<script setup>
import {
  isVideoAttachmentExt,
  getAttachmentCategory,
  getAttachmentIconSvg,
  getAttachmentTypeLabel,
  formatAttachmentSize
} from '@/utils/attachments'

defineProps({
  modelValue: { type: Boolean, default: false },
  attachments: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  editable: { type: Boolean, default: true },
  readMenu: { type: Object, default: null }
})

defineEmits(['update:modelValue', 'preview', 'download', 'remove-ref', 'delete-permanent', 'menu-action'])
</script>

<style scoped>
.sn-nad-state {
  padding: 28px 12px;
  text-align: center;
  font-size: 13.5px;
  color: var(--text-muted, #5b6b82);
}

.sn-nad-list {
  max-height: min(60dvh, 460px);
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.sn-nad-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border-radius: 8px;
  border: 1px solid var(--border-color, #e6ecf4);
  background: var(--bg-secondary, #f6f8fd);
}

.sn-nad-ic {
  width: 32px;
  height: 32px;
  border-radius: 7px;
  background: var(--bg-primary, #ffffff);
  border: 1px solid var(--border-light, #eef2f8);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  color: var(--text-secondary, #475569);
}

.sn-nad-ic :deep(svg) {
  width: 17px;
  height: 17px;
}

.sn-nad-info {
  flex: 1 1 auto;
  min-width: 0;
}

.sn-nad-name {
  font-size: 13.5px;
  font-weight: 500;
  color: var(--text-primary, #0f172a);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sn-nad-meta {
  display: flex;
  align-items: center;
  gap: 5px;
  margin-top: 2px;
  font-size: 12px;
  color: var(--text-muted, #5b6b82);
}

.sn-nad-ops {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: 0 0 auto;
  flex-wrap: wrap;
}

.sn-nad-btn {
  min-height: 26px;
  height: auto;
  padding: 3px 8px;
  line-height: 1.25;
  white-space: nowrap;
  border: 1px solid var(--border-color, #e6ecf4);
  border-radius: 5px;
  background: var(--bg-primary, #ffffff);
  color: var(--text-secondary, #475569);
  font-size: 12px;
  cursor: pointer;
}

.sn-nad-btn:hover {
  border-color: var(--primary-color, #2563eb);
  color: var(--primary-color, #2563eb);
}

.sn-nad-btn.is-danger {
  color: var(--danger-text-color, #dc2626);
}

.sn-nad-btn.is-danger:hover {
  border-color: var(--danger-text-color, #dc2626);
  background: rgba(220, 38, 38, 0.08);
}

@media (max-width: 640px) {
  .sn-nad-row {
    flex-wrap: wrap;
  }

  .sn-nad-ops {
    width: 100%;
    justify-content: flex-end;
  }
}
</style>
