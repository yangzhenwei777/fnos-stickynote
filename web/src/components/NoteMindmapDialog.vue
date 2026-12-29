<template>
  <Teleport to="body">
    <div
      v-if="modelValue"
      class="sn-mindmap-backdrop"
      :class="{ 'is-fullscreen': isFullscreen }"
      role="dialog"
      aria-modal="true"
      aria-label="思维导图预览"
      @click.self="close"
    >
      <div
        class="sn-mindmap-modal"
        :class="{ 'is-fullscreen': isFullscreen }"
      >
        <header class="sn-mindmap-header">
          <div class="sn-mindmap-title-group">
            <span
              class="sn-mindmap-badge"
              aria-hidden="true"
            >
              <svg
                viewBox="0 0 24 24"
                width="16"
                height="16"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
              >
                <rect
                  x="2"
                  y="9"
                  width="6"
                  height="6"
                  rx="1.5"
                />
                <rect
                  x="16"
                  y="3"
                  width="6"
                  height="5"
                  rx="1.5"
                />
                <rect
                  x="16"
                  y="16"
                  width="6"
                  height="5"
                  rx="1.5"
                />
                <path d="M8 12h4v-6.5h4" />
                <path d="M12 12v6.5h4" />
              </svg>
            </span>
            <h2
              class="sn-mindmap-title"
              :title="noteTitle || '无标题'"
            >
              {{ noteTitle || '无标题' }}
            </h2>
            <span class="sn-mindmap-meta">{{ treeResult.headingCount }} 个标题</span>
          </div>

          <div
            class="sn-mindmap-layout-switch"
            role="radiogroup"
            aria-label="思维导图类型"
          >
            <button
              v-for="item in MINDMAP_LAYOUTS"
              :key="item.id"
              type="button"
              class="sn-mm-layout-btn"
              :class="{ active: layoutType === item.id }"
              :aria-checked="layoutType === item.id ? 'true' : 'false'"
              role="radio"
              @click="selectLayout(item.id)"
            >
              {{ item.label }}
            </button>
          </div>

          <div class="sn-mindmap-tools">
            <button
              type="button"
              class="sn-mm-tool-btn"
              title="全部展开分支；全部分支已展开时再点展开全部正文"
              @click="expandAllBranches"
            >
              全部展开
            </button>
            <button
              type="button"
              class="sn-mm-tool-btn"
              title="收起正文并折叠下级分支；再点折叠至根节点"
              @click="collapseBranches"
            >
              全部折叠
            </button>
            <span class="sn-mm-divider" />
            <button
              type="button"
              class="sn-mm-icon-btn"
              title="缩小"
              aria-label="缩小"
              @click="zoomBy(-0.15)"
            >
              −
            </button>
            <span class="sn-mm-zoom-label">{{ Math.round(scale * 100) }}%</span>
            <button
              type="button"
              class="sn-mm-icon-btn"
              title="放大"
              aria-label="放大"
              @click="zoomBy(0.15)"
            >
              +
            </button>
            <button
              type="button"
              class="sn-mm-tool-btn"
              title="适配画布居中显示"
              @click="fitToView"
            >
              适配画布
            </button>
            <button
              v-if="hasCustomNodeWidths"
              type="button"
              class="sn-mm-tool-btn"
              title="恢复所有节点默认宽度"
              @click="resetAllNodeWidths"
            >
              重置宽度
            </button>
            <button
              type="button"
              class="sn-mm-icon-btn sn-mm-fullscreen-btn"
              :title="isFullscreen ? '退出全屏' : '全屏预览'"
              :aria-label="isFullscreen ? '退出全屏' : '全屏预览'"
              @click="toggleFullscreen"
            >
              <svg
                v-if="!isFullscreen"
                viewBox="0 0 24 24"
                width="14"
                height="14"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
              >
                <polyline points="15 3 21 3 21 9" />
                <polyline points="9 21 3 21 3 15" />
                <line
                  x1="21"
                  y1="3"
                  x2="14"
                  y2="10"
                />
                <line
                  x1="3"
                  y1="21"
                  x2="10"
                  y2="14"
                />
              </svg>
              <svg
                v-else
                viewBox="0 0 24 24"
                width="14"
                height="14"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
              >
                <polyline points="4 14 10 14 10 20" />
                <polyline points="20 10 14 10 14 4" />
                <line
                  x1="14"
                  y1="10"
                  x2="21"
                  y2="3"
                />
                <line
                  x1="3"
                  y1="21"
                  x2="10"
                  y2="14"
                />
              </svg>
            </button>
            <button
              type="button"
              class="sn-mm-close-btn"
              title="关闭 (ESC)"
              aria-label="关闭思维导图预览"
              @click="close"
            >
              ×
            </button>
          </div>
        </header>

        <div
          ref="stageRef"
          class="sn-mindmap-stage"
          :class="{ 'is-dragging': dragging }"
          @mousedown="onStageMouseDown"
          @wheel.prevent="onStageWheel"
        >
          <div
            v-if="treeResult.headingCount === 0"
            class="sn-mindmap-empty"
          >
            <p class="sn-mindmap-empty-title">
              当前笔记暂无大纲标题
            </p>
            <p class="sn-mindmap-empty-desc">
              在笔记中添加标题（标题 1 / 标题 2 / 标题 3）后，即可自动生成思维导图。
            </p>
          </div>

          <svg
            v-else
            class="sn-mindmap-svg"
            width="100%"
            height="100%"
          >
            <g :transform="`translate(${panX}, ${panY}) scale(${scale})`">
              <path
                v-for="edge in layout.edges"
                :key="edge.id"
                class="sn-mm-edge"
                :d="edge.d"
              />

              <g
                v-for="node in layout.nodes"
                :key="node.id"
                class="sn-mm-node"
                :class="[
                  `is-depth-${Math.min(node.depth, 3)}`,
                  {
                    'is-expandable': node.hasExpandableText,
                    'is-text-expanded': node.textExpanded,
                    'is-resizing': resizingNodeId === node.id
                  }
                ]"
                :transform="`translate(${node.x}, ${node.y})`"
                @mousedown.stop
                @click="onNodeClick(node.id)"
                @contextmenu.prevent.stop="openNodeMenu($event, node.id)"
              >
                <rect
                  class="sn-mm-node-rect"
                  :width="node.width"
                  :height="node.height"
                  :rx="node.depth === 0 ? 10 : 7"
                />

                <text
                  v-for="(line, li) in node.titleLines"
                  :key="'t-' + li"
                  class="sn-mm-node-title"
                  :x="14"
                  :y="9 + 14 + li * 19"
                  :style="{ fontSize: node.fontSize + 'px' }"
                >
                  {{ line }}
                </text>

                <template v-if="node.textExpanded && node.bodyLines.length">
                  <line
                    class="sn-mm-node-sep"
                    :x1="12"
                    :x2="node.width - 12"
                    :y1="9 + node.titleLines.length * 19 + 4"
                    :y2="9 + node.titleLines.length * 19 + 4"
                  />
                  <text
                    v-for="(bline, bi) in node.bodyLines"
                    :key="'b-' + bi"
                    class="sn-mm-node-body"
                    :x="14"
                    :y="9 + node.titleLines.length * 19 + 8 + 13 + bi * 17"
                  >
                    {{ bline }}
                  </text>
                </template>

                <g
                  v-if="node.hasExpandableText"
                  class="sn-mm-text-toggle"
                  :transform="`translate(14, ${node.height - 9})`"
                  @click.stop="toggleNodeText(node.id)"
                >
                  <text class="sn-mm-text-toggle-label">
                    {{ node.textExpanded ? '▴ 收起文字' : (node.hasBody ? '▾ 展开正文' : '▾ 展开全文') }}
                  </text>
                </g>

                <g
                  v-if="node.headingIndex >= 0"
                  class="sn-mm-locate-btn"
                  :transform="`translate(${node.width - 24}, 6)`"
                  @click.stop="locateHeading(node.headingIndex)"
                >
                  <title>定位到正文标题</title>
                  <rect
                    width="16"
                    height="16"
                    rx="4"
                    class="sn-mm-locate-bg"
                  />
                  <path
                    d="M5 11L11 5M7 5h4v4"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.5"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                  />
                </g>

                <!-- v2.8.3-1：右侧边缘把手全节点可用；左侧分支节点同时提供左边缘把手，双边均可调宽且不与折叠圆点重叠 -->
                <g
                  v-if="node.side === 'left'"
                  class="sn-mm-resize-handle is-left-edge"
                  :class="{ 'is-active': resizingNodeId === node.id }"
                  transform="translate(-1, 4)"
                  @mousedown.stop.prevent="onNodeResizeStart($event, node.id, -1)"
                  @click.stop
                  @dblclick.stop.prevent="resetSingleNodeWidth(node.id)"
                >
                  <title>拖动左边缘调节节点宽度（双击恢复默认）</title>
                  <rect
                    class="sn-mm-resize-hit"
                    width="8"
                    :height="Math.max(12, node.height - 8)"
                  />
                  <line
                    class="sn-mm-resize-bar"
                    x1="3"
                    x2="3"
                    y1="2"
                    :y2="Math.max(10, node.height - 10)"
                  />
                </g>

                <g
                  class="sn-mm-resize-handle is-right-edge"
                  :class="{ 'is-active': resizingNodeId === node.id }"
                  :transform="`translate(${node.width - 7}, 4)`"
                  @mousedown.stop.prevent="onNodeResizeStart($event, node.id, 1)"
                  @click.stop
                  @dblclick.stop.prevent="resetSingleNodeWidth(node.id)"
                >
                  <title>拖动右边缘调节节点宽度（双击恢复默认）</title>
                  <rect
                    class="sn-mm-resize-hit"
                    width="8"
                    :height="Math.max(12, node.height - 8)"
                  />
                  <line
                    class="sn-mm-resize-bar"
                    x1="5"
                    x2="5"
                    y1="2"
                    :y2="Math.max(10, node.height - 10)"
                  />
                </g>
              </g>

              <g
                v-for="node in foldButtons"
                :key="'fold-' + node.id"
                class="sn-mm-fold-btn"
                :class="{ 'is-collapsed': node.collapsed }"
                :transform="`translate(${node.foldBtn.x}, ${node.foldBtn.y})`"
                @mousedown.stop
                @click.stop="toggleBranch(node.id)"
              >
                <title>{{ node.collapsed ? `展开 ${node.hiddenCount} 个子节点` : '折叠分支' }}</title>
                <circle
                  r="9"
                  class="sn-mm-fold-circle"
                />
                <text
                  class="sn-mm-fold-text"
                  text-anchor="middle"
                  dominant-baseline="central"
                >
                  {{ node.collapsed ? `+${node.hiddenCount}` : '−' }}
                </text>
              </g>
            </g>
          </svg>
        </div>

        <footer class="sn-mindmap-footer">
          <span>左键拖动画布 · 滚轮缩放 · 拖动节点边缘调节宽度（双击还原） · 点击节点可展开/折叠文字 · 右键节点可跳转到文档位置</span>
        </footer>

        <div
          v-if="nodeMenu.visible && nodeMenu.node"
          class="sn-mm-ctx-menu"
          :style="{ left: nodeMenu.x + 'px', top: nodeMenu.y + 'px' }"
          role="menu"
          @mousedown.stop
          @contextmenu.prevent
        >
          <button
            type="button"
            class="sn-mm-ctx-item is-primary"
            @click="handleNodeMenuAction('locate')"
          >
            跳转到文档位置
          </button>
          <button
            v-if="nodeMenu.node.hasExpandableText"
            type="button"
            class="sn-mm-ctx-item"
            @click="handleNodeMenuAction('toggleText')"
          >
            {{ nodeMenu.node.textExpanded ? '收起文字' : (nodeMenu.node.hasBody ? '展开正文' : '展开全文') }}
          </button>
          <button
            v-if="nodeMenu.node.hasChildren"
            type="button"
            class="sn-mm-ctx-item"
            @click="handleNodeMenuAction('toggleBranch')"
          >
            {{ nodeMenu.node.collapsed ? '展开分支' : '折叠分支' }}
          </button>
          <button
            v-if="nodeMenu.node.customWidth"
            type="button"
            class="sn-mm-ctx-item"
            @click="handleNodeMenuAction('resetWidth')"
          >
            恢复默认宽度
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, watch, nextTick, onBeforeUnmount } from 'vue'
import {
  MINDMAP_LAYOUTS,
  buildMindmapTree,
  collectBranchIds
} from '@/utils/mindmapTree'
import {
  computeMindmapLayout,
  clampMindmapNodeWidth
} from '@/utils/mindmapLayout'
import { getUserPreference, setUserPreference } from '@/api/preferences'

