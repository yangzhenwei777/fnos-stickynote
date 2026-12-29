import { TableCell, TableHeader, TableRow } from '@tiptap/extension-table'

// tableExt.js — 表格单元格列宽回读扩展（v2.2.2 R3）。
//
// 为什么需要：Tiptap v3 的 TableCell/TableHeader `colwidth.parseHTML` 只认两条通道——
//   ① 单元格自身的 `colwidth` 属性（首选，服务端白名单 R2 起放行）
//   ② `colgroup > col` 的 **width 属性**（回退；注意**只认属性、不认 style**）
// 而 Tiptap 自身序列化写的是 `<col style="width:180px">`，R2 之前入库的存量内容
// 也只有 style 一条通道 ⇒ 重编辑时列宽全丢（用户实测缺陷）。
//
// R2 曾用「载入前正则改写 HTML」补写 width 属性，因正则未吞掉标签收尾 `>` 而
// 在 colgroup 内残留 `>` 文本，演变成「点一次编辑多一行 >」的 P0 缺陷（见
// tableColWidth.js 头注）。R3 改为**在节点解析层**扩展第三条通道（col 的 style），
// 不改写任何内容字符串：载入即正确、序列化自然收敛到规范形态、往返幂等。

/** col 的 style 中的显式像素宽度（min-width 不算显式列宽） */
const COL_STYLE_WIDTH_RE = /(?:^|;)\s*width\s*:\s*(\d+(?:\.\d+)?)px\s*(?:;|$)/i

/**
 * 从 `colgroup > col` 读显式像素宽度：先 width 属性，再 style 的 width 声明。
 * @param {Element|null} col
 * @returns {number|null}
 */
export function readColWidthFromCol (col) {
  if (!col || !col.getAttribute) return null
  const attr = (col.getAttribute('width') || '').trim()
  if (attr && /^\d+(?:\.\d+)?$/.test(attr)) return Math.round(parseFloat(attr))
  const m = COL_STYLE_WIDTH_RE.exec(col.getAttribute('style') || '')
  return m ? Math.round(parseFloat(m[1])) : null
}

/**
 * 收集归属于当前 table 的全部直接 <col> 定义（展开 col[span]，排除嵌套子表内的 colgroup）。
 * @param {Element} table
 * @returns {Element[]}
 */
function collectTableCols (table) {
  const cols = []
  for (const child of Array.from(table.children)) {
    const tag = child.tagName && child.tagName.toUpperCase()
    if (tag !== 'COLGROUP') continue
    for (const c of Array.from(child.children)) {
      if (!c.tagName || c.tagName.toUpperCase() !== 'COL') continue
      const spRaw = parseInt(c.getAttribute('span') || '1', 10)
      const span = Number.isFinite(spRaw) && spRaw > 0 ? spRaw : 1
      for (let i = 0; i < span; i++) cols.push(c)
    }
  }
  return cols
}

/**
 * 计算单元格在所属表格中的真实逻辑列起始下标与跨列数（兼容 colspan / rowspan 与嵌套表）。
 * 按 HTML 表格占格规则逐行推进，修复按 DOM 子节点序号取 col 在合并单元格后错位的问题（X13）。
 * @param {Element} table
 * @param {Element} cell
 * @returns {{ startCol: number, colspan: number }|null}
 */
export function resolveCellColumnRange (table, cell) {
  if (!table || !cell) return null
  const rows = []
  for (const child of Array.from(table.children)) {
    const tag = child.tagName && child.tagName.toUpperCase()
    if (tag === 'TR') {
      rows.push(child)
    } else if (tag === 'THEAD' || tag === 'TBODY' || tag === 'TFOOT') {
      for (const tr of Array.from(child.children)) {
        if (tr.tagName && tr.tagName.toUpperCase() === 'TR') rows.push(tr)
      }
    }
  }
  const occupied = []
  for (let r = 0; r < rows.length; r++) {
    if (!occupied[r]) occupied[r] = []
    let colIdx = 0
    for (const el of Array.from(rows[r].children)) {
      const tag = el.tagName && el.tagName.toUpperCase()
      if (tag !== 'TD' && tag !== 'TH') continue
      while (occupied[r][colIdx]) colIdx++
      const csRaw = parseInt(el.getAttribute('colspan') || '1', 10)
      const rsRaw = parseInt(el.getAttribute('rowspan') || '1', 10)
      const colspan = Number.isFinite(csRaw) && csRaw > 0 ? csRaw : 1
      const rowspan = Number.isFinite(rsRaw) && rsRaw > 0 ? rsRaw : 1
      if (el === cell) {
        return { startCol: colIdx, colspan }
      }
      for (let dr = 0; dr < rowspan; dr++) {
        if (!occupied[r + dr]) occupied[r + dr] = []
        for (let dc = 0; dc < colspan; dc++) {
          occupied[r + dr][colIdx + dc] = true
        }
      }
      colIdx += colspan
    }
  }
  return null
}

