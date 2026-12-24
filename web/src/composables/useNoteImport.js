import { ref } from 'vue'
import { message } from '@/utils/message'
import { insertNoteRespectingPin, splitTags } from '@/utils/note'
import api from '@/api/request'
import { pickAndImportNote, pickAndImportNotes } from '@/api/local/desktopNativeFile'

/**
 * isImportedNote — 导入接口返回体形状校验（纵深防御）。
 *
 * 为什么必须有：导入链路曾出现「提示导入成功但笔记标题为空、关闭后消失」——
 * 根因是桌面 LocalTransport 未接线该端点、且未接线路由当时返回的是**成功形状的 501**，
 * 调用点无条件 message.success 并把错误对象当笔记 unshift 进列表（未落库，重拉即消失）。
 * transport 侧已改为 reject（止血），这里再挡一道：**返回体没有有效 id 就不是一篇笔记**，
 * 绝不把它塞进列表、也绝不弹成功。
 */
export function isImportedNote (data) {
  if (!data || typeof data !== 'object' || Array.isArray(data)) return false
  const id = Number(data.id)
  return Number.isFinite(id) && id > 0
}

function buildImportFormData (file, folderId) {
  const formData = new FormData()
  formData.append('file', file)
  // folder_id 走独立表单字段（multipart body 放不了 JSON 字段；见 transport.folderOfForm）。
  // v2.7.5：'all'/'default' 语义为默认文件夹（不传 folder_id，与新建笔记口径及后端对齐）。
  if (folderId !== undefined && folderId !== null && folderId !== '' && folderId !== 'all' && folderId !== 'default') {
    formData.append('folder_id', String(folderId))
  }
  return formData
}

function formatFailedList (failed) {
  const maxShow = 3
  const parts = failed.slice(0, maxShow).map((item) => {
    const name = item?.filename || '未命名文件'
    const reason = item?.error || '导入失败'
    return `${name}（${reason}）`
  })
  if (failed.length > maxShow) {
    return `${parts.join('、')} 等 ${failed.length} 篇`
  }
  return parts.join('、')
}

function emitBatchImportSummary ({ imported, failed, skippedImages }) {
  const okCount = imported.length
  const failCount = failed.length
  const skipped = Number(skippedImages || 0)

  if (okCount === 0 && failCount === 0) return

  if (okCount > 0 && failCount === 0) {
    if (okCount === 1) {
      if (skipped > 0) {
        message.warning(`导入成功（其中 ${skipped} 张异常或超限图片已跳过）`)
      } else {
        message.success('导入成功')
      }
      return
    }
    if (skipped > 0) {
      message.warning(`成功导入 ${okCount} 篇笔记（其中 ${skipped} 张异常或超限图片已跳过）`)
    } else {
      message.success(`成功导入 ${okCount} 篇笔记`)
    }
    return
  }

  if (okCount > 0 && failCount > 0) {
    const total = okCount + failCount
    const skipPart = skipped > 0 ? `；已跳过 ${skipped} 张异常或超限图片` : ''
    message.warning(`成功导入 ${okCount}/${total} 篇；失败 ${failCount} 篇：${formatFailedList(failed)}${skipPart}`)
    return
  }

  if (failCount === 1) {
    const first = failed[0]
    if (first?.filename) {
      message.error(`导入失败：${first.filename}（${first.error || '导入失败'}）`)
    } else {
      message.error(first?.error || '导入失败')
    }
    return
  }
  message.error(`导入失败（共 ${failCount} 篇）：${formatFailedList(failed)}`)
}

/**
 * importNoteFile — 单文件导入共用底层（保持向后兼容）。
 *
 * 返回：导入成功的笔记对象；失败返回 null（提示已由本函数发出）。
 */
export async function importNoteFile (file, folderId) {
  if (!file) return null
  const formData = buildImportFormData(file, folderId)
  try {
    const { data } = await api.post('/notes/import', formData, {
      headers: { 'Content-Type': 'multipart/form-data' }
    })
    if (!isImportedNote(data)) {
      message.error('导入失败：未返回有效的笔记数据')
      return null
    }
    const skipped = Number(data.skipped_images || 0)
    if (skipped > 0) {
      message.warning(`导入成功（其中 ${skipped} 张异常或超限图片已跳过）`)
    } else {
      message.success('导入成功')
    }
    return data
  } catch (e) {
    message.error(e.response?.data?.error || '导入失败')
    return null
  }
}

/**
 * importNoteFiles — 多文件顺序批量导入：
 * - 单篇失败隔离，绝不中断后续文件导入；
 * - 整批结束后仅发出 1 条汇总提示（全部成功 / 部分失败 / 全部失败）。
 */
