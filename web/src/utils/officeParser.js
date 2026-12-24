/**
 * officeParser.js — 纯前端只读 Office (DOCX / XLSX / PPTX) 与 ZIP 解析引擎。
 *
 * 安全红线（防 Zip Bomb / 内存耗尽 / 宏与公式执行）：
 * - 动态按需 import('fflate')，不进入首屏主包；
 * - 解压前先扫描 ZIP 中央目录 / 本地头，强制校验硬上限：
 *     1. 压缩包本体 <= 25 MB
 *     2. 条目数 <= 2000
 *     3. 解压总大小 <= 120 MB
 *     4. 单条目解压大小 <= 12 MB
 *     5. 压缩比 <= 200（对 >4KB 条目生效，防止 Zip Bomb）
 *     6. 拒绝加密 ZIP（GPBF bit 0）
 * - 解压后二次校验实际字节数，防范伪造头绕过；
 * - 绝不执行公式、绝不执行宏、绝不输出未转义原始 HTML；
 * - Excel 硬上限：<= 20 工作表 × 2000 行 × 100 列；
 * - PPT 硬上限：<= 200 页幻灯片；
 * - ZIP 仅列出只读目录树。
 */

export const OFFICE_LIMITS = {
  MAX_ARCHIVE_BYTES: 25 * 1024 * 1024,
  MAX_ENTRIES: 2000,
  MAX_TOTAL_UNCOMPRESSED: 120 * 1024 * 1024,
  MAX_SINGLE_ENTRY: 12 * 1024 * 1024,
  MAX_COMPRESSION_RATIO: 200,
  MAX_EXCEL_SHEETS: 20,
  MAX_EXCEL_ROWS: 2000,
  MAX_EXCEL_COLS: 100,
  MAX_PPT_SLIDES: 200
}

function makeParserError(code, message) {
  const err = new Error(message)
  err.code = code
  return err
}

function readU16(bytes, off) {
  return bytes[off] | (bytes[off + 1] << 8)
}

function readU32(bytes, off) {
  return (bytes[off] | (bytes[off + 1] << 8) | (bytes[off + 2] << 16) | (bytes[off + 3] << 24)) >>> 0
}

function decodeUtf8(u8) {
  return new TextDecoder('utf-8', { fatal: false }).decode(u8)
}

/**
 * 扫描 ZIP 中央目录（End of Central Directory + Central Directory Headers）。
 * 在调用 fflate 解压前拦截加密包、超条目、超体积与高压缩比炸弹。
 */
