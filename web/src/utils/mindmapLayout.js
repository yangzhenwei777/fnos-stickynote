// mindmapLayout.js — v2.8.1 纯前端 SVG 思维导图 4 种结构布局引擎（零外部依赖）
// 支持：logic（逻辑结构图）、mindmap（思维导图左右均衡）、org（组织架构图）、catalog（目录组织图）

import { countDescendants } from './mindmapTree'

const PAD_X = 14
const PAD_Y = 9
const TITLE_LINE_H = 19
const BODY_LINE_H = 17
const BODY_GAP = 8
const EXPAND_FOOTER_H = 18
const H_GAP = 54
const V_GAP = 16
const ORG_H_GAP = 22
const ORG_V_GAP = 46
const CAT_INDENT = 34
const CAT_V_GAP = 12

export const MINDMAP_NODE_MIN_WIDTH = 100
export const MINDMAP_NODE_MAX_WIDTH = 640

export function clampMindmapNodeWidth(width) {
  const num = Number(width)
  if (!Number.isFinite(num)) return MINDMAP_NODE_MIN_WIDTH
  return Math.round(Math.max(MINDMAP_NODE_MIN_WIDTH, Math.min(MINDMAP_NODE_MAX_WIDTH, num)))
}

function normalizeNodeWidthsMap(raw) {
  if (!raw) return null
  if (raw instanceof Map) return raw.size ? raw : null
  if (typeof raw === 'object') {
    const map = new Map()
    for (const [k, v] of Object.entries(raw)) {
      const n = Number(v)
      if (Number.isFinite(n) && n > 0) map.set(k, clampMindmapNodeWidth(n))
    }
    return map.size ? map : null
  }
  return null
}

function charUnits(ch) {
  const code = ch.codePointAt(0)
  if (!code) return 1
  if (code <= 0x7f) return 0.56
  return 1.0
}

function measureUnits(str) {
  let u = 0
  for (const ch of str) u += charUnits(ch)
  return u
}

/**
 * 按视觉字符宽折行（兼顾中英文混排，无需 DOM 测量）。
 * @param {string} text
 * @param {number} maxUnits 每行最大中文字符等宽单位
 * @param {number} [maxLines=0] 0 表示不限制行数
 */
export function wrapMindmapLines(text, maxUnits, maxLines = 0) {
  if (!text) return { lines: [], truncated: false }
  const paragraphs = String(text).replace(/\r\n/g, '\n').split('\n')
  const lines = []
  let truncated = false

  for (const para of paragraphs) {
    const trimmed = para.trim()
    if (!trimmed) continue
    let cur = ''
    let curUnits = 0
    for (const ch of trimmed) {
      const cu = charUnits(ch)
      if (cur && curUnits + cu > maxUnits) {
        lines.push(cur)
        cur = ch
        curUnits = cu
        if (maxLines > 0 && lines.length >= maxLines) {
          truncated = true
          break
        }
      } else {
        cur += ch
        curUnits += cu
      }
    }
    if (truncated) break
    if (cur) {
      lines.push(cur)
      if (maxLines > 0 && lines.length >= maxLines) {
        // 检查是否还有后续非空段落
        const idx = paragraphs.indexOf(para)
        if (paragraphs.slice(idx + 1).some((p) => p.trim())) {
          truncated = true
          break
        }
      }
    }
  }

  if (truncated && lines.length > 0) {
    const last = lines[lines.length - 1]
    lines[lines.length - 1] = last.length > 1 ? `${last.slice(0, -1)}…` : `${last}…`
  }
  return { lines, truncated }
}

