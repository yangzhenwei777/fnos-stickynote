import api from './request'

export function createNoteShare(id, expiresInDays, allowAttachmentDownload = false) {
  return api.post(`/notes/${id}/share`, {
    expires_in_days: expiresInDays,
    allow_attachment_download: !!allowAttachmentDownload
  })
}

export function listNoteShares(id) {
  return api.get(`/notes/${id}/shares`)
}

export function revokeNoteShare(id, shareId) {
  return api.delete(`/notes/${id}/shares/${shareId}`)
}

export function getSharedNote(token) {
  return api.get(`/share/${token}`)
}

export function listMyShares() {
  return api.get('/shares')
}

export function updateMyShare(shareId, allowAttachmentDownload) {
  return api.patch(`/shares/${shareId}`, {
    allow_attachment_download: !!allowAttachmentDownload
  })
}

export function revokeMyShare(shareId) {
  return api.delete(`/shares/${shareId}`)
}