export function inspectZipArchive(inputBytes, limits = OFFICE_LIMITS) {
  const bytes = inputBytes instanceof Uint8Array ? inputBytes : new Uint8Array(inputBytes || 0)
  if (!bytes.byteLength) {
    throw makeParserError('ARCHIVE_EMPTY', '文件内容为空，无法预览')
  }
  if (bytes.byteLength > limits.MAX_ARCHIVE_BYTES) {
    throw makeParserError(
      'ARCHIVE_TOO_LARGE',
      `压缩包超过在线预览体积上限（${Math.round(limits.MAX_ARCHIVE_BYTES / (1024 * 1024))} MB），请下载后查看`
    )
  }

  // 查找 EOCD (0x06054b50)，从尾部向前扫描最多 65557 字节
  const minPos = Math.max(0, bytes.byteLength - 65557)
  let eocdPos = -1
  for (let i = bytes.byteLength - 22; i >= minPos; i--) {
    if (
      bytes[i] === 0x50 &&
      bytes[i + 1] === 0x4b &&
      bytes[i + 2] === 0x05 &&
      bytes[i + 3] === 0x06
    ) {
      eocdPos = i
      break
    }
  }
  if (eocdPos < 0) {
    throw makeParserError('ARCHIVE_CORRUPT', '文件不是有效的 ZIP/Office 压缩格式或已损坏')
  }

  const totalEntriesHeader = readU16(bytes, eocdPos + 10)
  const cdSize = readU32(bytes, eocdPos + 12)
  const cdOffset = readU32(bytes, eocdPos + 16)

  if (totalEntriesHeader > limits.MAX_ENTRIES) {
    throw makeParserError('ARCHIVE_TOO_MANY_ENTRIES', `压缩包条目数超出上限（最多 ${limits.MAX_ENTRIES} 项）`)
  }
  if (cdOffset === 0xffffffff || cdSize === 0xffffffff || cdOffset + cdSize > bytes.byteLength) {
    throw makeParserError('ARCHIVE_CORRUPT', '暂不支持 ZIP64 超大压缩包或中央目录已损坏，请下载查看')
  }

  const entries = []
  let pos = cdOffset
  const end = cdOffset + cdSize
  let totalUncompressed = 0

  while (pos + 46 <= end) {
    if (
      bytes[pos] !== 0x50 ||
      bytes[pos + 1] !== 0x4b ||
      bytes[pos + 2] !== 0x01 ||
      bytes[pos + 3] !== 0x02
    ) {
      throw makeParserError('ARCHIVE_CORRUPT', '压缩包目录结构异常，已中止解析')
    }
    const flags = readU16(bytes, pos + 8)
    const compressedSize = readU32(bytes, pos + 20)
    const uncompressedSize = readU32(bytes, pos + 24)
    const nameLen = readU16(bytes, pos + 28)
    const extraLen = readU16(bytes, pos + 30)
    const commentLen = readU16(bytes, pos + 32)

    if ((flags & 0x0001) !== 0) {
      throw makeParserError('ARCHIVE_ENCRYPTED', '文件受密码加密保护，暂不支持在线预览，请下载后打开')
    }

    const headerEnd = pos + 46 + nameLen + extraLen + commentLen
    if (headerEnd > end) {
      throw makeParserError('ARCHIVE_CORRUPT', '压缩包条目头越界，已中止解析')
    }

    const rawPath = decodeUtf8(bytes.subarray(pos + 46, pos + 46 + nameLen)).replace(/\\/g, '/')
    if (uncompressedSize > limits.MAX_SINGLE_ENTRY) {
      throw makeParserError(
        'ARCHIVE_ENTRY_TOO_LARGE',
        `内部文件超出单文件体积上限（${Math.round(limits.MAX_SINGLE_ENTRY / (1024 * 1024))} MB），请下载查看`
      )
    }
    totalUncompressed += uncompressedSize
    if (totalUncompressed > limits.MAX_TOTAL_UNCOMPRESSED) {
      throw makeParserError(
        'ARCHIVE_TOTAL_TOO_LARGE',
        `解压总大小超出安全上限（${Math.round(limits.MAX_TOTAL_UNCOMPRESSED / (1024 * 1024))} MB），已拒绝展开`
      )
    }
    if (uncompressedSize > 4096) {
      const ratio = uncompressedSize / Math.max(1, compressedSize)
      if (ratio > limits.MAX_COMPRESSION_RATIO) {
        throw makeParserError('ARCHIVE_ZIP_BOMB', '检测到异常高压缩比（疑似压缩炸弹），已拒绝在线展开')
      }
    }

    const isDir = rawPath.endsWith('/')
    const cleanPath = rawPath.replace(/^\/+/, '').replace(/\/+$/, '')
    const parts = cleanPath ? cleanPath.split('/') : []
    entries.push({
      path: rawPath,
      cleanPath,
      name: parts[parts.length - 1] || rawPath,
      depth: Math.max(0, parts.length - 1),
      isDir,
      size: uncompressedSize,
      compressedSize
    })
    if (entries.length > limits.MAX_ENTRIES) {
      throw makeParserError('ARCHIVE_TOO_MANY_ENTRIES', `压缩包条目数超出上限（最多 ${limits.MAX_ENTRIES} 项）`)
    }
    pos = headerEnd
  }

  return {
    entries,
    totalEntries: entries.length,
    totalUncompressed
  }
}

/** 按过滤条件安全解压，带头检查与解压后二次体积防线 */
async function safeUnzipFiltered(inputBytes, filterFn, limits = OFFICE_LIMITS) {
  const bytes = inputBytes instanceof Uint8Array ? inputBytes : new Uint8Array(inputBytes || 0)
  const meta = inspectZipArchive(bytes, limits)
  const { unzipSync } = await import('fflate')
  let files
  try {
    files = unzipSync(bytes, {
      filter: (file) => {
        if (file.originalSize > limits.MAX_SINGLE_ENTRY) return false
        return typeof filterFn === 'function' ? filterFn(file.name) : true
      }
    })
  } catch (err) {
    if (err?.code) throw err
    throw makeParserError('ARCHIVE_CORRUPT', '压缩包解压失败（可能已损坏或包含不支持的压缩算法）')
  }

  let actualTotal = 0
  for (const key of Object.keys(files)) {
    const u8 = files[key]
    if (u8.byteLength > limits.MAX_SINGLE_ENTRY) {
      throw makeParserError('ARCHIVE_ENTRY_TOO_LARGE', '内部文件实际大小超出安全上限，已中止预览')
    }
    actualTotal += u8.byteLength
    if (actualTotal > limits.MAX_TOTAL_UNCOMPRESSED) {
      throw makeParserError('ARCHIVE_TOTAL_TOO_LARGE', '解压总大小超出安全上限，已中止预览')
    }
  }
  return { meta, files }
}