const STORAGE_KEY = 'sn_mindmap_layout'
const WIDTHS_STORAGE_KEY = 'sn_mindmap_node_widths'
const WIDTHS_PREF_KEY = 'mindmap_node_widths'
const WIDTHS_STORAGE_MAX_NOTES = 50
const VALID_LAYOUTS = new Set(MINDMAP_LAYOUTS.map((l) => l.id))

function readStoredLayout() {
  try {
    const val = localStorage.getItem(STORAGE_KEY)
    if (val && VALID_LAYOUTS.has(val)) return val
  } catch { /* ignore */ }
  return 'logic'
}

function readAllStoredWidthEntries() {
  try {
    const raw = localStorage.getItem(WIDTHS_STORAGE_KEY)
    if (!raw) return {}
    const parsed = JSON.parse(raw)
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      return parsed
    }
  } catch { /* ignore */ }
  return {}
}

function sanitizeWidthEntry(entry) {
  const map = new Map()
  if (!entry || typeof entry !== 'object' || Array.isArray(entry)) return map
  for (const [k, v] of Object.entries(entry)) {
    const n = Number(v)
    if (Number.isFinite(n) && n > 0) map.set(k, clampMindmapNodeWidth(n))
  }
  return map
}

function readStoredNodeWidths(primaryKey, fallbackKey = '') {
  const all = readAllStoredWidthEntries()
  if (primaryKey && all[primaryKey]) return sanitizeWidthEntry(all[primaryKey])
  if (fallbackKey && all[fallbackKey]) return sanitizeWidthEntry(all[fallbackKey])
  return new Map()
}

