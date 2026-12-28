// mindmapTree.js — v2.8.1 大纲思维导图纯前端树构建（方案 A：标题为主树，正文按节折叠挂载）

export const MINDMAP_LAYOUTS = [
  { id: 'logic', label: '逻辑结构图' },
  { id: 'mindmap', label: '思维导图' },
  { id: 'org', label: '组织架构图' },
  { id: 'catalog', label: '目录组织图' }
]

const HEADING_RE = /^H([1-6])$/
const MAX_BODY_CHARS = 1800

function normalizeBlockText(el) {
  if (!el) return ''
  const tag = (el.tagName || '').toUpperCase()
  if (tag === 'UL' || tag === 'OL') {
    const items = []
    for (const li of el.querySelectorAll(':scope > li')) {
      const t = (li.textContent || '').replace(/\s+/g, ' ').trim()
      if (t) items.push(`• ${t}`)
    }
    return items.join('\n')
  }
  if (tag === 'TABLE') {
    const rows = []
    for (const tr of el.querySelectorAll('tr')) {
      const cells = Array.from(tr.querySelectorAll('th, td'))
        .map((c) => (c.textContent || '').replace(/\s+/g, ' ').trim())
        .filter(Boolean)
      if (cells.length) rows.push(cells.join(' | '))
    }
    return rows.join('\n')
  }
  if (tag === 'PRE') {
    return (el.textContent || '').replace(/\r\n/g, '\n').trim()
  }
  return (el.textContent || '').replace(/\s+/g, ' ').trim()
}

function appendBodyText(target, snippet) {
  if (!snippet) return
  if (target.bodyText.length >= MAX_BODY_CHARS) return
  const next = target.bodyText ? `${target.bodyText}\n${snippet}` : snippet
  target.bodyText = next.length > MAX_BODY_CHARS
    ? `${next.slice(0, MAX_BODY_CHARS).trimEnd()}…`
    : next
}

/**
 * 判断笔记 HTML 是否包含至少一个非空标题（h1~h6）。
 * @param {string} html
 * @returns {boolean}
 */
export function hasMindmapOutline(html) {
  if (typeof html !== 'string' || !html.trim()) return false
  const doc = new DOMParser().parseFromString(html, 'text/html')
  for (const node of doc.body.querySelectorAll('h1, h2, h3, h4, h5, h6')) {
    if ((node.textContent || '').trim()) return true
  }
  return false
}

/**
 * 从已消毒的笔记 HTML 构建大纲思维导图树：
 * - 根节点为笔记标题；
 * - h1~h6 按层级自动挂接（支持跳级容错，如 H1 直连 H3）；
 * - 每个标题下方的正文/列表/表格归属该标题的 `bodyText`（默认折叠，点击展开）。
 * @param {string} title
 * @param {string} html
 * @param {number} [maxHeadings=120]
 */
export function buildMindmapTree(title, html, maxHeadings = 120) {
  const root = {
    id: 'root',
    level: 0,
    headingIndex: -1,
    text: (typeof title === 'string' && title.trim()) ? title.trim() : '无标题',
    bodyText: '',
    children: []
  }

  if (typeof html !== 'string' || !html.trim()) {
    return { root, headingCount: 0, totalNodes: 1 }
  }

  const doc = new DOMParser().parseFromString(html, 'text/html')
  const stack = [root]
  let currentTarget = root
  let headingCount = 0
  let domHeadingIndex = 0

  const walkChildren = (container) => {
    for (const child of Array.from(container.childNodes)) {
      if (child.nodeType === 3) {
        const txt = (child.textContent || '').trim()
        if (txt) appendBodyText(currentTarget, txt)
        continue
      }
      if (child.nodeType !== 1) continue
      const tag = (child.tagName || '').toUpperCase()
      const hm = HEADING_RE.exec(tag)
      if (hm) {
        const text = (child.textContent || '').replace(/\s+/g, ' ').trim()
        const level = Number(hm[1])
        const matchedIdx = domHeadingIndex
        domHeadingIndex += 1
        if (!text || headingCount >= maxHeadings) continue
        const node = {
          id: `h-${headingCount}`,
          level,
          headingIndex: matchedIdx,
          text,
          bodyText: '',
          children: []
        }
        headingCount += 1
        while (stack.length > 1 && stack[stack.length - 1].level >= level) {
          stack.pop()
        }
        stack[stack.length - 1].children.push(node)
        stack.push(node)
        currentTarget = node
      } else if (tag === 'DIV' || tag === 'SECTION' || tag === 'ARTICLE') {
        if (child.querySelector('h1, h2, h3, h4, h5, h6')) {
          walkChildren(child)
        } else {
          appendBodyText(currentTarget, normalizeBlockText(child))
        }
      } else {
        appendBodyText(currentTarget, normalizeBlockText(child))
      }
    }
  }

  walkChildren(doc.body)
  return { root, headingCount, totalNodes: headingCount + 1 }
}

/**
 * 统计节点下的全部后代数量（用于折叠态 `+N` 徽标）。
 * @param {object} node
 * @returns {number}
 */
export function countDescendants(node) {
  if (!node || !Array.isArray(node.children) || !node.children.length) return 0
  let sum = 0
  for (const child of node.children) {
    sum += 1 + countDescendants(child)
  }
  return sum
}

/**
 * 收集树中所有包含子节点的节点 ID（可选最小层级过滤）。
 * @param {object} root
 * @param {number} [minDepth=1]
 * @returns {string[]}
 */
export function collectBranchIds(root, minDepth = 1) {
  const ids = []
  const walk = (node, depth) => {
    if (!node || !Array.isArray(node.children) || !node.children.length) return
    if (depth >= minDepth) ids.push(node.id)
    for (const child of node.children) walk(child, depth + 1)
  }
  walk(root, 0)
  return ids
}
