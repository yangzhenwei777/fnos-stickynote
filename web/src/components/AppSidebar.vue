<template>
  <!-- v21.86 左侧菜单栏（PC 端常驻，移动端由 MainLayout 隐藏）。
       展开态：LOGO/全部笔记/文件夹(含子列表)/回收站 + 暗色切换 + 用户菜单；
       收起态：仅图标列；用户菜单收起态仍可弹出。右缘 DragResizer 拖动自定义宽度。 -->
  <aside
    class="app-sidebar"
    :class="{ collapsed }"
    :style="collapsed ? undefined : { width: width + 'px' }"
  >
    <!-- 顶部：LOGO + 便签 + 收起箭头 -->
    <div class="sb-top">
      <div
        class="sb-logo"
        :title="collapsed ? 'Sticky note' : ''"
        @click="goHome"
      >
        <!-- 2.6.4：左上图标换应用图标（原 Element 线型 Document 图标） -->
        <img
          class="sb-logo-icon-img"
          :src="appIconUrl"
          alt=""
        >
        <span
          v-if="!collapsed"
          class="sb-logo-text"
        >{{ config.siteTitle }}</span>
      </div>
      <button
        v-if="!collapsed"
        class="sb-collapse-btn"
        title="收起菜单"
        @click="collapsed = true"
      >
        <el-icon><ArrowLeft /></el-icon>
      </button>
    </div>

    <!-- 收起态的展开按钮 -->
    <button
      v-if="collapsed"
      class="sb-expand-btn"
      title="展开菜单"
      @click="collapsed = false"
    >
      <el-icon><ArrowRight /></el-icon>
    </button>

    <!-- 中部菜单 -->
    <nav class="sb-menu">
      <!-- 全部笔记 -->
      <div
        class="sb-item"
        :class="{ active: isNotesRoute && !activeTag && activeFolderId === 'all' }"
        :title="collapsed ? '全部笔记' : ''"
        @click="showAllNotes"
      >
        <el-icon class="sb-item-icon">
          <Files />
        </el-icon>
        <span
          v-if="!collapsed"
          class="sb-item-text"
        >全部笔记</span>
      </div>

      <!-- 文件夹（父级） -->
      <div
        class="sb-item"
        :class="{
          'active-group': !collapsed && isNotesRoute && !activeTag && activeFolderId !== 'all',
          'drag-drop-target': noteDragState.active && noteDragState.overFolderGroup
        }"
        data-drop-folder-group="1"
        :title="collapsed ? '文件夹' : ''"
        @click="collapsed ? expandFromIcon() : foldersExpanded = !foldersExpanded"
      >
        <el-icon class="sb-item-icon">
          <Folder />
        </el-icon>
        <span
          v-if="!collapsed"
          class="sb-item-text"
        >文件夹</span>
        <button
          v-if="!collapsed"
          class="sb-add-btn"
          title="新建文件夹"
          @click.stop="openCreateDialog"
        >
          <el-icon><Plus /></el-icon>
        </button>
        <el-icon
          v-if="!collapsed"
          class="sb-caret"
          :class="{ open: foldersExpanded }"
        >
          <CaretBottom />
        </el-icon>
      </div>

      <!-- 文件架子列表（仅展开态） -->
      <div
        v-if="!collapsed && foldersExpanded"
        class="sb-folder-list"
      >
        <div
          class="sb-folder-item sb-folder-default"
          :class="{
            active: isNotesRoute && !activeTag && activeFolderId === 'default',
            'drag-drop-target': noteDragState.active && noteDragState.overFolderId === 'default'
          }"
          data-drop-folder-id="default"
          @click="selectFolder('default')"
        >
          <span
            class="sb-tree-spacer-default"
            aria-hidden="true"
          />
          <el-icon class="sb-folder-icon">
            <Document />
          </el-icon>
          <span
            class="sb-folder-name"
            title="我的笔记"
          >我的笔记</span>
          <span
            v-if="isDefaultFolderHinted()"
            class="sb-folder-dot"
            aria-hidden="true"
          />
        </div>
        <FolderTreeItem
          v-for="node in folderTree"
          :key="node.id"
          :node="node"
          :active-folder-id="activeFolderId"
          :active-tag="activeTag"
          :is-notes-route="isNotesRoute"
          :is-hinted="isFolderHinted"
          :context-target-id="folderCtx.visible ? folderCtx.folder?.id : null"
          :drag-over-folder-id="noteDragState.active ? noteDragState.overFolderId : null"
          @select="selectFolder"
          @more="openFolderMoreMenu"
          @contextmenu="openFolderContextMenu"
        />
      </div>

      <!-- 回收站 -->
      <div
        class="sb-item"
        :class="{ active: route.path === '/trash' }"
        :title="collapsed ? '回收站' : ''"
        @click="router.push('/trash')"
      >
        <el-icon class="sb-item-icon">
          <Delete />
        </el-icon>
        <span
          v-if="!collapsed"
          class="sb-item-text"
        >回收站</span>
      </div>

      <!-- v2.7.2 标签栏目（位于回收站下方，拉高 32px 间距；图标左侧设文件夹同款折叠箭头，支持折叠与右键重命名/删除） -->
      <SidebarTagSection
        :collapsed="collapsed"
        :expanded="tagsExpanded"
        :is-notes-route="isNotesRoute"
        :tags="sidebarTags"
        :active-tag="activeTag"
        @toggle-expand="tagsExpanded = !tagsExpanded"
        @expand-from-icon="expandTagsFromIcon"
        @ensure-expanded="tagsExpanded = true"
        @select="selectTag"
      />
    </nav>

    <!-- 底部：暗色切换 + 用户 -->
    <div class="sb-bottom">
      <div
        class="sb-item"
        :title="collapsed ? (isDark ? '切换亮色模式' : '切换暗色模式') : ''"
        @click="toggleTheme"
      >
        <el-icon class="sb-item-icon">
          <Moon v-if="isDark" />
          <Sunny v-else />
        </el-icon>
        <span
          v-if="!collapsed"
          class="sb-item-text"
        >{{ isDark ? '亮色模式' : '暗色模式' }}</span>
      </div>

      <!-- 用户菜单（收起态仍可弹出；v2.7.1-2 重构为与文件夹右键一致的悬浮菜单风格） -->
      <div
        class="sb-item sb-user-item"
        role="button"
        tabindex="0"
        :title="collapsed ? user?.username : ''"
        @click.stop="toggleUserMenu($event)"
        @keydown.enter.prevent="toggleUserMenu($event)"
        @keydown.space.prevent="toggleUserMenu($event)"
      >
        <div class="sb-avatar">
          {{ user?.username?.charAt(0)?.toUpperCase() || 'U' }}
        </div>
        <span
          v-if="!collapsed"
          class="sb-item-text sb-username"
        >{{ user?.username }}</span>
        <el-icon
          v-if="!collapsed"
          class="sb-user-caret"
        >
          <ArrowUp />
        </el-icon>
      </div>
    </div>

    <!-- 新建/重命名文件夹弹窗（2026-11-03 拆分轮抽为 FolderEditDialog，逻辑见该组件） -->
    <FolderEditDialog
      ref="folderDialog"
      @created="foldersExpanded = true"
    />
    <!-- v2.7.1-2 PC 端文件夹统一操作菜单（右键与三个点共用，彻底消除双菜单并统一风格） -->
    <FolderContextMenu
      :visible="folderCtx.visible"
      :x="folderCtx.x"
      :y="folderCtx.y"
      :align="folderCtx.align"
      :trigger-el="folderCtx.triggerEl"
      :folder="folderCtx.folder"
      @close="closeFolderContextMenu"
      @command="handleFolderCmd"
    />
    <!-- v2.7.2 PC 端笔记长按拖拽浮标 -->
    <Teleport to="body">
      <div
        v-if="noteDragState.active && noteDragState.note"
        class="sn-note-drag-ghost"
        :style="{ left: (noteDragState.x + 14) + 'px', top: (noteDragState.y + 14) + 'px' }"
      >
        <el-icon class="sn-drag-ghost-icon">
          <Document />
        </el-icon>
        <span class="sn-drag-ghost-title">{{ noteDragState.note.title || '无标题' }}</span>
      </div>
    </Teleport>
    <!-- v2.7.1-2 左下角个人中心悬浮菜单（与文件夹右键风格一致，仅关于/退出登录间设分割线） -->
    <UserContextMenu
      :visible="userMenu.visible"
      :placement="collapsed ? 'right-start' : 'top-start'"
      :trigger-el="userMenu.triggerEl"
      :user="user"
      :is-desktop="IS_DESKTOP"
      @close="closeUserMenu"
      @command="handleUserCmd"
    />
  </aside>
  <!-- 展开态右缘分割线：拖动自定义宽度（收起态隐藏）；v2.7.1 放宽上限至 420px 便于展示完整多级目录名 -->
  <DragResizer
    v-if="!collapsed"
    v-model="width"
    :min="160"
    :max="420"
    @resize-end="persistWidth"
  />