/**
 * 单元格列宽解析（三通道通吃）：
 *  1. `colwidth="180"` / `colwidth="180,120"`（跨合单元格，逗号分隔）
 *  2. 同列 `col` 的 `width` 属性（Tiptap 官方回退口径）
 *  3. 同列 `col` 的 `style="width:180px"`（本仓存量入库形态，R3 新增通道；X13 起按逻辑列网格映射）
 * @param {Element} element th/td 元素
 * @returns {number[]|null}
 */
export function parseCellColWidth (element) {
  const raw = element.getAttribute && element.getAttribute('colwidth')
  if (raw) {
    const arr = raw.split(',').map(v => parseInt(v, 10)).filter(n => Number.isFinite(n) && n > 0)
    if (arr.length) return arr
  }
  const table = element.closest && element.closest('table')
  if (!table) return null
  const range = resolveCellColumnRange(table, element)
  if (!range) return null
  const cols = collectTableCols(table)
  const widths = []
  let hasExplicit = false
  for (let i = 0; i < range.colspan; i++) {
    const w = readColWidthFromCol(cols[range.startCol + i] || null)
    if (w) hasExplicit = true
    widths.push(w || 0)
  }
  return hasExplicit ? widths : null
}

const DANGEROUS_BG_RE = /(?:url\s*\(|expression\s*\(|javascript:|;)/i

/**
 * 规范化表格单元格背景色（允许标准 hex / rgb / rgba / hsl 值，拒绝空值或危险声明）。
 * @param {string|null|undefined} raw
 * @returns {string|null}
 */
export function normalizeCellBgColor (raw) {
  if (typeof raw !== 'string') return null
  const val = raw.trim()
  if (!val || val === 'transparent' || val === 'none' || val === 'inherit' || DANGEROUS_BG_RE.test(val)) {
    return null
  }
  return val
}

/** 在节点基础上覆写 colwidth 解析器并扩展 backgroundColor（v2.8.1 表格背景色填充） */
function withColWidthParser (Base) {
  return Base.extend({
    addAttributes () {
      return {
        ...(this.parent ? this.parent() : {}),
        colwidth: {
          default: null,
          parseHTML: parseCellColWidth
        },
        backgroundColor: {
          default: null,
          parseHTML: (element) => normalizeCellBgColor(element?.style?.backgroundColor || element?.getAttribute?.('data-bg-color')),
          renderHTML: (attrs) => {
            const bg = normalizeCellBgColor(attrs?.backgroundColor)
            return bg ? { style: `background-color: ${bg}` } : {}
          }
        }
      }
    }
  })
}

export const StickyTableCell = withColWidthParser(TableCell)
export const StickyTableHeader = withColWidthParser(TableHeader)

// v2.8.3-3 表格行高调节：允许 28px ~ 400px 整数像素，null 表示默认自适应高度
export const TABLE_ROW_HEIGHT_MIN = 28
export const TABLE_ROW_HEIGHT_MAX = 400
export const TABLE_ROW_HEIGHT_STEP = 8

const ROW_HEIGHT_PX_RE = /^(\d+(?:\.\d+)?)(?:px)?$/i

/**
 * 规范化表格行高（px）：返回 28~400 整数；空值或非法值返回 null（恢复默认自适应）。
 * @param {string|number|null|undefined} raw
 * @returns {number|null}
 */
export function normalizeRowHeight (raw) {
  if (raw === null || raw === undefined || raw === '') return null
  let num = NaN
  if (typeof raw === 'number') {
    num = raw
  } else if (typeof raw === 'string') {
    const m = ROW_HEIGHT_PX_RE.exec(raw.trim())
    if (m) num = parseFloat(m[1])
  }
  if (!Number.isFinite(num) || num <= 0) return null
  return Math.round(Math.max(TABLE_ROW_HEIGHT_MIN, Math.min(TABLE_ROW_HEIGHT_MAX, num)))
}

/** 扩展 TableRow：支持 rowHeight 属性（序列化为 <tr style="height: Npx">）及拖拽期实时预览放行 */
export const StickyTableRow = TableRow.extend({
  addAttributes () {
    return {
      ...(this.parent ? this.parent() : {}),
      rowHeight: {
        default: null,
        parseHTML: (element) => normalizeRowHeight(element?.style?.height || element?.getAttribute?.('height')),
        renderHTML: (attrs) => {
          const h = normalizeRowHeight(attrs?.rowHeight)
          return h ? { style: `height: ${h}px` } : {}
        }
      }
    }
  },

  addNodeView () {
    return ({ node }) => {
      let curNode = node
      const dom = document.createElement('tr')
      const applyHeight = (n) => {
        const h = normalizeRowHeight(n.attrs?.rowHeight)
        const next = h ? `${h}px` : ''
        if (dom.style.height !== next) dom.style.height = next
      }
      applyHeight(curNode)
      return {
        dom,
        contentDOM: dom,
        update (updatedNode) {
          if (updatedNode.type !== curNode.type) return false
          curNode = updatedNode
          if (dom.dataset.snDraggingHeight !== '1') {
            applyHeight(curNode)
          }
          return true
        },
        ignoreMutation (mutation) {
          return dom.dataset.snDraggingHeight === '1' &&
            mutation.type === 'attributes' &&
            (mutation.attributeName === 'style' || mutation.attributeName === 'data-sn-dragging-height') &&
            mutation.target === dom
        }
      }
    }
  }
})
