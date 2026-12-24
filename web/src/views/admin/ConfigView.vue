<template>
  <div class="admin-container">
    <div class="admin-header">
      <div class="admin-header-left">
        <button
          type="button"
          class="back-btn"
          title="返回上一级页面"
          aria-label="返回上一级页面"
          @click="goBack"
        >
          <el-icon><ArrowLeft /></el-icon>
        </button>
        <h2>系统配置</h2>
      </div>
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
            v-if="editingConfig.key === 'share_enabled'"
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
            v-else-if="editingConfig.key === 'admin_log_retention_days'"
            :model-value="Number(editValue)"
            :min="0"
            :max="3650"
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
import { useRouter } from 'vue-router'
import { ArrowLeft } from '@element-plus/icons-vue'
import { getConfigs, updateConfig } from '../../api/config'
import { message } from '@/utils/message'
import { useConfigStore } from '@/stores/config'

const router = useRouter()

function goBack () {
  if (typeof window !== 'undefined' && window.history?.state?.back) {
    router.back()
  } else {
    router.push('/admin-limits')
  }
}

// 已在「配额与限额」卡片页集中管理的 10 个配置项，在全部配置项表格前端过滤隐藏（不删库、不改 API）
const LIMITS_PAGE_KEYS = new Set([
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
])

const configs = ref([])
const editDialogVisible = ref(false)
const editingConfig = ref({})
const editValue = ref('')
const isMobile = ref(false)
const config = useConfigStore() // 保存后即时刷新全局公共配置（store.siteTitle 等）

onMounted(() => {
  checkMobile()
  window.addEventListener('resize', checkMobile)
  loadConfigs()
})

onUnmounted(() => {
  window.removeEventListener('resize', checkMobile)
})

function checkMobile () {
  isMobile.value = window.innerWidth <= 768
}

async function loadConfigs () {
  try {
    const { data } = await getConfigs()
    const raw = Array.isArray(data?.configs) ? data.configs : []
    configs.value = raw.filter(c => !LIMITS_PAGE_KEYS.has(c?.key))
  } catch (e) {
    message.errorOnce(e.response?.data?.error || '系统配置加载失败')
  }
}

function formatValue (cfg) {
  if (cfg.key === 'share_enabled') {
    return cfg.value === 'true' ? '允许' : '禁止'
  }
  if (cfg.key === 'admin_log_retention_days') {
    const n = parseInt(cfg.value, 10)
    if (!Number.isFinite(n)) return cfg.value
    return n === 0 ? '永久保留' : `${n} 天`
  }
  return cfg.value
}

function showEditDialog (cfg) {
  editingConfig.value = cfg
  editValue.value = cfg.value
  editDialogVisible.value = true
}

async function handleEdit () {
  try {
    await updateConfig(editingConfig.value.key, editValue.value)
    message.success('配置更新成功')
    editDialogVisible.value = false
    loadConfigs()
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

.admin-header-left {
  display: flex;
  align-items: center;
  gap: 10px;
}

.back-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  padding: 0;
  border: 1px solid var(--border-color);
  border-radius: var(--radius-md, 8px);
  background: var(--bg-secondary, transparent);
  color: var(--text-primary);
  cursor: pointer;
  transition: background-color 0.15s ease, border-color 0.15s ease, color 0.15s ease;
  flex-shrink: 0;
}

.back-btn:hover {
  background: var(--bg-hover, rgba(37, 99, 235, 0.08));
  border-color: var(--primary-color, #2563eb);
  color: var(--primary-color, #2563eb);
}

.back-btn:focus-visible {
  outline: 2px solid var(--primary-color, #2563eb);
  outline-offset: 2px;
}

.back-btn .el-icon {
  font-size: 16px;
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
  /* CORS 等长 URL 串无断点，放不下时允许任意位置折行，避免撑出横向滚动 */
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