</template>

<script setup>
import DragResizer from '@/components/DragResizer.vue'
import FolderEditDialog from '@/components/FolderEditDialog.vue'
import FolderTreeItem from '@/components/FolderTreeItem.vue'
import FolderContextMenu from '@/components/FolderContextMenu.vue'
import SidebarTagSection from '@/components/SidebarTagSection.vue'
import UserContextMenu from '@/components/UserContextMenu.vue'
import { useAppSidebar } from '@/composables/useAppSidebar'

const {
  IS_DESKTOP,
  router,
  route,
  config,
  appIconUrl,
  isDark,
  toggleTheme,
  user,
  folderTree,
  activeFolderId,
  sidebarTags,
  activeTag,
  isNotesRoute,
  noteDragState,
  isDefaultFolderHinted,
  isFolderHinted,
  collapsed,
  foldersExpanded,
  tagsExpanded,
  width,
  persistWidth,
  expandFromIcon,
  expandTagsFromIcon,
  goHome,
  showAllNotes,
  selectFolder,
  selectTag,
  folderDialog,
  folderCtx,
  userMenu,
  openFolderContextMenu,
  openFolderMoreMenu,
  closeFolderContextMenu,
  toggleUserMenu,
  closeUserMenu,
  openCreateDialog,
  handleFolderCmd,
  handleUserCmd
} = useAppSidebar()
</script>

