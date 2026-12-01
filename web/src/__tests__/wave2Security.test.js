import { describe, it, expect, vi, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import axios from 'axios'
import { useAuthStore } from '@/stores/auth'
import { setTokens, getAccessToken, getRefreshToken, clearTokens } from '@/api/request'

describe('Wave 2 W2-F2 — authStore.tryRefresh 单飞与双 token 轮换', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    localStorage.clear()
    sessionStorage.clear()
    clearTokens()
    vi.restoreAllMocks()
  })

  it('tryRefresh 同步更新 access_token 与 refresh_token 且并发调用单飞去重', async () => {
    setTokens('old-access', 'old-refresh', true)
    const postSpy = vi.spyOn(axios, 'post').mockResolvedValue({
      data: {
        access_token: 'new-access-2',
        refresh_token: 'new-refresh-2',
        user: { id: 1, username: 'alice', role: 'user' }
      }
    })

    const store = useAuthStore()
    const [ok1, ok2] = await Promise.all([store.tryRefresh(), store.tryRefresh()])

    expect(ok1).toBe(true)
    expect(ok2).toBe(true)
    expect(postSpy).toHaveBeenCalledTimes(1)
    expect(getAccessToken()).toBe('new-access-2')
    expect(getRefreshToken()).toBe('new-refresh-2')
    expect(store.user?.username).toBe('alice')
  })
})
