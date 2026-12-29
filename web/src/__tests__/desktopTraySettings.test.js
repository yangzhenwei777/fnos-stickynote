import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

vi.mock('element-plus', () => ({
  ElMessage: {
    success: vi.fn(),
    error: vi.fn(),
    warning: vi.fn(),
    info: vi.fn()
  }
}))

import { ElMessage } from 'element-plus'
import {
  DESKTOP_CLOSE_BEHAVIOR_EXIT,
  DESKTOP_CLOSE_BEHAVIOR_MINIMIZE,
  normalizeDesktopPrefs,
  getDesktopPrefs,
  setDesktopPrefs,
  confirmCloseAction,
  onDesktopCloseRequested
} from '@/api/local/desktopApi'
import DesktopSettingsCard from '@/components/DesktopSettingsCard.vue'
import DesktopCloseDialog from '@/components/DesktopCloseDialog.vue'

const commonStubs = {
  'el-icon': { template: '<span class="ei"><slot /></span>' },
  'el-alert': {
    props: ['title', 'description'],
    template: '<div class="ea">{{ title }} {{ description }}</div>'
  },
  'el-button': {
    props: ['disabled', 'loading', 'type'],
    emits: ['click'],
    template: '<button type="button" class="eb" :disabled="disabled || loading" @click="$emit(\'click\')"><slot /></button>'
  },
  'el-checkbox': {
    props: ['modelValue', 'disabled'],
    emits: ['update:modelValue', 'change'],
    template: '<label class="ec"><input type="checkbox" :checked="modelValue" :disabled="disabled" @change="$emit(\'update:modelValue\', $event.target.checked); $emit(\'change\', $event.target.checked)" /><slot /></label>'
  }
}