export async function importNoteFiles (files, folderId) {
  const list = Array.from(files || []).filter(Boolean)
  if (!list.length) {
    return { imported: [], failed: [], skippedImages: 0, cancelled: true }
  }

  const imported = []
  const failed = []
  let skippedImages = 0

  for (const file of list) {
    const filename = file?.name || '未命名文件'
    try {
      const formData = buildImportFormData(file, folderId)
      const { data } = await api.post('/notes/import', formData, {
        headers: { 'Content-Type': 'multipart/form-data' }
      })
      if (!isImportedNote(data)) {
        failed.push({ filename, error: '未返回有效的笔记数据' })
        continue
      }
      imported.push(data)
      skippedImages += Number(data.skipped_images || 0)
    } catch (e) {
      failed.push({
        filename,
        error: e?.response?.data?.error || e?.message || '导入失败'
      })
    }
  }

  emitBatchImportSummary({ imported, failed, skippedImages })
  return { imported, failed, skippedImages, cancelled: false }
}

export async function importNoteNativeDesktop (folderId) {
  try {
    const res = await pickAndImportNote(folderId)
    if (!res || res.cancelled) return null
    const data = res.note
    if (!isImportedNote(data)) {
      message.error('导入失败：未返回有效的笔记数据')
      return null
    }
    const skipped = Number(res.skipped_images || 0)
    if (skipped > 0) {
      message.warning(`导入成功（其中 ${skipped} 张异常或超限图片已跳过）`)
    } else {
      message.success('导入成功')
    }
    return data
  } catch (e) {
    message.error(e?.response?.data?.error || e?.message || String(e) || '导入失败')
    return null
  }
}

/**
 * importNotesNativeDesktop — 桌面原生多选批量导入（旧桥自动降级单选）。
 */
export async function importNotesNativeDesktop (folderId) {
  try {
    const res = await pickAndImportNotes(folderId)
    if (!res || res.cancelled) {
      return { imported: [], failed: [], skippedImages: 0, cancelled: true }
    }
    const rawImported = Array.isArray(res.imported)
      ? res.imported
      : (res.note ? [res.note] : [])
    const imported = []
    const failed = []

    for (const item of rawImported) {
      if (isImportedNote(item)) {
        imported.push(item)
      } else {
        failed.push({
          filename: item?.filename || item?.title || '未命名文件',
          error: '未返回有效的笔记数据'
        })
      }
    }
    if (Array.isArray(res.failed)) {
      for (const f of res.failed) {
        failed.push({
          filename: f?.filename || '未命名文件',
          error: f?.error || '导入失败'
        })
      }
    }
    const skippedImages = Number(res.skipped_images ?? res.skippedImages ?? 0) || 0

    if (imported.length === 0 && failed.length === 0) {
      const fallbackFailed = [{ filename: '', error: '未返回有效的笔记数据' }]
      emitBatchImportSummary({ imported: [], failed: fallbackFailed, skippedImages: 0 })
      return { imported: [], failed: fallbackFailed, skippedImages: 0, cancelled: false }
    }

    emitBatchImportSummary({ imported, failed, skippedImages })
    return { imported, failed, skippedImages, cancelled: false }
  } catch (e) {
    const errText = e?.response?.data?.error || e?.message || String(e) || '导入失败'
    message.error(errText)
    return {
      imported: [],
      failed: [{ filename: '', error: errText }],
      skippedImages: 0,
      cancelled: false
    }
  }
}

/**
 * useNoteImport — 文档导入（阅读页 NotesView.vue 专用包装，支持单选/多选批量导入）
 */
export function useNoteImport () {
  const fileInput = ref(null)

  async function handleImportFile (e, notes, currentNote, currentTagInput, currentFolderId) {
    const files = Array.from(e?.target?.files || []).filter(Boolean)
    if (!files.length) return null
    try {
      const result = await importNoteFiles(files, currentFolderId)
      if (!result || !result.imported.length) return result
      const seen = new Set((notes.value || []).map(n => n?.id))
      for (const note of result.imported) {
        if (!note || seen.has(note.id)) continue
        insertNoteRespectingPin(notes.value, note)
        seen.add(note.id)
      }
      const newest = result.imported[result.imported.length - 1]
      currentNote.value = { ...newest }
      currentTagInput.value = splitTags(newest.tags)
      return result
    } finally {
      if (fileInput.value) fileInput.value.value = ''
    }
  }

  function triggerFileInput () {
    if (fileInput.value) fileInput.value.click()
  }

  return { fileInput, handleImportFile, triggerFileInput }
}
