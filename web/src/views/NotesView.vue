<!--
  主工作区：查看/编辑/预览与笔记列表编排。
  编辑器按需异步加载，降低阅读态首屏资源量；业务状态由 useNotesView 管理。
-->
<template>
  <div
    ref="notesRootRef"
    class="notes-container"
  >
    <div
      v-if="isMobile && sidebarOpen"
      class="sidebar-overlay"
      @click="sidebarOpen = false"
    />

    <div
      class="notes-sidebar"
      :class="{ 'sidebar-open': isMobile && sidebarOpen, 'sidebar-collapsed': sidebarCollapsed }"
      :style="!isMobile && !sidebarCollapsed ? { width: noteSidebarWidth + 'px' } : undefined"
    >
      <div class="sidebar-header">
        <el-button
          type="primary"
          class="create-btn"
          :icon="Plus"
          @click="createNewNote"
        >
          <span>新建笔记</span>
        </el-button>
        <input
          ref="fileInput"
          type="file"
          accept=".md,.txt,.html,.htm"
          multiple
          style="display:none"
          @change="handleImportFile"
        >
        <el-button
          class="import-btn"
          :icon="Upload"
          @click="triggerImport"
        >
          <span>导入</span>
        </el-button>
        <el-button
          v-if="!isMobile"
          class="sidebar-toggle-btn"
          :icon="sidebarCollapsed ? ArrowRight : ArrowLeft"
          text
          title="收起笔记列表"
          @click="sidebarCollapsed = !sidebarCollapsed"
        />
      </div>
      <NoteSidebar
        :search-query="searchQuery"
        :show-short-query-hint="showShortQueryHint"
        @update:search="searchQuery = $event"
        @search="debouncedSearch"
      />
      <div
        v-if="activeFolderBreadcrumb"
        class="note-list-breadcrumb"
        :title="activeFolderBreadcrumb"
      >
        {{ activeFolderBreadcrumb }}
      </div>
      <!-- 2026-10-15 用户需求：列表默认 20 条 + 触底续载（useNotes 内部三闸门防重）；v2.7.1-4 取消列表滚动条展示 -->
      <div
        ref="noteListRef"
        class="note-list"
        @scroll.passive="onListScroll"
      >
        <template
          v-for="(note, idx) in displayedNotes"
          :key="note.id"
        >
          <div
            class="note-item"
            :class="{
              active: currentNote?.id === note.id,
              'is-pinned': note.is_pinned,
              'is-encrypted': note.is_encrypted,
              'is-last-pinned': isLastPinnedIndex(idx) || isPinnedToggleAfterIndex(idx),
              'context-active': noteCtx.visible && noteCtx.source === 'context' && noteCtx.note?.id === note.id
            }"
            @mousedown="onNoteItemMouseDown($event, note)"
            @click="selectNote(note)"
            @contextmenu.prevent="openNoteContextMenu($event, note)"
          >
            <div class="note-item-header">
              <div class="note-item-title">
                {{ note.title || '无标题' }}
              </div>
            </div>
            <div
              v-if="note.highlight"
              class="note-item-preview"
              v-html="noteHighlight(note)"
            />
            <div
              v-else
              class="note-item-preview"
            >
              {{ notePreviewText(note) }}
            </div>
            <!-- v2.7.1-2：右侧灰色状态图标区；同时加密与置顶时顺序为：小锁图标、置顶图标 -->
            <div
              v-if="note.is_encrypted || note.is_pinned"
              class="note-item-badges"
            >
              <span
                v-if="note.is_encrypted"
                class="note-item-lock"
                title="已加密"
                aria-label="已加密"
              >
                <svg
                  viewBox="0 0 24 24"
                  width="14"
                  height="14"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="2"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                >
                  <rect
                    x="4"
                    y="11"
                    width="16"
                    height="10"
                    rx="2"
                    ry="2"
                  />
                  <path d="M8 11V7a4 4 0 0 1 8 0v4" />
                </svg>
              </span>
              <span
                v-if="note.is_pinned"
                class="note-item-pin"
                title="已置顶"
                aria-label="已置顶"
              >
                <svg
                  viewBox="0 0 24 24"
                  width="14"
                  height="14"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="2"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                >
                  <path d="M12 17v5" />
                  <path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16h14v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z" />
                </svg>
              </span>
            </div>
          </div>
          <button
            v-if="isPinnedToggleAfterIndex(idx)"
            type="button"
            class="note-pin-toggle-btn"
            @click.stop="togglePinnedExpanded"
          >
            <span>{{ pinnedExpanded ? `收起置顶（${effectivePinnedTotal}）` : `展开置顶（${effectivePinnedTotal}）` }}</span>
          </button>
          <div
            v-if="isLastPinnedIndex(idx)"
            class="note-pin-divider"
            aria-hidden="true"
          />
        </template>
        <!-- 滚动续载尾部两态：仅已有数据时渲染（空态/错误态沿用下方既有分支） -->
        <div
          v-if="notes.length > 0 && loadingMore"
          class="list-tail-hint"
        >
          <el-icon class="is-loading">
            <Loading />
          </el-icon>
          <span>加载中…</span>
        </div>
        <div
          v-else-if="notes.length > 0 && !hasMore && !listError"
          class="list-tail-hint"
        >
          已全部加载（共 {{ total }} 条）
        </div>
        <!-- v21.107 P2-3：加载失败 ≠ 没有笔记——错误态与空态分离，给出重试入口 -->
        <div
          v-if="notes.length === 0 && !loading && listError"
          class="empty-list"
        >
          <h3>列表加载失败</h3>
          <p>{{ listError }}</p>
          <el-button
            size="small"
            @click="loadNotes(searchQuery, activeTag, folderStore.listParam)"
          >
            重试
          </el-button>
        </div>
        <div
          v-else-if="notes.length === 0 && !loading"
          class="empty-list"
        >
          <div class="empty-icon">
            <el-icon :size="56">
              <Document />
            </el-icon>
          </div>
          <h3>{{ searchQuery ? '没有找到笔记' : '还没有笔记' }}</h3>
          <p>{{ searchQuery ? '试试其他关键词' : '点击上方按钮创建新笔记' }}</p>
        </div>
      </div>
    </div>

    <!-- v21.86 笔记列表侧栏右缘分割线：拖动自定义宽度（收起态/移动端隐藏） -->
    <DragResizer
      v-if="!isMobile && !sidebarCollapsed"
      v-model="noteSidebarWidth"
      :min="240"
      :max="560"
      @resize-end="persistNoteSidebarWidth"
    />

    <div class="notes-editor">
      <el-button
        v-if="sidebarCollapsed && !isMobile"
        class="sidebar-expand-btn"
        :icon="ArrowRight"
        text
        title="展开笔记列表"
        @click="sidebarCollapsed = false"
      />

      <!-- v21.89 移动端文件夹栏已整个移除（用户确认）：文件夹入口迁移到
           /notes-list 卡片列表页标题旁（NotesListView），主页/预览/编辑均不再显示。
           相关样式与 handleMobileFolder/mobileFolderLabel 一并清理。 -->

      <template v-if="currentNote">
        <!-- View Mode -->
        <div
          v-if="!editMode"
          class="note-view"
          :class="{ 'has-expand-btn': sidebarCollapsed && !isMobile }"
        >
          <div class="view-header">
            <div class="view-title-row">
              <h1 class="view-title">
                <span
                  v-if="currentNote.is_encrypted && !encryptUnlocked"
                  class="encrypt-icon"
                  title="已加密"
                  aria-label="已加密"
                ><LockIcon :size="20" /></span>{{ currentNote.title || '无标题' }}
              </h1>
              <!-- 预览重设计：操作按钮从标题上方移入标题行右侧——
                   主按钮随状态切换（未加密/已解锁=编辑，加密未解锁=查看），
                   其余操作收入【更多】下拉；删除确认改用 message.confirm 弹窗 -->
              <div class="view-actions">
                <el-button
                  v-if="!isEncryptedLocked && noteAttachmentCount > 0"
                  class="note-attachments-btn"
                  @click="openAttachmentsDialog"
                >
                  附件 ({{ noteAttachmentCount }})
                </el-button>
                <el-button
                  v-if="currentNote.is_encrypted && !encryptUnlocked"
                  type="primary"
                  :icon="View"
                  @click="showPasswordDialog('view')"
                >
                  查看
                </el-button>
                <el-button
                  v-else
                  type="primary"
                  :icon="EditPen"
                  @click="enterEditMode"
                >
                  编辑
                </el-button>
                <el-button
                  class="more-btn"
                  :icon="MoreFilled"
                  aria-label="更多操作"
                  @click.stop="toggleViewMoreMenu($event)"
                />
              </div>
            </div>
            <!-- v2.7.2 笔记标题栏下方标签行（Joplin 风格；加密未解锁仅只读展示已有标签） -->
            <div
              v-if="!isEncryptedLocked || currentTagInput.length > 0"
              class="note-tag-bar"
              :class="{ 'is-readonly': isEncryptedLocked }"
              :role="isEncryptedLocked ? undefined : 'button'"
              :tabindex="isEncryptedLocked ? undefined : 0"
              @click="openTagDialog"
              @keydown.enter.prevent="openTagDialog"
              @keydown.space.prevent="openTagDialog"
            >
              <div class="note-tag-left">
                <span
                  class="note-tag-icon"
                  aria-hidden="true"
                >
                  <svg
                    viewBox="0 0 24 24"
                    width="15"
                    height="15"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.8"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                  >
                    <path d="M9.5 3H4a1 1 0 0 0-1 1v5.5a1 1 0 0 0 .29.71l8.5 8.5a1.5 1.5 0 0 0 2.12 0l4.8-4.8a1.5 1.5 0 0 0 0-2.12l-8.5-8.5A1 1 0 0 0 9.5 3Z" />
                    <circle
                      cx="7.25"
                      cy="7.25"
                      r="1.15"
                      fill="currentColor"
                      stroke="none"
                    />
                    <path d="M13.5 3.5l7.2 7.2a1.5 1.5 0 0 1 0 2.12l-4.6 4.6" />
                  </svg>
                </span>
                <template v-if="currentTagInput.length">
                  <span
                    v-for="tag in currentTagInput"
                    :key="tag"
                    class="note-tag-pill"
                  >{{ tag }}</span>
                </template>
                <span
                  v-else
                  class="note-tag-placeholder"
                >单击以添加标签……</span>
              </div>
              <NoteSizeBadge
                :note-id="currentNote.id"
                :html="currentNote.content"
                :locked="isEncryptedLocked"
                :server-uploads="noteServerUploads"
              />
            </div>
          </div>
          <div class="view-body">
            <div
              ref="viewContentRef"
              v-scroll-hint
              class="view-content"
              @click="openImageViewer"
              @change="onPreviewCheckboxToggle"
              v-html="sanitizedContent"
            />
            <NoteOutlineAside
              v-if="!isMobile && noteOutline.length >= 2"
              :items="noteOutline"
              :scrolling="outlineScrolling"
              @wheel="onOutlineWheel"
              @scroll="onOutlineScroll"
              @select="scrollToOutlineHeading"
              @open-mindmap="openMindmapDialog"
            />
          </div>
        </div>

        <!-- 统一密码弹框（查看/编辑/解密）→ NotePasswordDialog.vue（NotesView 弹框组件化，逻辑仍在 useNoteEncrypt） -->
        <NotePasswordDialog
          v-model="pwdDialogVisible"
          v-model:input="pwdInput"
          v-model:confirm="pwdConfirm"
          :mode="pwdDialogMode"
          :title="pwdDialogTitle"
          :placeholder="pwdPlaceholder"
          :loading="pwdLoading"
          :is-mobile="isMobile"
          @submit="handlePwdSubmit"
          @cancel="handlePwdDialogCancel"
        />

        <!-- Edit Mode -->
        <div
          v-if="editMode"
          class="editor-edit-area"
        >
          <div
            class="editor-header"
            :class="{ 'has-expand-btn': sidebarCollapsed && !isMobile }"
          >
            <el-input
              v-model="currentNote.title"
              placeholder="笔记标题"
              class="title-input"
              :readonly="previewMode"
              @input="markDirty"
            />
            <el-button
              v-if="noteAttachmentCount > 0"
              class="note-attachments-btn"
              @click="openAttachmentsDialog"
            >
              附件 ({{ noteAttachmentCount }})
            </el-button>
            <el-button @click="togglePreview">
              {{ previewMode ? '编辑' : '预览' }}
            </el-button>
          </div>
          <!-- v2.7.2 编辑态标题栏下方标签行（Joplin 风格） -->
          <div
            class="note-tag-bar editor-tag-bar"
            :class="{ 'has-expand-btn': sidebarCollapsed && !isMobile }"
            role="button"
            tabindex="0"
            @click="openTagDialog"
            @keydown.enter.prevent="openTagDialog"
            @keydown.space.prevent="openTagDialog"
          >
            <div class="note-tag-left">
              <span
                class="note-tag-icon"
                aria-hidden="true"
              >
                <svg
                  viewBox="0 0 24 24"
                  width="15"
                  height="15"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="1.8"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                >
                  <path d="M9.5 3H4a1 1 0 0 0-1 1v5.5a1 1 0 0 0 .29.71l8.5 8.5a1.5 1.5 0 0 0 2.12 0l4.8-4.8a1.5 1.5 0 0 0 0-2.12l-8.5-8.5A1 1 0 0 0 9.5 3Z" />
                  <circle
                    cx="7.25"
                    cy="7.25"
                    r="1.15"
                    fill="currentColor"
                    stroke="none"
                  />
                  <path d="M13.5 3.5l7.2 7.2a1.5 1.5 0 0 1 0 2.12l-4.6 4.6" />
                </svg>
              </span>
              <template v-if="currentTagInput.length">
                <span
                  v-for="tag in currentTagInput"
                  :key="tag"
                  class="note-tag-pill"
                >{{ tag }}</span>
              </template>
              <span
                v-else
                class="note-tag-placeholder"
              >单击以添加标签……</span>
            </div>
            <NoteSizeBadge
              :note-id="currentNote.id"
              :html="currentNote.content"
              :locked="isEncryptedLocked"
              :server-uploads="noteServerUploads"
            />
          </div>

          <div
            v-scroll-hint
            class="editor-content"
          >
            <TiptapEditor
              v-show="!previewMode"
              ref="editorRef"
              v-model="currentNote.content"
              :show-outline-btn="!isMobile"
              :outline-open="editOutlineOpen"
              @ready="syncBaselineContent"
              @update:model-value="markDirty"
              @toggle-outline="toggleEditOutline"
            >
              <template #outline>
                <NoteOutlineAside
                  v-if="!isMobile && editOutlineOpen"
                  :items="noteOutline"
                  :scrolling="outlineScrolling"
                  :collapsible="false"
                  empty-text="暂无大纲标题，添加 H1–H3 标题后将自动生成大纲"
                  @wheel="onOutlineWheel"
                  @scroll="onOutlineScroll"
                  @select="scrollToOutlineHeading"
                  @open-mindmap="openMindmapDialog"
                />
              </template>
            </TiptapEditor>
            <div
              v-if="previewMode"
              ref="notePreviewContentRef"
              class="note-preview-content"
              @click="openImageViewer"
              @change="onPreviewCheckboxToggle"
              v-html="previewSanitizedContent"
            />
          </div>
        </div>
      </template>

      <div
        v-else-if="openingNote"
        class="editor-empty editor-loading"
      >
        <div class="dashboard-container">
          <el-skeleton
            :rows="8"
            animated
          />
        </div>
      </div>

      <div
        v-else
        class="editor-empty"
      >
        <div class="dashboard-container">
          <div class="dashboard-header">
            <h2>欢迎回来</h2>
            <p>开始记录您的灵感与想法</p>
          </div>

          <div class="recent-notes-section">
            <div class="section-header">
              <h3>最近笔记</h3>
              <el-button
                text
                class="more-link"
                @click="loadAllNotes"
              >
                <span>查看全部</span>
                <el-icon><ArrowRight /></el-icon>
              </el-button>
            </div>
            <div class="recent-notes-list">
              <div
                v-for="note in recentNotes"
                :key="note.id"
                class="recent-note-item"
                @click="selectNote(note)"
              >
                <div class="recent-note-title">
                  {{ note.title || '无标题' }}
                </div>
                <div
                  v-if="note.highlight"
                  class="recent-note-preview"
                  v-html="noteHighlight(note)"
                />
                <div
                  v-else
                  class="recent-note-preview"
                >
                  {{ notePreviewText(note) }}
                </div>
                <div class="recent-note-footer">
                  <!-- v21.115（用户需求）：最近笔记时间隐藏；footer 内编辑按钮保留 -->
                  <div
                    v-if="false"
                    class="recent-note-time"
                  >
                    {{ formatDate(note.updated_at) }}
                  </div>
                  <el-button
                    class="recent-note-edit-btn"
                    size="small"
                    :icon="EditPen"
                    @click.stop="quickEditNote(note)"
                  >
                    <span>编辑</span>
                  </el-button>
                </div>
              </div>
              <div
                v-if="recentNotes.length === 0"
                class="no-recent-notes"
              >
                <p>还没有笔记，点击上方按钮创建第一个笔记</p>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- 右下角保存状态指示器 -->
    <div
      v-if="saveStatus"
      id="save-status"
      :class="'save-status-' + saveStatus"
    >
      <span v-if="saveStatus === 'editing'">编辑中...</span>
      <span v-else-if="saveStatus === 'saving'">保存中...</span>
      <span v-else-if="saveStatus === 'saved'">✓ 已保存</span>
      <span v-else-if="saveStatus === 'error'">✗ 保存失败</span>
    </div>
  </div>
  <NoteImagePreview
    v-model:visible="imageViewerVisible"
    v-model:index="imageViewerIndex"
    :list="imageViewerList"
    :title="currentNote?.title || ''"
  />
  <!-- v21.87 移动到/复制到文件夹选择弹框 -->
  <FolderPickerDialog
    v-model="folderPickerVisible"
    :title="folderPickerTitle"
    :folders="customFolders"
    :current-folder-id="currentNote?.folder_id ?? null"
    :loading="folderPickerLoading"
    @confirm="handleFolderPick"
  />
  <NoteHistoryDialog
    v-model="historyDialogVisible"
    :note="currentNote"
    @restored="onHistoryRestored"
  />
  <ShareDialog
    v-model="shareDialogVisible"
    :note="currentNote"
  />
  <!-- v2.7.2 Joplin 风格笔记标签编辑模态弹窗 -->
  <NoteTagDialog
    v-model="tagDialogVisible"
    :tags="currentTagInput"
    :all-tags="tagStore.tags"
    :loading="tagSaving"
    @confirm="handleTagDialogConfirm"
  />
  <!-- v2.7.5-2 阅读态 / 编辑内预览态只读查找条（Ctrl+F / Ctrl+H 全局接管） -->
  <ViewSearchBar
    ref="viewSearchBarRef"
    :visible="viewSearchOpen"
    :target-el="viewSearchTargetEl"
    :content-key="editMode && previewMode ? previewSanitizedContent : sanitizedContent"
    @close="closeViewSearch"
  />
  <!-- v2.7.1-2 PC 端笔记列表右键 & 预览页三个点统一操作菜单 -->
  <NoteContextMenu
    :visible="noteCtx.visible"
    mode="context"
    :x="noteCtx.x"
    :y="noteCtx.y"
    :align="noteCtx.align"
    :trigger-el="noteCtx.triggerEl"
    :note="noteCtx.note"
    :unlocked="noteCtxUnlocked"
    @close="closeNoteContextMenu"
    @command="handleNoteContextCommand"
  />
  <!-- 2.8.1 大纲思维导图只读预览（4 种结构切换 + 分支/文字折叠展开 + 全屏 + 右键定位） -->
  <NoteMindmapDialog
    v-model="mindmapDialogVisible"
    :note-id="currentNote?.id || ''"
    :note-sync-id="currentNote?.sync_id || ''"
    :note-title="currentNote?.title || ''"
    :note-html="sanitizedContent"
    @locate="scrollToMindmapHeading"
  />
  <!-- 2.7.8-2 当前笔记附件列表、异步上传队列与纯前端只读预览中心 -->
  <NoteAttachmentsDialog
    v-model="attachmentsDialogVisible"
    :attachments="noteAttachments"
    :loading="attachmentsDialogLoading"
    :editable="!isEncryptedLocked"
    :read-menu="attachmentReadMenu"
    @preview="openAttachmentPreview"
    @download="(item) => triggerAttachmentDownload(item.src, item.name)"
    @remove-ref="handleRemoveAttachmentRef"
    @delete-permanent="permanentDeleteAttachment"
    @menu-action="runAttachmentReadMenuAction"
  />
  <AttachmentUploadQueue
    v-model:collapsed="attachmentQueueCollapsed"
    :tasks="attachmentUploadTasks"
    @cancel="attachmentUploadQueue.cancelTask"
    @retry="attachmentUploadQueue.retryTask"
    @remove="attachmentUploadQueue.removeTask"
    @clear-finished="attachmentUploadQueue.clearFinished"
    @copy-link="attachmentUploadQueue.copyTaskLink"
  />
  <AttachmentPreviewHost
    v-if="attachmentPreviewVisible"
    v-model:visible="attachmentPreviewVisible"
    :attachment="attachmentPreviewTarget"
  />
