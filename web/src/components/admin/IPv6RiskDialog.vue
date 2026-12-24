<template>
  <el-dialog
    :model-value="modelValue"
    title="公网 IPv6 端口监听设置"
    :width="isMobile ? '95%' : '480px'"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <el-form :label-width="isMobile ? 'auto' : '80px'">
      <el-form-item label="说明">
        <el-input
          type="textarea"
          :rows="3"
          resize="none"
          :model-value="description"
          disabled
        />
      </el-form-item>
      <el-form-item label="监听状态">
        <el-select
          v-model="editValue"
          style="width: 100%"
          @change="ipv6RiskConfirmed = false"
        >
          <el-option
            label="关闭（仅 IPv4，推荐）"
            value="false"
          />
          <el-option
            label="开启（同时监听 IPv6）"
            value="true"
          />
        </el-select>
      </el-form-item>
    </el-form>

    <div
      class="ipv6-risk-box"
      role="alert"
    >
      <div class="ipv6-risk-title">
        <svg
          class="ipv6-risk-icon"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z" />
          <line
            x1="12"
            y1="9"
            x2="12"
            y2="13"
          />
          <line
            x1="12"
            y1="17"
            x2="12.01"
            y2="17"
          />
        </svg>
        <span>安全风险提示</span>
      </div>
      <ul class="ipv6-risk-list">
        <li>飞牛统一网关（浏览器 / 飞牛 App / FN Connect）及局域网 IPv4 直连均不依赖此项，保持默认关闭即可正常使用。</li>
        <li>开启后服务端口将同时监听公网 IPv6，若无防火墙拦截，服务将直接暴露于公网，存在未授权访问、明文流量窃听与暴力破解风险。</li>
        <li>如确有业务需要，建议配合防火墙限制访问来源、通过反向代理启用 HTTPS，并开启两步验证（2FA）。</li>
      </ul>
      <p
        v-if="currentEnabled && editValue === 'false'"
        class="ipv6-close-tip"
      >
        关闭后将立即停止 IPv6 端口监听（无需重启应用）。若当前正通过 IPv6 地址访问，请改用飞牛网关或 IPv4 地址继续访问。
      </p>
      <el-checkbox
        v-if="needsIPv6RiskConfirm"
        v-model="ipv6RiskConfirmed"
        class="ipv6-risk-confirm"
      >
        我已了解公网 IPv6 直接暴露端口的安全风险，确认开启
      </el-checkbox>
    </div>

    <template #footer>
      <el-button @click="closeDialog">
        取消
      </el-button>
      <el-button
        type="primary"
        :loading="saving"
        :disabled="needsIPv6RiskConfirm && !ipv6RiskConfirmed"
        @click="handleSave"
      >
        保存
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup>
import { ref, computed, watch } from 'vue'
import { updateConfig } from '@/api/config'
import { message } from '@/utils/message'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  currentEnabled: { type: Boolean, default: false },
  description: { type: String, default: '公网 IPv6 端口监听（默认关闭，仅监听 IPv4）' },
  isMobile: { type: Boolean, default: false }
})

const emit = defineEmits(['update:modelValue', 'saved'])

const editValue = ref('false')
const ipv6RiskConfirmed = ref(false)
const saving = ref(false)

const needsIPv6RiskConfirm = computed(() => (
  !props.currentEnabled && editValue.value === 'true'
))

watch(() => props.modelValue, (visible) => {
  if (visible) {
    editValue.value = props.currentEnabled ? 'true' : 'false'
    ipv6RiskConfirmed.value = false
    saving.value = false
  }
}, { immediate: true })

function closeDialog () {
  emit('update:modelValue', false)
}

async function handleSave () {
  if (needsIPv6RiskConfirm.value && !ipv6RiskConfirmed.value) {
    message.warning('请先勾选确认已了解公网 IPv6 监听的安全风险')
    return
  }
  saving.value = true
  try {
    await updateConfig('listen_ipv6', editValue.value)
    const enabled = editValue.value === 'true'
    message.success(enabled ? '已开启 IPv6 监听（实时生效）' : '已关闭 IPv6 监听（实时生效）')
    emit('saved', enabled)
    emit('update:modelValue', false)
  } catch (e) {
    // 失败回退当前选项，保持与实际生效状态强一致
    editValue.value = props.currentEnabled ? 'true' : 'false'
    ipv6RiskConfirmed.value = false
    message.error(e?.response?.data?.error || '更新失败')
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.ipv6-risk-box {
  margin-top: 4px;
  padding: 12px 14px;
  border-radius: var(--radius-md, 8px);
  border: 1px solid rgba(230, 162, 60, 0.45);
  border-left: 3px solid #e6a23c;
  background: rgba(230, 162, 60, 0.1);
  color: var(--text-primary);
  font-size: 12.5px;
  line-height: 1.6;
}

.ipv6-risk-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-weight: 600;
  color: #b88230;
  margin-bottom: 6px;
}

.ipv6-risk-icon {
  width: 15px;
  height: 15px;
  flex-shrink: 0;
  color: #e6a23c;
}

.ipv6-risk-list {
  margin: 0;
  padding-left: 18px;
  color: var(--text-secondary);
}

.ipv6-risk-list li + li {
  margin-top: 4px;
}

.ipv6-close-tip {
  margin: 8px 0 0;
  color: var(--text-secondary);
}

.ipv6-risk-confirm {
  margin-top: 10px;
  height: auto;
  white-space: normal;
  align-items: flex-start;
}

.ipv6-risk-confirm :deep(.el-checkbox__label) {
  white-space: normal;
  line-height: 1.45;
  color: var(--text-primary);
  font-size: 12.5px;
}
</style>
