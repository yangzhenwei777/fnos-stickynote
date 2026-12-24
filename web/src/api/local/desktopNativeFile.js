// desktopNativeFile.js —— 2.7.3-2 Windows 桌面端原生文件对话框导入与插图封装。
// 绕开 WebView2 <input type="file"> 模态框关闭时 WM_SETFOCUS → MoveFocus 闪退缺陷。

function bridge () {
  const s = typeof window !== 'undefined' && window.go && window.go.main && window.go.main.LocalService
  return s || null
}

function normalizeFolderId (folderId) {
  if (folderId === undefined || folderId === null || folderId === '' || folderId === 'all' || folderId === 'default') {
    return null
  }
  const n = Number(folderId)
  return Number.isFinite(n) && n > 0 ? n : null
}

export async function pickAndImportNote (folderId) {
  const svc = bridge()
  if (!svc || typeof svc.PickAndImportNote !== 'function') {
    throw new Error('DESKTOP_BRIDGE_UNAVAILABLE')
  }
  return svc.PickAndImportNote(normalizeFolderId(folderId))
}

export async function pickAndImportNotes (folderId) {
  const svc = bridge()
  const fid = normalizeFolderId(folderId)
  if (svc && typeof svc.PickAndImportNotes === 'function') {
    return svc.PickAndImportNotes(fid)
  }
  if (svc && typeof svc.PickAndImportNote === 'function') {
    const res = await svc.PickAndImportNote(fid)
    if (!res || res.cancelled) {
      return { cancelled: true, imported: [], failed: [], skipped_images: 0 }
    }
    return {
      cancelled: false,
      imported: res.note ? [res.note] : [],
      failed: [],
      skipped_images: Number(res.skipped_images || 0)
    }
  }
  throw new Error('DESKTOP_BRIDGE_UNAVAILABLE')
}

export async function pickAndUploadImage () {
  const svc = bridge()
  if (!svc || typeof svc.PickAndUploadImage !== 'function') {
    throw new Error('DESKTOP_BRIDGE_UNAVAILABLE')
  }
  return svc.PickAndUploadImage()
}

export async function pickAndUploadAttachments () {
  const svc = bridge()
  if (!svc || typeof svc.PickAndUploadAttachments !== 'function') {
    throw new Error('DESKTOP_BRIDGE_UNAVAILABLE')
  }
  return svc.PickAndUploadAttachments()
}

export async function readDesktopClipboardText () {
  const svc = bridge()
  if (!svc || typeof svc.ReadClipboardText !== 'function') {
    throw new Error('DESKTOP_BRIDGE_UNAVAILABLE')
  }
  return svc.ReadClipboardText()
}

export async function readDesktopClipboardPayload () {
  const svc = bridge()
  if (!svc || typeof svc.ReadClipboardPayload !== 'function') {
    throw new Error('DESKTOP_BRIDGE_UNAVAILABLE')
  }
  return svc.ReadClipboardPayload()
}