function writeAllStoredWidthEntries(all) {
  const trimmed = { ...all }
  const keys = Object.keys(trimmed)
  if (keys.length > WIDTHS_STORAGE_MAX_NOTES) {
    for (const oldKey of keys.slice(0, keys.length - WIDTHS_STORAGE_MAX_NOTES)) {
      delete trimmed[oldKey]
    }
  }
  try {
    localStorage.setItem(WIDTHS_STORAGE_KEY, JSON.stringify(trimmed))
  } catch { /* ignore */ }
  return trimmed
}

function saveStoredNodeWidths(primaryKey, widthsMap, fallbackKey = '') {
  if (!primaryKey) return null
  const all = readAllStoredWidthEntries()
  delete all[primaryKey]
  if (fallbackKey && fallbackKey !== primaryKey) delete all[fallbackKey]
  if (widthsMap && widthsMap.size > 0) {
    const obj = {}
    for (const [k, v] of widthsMap.entries()) obj[k] = clampMindmapNodeWidth(v)
    all[primaryKey] = obj
  }
  return writeAllStoredWidthEntries(all)
}

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  noteId: { type: [Number, String], default: '' },
  noteSyncId: { type: String, default: '' },
  syncRemote: { type: Boolean, default: true },
  noteTitle: { type: String, default: '' },
  noteHtml: { type: String, default: '' }
})