</template>

<script setup>
// NotesView —— 主工作区（查看/编辑/预览 + 列表侧栏）。
// 2026-11-03 巨型 Vue 拆分 刀4：全部视图编排逻辑抽至 composables/useNotesView.js
// （setup 体机械搬移，零行为变化）；本文件保留模板 + 模板直接引用的图标/子组件/fn。
// 样式外置于 styles/notes-view.css（历史既定），历史修复点见 useNotesView.js 内注释。
import { Plus, Document, EditPen, View, Upload, ArrowLeft, ArrowRight, MoreFilled, Loading } from '@element-plus/icons-vue'
import { formatDate } from '@/utils/note'
import { defineAsyncComponent } from 'vue'
import '@/styles/attachment-capsule.css'
import EditorLoadingPlaceholder from '@/components/EditorLoadingPlaceholder.vue'
const TiptapEditor = defineAsyncComponent({
  loader: () => import('@/components/TiptapEditor.vue'),
  loadingComponent: EditorLoadingPlaceholder,
  delay: 0
})
const AttachmentPreviewHost = defineAsyncComponent(() => import('@/components/attachments/AttachmentPreviewHost.vue'))
import NoteSidebar from '@/components/NoteSidebar.vue'
import LockIcon from '@/components/LockIcon.vue'
import NoteImagePreview from '@/components/NoteImagePreview.vue'
import DragResizer from '@/components/DragResizer.vue'
import FolderPickerDialog from '@/components/FolderPickerDialog.vue'
import NotePasswordDialog from '@/components/NotePasswordDialog.vue'
import NoteHistoryDialog from '@/components/NoteHistoryDialog.vue'
import ShareDialog from '@/components/ShareDialog.vue'
import NoteTagDialog from '@/components/NoteTagDialog.vue'
import NoteContextMenu from '@/components/NoteContextMenu.vue'
import ViewSearchBar from '@/components/ViewSearchBar.vue'
import NoteSizeBadge from '@/components/NoteSizeBadge.vue'
import NoteAttachmentsDialog from '@/components/attachments/NoteAttachmentsDialog.vue'
import NoteOutlineAside from '@/components/NoteOutlineAside.vue'
import NoteMindmapDialog from '@/components/NoteMindmapDialog.vue'
import AttachmentUploadQueue from '@/components/attachments/AttachmentUploadQueue.vue'
import { useNotesView } from '@/composables/useNotesView'
import { useNoteAttachments } from '@/composables/useNoteAttachments'

