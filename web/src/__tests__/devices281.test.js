import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ProfileView from '@/views/ProfileView.vue'
import ProfileDevicesPanel from '@/components/profile/ProfileDevicesPanel.vue'

const mockGet = vi.fn()
const mockDelete = vi.fn()
const mockPost = vi.fn()
const mockConfirm = vi.fn()
const mockSuccess = vi.fn()
const mockError = vi.fn()

vi.mock('@/api/request', () => ({
  default: {
    get: (...args) => mockGet(...args),
    delete: (...args) => mockDelete(...args),
    post: (...args) => mockPost(...args)
  }
}))

vi.mock('@/utils/message', () => ({
  message: {
    confirm: (...args) => mockConfirm(...args),
    success: (...args) => mockSuccess(...args),
    error: (...args) => mockError(...args),
    warning: vi.fn(),
    errorOnce: vi.fn()
  }
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ replace: vi.fn(), push: vi.fn() })
}))

describe('v2.8.1-10 个人中心菜单顺序与设备管理', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('Web 端菜单顺序为 用量-我的分享-密码修改-安全问题-窗口锁定-两步验证-设备管理 且默认选中用量', () => {
    const wrapper = mount(ProfileView, {
      global: {
        stubs: {
          ProfileQuotaPanel: { template: '<div class="stub-quota">quota</div>' },
          ProfileSharesPanel: true,
          ProfilePasswordPanel: true,
          ProfileSecurityPanel: true,
          WindowLockPanel: true,
          ProfileTotpPanel: true,
          ProfileDevicesPanel: true,
          DesktopAccountCard: true,
          ConflictCenterCard: true,
          PortableBackupCard: true,
          ElIcon: { template: '<i><slot /></i>' }
        }
      }
    })

    const labels = wrapper.findAll('.menu-item span').map(el => el.text())
    expect(labels).toEqual([
      '用量',
      '我的分享',
      '密码修改',
      '安全问题',
      '窗口锁定',
      '两步验证',
      '设备管理'
    ])
    expect(wrapper.find('.menu-item.active span').text()).toBe('用量')
    expect(wrapper.find('.stub-quota').exists()).toBe(true)
  })

  it('ProfileDevicesPanel 展示已登录设备并支持下线其他设备', async () => {
    mockGet.mockResolvedValueOnce({
      data: {
        sessions: [
          {
            family_id: 'fam-web-1',
            device_name: 'Windows · Chrome',
            client_type: 'web',
            platform: 'Windows · Chrome',
            ip_address: '192.168.1.10',
            created_at: 1735300000,
            last_active_at: 1735303600,
            online: true,
            is_current: true
          },
          {
            family_id: 'fam-desk-2',
            device_name: 'OFFICE-PC',
            client_type: 'desktop',
            platform: 'Windows 桌面端',
            ip_address: '192.168.1.25',
            created_at: 1735200000,
            last_active_at: 1735203600,
            online: false,
            is_current: false
          }
        ]
      }
    })
    mockConfirm.mockResolvedValueOnce(true)
    mockDelete.mockResolvedValueOnce({ data: { revoked: true } })

    const wrapper = mount(ProfileDevicesPanel, {
      global: {
        stubs: {
          ElIcon: { template: '<i><slot /></i>' },
          ElButton: {
            props: ['disabled', 'loading'],
            emits: ['click'],
            template: '<button :disabled="disabled" @click="$emit(\'click\')"><slot /></button>'
          }
        },
        directives: { loading: () => {} }
      }
    })

    await flushPromises()
    const cards = wrapper.findAll('.device-card')
    expect(cards.length).toBe(2)
    expect(cards[0].text()).toContain('Windows · Chrome')
    expect(cards[0].text()).toContain('当前设备')
    expect(cards[0].text()).toContain('在线')
    expect(cards[1].text()).toContain('OFFICE-PC')
    expect(cards[1].text()).toContain('离线')

    const kickBtn = cards[1].find('button')
    await kickBtn.trigger('click')
    await flushPromises()

    expect(mockDelete).toHaveBeenCalledWith('/auth/sessions/fam-desk-2')
    expect(wrapper.findAll('.device-card').length).toBe(1)
    expect(mockSuccess).toHaveBeenCalledWith('设备已下线')
  })
})
