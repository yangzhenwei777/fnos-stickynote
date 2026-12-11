<template>
  <div class="admin-container">
    <div class="admin-header">
      <h2>系统配置</h2>
    </div>

    <!-- Desktop table -->
    <el-table
      v-if="!isMobile"
      :data="configs"
      stripe
      style="width: 100%"
    >
      <el-table-column
        prop="key"
        label="配置项"
        width="250"
      />
      <el-table-column
        prop="description"
        label="说明"
      />
      <el-table-column
        label="当前值"
        width="200"
      >
        <template #default="{ row }">
          {{ formatValue(row) }}
        </template>
      </el-table-column>
      <el-table-column
        label="操作"
        width="120"
      >
        <template #default="{ row }">
          <el-button
            size="small"
            type="primary"
            @click="showEditDialog(row)"
          >
            编辑
          </el-button>
        </template>
      </el-table-column>
    </el-table>

    <!-- Mobile card list -->
    <div
      v-else
      class="mobile-card-list"
    >
      <div
        v-for="cfg in configs"
        :key="cfg.key"
        class="mobile-card"
      >
        <div class="mobile-card-header">
          <span class="mobile-card-title">{{ cfg.description }}</span>
        </div>
        <div class="mobile-card-info">
          <span class="config-key">{{ cfg.key }}</span>
          <span class="config-value">{{ formatValue(cfg) }}</span>
        </div>
        <div class="mobile-card-actions">
          <el-button
            size="small"
            type="primary"
            @click="showEditDialog(cfg)"
          >
            编辑
          </el-button>
        </div>
      </div>
    </div>

    <el-dialog
      v-model="editDialogVisible"
      title="编辑配置"
      :width="isMobile ? '95%' : '400px'"
    >
      <el-form :label-width="isMobile ? 'auto' : '80px'">
        <el-form-item label="配置项">
          <el-input
            :model-value="editingConfig.key"
            disabled
          />
        </el-form-item>
        <el-form-item label="说明">
          <el-input
            :model-value="editingConfig.description"
            disabled
          />
        </el-form-item>
        <el-form-item label="值">
          <el-select
            v-if="editingConfig.key === 'allow_register' || editingConfig.key === 'share_enabled'"
            v-model="editValue"
          >
            <el-option
              label="允许"
              value="true"
            />
            <el-option
              label="禁止"
              value="false"
            />
          </el-select>
          <el-input-number
            v-else-if="isHistoryNumericKey(editingConfig.key)"
            :model-value="Number(editValue)"
            :min="historyInputMin(editingConfig.key)"
            :max="historyInputMax(editingConfig.key)"
            :step="1"
            style="width: 100%"
            @update:model-value="editValue = $event === null ? '' : String($event)"
          />
          <el-input
            v-else
            v-model="editValue"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editDialogVisible = false">
          取消
        </el-button>
        <el-button
          type="primary"
          @click="handleEdit"
        >
          保存
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, onMounted, onUnmounted } from 'vue'
import { getConfigs, updateConfig } from '../../api/config'
import { message } from '@/utils/message'
import { useConfigStore } from '@/stores/config'

const configs = ref([])
const editDialogVisible = ref(false)
const editingConfig = ref({})
const editValue = ref('')
const isMobile = ref(false)
const config = useConfigStore() // F-6：保存后即时刷新全局应用标题（store.siteTitle），实现「改完即时生效」

onMounted(() => {
  checkMobile()
  window.addEventListener('resize', checkMobile)
  loadConfigs()
})

onUnmounted(() => {
  window.removeEventListener('resize', checkMobile)
})

function checkMobile() {
  isMobile.value = window.innerWidth <= 768
}

async function loadConfigs() {
  // v21.107 P2-13：补 catch（与 UsersView 同口径）——失败不再卡加载态无提示
  try {
    const { data } = await getConfigs()
    configs.value = data.configs
  } catch (e) {
    message.errorOnce(e.response?.data?.error || '系统配置加载失败')
  }
}

