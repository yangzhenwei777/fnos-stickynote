// useAppSidebar —— AppSidebar.vue 的全部状态与交互逻辑（v2.7.3-2 TD-015 拆分，零行为变化）。
import { withBase } from '@/utils/appBase'
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import { useAuthStore } from '@/stores/auth'
import { useFolderStore } from '@/stores/folder'
import { useFolderSecurityStore } from '@/stores/folderSecurity'
import { useTagStore } from '@/stores/tag'
import { useWindowLockStore } from '@/stores/windowLock'
import { useTheme } from '@/composables/useTheme'
import { noteDragState, registerFolderGroupExpander, unregisterFolderGroupExpander } from '@/composables/useNoteDragMove'
import { message } from '@/utils/message'
import { useConfigStore } from '@/stores/config'
import { showAbout } from '@/composables/useAbout'
import { IS_DESKTOP } from '@/api/local/transport'

export function useAppSidebar() {
  const router = useRouter()
  const route = useRoute()
  const auth = useAuthStore()
  const folderStore = useFolderStore()
  const folderSecurity = useFolderSecurityStore()
  const tagStore = useTagStore()
  const windowLock = useWindowLockStore()
  const { isDark, toggleTheme } = useTheme()
  const config = useConfigStore() // F-6：侧栏 LOGO 文字读取全局 siteTitle，随高级设置即时更新
  const appIconUrl = withBase('/icon-192.png') // 2.6.4：侧栏 LOGO 用应用图标

  const user = computed(() => auth.user)
  const folderTree = computed(() => folderStore.folderTree)
  const activeFolderId = computed(() => folderStore.activeFolderId)
  const sidebarTags = computed(() => tagStore.tags)
  const activeTag = computed(() => tagStore.activeTag)
  const isNotesRoute = computed(() => route.path === '/')

  // 2.6.7 + 2.7.1：仅在「全部笔记」视图、且当前有选中笔记时，在其归属文件夹行右侧显示蓝点；
  // 若归属子文件夹处于折叠态，由 folderStore.effectiveHintFolderId 穿透到可见折叠祖先上显示。
  const showFolderDot = computed(() => isNotesRoute.value && !activeTag.value && activeFolderId.value === 'all')
  function isDefaultFolderHinted() {
    return showFolderDot.value && folderStore.effectiveHintFolderId === 'default'
  }
  function isFolderHinted(folderId) {
    return showFolderDot.value && folderStore.effectiveHintFolderId === folderId
  }

  // ---- 收起/展开 + 宽度（localStorage 持久化）----
  const collapsed = ref(localStorage.getItem('app_sidebar_collapsed') === '1')
  const foldersExpanded = ref(localStorage.getItem('folders_expanded') !== '0')
  const tagsExpanded = ref(localStorage.getItem('tags_expanded') !== '0')
  const width = ref(parseInt(localStorage.getItem('app_sidebar_width'), 10) || 200)

  watch(collapsed, (v) => localStorage.setItem('app_sidebar_collapsed', v ? '1' : '0'))
  watch(foldersExpanded, (v) => localStorage.setItem('folders_expanded', v ? '1' : '0'))
  watch(tagsExpanded, (v) => localStorage.setItem('tags_expanded', v ? '1' : '0'))
  function persistWidth() {
    localStorage.setItem('app_sidebar_width', String(width.value))
  }

  function expandFromIcon() {
    // 收起态点击文件夹图标：展开侧边栏（用户需求：点击图标后展开侧边栏）
    collapsed.value = false
    foldersExpanded.value = true
  }

  function expandTagsFromIcon() {
    collapsed.value = false
    tagsExpanded.value = true
  }

  // ---- 导航 ----
  function goHome() {
    // LOGO/便签 → 全部笔记（2026-09-23 用户拍板双端统一；原为默认文件夹视图/我的笔记）
    tagStore.clearActiveTag()
    folderStore.selectFolder('all')
    router.push('/')
  }
  function showAllNotes() {
    tagStore.clearActiveTag()
    folderStore.selectFolder('all')
    router.push('/')
  }
  function selectFolder(key) {
    if (typeof key === 'number') {
      const f = folderStore.folders.find(x => x.id === key)
      if (f && folderStore.isFolderLocked(f)) {
        // v2.3.0：点击锁定文件夹先验密，取消则不切换选中项
        folderSecurity.openUnlock(f, () => {
          tagStore.clearActiveTag()
          folderStore.selectFolder(key)
          router.push('/')
          folderStore.bumpNotesRefresh()
        })
        return
      }
    }
    tagStore.clearActiveTag()
    folderStore.selectFolder(key)
    router.push('/')
  }

  function selectTag(tag) {
    tagStore.selectTag(tag)
    router.push('/')
  }

  // ---- 文件夹操作（弹窗逻辑 2026-11-03 拆分轮抽至 FolderEditDialog.vue）----
  const folderDialog = ref(null)
  const folderCtx = ref({ visible: false, x: 0, y: 0, align: 'left', source: 'context', triggerEl: null, folder: null })
  const userMenu = ref({ visible: false, triggerEl: null })

  function openFolderContextMenu(ev, node) {
    folderCtx.value = {
      visible: true,
      x: ev.clientX,
      y: ev.clientY,
      align: 'left',
      source: 'context',
      triggerEl: null,
      folder: node
    }
  }

  function openFolderMoreMenu(ev, node) {
    const btn = ev.currentTarget
    if (folderCtx.value.visible && folderCtx.value.source === 'more' && folderCtx.value.folder?.id === node.id) {
      closeFolderContextMenu()
      return
    }
    const rect = btn.getBoundingClientRect()
    folderCtx.value = {
      visible: true,
      x: rect.left,
      y: rect.bottom + 4,
      align: 'left',
      source: 'more',
      triggerEl: btn,
      folder: node
    }
  }

  function closeFolderContextMenu() {
    folderCtx.value = { visible: false, x: 0, y: 0, align: 'left', source: 'context', triggerEl: null, folder: null }
  }

  function toggleUserMenu(ev) {
    if (userMenu.value.visible) {
      closeUserMenu()
      return
    }
    userMenu.value = { visible: true, triggerEl: ev.currentTarget }
  }

  function closeUserMenu() {
    userMenu.value = { visible: false, triggerEl: null }
  }

  function openCreateDialog() {
    folderDialog.value?.openCreate(null)
  }

  async function handleFolderCmd(cmd, f) {
    if (cmd === 'create-sub') {
      if (folderStore.isFolderLocked(f)) {
        folderSecurity.openUnlock(f, () => {
          folderDialog.value?.openCreate(f)
        })
        return
      }
      folderDialog.value?.openCreate(f)
    } else if (cmd === 'rename') {
      folderDialog.value?.openRename(f)
    } else if (cmd === 'encrypt') {
      folderSecurity.openEncrypt(f)
    } else if (cmd === 'decrypt') {
      folderSecurity.openDecrypt(f)
    } else if (cmd === 'delete') {
      await confirmDeleteFolder(f)
    } else if (cmd === 'up' || cmd === 'down' || cmd === 'top' || cmd === 'bottom') {
      await folderStore.moveFolderTo(f.id, cmd)
    }
  }

  async function confirmDeleteFolder(f) {
    const pathLabel = folderStore.folderBreadcrumb(f.id) || f.name
    const ok = await message.confirm(`确定删除文件夹【${pathLabel}】吗？`, {
      title: '删除文件夹',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
      type: 'warning',
      danger: true
    })
    if (!ok) return
    const res = await folderStore.removeFolder(f.id)
    if (res.ok) {
      message.success('删除成功')
    } else if (res.notEmpty) {
      // 用户需求：文件夹内还有笔记或子文件夹时，弹窗提示且只显示确定按钮
      ElMessageBox.alert('文件夹内还有笔记或子文件夹，无法删除。', '提示', {
        confirmButtonText: '确定',
        type: 'warning'
      })
    } else if (res.locked) {
      ElMessageBox.alert('文件夹已加密，请先解锁后再删除。', '提示', {
        confirmButtonText: '确定',
        type: 'warning'
      })
    }
  }

  // ---- 用户菜单 ----
  async function handleUserCmd(cmd) {
    if (cmd === 'profile') router.push('/profile')
    else if (cmd === 'lock-window') windowLock.requestLock()
    else if (cmd === 'about') await showAbout()
    else if (cmd === 'admin-users') router.push('/admin-users')
    else if (cmd === 'admin-configs') router.push('/admin-limits')
    else if (cmd === 'admin-logs') router.push('/admin-logs')
    else if (cmd === 'admin-backup') router.push('/admin-backup')
    else if (cmd === 'logout') {
      // v21.108 P1-10：明示登出=全设备下线（后端 logout 递增 token_version 踢掉所有设备）
      const ok = await message.confirm('确定要退出登录吗？退出后该账号在**所有设备**上都会下线，需要重新登录。', {
        title: '提示',
        confirmButtonText: '确定',
        cancelButtonText: '取消',
        type: 'info'
      })
      if (!ok) return
      windowLock.clearLockState()
      await auth.logout()
      window.location.replace(withBase('/login'))
    }
  }

  function expandFolderGroupOnDrag() {
    foldersExpanded.value = true
  }

  watch(() => folderStore.notesRefreshTick, () => {
    tagStore.loadTags()
  })

  onMounted(() => {
    if (!folderStore.loaded) folderStore.loadFolders()
    if (!tagStore.loaded) tagStore.loadTags()
    registerFolderGroupExpander(expandFolderGroupOnDrag)
  })

  onUnmounted(() => {
    unregisterFolderGroupExpander(expandFolderGroupOnDrag)
  })

  return {
    IS_DESKTOP,
    router,
    route,
    auth,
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
  }
}