function buildMetricsNode(raw, depth, layoutType, collapsedSet, expandedTextSet, nodeWidthsMap) {
  const isRoot = depth === 0
  const fontSize = isRoot ? 15 : (depth === 1 ? 13.5 : 13)
  const bodyFontSize = 12
  const customRaw = nodeWidthsMap ? nodeWidthsMap.get(raw.id) : undefined
  const customWidth = Number.isFinite(customRaw) && customRaw > 0 ? clampMindmapNodeWidth(customRaw) : null

  const locateReserve = raw.headingIndex >= 0 ? 18 : 0
  const maxTitleUnits = customWidth
    ? Math.max(4, (customWidth - PAD_X * 2 - locateReserve) / fontSize)
    : (isRoot ? 15 : (layoutType === 'org' ? 11 : 14))
  const titleExpanded = expandedTextSet.has(raw.id)
  const wrappedTitle = wrapMindmapLines(raw.text, maxTitleUnits, titleExpanded ? 0 : 2)
  const hasBody = Boolean(raw.bodyText && raw.bodyText.trim())
  const hasExpandableText = hasBody || wrappedTitle.truncated
  const textExpanded = hasExpandableText && titleExpanded

  let bodyLines = []
  if (textExpanded && hasBody) {
    const maxBodyUnits = customWidth
      ? Math.max(6, (customWidth - PAD_X * 2) / bodyFontSize)
      : (layoutType === 'org' ? 14 : 18)
    bodyLines = wrapMindmapLines(raw.bodyText, maxBodyUnits, customWidth ? 40 : 14).lines
  }

  let width
  if (customWidth) {
    width = customWidth
  } else {
    const maxTitlePx = wrappedTitle.lines.reduce((m, l) => Math.max(m, measureUnits(l) * fontSize), 0)
    const maxBodyPx = bodyLines.reduce((m, l) => Math.max(m, measureUnits(l) * bodyFontSize), 0)
    const minW = isRoot ? 116 : 92
    const maxW = layoutType === 'org' ? 210 : (textExpanded && hasBody ? 280 : 236)
    const contentW = Math.max(maxTitlePx, maxBodyPx, hasExpandableText ? 76 : 0)
    width = Math.round(Math.min(maxW, Math.max(minW, contentW + PAD_X * 2)))
  }

  const titleH = Math.max(1, wrappedTitle.lines.length) * TITLE_LINE_H
  const bodyH = bodyLines.length > 0 ? BODY_GAP + bodyLines.length * BODY_LINE_H : 0
  const footerH = hasExpandableText ? EXPAND_FOOTER_H : 0
  const height = Math.round(PAD_Y * 2 + titleH + bodyH + footerH)

  const hasChildren = Array.isArray(raw.children) && raw.children.length > 0
  const collapsed = hasChildren && collapsedSet.has(raw.id)
  const hiddenCount = collapsed ? countDescendants(raw) : 0
  const children = collapsed
    ? []
    : (raw.children || []).map((c) => buildMetricsNode(c, depth + 1, layoutType, collapsedSet, expandedTextSet, nodeWidthsMap))

  return {
    id: raw.id,
    text: raw.text,
    level: raw.level,
    depth,
    headingIndex: raw.headingIndex,
    width,
    customWidth: Boolean(customWidth),
    height,
    fontSize,
    titleLines: wrappedTitle.lines,
    bodyLines,
    hasBody,
    hasExpandableText,
    textExpanded,
    hasChildren,
    collapsed,
    hiddenCount,
    children,
    x: 0,
    y: 0,
    side: 'right',
    foldBtn: null
  }
}

function measureSubtreeHeight(node) {
  if (!node.children.length) {
    node._subH = node.height
    return node._subH
  }
  let sum = 0
  for (let i = 0; i < node.children.length; i++) {
    sum += measureSubtreeHeight(node.children[i])
    if (i > 0) sum += V_GAP
  }
  node._subH = Math.max(node.height, sum)
  return node._subH
}

