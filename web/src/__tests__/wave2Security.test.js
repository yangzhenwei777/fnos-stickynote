import { describe, it, expect, vi, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import axios from 'axios'
import { useAuthStore } from '@/stores/auth'
import api, { setTokens, getAccessToken, getRefreshToken, clearTokens } from '@/api/request'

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

  it('跨标签借票分支复用共享 user 并校验 /auth/session-check（不再请求不存在的 /auth/me）', async () => {
    setTokens('old-access', 'old-refresh', true)
    // 模拟另一标签页正在刷新（持锁）并在 50ms 后写入新 token 与 user
    localStorage.setItem('refresh_inflight', String(Date.now()))
    setTimeout(() => {
      localStorage.setItem('access_token', 'peer-access-3')
      localStorage.setItem('refresh_token', 'peer-refresh-3')
      localStorage.setItem('user', JSON.stringify({ id: 7, username: 'bob', role: 'user' }))
      localStorage.removeItem('refresh_inflight')
    }, 30)

    const getSpy = vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/auth/me') throw new Error('404: /auth/me does not exist')
      if (url === '/auth/session-check') return { data: { ok: true } }
      throw new Error(`unexpected url: ${url}`)
    })
    const postSpy = vi.spyOn(axios, 'post')

    const store = useAuthStore()
    const ok = await store.tryRefresh()

    expect(ok).toBe(true)
    expect(postSpy).not.toHaveBeenCalled()
    expect(getSpy).toHaveBeenCalledWith('/auth/session-check')
    expect(getSpy).not.toHaveBeenCalledWith('/auth/me')
    expect(store.user?.username).toBe('bob')
  })

  it('跨标签借票分支若 /auth/session-check 返回 401 则安全返回 false', async () => {
    setTokens('old-access', 'old-refresh', true)
    localStorage.setItem('refresh_inflight', String(Date.now()))
    setTimeout(() => {
      localStorage.setItem('access_token', 'revoked-access')
      localStorage.setItem('user', JSON.stringify({ id: 7, username: 'bob', role: 'user' }))
      localStorage.removeItem('refresh_inflight')
    }, 30)

    vi.spyOn(api, 'get').mockRejectedValue(new Error('401'))

    const store = useAuthStore()
    const ok = await store.tryRefresh()

    expect(ok).toBe(false)
    expect(store.user).toBeNull()
  })
})