const emit = defineEmits(['update:modelValue', 'locate'])

const stageRef = ref(null)
const layoutType = ref(readStoredLayout())
const collapsedIds = ref(new Set())
const expandedTextIds = ref(new Set())
const nodeWidths = ref(new Map())
const resizingNodeId = ref('')
const scale = ref(1)
const panX = ref(40)
const panY = ref(40)
const dragging = ref(false)
const isFullscreen = ref(false)
const nodeMenu = ref({ visible: false, x: 0, y: 0, node: null })
let dragStart = null
let resizeState = null
let suppressNextNodeClick = false
let remoteSaveTimer = null
let userModifiedWidthsInOpen = false

const primaryWidthKey = computed(() => {
  if (props.noteSyncId && String(props.noteSyncId).trim()) return String(props.noteSyncId).trim()
  if (props.noteId || props.noteId === 0) return String(props.noteId)
  return ''
})

const fallbackWidthKey = computed(() => {
  if (props.noteSyncId && (props.noteId || props.noteId === 0)) return String(props.noteId)
  return ''
})

const hasCustomNodeWidths = computed(() => nodeWidths.value.size > 0)

function persistNodeWidths(widthsMap) {
  const key = primaryWidthKey.value
  if (!key) return
  const savedAll = saveStoredNodeWidths(key, widthsMap, fallbackWidthKey.value)
  if (!props.syncRemote || !savedAll) return
  if (remoteSaveTimer) clearTimeout(remoteSaveTimer)
  remoteSaveTimer = setTimeout(() => {
    remoteSaveTimer = null
    setUserPreference(WIDTHS_PREF_KEY, savedAll).catch(() => { /* ignore offline */ })
  }, 300)
}

