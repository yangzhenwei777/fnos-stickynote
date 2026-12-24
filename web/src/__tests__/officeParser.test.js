import { describe, it, expect } from 'vitest'
import { zipSync, strToU8 } from 'fflate'
import {
  OFFICE_LIMITS,
  inspectZipArchive,
  parseZipArchive,
  parseDocx,
  parseXlsx,
  parsePptx
} from '@/utils/officeParser'

describe('officeParser.js — Office/ZIP 只读解析与安全防线', () => {
  it('ZIP 目录树解析返回排序条目与体积汇总', async () => {
    const zipBytes = zipSync({
      'docs/readme.txt': strToU8('hello world'),
      'a.json': strToU8('{"ok":true}')
    })
    const res = await parseZipArchive(zipBytes)
    expect(res.type).toBe('zip')
    expect(res.totalEntries).toBe(2)
    expect(res.entries.map((e) => e.cleanPath)).toEqual(['a.json', 'docs/readme.txt'])
    expect(res.totalUncompressed).toBe(22)
  })

  it('DOCX 正确解析标题、正文与表格（纯结构化文本，无原始 HTML）', async () => {
    const docXml = `<?xml version="1.0" encoding="UTF-8"?>
      <w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
        <w:body>
          <w:p>
            <w:pPr><w:pStyle w:val="Heading1"/></w:pPr>
            <w:r><w:t>项目总览</w:t></w:r>
          </w:p>
          <w:p>
            <w:r><w:rPr><w:b/></w:rPr><w:t>重点内容</w:t></w:r>
            <w:r><w:t>&lt;script&gt;alert(1)&lt;/script&gt;</w:t></w:r>
          </w:p>
          <w:tbl>
            <w:tr>
              <w:tc><w:p><w:r><w:t>列A</w:t></w:r></w:p></w:tc>
              <w:tc><w:p><w:r><w:t>列B</w:t></w:r></w:p></w:tc>
            </w:tr>
          </w:tbl>
        </w:body>
      </w:document>`
    const docxBytes = zipSync({ 'word/document.xml': strToU8(docXml) })
    const res = await parseDocx(docxBytes)
    expect(res.type).toBe('docx')
    expect(res.blocks).toHaveLength(3)
    expect(res.blocks[0].kind).toBe('heading')
    expect(res.blocks[0].level).toBe(1)
    expect(res.blocks[1].runs[0]).toMatchObject({ text: '重点内容', bold: true })
    expect(res.blocks[2]).toEqual({ kind: 'table', rows: [['列A', '列B']] })
  })

  it('XLSX 仅读取缓存值（不执行公式）并强制工作表/行/列上限', async () => {
    const wbXml = `<?xml version="1.0"?>
      <workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"
                xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
        <sheets><sheet name="预算表" sheetId="1" r:id="rId1"/></sheets>
      </workbook>`
    const relsXml = `<?xml version="1.0"?>
      <Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
        <Relationship Id="rId1" Target="worksheets/sheet1.xml"/>
      </Relationships>`
    const sstXml = `<?xml version="1.0"?>
      <sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
        <si><t>项目</t></si>
      </sst>`
    const sheetXml = `<?xml version="1.0"?>
      <worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
        <sheetData>
          <row r="1">
            <c r="A1" t="s"><v>0</v></c>
            <c r="B1"><f>SUM(1,2)</f><v>3</v></c>
            <c r="C1"><v>extra</v></c>
          </row>
          <row r="2"><c r="A2"><v>row2</v></c></row>
          <row r="3"><c r="A3"><v>row3</v></c></row>
        </sheetData>
      </worksheet>`
    const xlsxBytes = zipSync({
      'xl/workbook.xml': strToU8(wbXml),
      'xl/_rels/workbook.xml.rels': strToU8(relsXml),
      'xl/sharedStrings.xml': strToU8(sstXml),
      'xl/worksheets/sheet1.xml': strToU8(sheetXml)
    })

    const res = await parseXlsx(xlsxBytes, {
      ...OFFICE_LIMITS,
      MAX_EXCEL_ROWS: 2,
      MAX_EXCEL_COLS: 2
    })
    expect(res.type).toBe('xlsx')
    expect(res.sheets[0].name).toBe('预算表')
    expect(res.sheets[0].rows).toEqual([['项目', '3'], ['row2', '']])
    expect(res.sheets[0].truncatedRows).toBe(true)
    expect(res.sheets[0].truncatedCols).toBe(true)
  })

  it('PPTX 按页序提取纯文本段落并强制页数上限', async () => {
    const slide1 = `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>封面标题</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`
    const slide2 = `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>第二页</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`
    const pptxBytes = zipSync({
      'ppt/slides/slide2.xml': strToU8(slide2),
      'ppt/slides/slide1.xml': strToU8(slide1)
    })
    const res = await parsePptx(pptxBytes, { ...OFFICE_LIMITS, MAX_PPT_SLIDES: 1 })
    expect(res.slides).toHaveLength(1)
    expect(res.slides[0].texts).toEqual(['封面标题'])
    expect(res.truncatedSlides).toBe(true)
  })

  it('Zip Bomb 压缩比超过 200 倍时在解压前立即拦截', () => {
    // 512 KB 全零数据压缩后极小（压缩比 > 500）
    const bombPayload = new Uint8Array(512 * 1024)
    const bombZip = zipSync({ 'bomb.txt': bombPayload }, { level: 9 })
    expect(() => inspectZipArchive(bombZip)).toThrow(/压缩炸弹/)
  })

  it('超过条目数、单文件上限、总解压上限或归档本体上限均被拦截', () => {
    const smallZip = zipSync({
      'a.txt': strToU8('1234567890'),
      'b.txt': strToU8('1234567890')
    })
    expect(() => inspectZipArchive(smallZip, { ...OFFICE_LIMITS, MAX_ENTRIES: 1 }))
      .toThrow(/条目数超出上限/)
    expect(() => inspectZipArchive(smallZip, { ...OFFICE_LIMITS, MAX_SINGLE_ENTRY: 5 }))
      .toThrow(/单文件体积上限/)
    expect(() => inspectZipArchive(smallZip, { ...OFFICE_LIMITS, MAX_TOTAL_UNCOMPRESSED: 15 }))
      .toThrow(/解压总大小超出安全上限/)
    expect(() => inspectZipArchive(smallZip, { ...OFFICE_LIMITS, MAX_ARCHIVE_BYTES: 10 }))
      .toThrow(/超过在线预览体积上限/)
  })

  it('加密 ZIP（GPBF bit 0 置位）与损坏字节被安全拒绝', () => {
    const zipBytes = new Uint8Array(zipSync({ 'secret.txt': strToU8('abc') }))
    // 定位 Central Directory Header (PK\x01\x02) 并把 GPBF bit 0 置 1
    let cdPos = -1
    for (let i = 0; i < zipBytes.length - 4; i++) {
      if (zipBytes[i] === 0x50 && zipBytes[i + 1] === 0x4b && zipBytes[i + 2] === 0x01 && zipBytes[i + 3] === 0x02) {
        cdPos = i
        break
      }
    }
    expect(cdPos).toBeGreaterThan(-1)
    zipBytes[cdPos + 8] |= 0x01
    expect(() => inspectZipArchive(zipBytes)).toThrow(/加密保护/)
    expect(() => inspectZipArchive(new Uint8Array([1, 2, 3, 4]))).toThrow(/不是有效的 ZIP/)
  })
})
