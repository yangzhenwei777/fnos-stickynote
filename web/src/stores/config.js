import { defineStore } from 'pinia'
import { ref } from 'vue'
import api from '../api/request'

export const useConfigStore = defineStore('config', () => {
  const siteTitle = ref('Sticky note')
  const allowRegister = ref(true)
  let inFlight = null
  let reqSeq = 0

  async function fetchPublicConfig(options = {}) {
    const force = options === true || options?.force === true
    if (inFlight && !force) return inFlight
    const seq = ++reqSeq
    const req = api.get('/public-config')
      .then(({ data }) => {
        if (seq === reqSeq) {
          siteTitle.value = data?.site_title || 'Sticky note'
          allowRegister.value = data?.allow_register === 'true'
        }
        return data
      })
      .catch(() => {})
      .finally(() => {
        if (inFlight === req) inFlight = null
      })
    inFlight = req
    return req
  }

  return { siteTitle, allowRegister, fetchPublicConfig }
})