<style scoped>
.app-sidebar {
  display: flex;
  flex-direction: column;
  height: 100vh;
  /* v21.207 改版：导航栏用冷调浅蓝白底，与白色列表/编辑区形成层次 */
  background: var(--bg-secondary);
  border-right: 1px solid var(--border-color);
  overflow: hidden;
  flex-shrink: 0;
  transition: width 0.2s ease;
}

.app-sidebar.collapsed {
  width: 60px !important;
}

.sb-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 12px;
  min-height: 60px;
}

.collapsed .sb-top {
  justify-content: center;
  padding: 0;
}

.sb-logo {
  display: flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
  min-width: 0;
}

.sb-logo:hover .sb-logo-text {
  color: var(--primary-color);
}

.sb-logo-icon-img {
  width: 28px;
  height: 28px;
  border-radius: var(--radius-sm);
  display: block;
  object-fit: cover;
  flex-shrink: 0;
}

.sb-logo-text {
  font-size: 15px;
  font-weight: 600;
  color: var(--text-primary);
  white-space: nowrap;
}

.sb-collapse-btn,
.sb-expand-btn {
  width: 28px;
  height: 28px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.sb-collapse-btn:hover,
.sb-expand-btn:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}

.sb-expand-btn {
  margin: 8px auto 0;
}

