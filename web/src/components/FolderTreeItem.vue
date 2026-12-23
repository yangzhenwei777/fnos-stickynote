<template>
  <div class="sb-tree-node">
    <div
      class="sb-folder-item"
      :class="{
        active: isNotesRoute && !activeTag && activeFolderId === node.id,
        'is-level-1': node.depth === 1,
        'context-active': contextTargetId === node.id,
        'drag-drop-target': dragOverFolderId === node.id
      }"
      :data-drop-folder-id="String(node.id)"
      :style="{ paddingLeft: (8 + (node.depth - 1) * 12) + 'px' }"
      @click="onRowClick"
      @contextmenu.prevent.stop="$emit('contextmenu', $event, node)"
    >
      <button
        v-if="hasChildren && !isLocked"
        class="sb-tree-toggle"
        :title="isExpanded ? '收起子文件夹' : '展开子文件夹'"
        :aria-label="isExpanded ? '收起子文件夹' : '展开子文件夹'"
        @click.stop="folderStore.toggleFolderExpand(node.id)"
      >
        <el-icon
          class="sb-tree-caret"
          :class="{ open: isExpanded }"
        >
          <CaretRight />
        </el-icon>
      </button>
      <span
        v-else
        class="sb-tree-spacer"
        aria-hidden="true"
      />
      <el-icon class="sb-folder-icon">
        <Lock v-if="isLocked" />
        <Folder v-else />
      </el-icon>
      <span
        class="sb-folder-name"
        :title="node.breadcrumb || node.name"
      >{{ node.name }}</span>
      <button
        type="button"
        class="sb-more-btn sb-folder-more"
        title="文件夹选项"
        aria-label="文件夹选项"
        @click.stop="$emit('more', $event, node)"
      >
        <el-icon><MoreFilled /></el-icon>
      </button>
      <span
        v-if="isHinted(node.id)"
        class="sb-folder-dot"
        aria-hidden="true"
      />
    </div>
    <div
      v-if="hasChildren && !isLocked && isExpanded"
      class="sb-tree-children"
    >
      <FolderTreeItem
        v-for="child in node.children"
        :key="child.id"
        :node="child"
        :active-folder-id="activeFolderId"
        :active-tag="activeTag"
        :is-notes-route="isNotesRoute"
        :is-hinted="isHinted"
        :context-target-id="contextTargetId"
        :drag-over-folder-id="dragOverFolderId"
        @select="$emit('select', $event)"
        @more="(ev, f) => $emit('more', ev, f)"
        @contextmenu="(ev, f) => $emit('contextmenu', ev, f)"
      />
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { Folder, CaretRight, MoreFilled, Lock } from '@element-plus/icons-vue'
import { useFolderStore } from '@/stores/folder'

defineOptions({ name: 'FolderTreeItem' })

const props = defineProps({
  node: { type: Object, required: true },
  activeFolderId: { type: [String, Number], default: 'all' },
  activeTag: { type: String, default: '' },
  isNotesRoute: { type: Boolean, default: false },
  isHinted: { type: Function, default: () => false },
  contextTargetId: { type: Number, default: null },
  dragOverFolderId: { type: [String, Number], default: null }
})

const emit = defineEmits(['select', 'more', 'contextmenu'])

const folderStore = useFolderStore()
const hasChildren = computed(() => Array.isArray(props.node.children) && props.node.children.length > 0)
const isLocked = computed(() => folderStore.isFolderLocked(props.node))
const isExpanded = computed(() => folderStore.isFolderExpanded(props.node.id))

// v2.7.7-1：点击含子文件夹且未锁定的文件夹整行：
// - 折叠态 → 选中该文件夹并自动展开下级子文件夹；
// - 展开态 → 仅选中该文件夹，保持展开不折叠（仅点击左侧折叠箭头才折叠）。
// 左侧箭头按钮仍 @click.stop 仅做展开/折叠，不切换当前已选中的文件夹。
function onRowClick () {
  if (hasChildren.value && !isLocked.value && !isExpanded.value) {
    folderStore.expandFolder(props.node.id)
  }
  emit('select', props.node.id)
}
</script>

<style scoped>
.sb-tree-node {
  display: flex;
  flex-direction: column;
  flex-shrink: 0;
}

.sb-tree-children {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-top: 2px;
  flex-shrink: 0;
}

.sb-folder-item {
  display: flex;
  align-items: center;
  gap: 5px;
  height: 32px;
  padding-right: 6px;
  border-radius: var(--radius-md);
  cursor: pointer;
  color: var(--text-secondary);
  font-size: 13.5px;
  min-width: 0;
  flex-shrink: 0;
  transition: background-color 0.15s, box-shadow 0.15s;
}

.sb-folder-item:hover {
  background: var(--bg-hover);
}

.sb-folder-item.active {
  background: var(--primary-tint);
  color: var(--primary-ink);
  font-weight: 600;
}

.sb-folder-item.context-active {
  box-shadow: inset 0 0 0 1.5px var(--primary-color);
  background: var(--bg-hover);
}

.sb-folder-item.drag-drop-target {
  box-shadow: inset 0 0 0 1.5px var(--primary-color);
  background: var(--primary-tint);
  color: var(--primary-ink);
}

.sb-tree-toggle {
  width: 16px;
  height: 22px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 4px;
  cursor: pointer;
  flex-shrink: 0;
}

.sb-tree-toggle:hover {
  background: var(--bg-tertiary, rgba(0, 0, 0, 0.05));
  color: var(--text-primary);
}

.sb-tree-caret {
  font-size: 11px;
  transition: transform 0.16s ease;
}

.sb-tree-caret.open {
  transform: rotate(90deg);
}

.sb-tree-spacer {
  width: 16px;
  flex-shrink: 0;
}

.sb-folder-icon {
  font-size: 15px;
  flex-shrink: 0;
  opacity: 0.85;
}

.sb-folder-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* v2.7.7-1：左侧一级文件夹名称加粗以突出层级，其余状态与样式不变 */
.sb-folder-item.is-level-1 .sb-folder-name {
  font-weight: 600;
}

.sb-folder-more {
  flex-shrink: 0;
  opacity: 0;
  transition: opacity 0.15s;
}

.sb-folder-item:hover .sb-folder-more,
.sb-folder-item:focus-within .sb-folder-more,
.sb-folder-item.active .sb-folder-more,
.sb-folder-item.context-active .sb-folder-more {
  opacity: 1;
}

.sb-more-btn {
  width: 24px;
  height: 24px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.sb-more-btn:hover {
  background: var(--bg-tertiary, rgba(0, 0, 0, 0.06));
  color: var(--text-primary);
}

.sb-folder-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--primary-color);
  flex-shrink: 0;
  margin-right: 4px;
}
</style>