function parseXml(xmlText) {
  if (typeof DOMParser === 'undefined') {
    throw makeParserError('XML_UNAVAILABLE', '当前环境不支持 XML 解析')
  }
  const doc = new DOMParser().parseFromString(xmlText, 'application/xml')
  if (doc.querySelector('parsererror')) {
    throw makeParserError('ARCHIVE_CORRUPT', '文档 XML 结构损坏，无法在线预览')
  }
  return doc
}

function localName(el) {
  return el?.localName || (el?.tagName || '').split(':').pop() || ''
}

function directChildren(el, name) {
  const out = []
  if (!el || !el.childNodes) return out
  for (let i = 0; i < el.childNodes.length; i++) {
    const c = el.childNodes[i]
    if (c.nodeType === 1 && (!name || localName(c) === name)) out.push(c)
  }
  return out
}

function getAttrLocal(el, name) {
  if (!el || !el.attributes) return ''
  for (let i = 0; i < el.attributes.length; i++) {
    const a = el.attributes[i]
    const ln = a.localName || a.name.split(':').pop()
    if (ln === name) return a.value
  }
  return ''
}

/** 1. ZIP 只读目录树解析（不解压内容体，仅扫描中央目录） */
export async function parseZipArchive(inputBytes, limits = OFFICE_LIMITS) {
  const meta = inspectZipArchive(inputBytes, limits)
  const sorted = [...meta.entries].sort((a, b) => a.cleanPath.localeCompare(b.cleanPath))
  return {
    type: 'zip',
    entries: sorted,
    totalEntries: meta.totalEntries,
    totalUncompressed: meta.totalUncompressed
  }
}

/** 2. DOCX 只读结构化解析（段落、标题、粗斜体、简单表格，无宏无脚本） */
export async function parseDocx(inputBytes, limits = OFFICE_LIMITS) {
  const { files } = await safeUnzipFiltered(
    inputBytes,
    (name) => name === 'word/document.xml',
    limits
  )
  const docBytes = files['word/document.xml']
  if (!docBytes) {
    throw makeParserError('DOCX_MISSING_BODY', '未在 DOCX 中找到正文内容（word/document.xml）')
  }
  const xml = parseXml(decodeUtf8(docBytes))
  const body = Array.from(xml.getElementsByTagName('*')).find((el) => localName(el) === 'body')
  if (!body) {
    throw makeParserError('DOCX_MISSING_BODY', 'DOCX 正文节点缺失')
  }

  const MAX_BLOCKS = 3000
  const blocks = []
  let truncated = false

  function extractParagraph(pEl) {
    let headingLevel = 0
    let isList = false
    const pPr = directChildren(pEl, 'pPr')[0]
    if (pPr) {
      const pStyle = directChildren(pPr, 'pStyle')[0]
      const styleVal = pStyle ? getAttrLocal(pStyle, 'val') : ''
      const hm = /^(?:Heading|标题|heading)([1-6])$/i.exec(styleVal)
      if (hm) headingLevel = Math.min(6, Math.max(1, Number(hm[1])))
      if (directChildren(pPr, 'numPr').length > 0) isList = true
    }

    const runs = []
    const walkRuns = (node) => {
      for (const child of directChildren(node)) {
        const ln = localName(child)
        if (ln === 'r') {
          const rPr = directChildren(child, 'rPr')[0]
          const bold = !!(rPr && directChildren(rPr, 'b').length)
          const italic = !!(rPr && directChildren(rPr, 'i').length)
          const underline = !!(rPr && directChildren(rPr, 'u').length)
          let text = ''
          for (const rc of directChildren(child)) {
            const rln = localName(rc)
            if (rln === 't') text += rc.textContent || ''
            else if (rln === 'tab') text += '    '
            else if (rln === 'br') text += '\n'
          }
          if (text) runs.push({ text, bold, italic, underline })
        } else if (ln === 'hyperlink' || ln === 'ins' || ln === 'smartTag') {
          walkRuns(child)
        }
      }
    }
    walkRuns(pEl)
    const plain = runs.map((r) => r.text).join('').trim()
    if (!plain) return null
    return {
      kind: headingLevel ? 'heading' : isList ? 'list-item' : 'paragraph',
      level: headingLevel,
      runs
    }
  }

  for (const child of directChildren(body)) {
    if (blocks.length >= MAX_BLOCKS) {
      truncated = true
      break
    }
    const ln = localName(child)
    if (ln === 'p') {
      const p = extractParagraph(child)
      if (p) blocks.push(p)
    } else if (ln === 'tbl') {
      const rows = []
      for (const tr of directChildren(child, 'tr')) {
        if (rows.length >= 200) break
        const cells = []
        for (const tc of directChildren(tr, 'tc')) {
          if (cells.length >= 30) break
          const cellTexts = directChildren(tc, 'p')
            .map((p) => extractParagraph(p))
            .filter(Boolean)
            .map((p) => p.runs.map((r) => r.text).join(''))
          cells.push(cellTexts.join('\n'))
        }
        if (cells.length) rows.push(cells)
      }
      if (rows.length) blocks.push({ kind: 'table', rows })
    }
  }

  return { type: 'docx', blocks, truncated }
}