function formatValue(config) {
  if (config.key === 'allow_register' || config.key === 'share_enabled') {
    return config.value === 'true' ? '允许' : '禁止'
  }
  if (config.key === 'trash_retention_days') {
    const n = parseInt(config.value, 10)
    if (!Number.isFinite(n)) return config.value
    return n === 0 ? '永久保留' : `${n} 天`
  }
  if (config.key === 'history_max_per_note') {
    const n = parseInt(config.value, 10)
    if (!Number.isFinite(n)) return config.value
    return n === 0 ? '0 份（已停止生成）' : `${n} 份`
  }
  if (config.key === 'history_retention_days') {
    const n = parseInt(config.value, 10)
    return Number.isFinite(n) ? `${n} 天` : config.value
  }
  if (config.key === 'history_max_total_mb') {
    const n = parseInt(config.value, 10)
    return Number.isFinite(n) ? `${n} MB` : config.value
  }
  if (config.key === 'admin_log_retention_days') {
    const n = parseInt(config.value, 10)
    if (!Number.isFinite(n)) return config.value
    return n === 0 ? '永久保留' : `${n} 天`
  }
  return config.value
}

function isHistoryNumericKey(key) {
  return [
    'history_max_per_note',
    'history_retention_days',
    'history_max_total_mb',
    'admin_log_retention_days',
  ].includes(key)
}

function historyInputMin(key) {
  if (key === 'history_max_per_note') return 0
  if (key === 'history_retention_days') return 1
  if (key === 'admin_log_retention_days') return 0
  return 64
}

function historyInputMax(key) {
  if (key === 'history_max_per_note') return 1000
  if (key === 'history_retention_days') return 3650
  if (key === 'admin_log_retention_days') return 3650
  return 102400
}

function showEditDialog(config) {
  editingConfig.value = config
  editValue.value = config.value
  editDialogVisible.value = true
}

async function handleEdit() {
  try {
    await updateConfig(editingConfig.value.key, editValue.value)
    message.success('配置更新成功')
    editDialogVisible.value = false
    loadConfigs()
    // F-6（Q7 即时生效）：应用标题类配置改完主动刷新公共配置，
    // 使 store.siteTitle 立即更新，页头/登录页标题无需重登即生效。
    await config.fetchPublicConfig()
  } catch (e) {
    message.error(e.response?.data?.error || '更新失败')
  }
}
</script>

<style scoped>
.admin-container {
  padding: 24px;
  overflow-y: auto;
  height: 100%;
  -webkit-overflow-scrolling: touch;
  background: var(--bg-primary);
  border-radius: var(--radius-xl);
  border: 1px solid var(--border-color);
}

.admin-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 20px;
}

.admin-header h2 {
  margin: 0;
}

.mobile-card-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.mobile-card {
  background: var(--card-bg);
  border-radius: var(--radius-lg);
  padding: 14px 16px;
  border: 1px solid var(--border-color);
}

.mobile-card-header {
  margin-bottom: 8px;
}

.mobile-card-title {
  font-weight: 500;
  font-size: 15px;
}

.mobile-card-info {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 13px;
  margin-bottom: 10px;
}

.config-key {
  color: var(--text-secondary);
  font-family: monospace;
  font-size: 12px;
}

.config-value {
  color: var(--text-primary);
  font-weight: 500;
  /* 2.6.5：CORS 等长 URL 串无断点，放不下时允许任意位置折行，避免撑出横向滚动 */
  overflow-wrap: anywhere;
  word-break: break-word;
  max-width: 100%;
}

.mobile-card-actions {
  display: flex;
  gap: 8px;
}

@media (max-width: 768px) {
  .admin-container {
    padding: 16px;
  }

  .admin-header h2 {
    font-size: 18px;
  }
}
</style>