function placeHorizontal(node, x, topY, dir, nodes, edges) {
  node.side = dir >= 0 ? 'right' : 'left'
  node.x = dir >= 0 ? x : x - node.width
  node.y = topY + (node._subH - node.height) / 2
  if (node.hasChildren) {
    // v2.8.3-1：折叠圆点外移至距节点边缘 13px（半径 9px，留 4px 净空），彻底避免与边缘调宽把手重叠
    node.foldBtn = {
      x: dir >= 0 ? node.x + node.width + 13 : node.x - 13,
      y: node.y + node.height / 2
    }
  }
  nodes.push(node)

  if (!node.children.length) return
  let totalChildrenH = 0
  for (let i = 0; i < node.children.length; i++) {
    totalChildrenH += node.children[i]._subH
    if (i > 0) totalChildrenH += V_GAP
  }
  let curY = topY + (node._subH - totalChildrenH) / 2
  const startX = dir >= 0 ? node.x + node.width : node.x
  const startY = node.y + node.height / 2

  for (const child of node.children) {
    const nextX = dir >= 0 ? node.x + node.width + H_GAP : node.x - H_GAP
    placeHorizontal(child, nextX, curY, dir, nodes, edges)
    const endX = dir >= 0 ? child.x : child.x + child.width
    const endY = child.y + child.height / 2
    const midX = (startX + endX) / 2
    edges.push({
      id: `${node.id}->${child.id}`,
      d: `M ${startX} ${startY} C ${midX} ${startY}, ${midX} ${endY}, ${endX} ${endY}`
    })
    curY += child._subH + V_GAP
  }
}

function layoutLogic(root, nodes, edges) {
  measureSubtreeHeight(root)
  placeHorizontal(root, 0, 0, 1, nodes, edges)
}

function layoutMindmap(root, nodes, edges) {
  const allChildren = root.children
  const rightCount = Math.ceil(allChildren.length / 2)
  const rightKids = allChildren.slice(0, rightCount)
  const leftKids = allChildren.slice(rightCount)

  const sumH = (arr) => arr.reduce((acc, c, i) => acc + measureSubtreeHeight(c) + (i > 0 ? V_GAP : 0), 0)
  const rightH = sumH(rightKids)
  const leftH = sumH(leftKids)
  const totalH = Math.max(root.height, rightH, leftH)

  root.side = 'center'
  root.x = 0
  root.y = (totalH - root.height) / 2
  if (root.hasChildren) {
    root.foldBtn = { x: root.x + root.width / 2, y: root.y + root.height + 11 }
  }
  nodes.push(root)

  const placeSide = (kids, sideH, dir) => {
    let curY = (totalH - sideH) / 2
    const startX = dir >= 0 ? root.x + root.width : root.x
    const startY = root.y + root.height / 2
    for (const child of kids) {
      const nextX = dir >= 0 ? root.x + root.width + H_GAP : root.x - H_GAP
      placeHorizontal(child, nextX, curY, dir, nodes, edges)
      const endX = dir >= 0 ? child.x : child.x + child.width
      const endY = child.y + child.height / 2
      const midX = (startX + endX) / 2
      edges.push({
        id: `${root.id}->${child.id}`,
        d: `M ${startX} ${startY} C ${midX} ${startY}, ${midX} ${endY}, ${endX} ${endY}`
      })
      curY += child._subH + V_GAP
    }
  }

  placeSide(rightKids, rightH, 1)
  placeSide(leftKids, leftH, -1)
}

function measureSubtreeWidth(node) {
  if (!node.children.length) {
    node._subW = node.width
    return node._subW
  }
  let sum = 0
  for (let i = 0; i < node.children.length; i++) {
    sum += measureSubtreeWidth(node.children[i])
    if (i > 0) sum += ORG_H_GAP
  }
  node._subW = Math.max(node.width, sum)
  return node._subW
}