async function syncRemoteNodeWidths() {
  const key = primaryWidthKey.value
  if (!props.syncRemote || !key) return
  try {
    const resp = await getUserPreference(WIDTHS_PREF_KEY)
    const remoteAll = resp?.data?.value
    if (!remoteAll || typeof remoteAll !== 'object' || Array.isArray(remoteAll)) return
    const merged = writeAllStoredWidthEntries({
      ...readAllStoredWidthEntries(),
      ...remoteAll
    })
    if (!props.modelValue || userModifiedWidthsInOpen) return
    const remoteEntry = merged[key] || (fallbackWidthKey.value ? merged[fallbackWidthKey.value] : null)
    const nextMap = sanitizeWidthEntry(remoteEntry)
    let changed = nextMap.size !== nodeWidths.value.size
    if (!changed) {
      for (const [k, v] of nextMap.entries()) {
        if (nodeWidths.value.get(k) !== v) {
          changed = true
          break
        }
      }
    }
    if (changed) {
      nodeWidths.value = nextMap
      nextTick(fitToView)
    }
  } catch { /* ignore offline / unauthenticated */ }
}

const treeResult = computed(() => buildMindmapTree(props.noteTitle, props.noteHtml))

const layout = computed(() => computeMindmapLayout(treeResult.value.root, {
  layoutType: layoutType.value,
  collapsedIds: collapsedIds.value,
  expandedTextIds: expandedTextIds.value,
  nodeWidths: nodeWidths.value
}))

const foldButtons = computed(() => layout.value.nodes.filter((n) => n.hasChildren && n.foldBtn))

function close() {
  closeNodeMenu()
  isFullscreen.value = false
  emit('update:modelValue', false)
}

function toggleFullscreen() {
  closeNodeMenu()
  isFullscreen.value = !isFullscreen.value
  nextTick(fitToView)
}

function openNodeMenu(e, nodeId) {
  const node = typeof nodeId === 'string'
    ? layout.value.nodes.find((n) => n.id === nodeId)
    : nodeId
  if (!node) return
  const vw = window.innerWidth || 1024
  const vh = window.innerHeight || 768
  const estW = 152
  const estH = 112
  const x = Math.max(8, Math.min(e.clientX, vw - estW - 8))
  const y = Math.max(8, Math.min(e.clientY, vh - estH - 8))
  nodeMenu.value = { visible: true, x, y, node }
}

function closeNodeMenu() {
  if (nodeMenu.value.visible) {
    nodeMenu.value = { visible: false, x: 0, y: 0, node: null }
  }
}

function handleNodeMenuAction(action) {
  const target = nodeMenu.value.node
  closeNodeMenu()
  if (!target) return
  if (action === 'locate') {
    locateHeading(target.headingIndex)
  } else if (action === 'toggleText') {
    toggleNodeText(target.id)
  } else if (action === 'toggleBranch') {
    toggleBranch(target.id)
  } else if (action === 'resetWidth') {
    resetSingleNodeWidth(target.id)
  }
}

function selectLayout(id) {
  if (!VALID_LAYOUTS.has(id) || layoutType.value === id) return
  layoutType.value = id
  try {
    localStorage.setItem(STORAGE_KEY, id)
  } catch { /* ignore */ }
  nextTick(fitToView)
}