function colRefToIndex(ref) {
  const m = /^([A-Za-z]+)/.exec(ref || '')
  if (!m) return -1
  const letters = m[1].toUpperCase()
  let idx = 0
  for (let i = 0; i < letters.length; i++) {
    idx = idx * 26 + (letters.charCodeAt(i) - 64)
  }
  return idx - 1
}

/** 3. XLSX 只读解析（仅读取缓存值，不执行公式，强制工作表/行/列硬上限） */
export async function parseXlsx(inputBytes, limits = OFFICE_LIMITS) {
  const { files } = await safeUnzipFiltered(
    inputBytes,
    (name) =>
      name === 'xl/workbook.xml' ||
      name === 'xl/_rels/workbook.xml.rels' ||
      name === 'xl/sharedStrings.xml' ||
      /^xl\/worksheets\/sheet\d+\.xml$/i.test(name),
    limits
  )

  const wbBytes = files['xl/workbook.xml']
  if (!wbBytes) {
    throw makeParserError('XLSX_MISSING_WORKBOOK', '未在 XLSX 中找到工作簿元数据（xl/workbook.xml）')
  }

  // 解析共享字符串表
  const sharedStrings = []
  if (files['xl/sharedStrings.xml']) {
    const sstDoc = parseXml(decodeUtf8(files['xl/sharedStrings.xml']))
    const siNodes = Array.from(sstDoc.getElementsByTagName('*')).filter((el) => localName(el) === 'si')
    for (const si of siNodes) {
      const tNodes = Array.from(si.getElementsByTagName('*')).filter((el) => localName(el) === 't')
      sharedStrings.push(tNodes.map((t) => t.textContent || '').join(''))
    }
  }

  // 解析工作表关系映射
  const relMap = new Map()
  if (files['xl/_rels/workbook.xml.rels']) {
    const relDoc = parseXml(decodeUtf8(files['xl/_rels/workbook.xml.rels']))
    const rels = Array.from(relDoc.getElementsByTagName('*')).filter((el) => localName(el) === 'Relationship')
    for (const r of rels) {
      const id = getAttrLocal(r, 'Id')
      const target = getAttrLocal(r, 'Target').replace(/^\/+/, '')
      if (id && target) {
        relMap.set(id, target.startsWith('xl/') ? target : `xl/${target}`)
      }
    }
  }

  const wbDoc = parseXml(decodeUtf8(wbBytes))
  const sheetEls = Array.from(wbDoc.getElementsByTagName('*')).filter((el) => localName(el) === 'sheet')
  const truncatedSheets = sheetEls.length > limits.MAX_EXCEL_SHEETS
  const selectedSheets = sheetEls.slice(0, limits.MAX_EXCEL_SHEETS)

  const sheets = []
  selectedSheets.forEach((sEl, idx) => {
    const name = getAttrLocal(sEl, 'name') || `Sheet${idx + 1}`
    const rId = getAttrLocal(sEl, 'id')
    const target = relMap.get(rId) || `xl/worksheets/sheet${idx + 1}.xml`
    const sBytes = files[target]
    if (!sBytes) {
      sheets.push({ name, rows: [], truncatedRows: false, truncatedCols: false })
      return
    }
    const sDoc = parseXml(decodeUtf8(sBytes))
    const sheetData = Array.from(sDoc.getElementsByTagName('*')).find((el) => localName(el) === 'sheetData')
    const rowEls = sheetData ? directChildren(sheetData, 'row') : []
    const truncatedRows = rowEls.length > limits.MAX_EXCEL_ROWS
    let truncatedCols = false
    let maxColCount = 0
    const rows = []

    for (const rowEl of rowEls.slice(0, limits.MAX_EXCEL_ROWS)) {
      const cells = []
      const cellEls = directChildren(rowEl, 'c')
      let fallbackCol = 0
      for (const cEl of cellEls) {
        const ref = getAttrLocal(cEl, 'r')
        const colIdx = ref ? colRefToIndex(ref) : fallbackCol
        fallbackCol = Math.max(fallbackCol + 1, colIdx + 1)
        if (colIdx < 0) continue
        if (colIdx >= limits.MAX_EXCEL_COLS) {
          truncatedCols = true
          continue
        }
        const type = getAttrLocal(cEl, 't')
        let val
        if (type === 'inlineStr') {
          const tNodes = Array.from(cEl.getElementsByTagName('*')).filter((n) => localName(n) === 't')
          val = tNodes.map((t) => t.textContent || '').join('')
        } else {
          const vEl = directChildren(cEl, 'v')[0]
          const rawVal = vEl ? vEl.textContent || '' : ''
          if (type === 's') {
            const sIdx = Number(rawVal)
            val = Number.isInteger(sIdx) && sIdx >= 0 && sIdx < sharedStrings.length ? sharedStrings[sIdx] : ''
          } else if (type === 'b') {
            val = rawVal === '1' ? 'TRUE' : 'FALSE'
          } else {
            val = rawVal
          }
        }
        while (cells.length < colIdx) cells.push('')
        cells[colIdx] = val
      }
      if (cells.length > maxColCount) maxColCount = cells.length
      rows.push(cells)
    }

    // 对齐每行列数，方便表格渲染
    const normalizedRows = rows.map((r) => {
      if (r.length >= maxColCount) return r
      return [...r, ...new Array(maxColCount - r.length).fill('')]
    })
    sheets.push({ name, rows: normalizedRows, truncatedRows, truncatedCols })
  })

  return { type: 'xlsx', sheets, truncatedSheets }
}