function placeOrg(node, leftX, y, nodes, edges) {
  node.side = 'bottom'
  node.x = leftX + (node._subW - node.width) / 2
  node.y = y
  if (node.hasChildren) {
    node.foldBtn = { x: node.x + node.width / 2, y: node.y + node.height + 11 }
  }
  nodes.push(node)

  if (!node.children.length) return
  let totalW = 0
  for (let i = 0; i < node.children.length; i++) {
    totalW += node.children[i]._subW
    if (i > 0) totalW += ORG_H_GAP
  }
  let curX = leftX + (node._subW - totalW) / 2
  const startX = node.x + node.width / 2
  const startY = node.y + node.height
  const nextY = node.y + node.height + ORG_V_GAP

  for (const child of node.children) {
    placeOrg(child, curX, nextY, nodes, edges)
    const endX = child.x + child.width / 2
    const endY = child.y
    const midY = (startY + endY) / 2
    edges.push({
      id: `${node.id}->${child.id}`,
      d: `M ${startX} ${startY} C ${startX} ${midY}, ${endX} ${midY}, ${endX} ${endY}`
    })
    curX += child._subW + ORG_H_GAP
  }
}

function layoutOrg(root, nodes, edges) {
  measureSubtreeWidth(root)
  placeOrg(root, 0, 0, nodes, edges)
}

function layoutCatalog(root, nodes, edges) {
  let curY = 0
  const walk = (node, depth, parent) => {
    node.side = 'catalog'
    node.x = depth * CAT_INDENT
    node.y = curY
    if (node.hasChildren) {
      node.foldBtn = { x: node.x + node.width + 13, y: node.y + node.height / 2 }
    }
    nodes.push(node)
    if (parent) {
      const px = parent.x + 14
      const py = parent.y + parent.height
      const cx = node.x
      const cy = node.y + node.height / 2
      edges.push({
        id: `${parent.id}->${node.id}`,
        d: `M ${px} ${py} V ${cy} H ${cx}`
      })
    }
    curY += node.height + CAT_V_GAP
    for (const child of node.children) {
      walk(child, depth + 1, node)
    }
  }
  walk(root, 0, null)
}

/**
 * 计算思维导图节点坐标与连线路径。
 * @param {object} root 由 buildMindmapTree 生成的根节点
 * @param {{ layoutType?: string, collapsedIds?: Set<string>, expandedTextIds?: Set<string>, nodeWidths?: Map<string, number>|Record<string, number> }} [opts]
 */
export function computeMindmapLayout(root, opts = {}) {
  const layoutType = opts.layoutType || 'logic'
  const collapsedSet = opts.collapsedIds instanceof Set ? opts.collapsedIds : new Set()
  const expandedTextSet = opts.expandedTextIds instanceof Set ? opts.expandedTextIds : new Set()
  const nodeWidthsMap = normalizeNodeWidthsMap(opts.nodeWidths)

  if (!root) {
    return { nodes: [], edges: [], bounds: { minX: 0, minY: 0, maxX: 0, maxY: 0, width: 0, height: 0 } }
  }

  const metricRoot = buildMetricsNode(root, 0, layoutType, collapsedSet, expandedTextSet, nodeWidthsMap)
  const nodes = []
  const edges = []

  if (layoutType === 'mindmap') layoutMindmap(metricRoot, nodes, edges)
  else if (layoutType === 'org') layoutOrg(metricRoot, nodes, edges)
  else if (layoutType === 'catalog') layoutCatalog(metricRoot, nodes, edges)
  else layoutLogic(metricRoot, nodes, edges)

  let minX = Infinity
  let minY = Infinity
  let maxX = -Infinity
  let maxY = -Infinity
  for (const n of nodes) {
    minX = Math.min(minX, n.x - 28)
    minY = Math.min(minY, n.y - 24)
    maxX = Math.max(maxX, n.x + n.width + 32)
    maxY = Math.max(maxY, n.y + n.height + 28)
  }
  if (!Number.isFinite(minX)) {
    minX = 0; minY = 0; maxX = 0; maxY = 0
  }

  return {
    nodes,
    edges,
    bounds: {
      minX,
      minY,
      maxX,
      maxY,
      width: Math.max(1, maxX - minX),
      height: Math.max(1, maxY - minY)
    }
  }
}
