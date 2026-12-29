/**
 * 桌面端方案 A 运行时策略与安全渲染模式可见性测试：
 *   1. App.vue 挂载完成即回调 markUIMounted() 关闭启动崩溃哨兵；
 *   2. 默认系统 WebView2 模式（degraded=false）不弹告警横幅；
 *   3. 仅外挂兼容内核包解压失败（degraded=true）才弹 warning 横幅；
 *   4. DesktopAccountCard 展示当前内核状态；安全模式下提供「恢复标准渲染」按钮并触发 resetRenderSafeMode。
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

const elMessageSpy = vi.fn()
const markUIMountedSpy = vi.fn().mockResolvedValue({ ok: true })
const fetchRuntimeStatusSpy = vi.fn()
const resetRenderSafeModeSpy = vi.fn().mockResolvedValue()

vi.mock('element-plus', () => ({
  ElMessage: (...args) => elMessageSpy(...args),
  ElMessageBox: { confirm: vi.fn() }
}))
vi.mock('@/stores/config', () => ({
  useConfigStore: () => ({ fetchPublicConfig: vi.fn() })
}))
vi.mock('@/stores/folder', () => ({
  useFolderStore: () => ({ restoreUnlocks: vi.fn() })
}))
vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ login: vi.fn().mockResolvedValue({}) })
}))
vi.mock('@/components/FolderPasswordDialog.vue', () => ({
  default: { template: '<div />' }
}))
vi.mock('@/components/WindowLockOverlay.vue', () => ({
  default: { template: '<div />' }
}))
vi.mock('@/components/DesktopCloseDialog.vue', () => ({
  default: { template: '<div />' }
}))
vi.mock('@/api/local/transport', () => ({ IS_DESKTOP: true }))
vi.mock('@/api/local/desktopStatus', () => ({
  useDesktopStatus: () => ({
    auth: { value: { logged_in: true, online: true, server_url: 'http://nas.local:13389', username: 'alice' } },
    sched: { value: {} },
    paused: { value: false },
    loading: { value: false },
    everLoaded: { value: true },
    degraded: { value: false },
    lastError: { value: '' },
    ensureFresh: vi.fn().mockResolvedValue(true),
    start: vi.fn()
  }),
  startDesktopStatus: vi.fn(),
  refreshPaused: vi.fn().mockResolvedValue(false)
}))
vi.mock('@/api/local/desktopApi', () => ({
  fetchRuntimeStatus: (...args) => fetchRuntimeStatusSpy(...args),
  markUIMounted: (...args) => markUIMountedSpy(...args),
  resetRenderSafeMode: (...args) => resetRenderSafeModeSpy(...args),
  remoteLogin: vi.fn(),
  remoteLoginTOTP: vi.fn(),
  logoutDesktop: vi.fn(),
  bootstrapNow: vi.fn(),
  forceFullResync: vi.fn(),
  syncNow: vi.fn(),
  exportDiagnostics: vi.fn().mockResolvedValue(''),
  formatAuthError: vi.fn((e) => String((e && e.message) || e || '操作失败')),
  validateLoginInput: vi.fn(() => null),
  hardReloadHome: vi.fn()
}))
vi.mock('@/utils/message', () => ({
  message: { success: vi.fn(), error: vi.fn(), info: vi.fn() }
}))

import App from '../App.vue'
import DesktopAccountCard from '../components/DesktopAccountCard.vue'
import { message } from '@/utils/message'

beforeEach(() => {
  vi.clearAllMocks()
  fetchRuntimeStatusSpy.mockResolvedValue({
    known: true,
    pinned: false,
    source: 'system',
    version: '158.0.4370.61',
    system_version: '158.0.4370.61',
    safe_mode: 'normal',
    degraded: false,
    webview2: '158.0.4370.61'
  })
})

describe('方案 A 桌面运行时挂载确认与告警策略', () => {
  it('默认系统 WebView2 正常挂载：回调 markUIMounted 且不弹任何告警横幅', async () => {
    const w = mount(App, {
      global: { stubs: { 'router-view': { template: '<div />' } } }
    })
    await flushPromises()
    expect(markUIMountedSpy).toHaveBeenCalledTimes(1)
    expect(elMessageSpy).not.toHaveBeenCalled()
    w.unmount()
  })

  it('外挂兼容内核包解压失败（degraded=true）：弹出 warning 横幅说明原因', async () => {
    fetchRuntimeStatusSpy.mockResolvedValueOnce({
      known: true,
      pinned: false,
      source: 'system',
      degraded: true,
      error: 'extract failed',
      webview2: '158.0.4370.61'
    })
    const w = mount(App, {
      global: { stubs: { 'router-view': { template: '<div />' } } }
    })
    await flushPromises()
    expect(markUIMountedSpy).toHaveBeenCalledTimes(1)
    expect(elMessageSpy).toHaveBeenCalledWith(expect.objectContaining({
      type: 'warning',
      duration: 0,
      message: expect.stringContaining('外挂兼容内核包解压失败')
    }))
    w.unmount()
  })

  it('DesktopAccountCard 标准模式显示系统内核，不显示「恢复标准渲染」按钮', async () => {
    const w = mount(DesktopAccountCard, {
      global: {
        stubs: {
          'el-alert': { template: '<div />' },
          'el-input': { template: '<input />' },
          'el-button': { emits: ['click'], template: '<button class="eb" @click="$emit(\'click\')"><slot /></button>' }
        }
      }
    })
    await flushPromises()
    expect(w.text()).toContain('系统 WebView2 158.0.4370.61 · 标准渲染')
    expect(w.text()).not.toContain('恢复标准渲染')
    w.unmount()
  })

  it('DesktopAccountCard 安全模式下展示模式说明并支持点击「恢复标准渲染」', async () => {
    fetchRuntimeStatusSpy.mockResolvedValue({
      known: true,
      pinned: false,
      source: 'system',
      safe_mode: 'safe_gpu',
      preferred_mode: 'safe_gpu',
      degraded: false,
      webview2: '158.0.4370.61'
    })
    const w = mount(DesktopAccountCard, {
      global: {
        stubs: {
          'el-alert': { template: '<div />' },
          'el-input': { template: '<input />' },
          'el-button': { emits: ['click'], template: '<button class="eb" @click="$emit(\'click\')"><slot /></button>' }
        }
      }
    })
    await flushPromises()
    expect(w.text()).toContain('安全渲染模式（已关闭 GPU 加速）')
    const resetBtn = w.findAll('.eb').find(b => b.text().trim() === '恢复标准渲染')
    expect(resetBtn).toBeTruthy()
    await resetBtn.trigger('click')
    await flushPromises()
    expect(resetRenderSafeModeSpy).toHaveBeenCalledTimes(1)
    expect(message.success).toHaveBeenCalledWith(expect.stringContaining('已恢复标准渲染配置'))
    w.unmount()
  })
})
