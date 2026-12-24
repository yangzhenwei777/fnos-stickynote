/**
 * 2.7.8-2 系统配置重构单元测试：
 * 1. LimitsView.vue：10 张卡片顺序、max_attachment_mb 范围校验（1~512）、
 *    allow_register / trash_retention_days 保存刷新公共配置、底栏提示文案；
 * 2. IPv6RiskDialog.vue（经 LimitsView 第 10 张卡片）：默认关闭文案、风险提示区、
 *    开启前强制勾选确认、关闭无需勾选、API 失败回退保持关闭；
 * 3. ConfigView.vue：隐藏 LimitsView 已承载的 10 个键，仅展示其余配置项（site_title 等）。
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { h } from 'vue'

const pushMock = vi.fn()
const backMock = vi.fn()
vi.mock('vue-router', () => ({
  useRouter: () => ({ push: pushMock, back: backMock })
}))

vi.mock('@/api/config', () => ({
  getConfigs: vi.fn(),
  updateConfig: vi.fn()
}))

vi.mock('@/utils/message', () => ({
  message: {
    success: vi.fn(),
    error: vi.fn(),
    warning: vi.fn(),
    errorOnce: vi.fn()
  }
}))

const fetchPublicConfigMock = vi.fn().mockResolvedValue()
vi.mock('@/stores/config', () => ({
  useConfigStore: () => ({
    fetchPublicConfig: fetchPublicConfigMock
  })
}))

import LimitsView from '@/views/admin/LimitsView.vue'
import ConfigView from '@/views/admin/ConfigView.vue'
import { getConfigs, updateConfig } from '@/api/config'
import { message } from '@/utils/message'

const ElButtonStub = {
  name: 'ElButton',
  props: {
    disabled: { type: Boolean, default: false },
    loading: { type: Boolean, default: false },
    type: { type: String, default: '' },
    size: { type: String, default: '' },
    link: { type: Boolean, default: false }
  },
  emits: ['click'],
  setup (props, { slots, emit }) {
    return () => h('button', {
      disabled: props.disabled,
      'data-type': props.type,
      onClick: () => { if (!props.disabled) emit('click') }
    }, slots.default?.())
  }
}

const ElDialogStub = {
  name: 'ElDialog',
  props: {
    modelValue: { type: Boolean, default: false },
    title: { type: String, default: '' }
  },
  emits: ['update:modelValue'],
  setup (props, { slots }) {
    return () => (props.modelValue
      ? h('div', { class: 'dialog-stub', 'data-title': props.title }, [
        slots.default?.(),
        h('div', { class: 'dialog-footer' }, slots.footer?.())
      ])
      : null)
  }
}

const ElSelectStub = {
  name: 'ElSelect',
  props: { modelValue: { type: String, default: '' } },
  emits: ['update:modelValue', 'change'],
  setup (props, { slots, emit }) {
    return () => h('select', {
      value: props.modelValue,
      onChange: (e) => {
        emit('update:modelValue', e.target.value)
        emit('change', e.target.value)
      }
    }, slots.default?.())
  }
}

const ElOptionStub = {
  name: 'ElOption',
  props: {
    label: { type: String, default: '' },
    value: { type: String, default: '' }
  },
  setup (props) {
    return () => h('option', { value: props.value }, props.label)
  }
}

const ElCheckboxStub = {
  name: 'ElCheckbox',
  props: { modelValue: { type: Boolean, default: false } },
  emits: ['update:modelValue'],
  setup (props, { slots, emit }) {
    return () => h('label', { class: 'checkbox-stub' }, [
      h('input', {
        type: 'checkbox',
        checked: props.modelValue,
        onChange: (e) => emit('update:modelValue', e.target.checked)
      }),
      slots.default?.()
    ])
  }
}

const ElSwitchStub = {
  name: 'ElSwitch',
  props: { modelValue: { type: Boolean, default: false } },
  emits: ['update:modelValue', 'change'],
  setup (props, { emit }) {
    return () => h('input', {
      class: 'switch-stub',
      type: 'checkbox',
      checked: props.modelValue,
      onChange: (e) => {
        emit('update:modelValue', e.target.checked)
        emit('change', e.target.checked)
      }
    })
  }
}

const ElInputStub = {
  name: 'ElInput',
  props: {
    modelValue: { type: [String, Number], default: '' },
    type: { type: String, default: 'text' },
    disabled: { type: Boolean, default: false }
  },
  emits: ['update:modelValue'],
  setup (props, { emit }) {
    return () => h(props.type === 'textarea' ? 'textarea' : 'input', {
      value: props.modelValue,
      disabled: props.disabled,
      onInput: (e) => emit('update:modelValue', e.target.value)
    })
  }
}

const ElInputNumberStub = {
  name: 'ElInputNumber',
  props: {
    modelValue: { type: [String, Number], default: 0 },
    min: { type: Number, default: -Infinity },
    max: { type: Number, default: Infinity },
    step: { type: Number, default: 1 },
    precision: { type: Number, default: undefined }
  },
  emits: ['update:modelValue'],
  setup (props, { emit }) {
    return () => h('input', {
      class: 'input-number-stub',
      type: 'number',
      value: props.modelValue,
      min: props.min,
      max: props.max,
      step: props.step,
      onInput: (e) => emit('update:modelValue', Number(e.target.value))
    })
  }
}

const ElTableStub = {
  name: 'ElTable',
  props: { data: { type: Array, default: () => [] } },
  setup (props, { slots }) {
    return () => h('div', { class: 'table-stub' }, props.data.map((row) =>
      h('div', { class: 'table-row', 'data-key': row.key }, slots.default?.().map((vnode) => {
        if (vnode.children && typeof vnode.children.default === 'function') {
          return h('span', vnode.children.default({ row }))
        }
        return h('span', row[vnode.props?.prop] ?? '')
      }))
    ))
  }
}

const ElTableColumnStub = {
  name: 'ElTableColumn',
  props: {
    prop: { type: String, default: '' },
    label: { type: String, default: '' }
  },
  setup () { return () => null }
}

const ElFormStub = {
  name: 'ElForm',
  setup (_, { slots }) { return () => h('form', slots.default?.()) }
}

const ElFormItemStub = {
  name: 'ElFormItem',
  props: { label: { type: String, default: '' } },
  setup (props, { slots }) {
    return () => h('div', { class: 'form-item' }, [h('span', props.label), slots.default?.()])
  }
}

const globalStubs = {
  'el-button': ElButtonStub,
  'el-dialog': ElDialogStub,
  'el-select': ElSelectStub,
  'el-option': ElOptionStub,
  'el-checkbox': ElCheckboxStub,
  'el-switch': ElSwitchStub,
  'el-input': ElInputStub,
  'el-input-number': ElInputNumberStub,
  'el-table': ElTableStub,
  'el-table-column': ElTableColumnStub,
  'el-form': ElFormStub,
  'el-form-item': ElFormItemStub
}

const FULL_CONFIGS = [
  { key: 'max_storage_mb_per_user', value: '1024', description: '每用户存储配额' },
  { key: 'max_notes_per_user', value: '1000', description: '每用户笔记数上限' },
  { key: 'max_note_content_kb', value: '10240', description: '单篇笔记正文大小上限' },
  { key: 'max_attachment_mb', value: '30', description: '单个附件大小上限' },
  { key: 'history_max_per_note', value: '50', description: '单篇历史份数' },
  { key: 'history_retention_days', value: '180', description: '历史保留天数' },
  { key: 'history_max_total_mb', value: '2048', description: '历史总容量上限' },
  { key: 'trash_retention_days', value: '0', description: '回收站保留天数' },
  { key: 'allow_register', value: 'true', description: '允许注册' },
  { key: 'listen_ipv6', value: 'false', description: '公网 IPv6 端口监听（默认关闭，仅监听 IPv4）' },
  { key: 'site_title', value: 'Sticky note', description: '应用标题' },
  { key: 'cors_origins', value: '', description: '跨域白名单' },
  { key: 'share_enabled', value: 'true', description: '分享开关' },
  { key: 'admin_log_retention_days', value: '180', description: '操作日志保存期限' }
]

describe('LimitsView 10 张卡片顺序、附件上限与公网 IPv6 风险确认', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1280 })
    getConfigs.mockResolvedValue({ data: { configs: FULL_CONFIGS.map(c => ({ ...c })) } })
    updateConfig.mockResolvedValue({ data: { message: '配置更新成功' } })
    fetchPublicConfigMock.mockResolvedValue()
  })

  it('严格按顺序渲染 10 张限额/开关卡片并更新底栏提示文案', async () => {
    const wrapper = mount(LimitsView, { global: { stubs: globalStubs } })
    await flushPromises()

    const cards = wrapper.findAll('.limit-card')
    expect(cards).toHaveLength(10)
    expect(cards.map(c => c.find('.limit-title').text())).toEqual([
      '存储配额',
      '笔记数上限',
      '单篇笔记上限',
      '附件大小上限',
      '历史版本份数',
      '历史保留天数',
      '历史总容量上限',
      '回收站清空时间',
      '注册开关',
      '公网 IPv6 端口监听开关'
    ])
    expect(cards.map(c => c.attributes('data-config-key'))).toEqual([
      'max_storage_mb_per_user',
      'max_notes_per_user',
      'max_note_content_kb',
      'max_attachment_mb',
      'history_max_per_note',
      'history_retention_days',
      'history_max_total_mb',
      'trash_retention_days',
      'allow_register',
      'listen_ipv6'
    ])

    // 单篇笔记上限明确注明仅正文；附件大小上限默认 30 MB
    expect(cards[2].text()).toContain('仅限正文')
    expect(cards[3].text()).toContain('30 MB')
    expect(wrapper.find('.all-configs-hint').text()).toBe('（应用标题、跨域白名单、分享开关、操作日志保存期限等在此修改）')
  })

  it('附件大小上限 max_attachment_mb 校验 1~512 整数范围并保存', async () => {
    const wrapper = mount(LimitsView, { global: { stubs: globalStubs } })
    await flushPromises()

    await wrapper.find('.limit-card[data-config-key="max_attachment_mb"] button').trigger('click')
    const numInput = wrapper.find('.dialog-stub input.input-number-stub')
    expect(numInput.exists()).toBe(true)
    expect(numInput.attributes('min')).toBe('1')
    expect(numInput.attributes('max')).toBe('512')
    expect(numInput.attributes('step')).toBe('10')

    // 越界值 0 与 513 应拦截，不发请求
    await numInput.setValue('0')
    await wrapper.find('.dialog-footer button[data-type="primary"]').trigger('click')
    expect(updateConfig).not.toHaveBeenCalled()
    expect(message.warning).toHaveBeenCalledTimes(1)

    await numInput.setValue('513')
    await wrapper.find('.dialog-footer button[data-type="primary"]').trigger('click')
    expect(updateConfig).not.toHaveBeenCalled()
    expect(message.warning).toHaveBeenCalledTimes(2)

    // 合法整数 64 正常保存
    await numInput.setValue('64')
    await wrapper.find('.dialog-footer button[data-type="primary"]').trigger('click')
    await flushPromises()
    expect(updateConfig).toHaveBeenCalledWith('max_attachment_mb', '64')
    expect(message.success).toHaveBeenCalledWith('配置更新成功')
  })

  it('切换注册开关与修改回收站保留天数后刷新公共配置', async () => {
    const wrapper = mount(LimitsView, { global: { stubs: globalStubs } })
    await flushPromises()

    const regSwitch = wrapper.find('.limit-card[data-config-key="allow_register"] input.switch-stub')
    await regSwitch.setValue(false)
    await flushPromises()
    expect(updateConfig).toHaveBeenCalledWith('allow_register', 'false')
    expect(fetchPublicConfigMock).toHaveBeenCalledTimes(1)

    await wrapper.find('.limit-card[data-config-key="trash_retention_days"] button').trigger('click')
    await wrapper.find('.dialog-stub input.input-number-stub').setValue('30')
    await wrapper.find('.dialog-footer button[data-type="primary"]').trigger('click')
    await flushPromises()
    expect(updateConfig).toHaveBeenCalledWith('trash_retention_days', '30')
    expect(fetchPublicConfigMock).toHaveBeenCalledTimes(2)
  })

  it('公网 IPv6 开启前强制风险确认，关闭无需勾选，失败时保持关闭并回退选项', async () => {
    const wrapper = mount(LimitsView, { global: { stubs: globalStubs } })
    await flushPromises()

    const ipv6Card = wrapper.find('.limit-card[data-config-key="listen_ipv6"]')
    expect(ipv6Card.text()).toContain('关闭（仅 IPv4，推荐）')

    await ipv6Card.find('button').trigger('click')
    expect(wrapper.find('.ipv6-risk-box').exists()).toBe(true)
    expect(wrapper.find('.ipv6-risk-box').text()).toContain('安全风险提示')
    expect(wrapper.find('.ipv6-risk-box').text()).toContain('公网 IPv6')
    expect(wrapper.find('input[type="checkbox"].switch-stub').exists()).toBe(true)
    expect(wrapper.find('.dialog-stub input[type="checkbox"]').exists()).toBe(false)

    // 切为开启：未勾选禁用保存
    await wrapper.find('.dialog-stub select').setValue('true')
    const confirmCb = wrapper.find('.dialog-stub input[type="checkbox"]')
    expect(confirmCb.exists()).toBe(true)
    const saveBtn = wrapper.find('.dialog-footer button[data-type="primary"]')
    expect(saveBtn.attributes('disabled')).toBeDefined()
    await saveBtn.trigger('click')
    expect(updateConfig).not.toHaveBeenCalled()

    // 模拟后端开启失败：保持关闭态且回退下拉选项
    updateConfig.mockRejectedValueOnce({ response: { data: { error: '当前环境不支持 IPv6 监听' } } })
    await confirmCb.setValue(true)
    expect(saveBtn.attributes('disabled')).toBeUndefined()
    await saveBtn.trigger('click')
    await flushPromises()

    expect(updateConfig).toHaveBeenCalledWith('listen_ipv6', 'true')
    expect(message.error).toHaveBeenCalledWith('当前环境不支持 IPv6 监听')
    expect(ipv6Card.text()).toContain('关闭（仅 IPv4，推荐）')
    expect(wrapper.find('.dialog-stub select').element.value).toBe('false')

    // 再次开启成功
    updateConfig.mockResolvedValueOnce({ data: { message: 'ok' } })
    getConfigs.mockResolvedValueOnce({
      data: {
        configs: FULL_CONFIGS.map(c => (c.key === 'listen_ipv6' ? { ...c, value: 'true' } : { ...c }))
      }
    })
    await wrapper.find('.dialog-stub select').setValue('true')
    await wrapper.find('.dialog-stub input[type="checkbox"]').setValue(true)
    await wrapper.find('.dialog-footer button[data-type="primary"]').trigger('click')
    await flushPromises()

    expect(message.success).toHaveBeenCalledWith('已开启 IPv6 监听（实时生效）')
    expect(ipv6Card.text()).toContain('开启（已监听 IPv6）')

    // 从开启切回关闭：无需勾选确认可直接保存
    updateConfig.mockResolvedValueOnce({ data: { message: 'ok' } })
    getConfigs.mockResolvedValueOnce({
      data: {
        configs: FULL_CONFIGS.map(c => ({ ...c }))
      }
    })
    await ipv6Card.find('button').trigger('click')
    await wrapper.find('.dialog-stub select').setValue('false')
    expect(wrapper.find('.dialog-stub input[type="checkbox"]').exists()).toBe(false)
    expect(wrapper.find('.ipv6-close-tip').exists()).toBe(true)
    const saveBtn2 = wrapper.find('.dialog-footer button[data-type="primary"]')
    expect(saveBtn2.attributes('disabled')).toBeUndefined()
    await saveBtn2.trigger('click')
    await flushPromises()

    expect(updateConfig).toHaveBeenCalledWith('listen_ipv6', 'false')
    expect(message.success).toHaveBeenCalledWith('已关闭 IPv6 监听（实时生效）')
    expect(ipv6Card.text()).toContain('关闭（仅 IPv4，推荐）')
  })
})

describe('ConfigView 过滤隐藏 10 项卡片配置', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    Object.defineProperty(window, 'innerWidth', { configurable: true, value: 1280 })
    getConfigs.mockResolvedValue({ data: { configs: FULL_CONFIGS.map(c => ({ ...c })) } })
    updateConfig.mockResolvedValue({ data: { message: '配置更新成功' } })
    fetchPublicConfigMock.mockResolvedValue()
  })

  it('不渲染已在 LimitsView 展示的 10 个键，仅保留 site_title 等 4 个可见键', async () => {
    const wrapper = mount(ConfigView, { global: { stubs: globalStubs } })
    await flushPromises()

    const renderedKeys = wrapper.findAll('.table-row').map(r => r.attributes('data-key'))
    const hiddenKeys = [
      'allow_register',
      'history_max_per_note',
      'history_max_total_mb',
      'history_retention_days',
      'listen_ipv6',
      'max_note_content_kb',
      'max_notes_per_user',
      'max_storage_mb_per_user',
      'trash_retention_days',
      'max_attachment_mb'
    ]
    for (const k of hiddenKeys) {
      expect(renderedKeys).not.toContain(k)
    }
    expect(renderedKeys).toEqual([
      'site_title',
      'cors_origins',
      'share_enabled',
      'admin_log_retention_days'
    ])

    // 编辑 site_title 正常保存并刷新公共配置
    await wrapper.find('.table-row[data-key="site_title"] button').trigger('click')
    const inputs = wrapper.findAll('.dialog-stub input')
    await inputs[inputs.length - 1].setValue('My Notes')
    await wrapper.find('.dialog-footer button[data-type="primary"]').trigger('click')
    await flushPromises()

    expect(updateConfig).toHaveBeenCalledWith('site_title', 'My Notes')
    expect(fetchPublicConfigMock).toHaveBeenCalledTimes(1)
  })

  it('左上角渲染返回上一级箭头按钮：有历史栈走 router.back()，直达打开回退至 /admin-limits', async () => {
    const wrapper = mount(ConfigView, {
      global: {
        stubs: {
          ...globalStubs,
          'el-icon': { template: '<i class="el-icon"><slot /></i>' }
        }
      }
    })
    await flushPromises()

    const backBtn = wrapper.find('.admin-header .back-btn')
    expect(backBtn.exists()).toBe(true)

    window.history.replaceState({ back: null }, '')
    await backBtn.trigger('click')
    expect(pushMock).toHaveBeenCalledWith('/admin-limits')
    expect(backMock).not.toHaveBeenCalled()

    pushMock.mockClear()
    window.history.replaceState({ back: '/admin-limits' }, '')
    await backBtn.trigger('click')
    expect(backMock).toHaveBeenCalledTimes(1)
    expect(pushMock).not.toHaveBeenCalled()
  })
})