/** 4. PPTX 只读解析（按页序提取幻灯片纯文本段落，硬上限 200 页） */
export async function parsePptx(inputBytes, limits = OFFICE_LIMITS) {
  const { files } = await safeUnzipFiltered(
    inputBytes,
    (name) => /^ppt\/slides\/slide\d+\.xml$/i.test(name),
    limits
  )
  const slideNames = Object.keys(files).sort((a, b) => {
    const na = Number(/slide(\d+)\.xml$/i.exec(a)?.[1] || 0)
    const nb = Number(/slide(\d+)\.xml$/i.exec(b)?.[1] || 0)
    return na - nb
  })
  if (!slideNames.length) {
    throw makeParserError('PPTX_NO_SLIDES', '未在 PPTX 中找到幻灯片内容')
  }

  const truncatedSlides = slideNames.length > limits.MAX_PPT_SLIDES
  const slides = slideNames.slice(0, limits.MAX_PPT_SLIDES).map((name, idx) => {
    const sDoc = parseXml(decodeUtf8(files[name]))
    const paragraphs = []
    const pEls = Array.from(sDoc.getElementsByTagName('*')).filter((el) => localName(el) === 'p')
    for (const pEl of pEls) {
      const tNodes = Array.from(pEl.getElementsByTagName('*')).filter((el) => localName(el) === 't')
      const line = tNodes.map((t) => t.textContent || '').join('').trim()
      if (line) paragraphs.push(line)
    }
    return {
      index: idx + 1,
      texts: paragraphs
    }
  })

  return { type: 'pptx', slides, truncatedSlides }
}

/** 统一入口：按扩展名派发只读解析 */
export async function parseOfficeOrZip(ext, inputBytes, limits = OFFICE_LIMITS) {
  const e = (ext || '').toLowerCase()
  if (e === '.zip') return parseZipArchive(inputBytes, limits)
  if (e === '.docx') return parseDocx(inputBytes, limits)
  if (e === '.xlsx') return parseXlsx(inputBytes, limits)
  if (e === '.pptx') return parsePptx(inputBytes, limits)
  throw makeParserError('UNSUPPORTED_FORMAT', `暂不支持在线解析 ${e || '该格式'}，请下载原文件查看`)
}
