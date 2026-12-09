/**
 * O7 桌面端「检查更新」与 O8 桌面 2FA 体验优化单元测试（2.6.8-test2）。
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

let authState = {}

vi.mock('@/api/local/desktopStatus', () => ({
  useDesktopStatus: () => ({
    auth: { value: authState },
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

const checkForUpdatesMock = vi.fn()
const openReleasePageMock = vi.fn()
const remoteLoginMock = vi.fn()

vi.mock('@/api/local/desktopApi', () => ({
  remoteLogin: (...args) => remoteLoginMock(...args),
  remoteLoginTOTP: vi.fn(),
  logoutDesktop: vi.fn(),
  bootstrapNow: vi.fn(),
  forceFullResync: vi.fn(),
  exportDiagnostics: vi.fn().mockResolvedValue(''),
  fetchRuntimeStatus: vi.fn().mockResolvedValue(null),
  resetRenderSafeMode: vi.fn().mockResolvedValue(),
  checkForUpdates: (...args) => checkForUpdatesMock(...args),
  openReleasePage: (...args) => openReleasePageMock(...args),
  formatAuthError: vi.fn((e) => String((e && e.message) || e || '操作失败')),
  validateLoginInput: vi.fn(() => null),
  hardReloadHome: vi.fn()
}))

vi.mock('@/api/local/transport', () => ({ IS_DESKTOP: true }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ login: vi.fn().mockResolvedValue({}) }) }))
vi.mock('@/utils/message', () => ({ message: { success: vi.fn(), error: vi.fn(), info: vi.fn() } }))
vi.mock('element-plus', () => ({ ElMessageBox: { confirm: vi.fn() } }))

import DesktopAccountCard from '../components/DesktopAccountCard.vue'

function mountCard () {
  return mount(DesktopAccountCard, {
    global: {
      stubs: {
        'el-alert': { template: '<div class="ea"><slot /></div>' },
        'el-input': {
          props: ['modelValue', 'placeholder', 'disabled'],
          emits: ['update:modelValue'],
          template: '<input class="ei" :placeholder="placeholder" :disabled="disabled" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />'
        },
        'el-button': { emits: ['click'], template: '<button class="eb" @click="$emit(\'click\')"><slot /></button>' }
      }
    }
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  authState = {
    logged_in: true,
    online: true,
    accounting: true,
    server_url: 'https://note.example.com',
    username: 'alice',
    device_id: 'dev-1234567890',
    device_name: 'WORKSTATION-01',
    last_login_at: '2026-12-09T05:00:00Z',
    last_revalidate_at: '2026-12-09T05:05:00Z',
    last_totp_verified_at: '2026-12-09T05:00:00Z',
    last_totp_device_name: 'WORKSTATION-01',
    last_totp_username: 'alice',
    last_totp_server_url: 'https://note.example.com'
  }
})

describe('O7 桌面端检查更新 + O8 2FA 体验优化', () => {
  it('挂载时不自动联网检查更新；点击「检查更新」发现新版后展示下载入口', async () => {
    checkForUpdatesMock.mockResolvedValueOnce({
      current_version: '2.6.8-test2',
      latest_version: '2.6.9',
      has_update: true,
      release_url: 'https://github.com/yangzhenwei777/fnos-stickynote/releases/tag/v2.6.9',
      summary: '桌面瘦身与崩溃自愈'
    })
    const w = mountCard()
    await flushPromises()
    expect(checkForUpdatesMock).not.toHaveBeenCalled()

    await w.findAll('.eb').find(b => b.text().trim() === '检查更新').trigger('click')
    await flushPromises()
    expect(checkForUpdatesMock).toHaveBeenCalledTimes(1)
    expect(w.text()).toContain('发现新版本 v2.6.9')
    expect(w.text()).toContain('当前 v2.6.8-test2')

    const dlBtn = w.findAll('.eb').find(b => b.text().trim() === '前往下载页')
    expect(dlBtn).toBeTruthy()
    await dlBtn.trigger('click')
    await flushPromises()
    expect(openReleasePageMock).toHaveBeenCalledWith('https://github.com/yangzhenwei777/fnos-stickynote/releases/tag/v2.6.9')
    w.unmount()
  })

  it('已是最新版或断网失败时如实展示状态，不崩溃', async () => {
    checkForUpdatesMock.mockResolvedValueOnce({
      current_version: '2.6.8',
      latest_version: '2.6.8',
      has_update: false,
      release_url: 'https://github.com/yangzhenwei777/fnos-stickynote/releases/tag/v2.6.8'
    })
    const w = mountCard()
    await flushPromises()
    await w.findAll('.eb').find(b => b.text().trim() === '检查更新').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('当前已是最新版本（v2.6.8）')

    checkForUpdatesMock.mockRejectedValueOnce(new Error('无法访问 GitHub 检查更新（请检查网络或代理；纯内网环境暂不支持在线检查）'))
    await w.findAll('.eb').find(b => b.text().trim() === '检查更新').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('无法访问 GitHub')
    w.unmount()
  })

  it('O8：卡片展示本机设备、上次联网重验与上次两步验证信息；跨账号不串显', async () => {
    const w = mountCard()
    await flushPromises()
    expect(w.text()).toContain('本机设备 WORKSTATION-01 (dev-1234)')
    expect(w.text()).toContain('上次联网重验')
    expect(w.text()).toContain('上次两步验证')
    expect(w.text()).toContain('设备 WORKSTATION-01')
    w.unmount()

    // 切换成其他用户后，旧账号的两步验证记录不得串显
    authState = { ...authState, username: 'bob' }
    const w2 = mountCard()
    await flushPromises()
    expect(w2.text()).not.toContain('上次两步验证')
    w2.unmount()
  })

  it('O8：触发两步验证输入步骤时展示「每次重登需输码」说明及上次验证时间/设备', async () => {
    authState = {
      ...authState,
      logged_in: false,
      online: false,
      session_recoverable: false
    }
    remoteLoginMock.mockResolvedValueOnce({ totp_required: true, totp_token: 'T-2' })
    const w = mountCard()
    await flushPromises()
    const inputs = w.findAll('.ei')
    await inputs[0].setValue('https://note.example.com')
    await inputs[1].setValue('alice')
    await inputs[2].setValue('pw-123456')
    await w.findAll('.eb').find(b => b.text().trim() === '登录').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('出于安全策略，重新登录需再次输入两步动态码')
    expect(w.text()).toContain('上次验证：')
    expect(w.text()).toContain('设备 WORKSTATION-01')
    w.unmount()
  })
})