.sb-menu {
  flex: 1;
  padding: 10px 8px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.sb-item {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 36px;
  padding: 0 10px;
  border-radius: var(--radius-md);
  cursor: pointer;
  color: var(--text-secondary);
  font-weight: 500;
  white-space: nowrap;
  min-width: 0;
  flex-shrink: 0;
}

/* v21.164：悬停底纹统一走 --bg-hover（冷灰蓝），替代灰块感更重的 --bg-tertiary */
.sb-item:hover {
  background: var(--bg-hover);
}

.sb-item.active {
  background: var(--primary-tint);
  color: var(--primary-ink);
  font-weight: 600;
}

.sb-item.active-group {
  color: var(--primary-ink);
}

.sb-item-icon {
  font-size: 18px;
  flex-shrink: 0;
}

.sb-item-text {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: 14px;
}

.collapsed .sb-item,
.collapsed .sb-user-item {
  justify-content: center;
  padding: 0;
}

/* 文件夹父级行的 + 与下插符 */
.sb-add-btn {
  width: 22px;
  height: 22px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--text-secondary);
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.sb-add-btn:hover {
  background: var(--primary-color);
  color: #fff;
}

.sb-caret {
  font-size: 12px;
  color: var(--text-muted);
  transition: transform 0.2s;
  flex-shrink: 0;
}

.sb-caret.open {
  transform: rotate(180deg);
}

/* 文件架子列表（2.7.1 缩进与节点样式下沉至 FolderTreeItem.vue） */
.sb-folder-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 2px 4px 6px 8px;
  flex-shrink: 0;
}

.sb-folder-item {
  display: flex;
  align-items: center;
  gap: 5px;
  height: 32px;
  padding: 0 6px 0 8px;
  border-radius: var(--radius-md);
  cursor: pointer;
  color: var(--text-secondary);
  min-width: 0;
  flex-shrink: 0;
}

.sb-tree-spacer-default {
  width: 16px;
  flex-shrink: 0;
}

.sb-folder-item:hover {
  background: var(--bg-hover);
}

.sb-folder-item.active {
  background: var(--primary-tint);
  color: var(--primary-ink);
  font-weight: 600;
}

.sb-item.drag-drop-target,
.sb-folder-item.drag-drop-target {
  box-shadow: inset 0 0 0 1.5px var(--primary-color);
  background: var(--primary-tint);
  color: var(--primary-ink);
}

:global(body.sn-note-dragging) {
  user-select: none !important;
  cursor: grabbing !important;
}

:global(.sn-note-drag-ghost) {
  position: fixed;
  z-index: 9500;
  pointer-events: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  max-width: 220px;
  padding: 6px 12px;
  border-radius: 8px;
  background: var(--bg-primary, #fff);
  color: var(--text-primary, #0f172a);
  border: 1px solid var(--primary-color, #2563eb);
  box-shadow: 0 8px 20px rgba(15, 23, 42, 0.16);
  font-size: 13px;
  font-weight: 500;
}

:global(.sn-drag-ghost-icon) {
  color: var(--primary-color, #2563eb);
  flex-shrink: 0;
}

:global(.sn-drag-ghost-title) {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sb-folder-icon {
  font-size: 15px;
  flex-shrink: 0;
}

.sb-folder-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 13.5px;
}

/* v2.7.7-1：「我的笔记」与自定义一级文件夹同级对齐，名称一并加粗 */
.sb-folder-default .sb-folder-name {
  font-weight: 600;
}

/* 2.6.7：全部笔记视图选中笔记所属文件夹的蓝点（6px 主题蓝圆点） */
.sb-folder-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--primary-color);
  flex-shrink: 0;
  margin-right: 4px;
}

/* 底部 */
.sb-bottom {
  border-top: 1px solid var(--border-light);
  padding: 10px 8px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.sb-user-item {
  gap: 10px;
  width: 100%;
}

/* 用户名占据剩余空间（底纹全宽的关键），超长截断 */
.sb-user-item .sb-item-text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sb-avatar {
  width: 28px;
  height: 28px;
  border-radius: var(--radius-sm);
  background: var(--primary-tint);
  color: var(--primary-ink);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 13px;
  font-weight: 600;
  flex-shrink: 0;
}

.sb-username {
  font-size: 13px;
}

.sb-user-caret {
  font-size: 12px;
  color: var(--text-muted);
  flex-shrink: 0;
}
</style>
