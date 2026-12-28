import api from './request'

export function getUserPreference(key) {
  return api.get(`/user/preferences/${encodeURIComponent(key)}`)
}

export function setUserPreference(key, value) {
  return api.put(`/user/preferences/${encodeURIComponent(key)}`, { value })
}