function toggleBranch(id) {
  const next = new Set(collapsedIds.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  collapsedIds.value = next
}

function toggleNodeText(id) {
  const next = new Set(expandedTextIds.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  expandedTextIds.value = next
}

function onNodeClick(nodeId) {
  if (suppressNextNodeClick) {
    suppressNextNodeClick = false
    return
  }
  const node = typeof nodeId === 'string'
    ? layout.value.nodes.find((n) => n.id === nodeId)
    : nodeId
  if (node?.hasExpandableText) {
    toggleNodeText(node.id)
  }
}

function resetSingleNodeWidth(id) {
  if (!nodeWidths.value.has(id)) return
  userModifiedWidthsInOpen = true
  const next = new Map(nodeWidths.value)
  next.delete(id)
  nodeWidths.value = next
  persistNodeWidths(next)
}

function resetAllNodeWidths() {
  if (!nodeWidths.value.size) return
  userModifiedWidthsInOpen = true
  nodeWidths.value = new Map()
  persistNodeWidths(nodeWidths.value)
  nextTick(fitToView)
}

function onNodeResizeStart(e, nodeId, dirOverride = 0) {
  closeNodeMenu()
  if (e.button !== 0) return
  const node = typeof nodeId === 'string'
    ? layout.value.nodes.find((n) => n.id === nodeId)
    : nodeId
  if (!node) return
  resizingNodeId.value = node.id
  resizeState = {
    id: node.id,
    startX: e.clientX,
    startWidth: nodeWidths.value.get(node.id) ?? node.width,
    direction: dirOverride || (node.side === 'left' ? -1 : 1),
    moved: false
  }
  window.addEventListener('mousemove', onNodeResizeMove)
  window.addEventListener('mouseup', onNodeResizeUp)
}

function onNodeResizeMove(e) {
  if (!resizeState) return
  const dxPx = e.clientX - resizeState.startX
  if (Math.abs(dxPx) >= 2) resizeState.moved = true
  const dx = dxPx / (scale.value || 1)
  const nextW = clampMindmapNodeWidth(resizeState.startWidth + dx * resizeState.direction)
  if (nodeWidths.value.get(resizeState.id) === nextW) return
  const next = new Map(nodeWidths.value)
  next.set(resizeState.id, nextW)
  nodeWidths.value = next
}

function onNodeResizeUp() {
  const wasMoved = Boolean(resizeState?.moved)
  resizeState = null
  resizingNodeId.value = ''
  window.removeEventListener('mousemove', onNodeResizeMove)
  window.removeEventListener('mouseup', onNodeResizeUp)
  if (wasMoved) {
    userModifiedWidthsInOpen = true
    persistNodeWidths(nodeWidths.value)
    suppressNextNodeClick = true
    setTimeout(() => { suppressNextNodeClick = false }, 0)
  }
}

function expandAllBranches() {
  // v2.8.3-2 方案 A：两段式联动展开
  // 1) 若存在被折叠的分支，优先展开全部分支（保持简洁的大纲树视图）；
  // 2) 若全部分支均已展开，再点一键展开所有节点的正文/超长标题。
  if (collapsedIds.value.size > 0) {
    collapsedIds.value = new Set()
    nextTick(fitToView)
    return
  }
  const expandableIds = layout.value.nodes
    .filter((n) => n.hasExpandableText)
    .map((n) => n.id)
  if (expandableIds.length > 0) {
    expandedTextIds.value = new Set(expandableIds)
  }
  nextTick(fitToView)
}

function collapseBranches() {
  // v2.8.3-2 方案 A：两段式联动折叠，兼顾多级标题、单层标题与已折叠根节点
  const root = treeResult.value.root
  const rootId = root?.id || 'root'
  const hasExpandedText = expandedTextIds.value.size > 0
  const subBranchIds = collectBranchIds(root, 1)

  if (collapsedIds.value.has(rootId)) {
    if (hasExpandedText) expandedTextIds.value = new Set()
    nextTick(fitToView)
    return
  }

  if (subBranchIds.length > 0) {
    const allSubCollapsed = subBranchIds.every((id) => collapsedIds.value.has(id))
    if (!allSubCollapsed || hasExpandedText) {
      expandedTextIds.value = new Set()
      collapsedIds.value = new Set(subBranchIds)
    } else {
      collapsedIds.value = new Set([rootId])
    }
    nextTick(fitToView)
    return
  }

  // 单层标题笔记（无二级及以下子分支）：先收起全部已展开正文，若已收起则折叠至根节点
  if (hasExpandedText) {
    expandedTextIds.value = new Set()
  } else if (root?.children?.length > 0) {
    collapsedIds.value = new Set([rootId])
  }
  nextTick(fitToView)
}

function locateHeading(headingIndex) {
  close()
  emit('locate', headingIndex)
}

function zoomBy(delta) {
  const next = Math.max(0.25, Math.min(2.5, Math.round((scale.value + delta) * 100) / 100))
  const el = stageRef.value
  if (el) {
    const cx = el.clientWidth / 2
    const cy = el.clientHeight / 2
    const ratio = next / scale.value
    panX.value = cx - (cx - panX.value) * ratio
    panY.value = cy - (cy - panY.value) * ratio
  }
  scale.value = next
}

function fitToView() {
  const el = stageRef.value
  if (!el || treeResult.value.headingCount === 0) return
  const vw = el.clientWidth || 800
  const vh = el.clientHeight || 520
  const b = layout.value.bounds
  const pad = 40
  const sx = (vw - pad * 2) / b.width
  const sy = (vh - pad * 2) / b.height
  const nextScale = Math.max(0.3, Math.min(1.15, Math.min(sx, sy)))
  scale.value = Math.round(nextScale * 100) / 100
  panX.value = Math.round((vw - b.width * scale.value) / 2 - b.minX * scale.value)
  panY.value = Math.round((vh - b.height * scale.value) / 2 - b.minY * scale.value)
}

function onStageWheel(e) {
  const el = stageRef.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  const mx = e.clientX - rect.left
  const my = e.clientY - rect.top
  const factor = e.deltaY < 0 ? 1.1 : 0.91
  const next = Math.max(0.25, Math.min(2.5, scale.value * factor))
  const ratio = next / scale.value
  panX.value = mx - (mx - panX.value) * ratio
  panY.value = my - (my - panY.value) * ratio
  scale.value = next
}

function onStageMouseDown(e) {
  closeNodeMenu()
  if (e.button !== 0) return
  dragging.value = true
  dragStart = { x: e.clientX, y: e.clientY, panX: panX.value, panY: panY.value }
  window.addEventListener('mousemove', onWindowMouseMove)
  window.addEventListener('mouseup', onWindowMouseUp)
}

function onWindowMouseMove(e) {
  if (!dragging.value || !dragStart) return
  panX.value = dragStart.panX + (e.clientX - dragStart.x)
  panY.value = dragStart.panY + (e.clientY - dragStart.y)
}

function onWindowMouseUp() {
  dragging.value = false
  dragStart = null
  window.removeEventListener('mousemove', onWindowMouseMove)
  window.removeEventListener('mouseup', onWindowMouseUp)
}

function onKeydown(e) {
  if (props.modelValue && e.key === 'Escape') {
    e.preventDefault()
    if (nodeMenu.value.visible) {
      closeNodeMenu()
    } else if (isFullscreen.value) {
      toggleFullscreen()
    } else {
      close()
    }
  }
}

watch(() => props.modelValue, (open) => {
  if (open) {
    isFullscreen.value = false
    closeNodeMenu()
    expandedTextIds.value = new Set()
    userModifiedWidthsInOpen = false
    nodeWidths.value = readStoredNodeWidths(primaryWidthKey.value, fallbackWidthKey.value)
    // 节点过多时默认折叠第 2 层及以下，防止首次打开视觉过载
    if (treeResult.value.totalNodes > 40) {
      collapsedIds.value = new Set(collectBranchIds(treeResult.value.root, 2))
    } else {
      collapsedIds.value = new Set()
    }
    window.addEventListener('keydown', onKeydown)
    nextTick(fitToView)
    syncRemoteNodeWidths()
  } else {
    window.removeEventListener('keydown', onKeydown)
    onWindowMouseUp()
    onNodeResizeUp()
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  onWindowMouseUp()
  onNodeResizeUp()
  if (remoteSaveTimer) {
    clearTimeout(remoteSaveTimer)
    remoteSaveTimer = null
  }
})
</script>

<style scoped src="@/styles/note-mindmap.css"></style>