describe('desktop tray & close settings (v2.8.3-6)', () => {
  let mockService
  let eventHandlers

  beforeEach(() => {
    vi.clearAllMocks()
    eventHandlers = {}
    mockService = {
      GetDesktopPrefs: vi.fn().mockResolvedValue({
        close_behavior: DESKTOP_CLOSE_BEHAVIOR_MINIMIZE,
        close_prompt_seen: false
      }),
      SetDesktopPrefs: vi.fn().mockImplementation(async (behavior, seen) => ({
        close_behavior: behavior,
        close_prompt_seen: seen
      })),
      ConfirmCloseAction: vi.fn().mockResolvedValue(undefined)
    }
    window.go = { main: { LocalService: mockService } }
    window.runtime = {
      EventsOn: vi.fn((name, cb) => {
        eventHandlers[name] = cb
        return () => { delete eventHandlers[name] }
      }),
      EventsOff: vi.fn((name) => { delete eventHandlers[name] })
    }
  })

  afterEach(() => {
    delete window.go
    delete window.runtime
    document.body.innerHTML = ''
  })

  it('desktopApi normalizes prefs and calls Wails bridge bindings', async () => {
    expect(normalizeDesktopPrefs(null)).toEqual({
      close_behavior: DESKTOP_CLOSE_BEHAVIOR_MINIMIZE,
      close_prompt_seen: false
    })
    expect(normalizeDesktopPrefs({ close_behavior: 'exit', close_prompt_seen: 1 })).toEqual({
      close_behavior: DESKTOP_CLOSE_BEHAVIOR_EXIT,
      close_prompt_seen: true
    })

    const cur = await getDesktopPrefs()
    expect(cur.close_behavior).toBe(DESKTOP_CLOSE_BEHAVIOR_MINIMIZE)
    expect(mockService.GetDesktopPrefs).toHaveBeenCalledTimes(1)

    const saved = await setDesktopPrefs(DESKTOP_CLOSE_BEHAVIOR_EXIT, true)
    expect(saved).toEqual({ close_behavior: DESKTOP_CLOSE_BEHAVIOR_EXIT, close_prompt_seen: true })
    expect(mockService.SetDesktopPrefs).toHaveBeenCalledWith(DESKTOP_CLOSE_BEHAVIOR_EXIT, true)

    await confirmCloseAction(DESKTOP_CLOSE_BEHAVIOR_MINIMIZE, false)
    expect(mockService.ConfirmCloseAction).toHaveBeenCalledWith(DESKTOP_CLOSE_BEHAVIOR_MINIMIZE, false)

    const seen = vi.fn()
    const off = onDesktopCloseRequested(seen)
    eventHandlers['desktop:close-requested']({ close_behavior: 'exit', close_prompt_seen: false })
    expect(seen).toHaveBeenCalledWith({ close_behavior: DESKTOP_CLOSE_BEHAVIOR_EXIT, close_prompt_seen: false })
    off()
    expect(eventHandlers['desktop:close-requested']).toBeUndefined()
  })

  it('DesktopSettingsCard loads prefs, switches close behavior, and toggles prompt', async () => {
    const wrapper = mount(DesktopSettingsCard, {
      global: { stubs: commonStubs }
    })
    await flushPromises()

    const radios = wrapper.findAll('.ds-option-card')
    expect(radios).toHaveLength(2)
    expect(radios[0].classes()).toContain('active')
    expect(radios[1].classes()).not.toContain('active')

    // 初始 close_prompt_seen=false -> 弹窗询问勾选框应为选中状态
    const askCheckbox = wrapper.find('input[type="checkbox"]')
    expect(askCheckbox.element.checked).toBe(true)

    // 切换到「直接退出应用」：立即保存并设置 close_prompt_seen=true
    await radios[1].trigger('click')
    await flushPromises()
    expect(mockService.SetDesktopPrefs).toHaveBeenCalledWith(DESKTOP_CLOSE_BEHAVIOR_EXIT, true)
    expect(radios[1].classes()).toContain('active')
    expect(askCheckbox.element.checked).toBe(false)
    expect(ElMessage.success).toHaveBeenCalled()

    // 重新勾选「每次点击关闭按钮时弹窗询问」-> close_prompt_seen=false
    await askCheckbox.setValue(true)
    await flushPromises()
    expect(mockService.SetDesktopPrefs).toHaveBeenLastCalledWith(DESKTOP_CLOSE_BEHAVIOR_EXIT, false)
  })

  it('DesktopCloseDialog opens on close-requested event and confirms or cancels cleanly', async () => {
    const wrapper = mount(DesktopCloseDialog, {
      attachTo: document.body,
      global: { stubs: commonStubs }
    })
    await flushPromises()

    expect(document.querySelector('.sn-close-card')).toBeNull()

    // 触发首次关闭事件
    eventHandlers['desktop:close-requested']({
      close_behavior: DESKTOP_CLOSE_BEHAVIOR_MINIMIZE,
      close_prompt_seen: false
    })
    await flushPromises()

    const card = document.querySelector('.sn-close-card')
    expect(card).not.toBeNull()
    const opts = card.querySelectorAll('.sn-close-opt')
    expect(opts[0].classList.contains('active')).toBe(true)
    const rememberBox = card.querySelector('input[type="checkbox"]')
    expect(rememberBox.checked).toBe(true)

    // 默认点「确定」-> minimize_to_tray + remember=true
    const buttons = card.querySelectorAll('.sn-close-actions button')
    buttons[1].click()
    await flushPromises()
    expect(mockService.ConfirmCloseAction).toHaveBeenCalledWith(DESKTOP_CLOSE_BEHAVIOR_MINIMIZE, true)
    expect(document.querySelector('.sn-close-card')).toBeNull()

    // 再次弹出 -> 选「直接退出应用」且取消勾选记住 -> 确认
    eventHandlers['desktop:close-requested']({
      close_behavior: DESKTOP_CLOSE_BEHAVIOR_MINIMIZE,
      close_prompt_seen: false
    })
    await flushPromises()
    const card2 = document.querySelector('.sn-close-card')
    card2.querySelectorAll('.sn-close-opt')[1].click()
    const rememberBox2 = card2.querySelector('input[type="checkbox"]')
    rememberBox2.checked = false
    rememberBox2.dispatchEvent(new Event('change'))
    await flushPromises()
    card2.querySelectorAll('.sn-close-actions button')[1].click()
    await flushPromises()
    expect(mockService.ConfirmCloseAction).toHaveBeenLastCalledWith(DESKTOP_CLOSE_BEHAVIOR_EXIT, false)

    // 再次弹出 -> 点「取消」不调用 ConfirmCloseAction
    mockService.ConfirmCloseAction.mockClear()
    eventHandlers['desktop:close-requested']({
      close_behavior: DESKTOP_CLOSE_BEHAVIOR_MINIMIZE,
      close_prompt_seen: false
    })
    await flushPromises()
    const card3 = document.querySelector('.sn-close-card')
    card3.querySelectorAll('.sn-close-actions button')[0].click()
    await flushPromises()
    expect(mockService.ConfirmCloseAction).not.toHaveBeenCalled()
    expect(document.querySelector('.sn-close-card')).toBeNull()

    wrapper.unmount()
  })
})