// 2.6.4：滚动提示指令——滚动时给容器加 is-scrolling（滚动条淡显），停止 3 秒后移除（隐藏）。
// 与阅读态大纲（useNotesView outlineScrolling）同口径；列表/查看正文/编辑内容三容器复用。
const vScrollHint = {
  mounted(el) {
    let timer = null
    el._scrollHintHandler = () => {
      el.classList.add('is-scrolling')
      if (timer) clearTimeout(timer)
      timer = setTimeout(() => {
        el.classList.remove('is-scrolling')
        timer = null
      }, 3000)
    }
    el.addEventListener('scroll', el._scrollHintHandler, { passive: true })
  },
  unmounted(el) {
    el.removeEventListener('scroll', el._scrollHintHandler)
  },
}

const {
  folderStore, tagStore, customFolders,
  currentNote, currentTagInput, editMode, previewMode, isMobile, sidebarOpen, sidebarCollapsed,
  imageViewerVisible, imageViewerList, imageViewerIndex, openingNote, editorRef,
  openImageViewer, onPreviewCheckboxToggle,
  noteSidebarWidth, persistNoteSidebarWidth,
  notes, displayedNotes, recentNotes, loading, listError, loadingMore, total, effectivePinnedTotal, pinnedExpanded, hasMore, togglePinnedExpanded,
  noteListRef, onListScroll,
  searchQuery, activeTag, showShortQueryHint, debouncedSearch, loadNotes,
  encryptUnlocked, isEncryptedLocked, pwdDialogVisible, pwdDialogMode, pwdDialogTitle,
  pwdPlaceholder, pwdInput, pwdConfirm, pwdLoading,
  saveStatus, markDirty, syncBaselineContent,
  sanitizedContent, previewSanitizedContent,
  noteOutline, editOutlineOpen, toggleEditOutline, scrollToOutlineHeading, scrollToMindmapHeading, outlineScrolling, onOutlineScroll, onOutlineWheel,
  viewContentRef, notePreviewContentRef, viewSearchOpen, viewSearchBarRef, viewSearchTargetEl, closeViewSearch, noteHighlight, notePreviewText,
  createNewNote, fileInput, triggerImport, handleImportFile, selectNote, enterEditMode, togglePreview, quickEditNote,
  showPasswordDialog,
  noteCtx, noteCtxUnlocked, openNoteContextMenu, toggleViewMoreMenu, closeNoteContextMenu, handleNoteContextCommand,
  isLastPinnedIndex, isPinnedToggleAfterIndex, onNoteItemMouseDown, activeFolderBreadcrumb,
  folderPickerVisible, folderPickerTitle, folderPickerLoading, handleFolderPick,
  historyDialogVisible, onHistoryRestored,
  mindmapDialogVisible, openMindmapDialog,
  shareDialogVisible,
  tagDialogVisible, tagSaving, openTagDialog, handleTagDialogConfirm,
  handlePwdSubmit, handlePwdDialogCancel, loadAllNotes, notesRootRef
} = useNotesView()

const {
  uploadQueue: attachmentUploadQueue,
  previewVisible: attachmentPreviewVisible,
  previewAttachment: attachmentPreviewTarget,
  openPreview: openAttachmentPreview,
  dialogVisible: attachmentsDialogVisible,
  dialogLoading: attachmentsDialogLoading,
  serverUploads: noteServerUploads,
  noteAttachments,
  noteAttachmentCount,
  openAttachmentsDialog,
  handleRemoveRef: handleRemoveAttachmentRef,
  permanentDeleteAttachment,
  readMenu: attachmentReadMenu,
  runReadMenuAction: runAttachmentReadMenuAction,
  triggerAttachmentDownload
} = useNoteAttachments({
  currentNote,
  editMode,
  previewMode,
  isEncryptedLocked,
  editorRef,
  viewContentRef,
  notePreviewContentRef,
  sanitizedContent,
  previewSanitizedContent,
  markDirty
})

const attachmentUploadTasks = attachmentUploadQueue.tasks
const attachmentQueueCollapsed = attachmentUploadQueue.collapsed
</script>

<style src="@/styles/notes-view.css" scoped></style>
