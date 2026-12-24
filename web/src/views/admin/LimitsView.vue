<template>
  <div class="admin-container">
    <div class="admin-header">
      <h2>配额与限额</h2>
    </div>

    <div class="limits-grid">
      <!-- 1. 存储配额 -->
      <div
        class="limit-card"
        data-config-key="max_storage_mb_per_user"
      >
        <div class="limit-header">
          <span class="limit-title">存储配额</span>
        </div>
        <p class="limit-desc">
          每用户上传文件总大小上限。设为 0 表示不限制。
        </p>
        <div class="limit-value">
          <span class="current">{{ storage.value === 0 ? '0 MB（不限）' : storage.value + ' MB' }}</span>
          <el-button
            size="small"
            type="primary"
            @click="editLimit('max_storage_mb_per_user', storage)"
          >
            编辑
          </el-button>
        </div>
      </div>

      <!-- 2. 笔记数上限 -->
      <div
        class="limit-card"
        data-config-key="max_notes_per_user"
      >
        <div class="limit-header">
          <span class="limit-title">笔记数上限</span>
        </div>
        <p class="limit-desc">
          每用户最多可创建的笔记数。设为 0 表示不限制。
        </p>
        <div class="limit-value">
          <span class="current">{{ notes.value === 0 ? '0 条（不限）' : notes.value + ' 条' }}</span>
          <el-button
            size="small"
            type="primary"
            @click="editLimit('max_notes_per_user', notes)"
          >
            编辑
          </el-button>
        </div>
      </div>

      <!-- 3. 单篇笔记上限 -->
      <div
        class="limit-card"
        data-config-key="max_note_content_kb"
      >
        <div class="limit-header">
          <span class="limit-title">单篇笔记上限</span>
        </div>
        <p class="limit-desc">
          单篇笔记正文大小上限（仅限正文内容，不含独立附件），超出将无法保存。设为 0 表示不限制。
        </p>
        <div class="limit-value">
          <span class="current">{{ content.value === 0 ? '0 MB（不限）' : content.value + ' MB' }}</span>
          <el-button
            size="small"
            type="primary"
            @click="editLimit('max_note_content_kb', content)"
          >
            编辑
          </el-button>
        </div>
      </div>

      <!-- 4. 附件大小上限 -->
      <div
        class="limit-card"
        data-config-key="max_attachment_mb"
      >
        <div class="limit-header">
          <span class="limit-title">附件大小上限</span>
        </div>
        <p class="limit-desc">
          单个上传文件（图片或附件）的大小上限，范围 1~512 MB，修改后即时生效。
        </p>
        <div class="limit-value">
          <span class="current">{{ maxAttachmentMb.value }} MB</span>
          <el-button
            size="small"
            type="primary"
            @click="editLimit('max_attachment_mb', maxAttachmentMb)"
          >
            编辑
          </el-button>
        </div>
      </div>

      <!-- 5. 历史版本份数 -->
      <div
        class="limit-card"
        data-config-key="history_max_per_note"
      >
        <div class="limit-header">
          <span class="limit-title">历史版本份数</span>
        </div>
        <p class="limit-desc">
          每篇笔记保留的历史版本份数。设为 0 表示停止生成新历史（已有历史保留）。
        </p>
        <div class="limit-value">
          <span class="current">{{ historyPerNote.value === 0 ? '0 份（已停止生成）' : historyPerNote.value + ' 份' }}</span>
          <el-button
            size="small"
            type="primary"
            @click="editLimit('history_max_per_note', historyPerNote)"
          >
            编辑
          </el-button>
        </div>
      </div>

      <!-- 6. 历史保留天数 -->
      <div
        class="limit-card"
        data-config-key="history_retention_days"
      >
        <div class="limit-header">
          <span class="limit-title">历史保留天数</span>
        </div>
        <p class="limit-desc">
          历史版本的保留天数（范围 1~3650 天）。
        </p>
        <div class="limit-value">
          <span class="current">{{ historyDays.value }} 天</span>
          <el-button
            size="small"
            type="primary"
            @click="editLimit('history_retention_days', historyDays)"
          >
            编辑
          </el-button>
        </div>
      </div>

      <!-- 7. 历史总容量上限 -->
      <div
        class="limit-card"
        data-config-key="history_max_total_mb"
      >
        <div class="limit-header">
          <span class="limit-title">历史总容量上限</span>
        </div>
        <p class="limit-desc">
          历史版本全库总容量上限（按文本内容估算，范围 64~102400 MB）。
        </p>
        <div class="limit-value">
          <span class="current">{{ historyTotalMb.value }} MB</span>
          <el-button
            size="small"
            type="primary"
            @click="editLimit('history_max_total_mb', historyTotalMb)"
          >
            编辑
          </el-button>
        </div>
      </div>

      <!-- 8. 回收站清空时间 -->
      <div
        class="limit-card"
        data-config-key="trash_retention_days"
      >
        <div class="limit-header">
          <span class="limit-title">回收站清空时间</span>
        </div>
        <p class="limit-desc">
          笔记删除后在回收站保留的天数，到期自动物理清除。设为 0 表示永久保留（默认）。
        </p>
        <div class="limit-value">
          <span class="current">{{ retention.value === 0 ? '永久保留' : retention.value + ' 天' }}</span>
          <el-button
            size="small"
            type="primary"
            @click="editLimit('trash_retention_days', retention)"
          >
            设置
          </el-button>
        </div>
        <p
          v-if="retention.value > 0"
          class="limit-warning"
        >
          <svg
            class="limit-warning-icon"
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
          <span>开启后超期笔记将自动物理删除，<b>不可恢复</b>（每 6 小时检查一次）</span>
        </p>
      </div>

      <!-- 9. 注册开关 -->
      <div
        class="limit-card"
        data-config-key="allow_register"
      >
        <div class="limit-header">
          <span class="limit-title">注册开关</span>
        </div>
        <p class="limit-desc">
          控制新用户是否可以通过注册页面自行注册。
        </p>
        <div class="limit-value">
          <el-switch
            v-model="registerEnabled"
            active-text="开启"
            inactive-text="关闭"
            inline-prompt
            @change="toggleRegister"
          />
        </div>
      </div>

      <!-- 10. 公网 IPv6 端口监听开关 -->
      <div
        class="limit-card"
        data-config-key="listen_ipv6"
      >
        <div class="limit-header">
          <span class="limit-title">公网 IPv6 端口监听开关</span>
        </div>
        <p class="limit-desc">
          控制服务端口是否同时监听公网 IPv6（默认关闭，仅监听 IPv4；修改后实时生效）。
        </p>
        <div class="limit-value">
          <span class="current current-status">{{ listenIpv6Enabled ? '开启（已监听 IPv6）' : '关闭（仅 IPv4，推荐）' }}</span>
          <el-button
            size="small"
            type="primary"
            @click="ipv6DialogVisible = true"
          >
            编辑
          </el-button>
        </div>
      </div>
    </div>

    <div class="all-configs-entry">
      <el-button
        link
        type="primary"
        class="all-configs-link"
        @click="gotoAllConfigs"
      >
        查看全部配置项 →
      </el-button>
      <span class="all-configs-hint">（应用标题、跨域白名单、分享开关、操作日志保存期限等在此修改）</span>
    </div>

    <!-- 数值限额编辑弹窗 -->
    <el-dialog
      v-model="dialogVisible"
      title="修改配置"
      :width="isMobile ? '95%' : '400px'"
    >
      <p style="margin:0 0 12px;color:var(--text-secondary);">
        {{ editingLabel }}
      </p>
      <el-input-number
        v-model="editVal"
        :min="editingMin"
        :max="editingMax"
        :step="editingStep"
        :precision="editingPrecision"
        style="width:100%"
      />
      <p style="margin:8px 0 0;font-size:12px;color:var(--text-muted);">
        {{ editingHint }}
      </p>
      <template #footer>
        <el-button @click="dialogVisible = false">
          取消
        </el-button>
        <el-button
          type="primary"
          @click="saveEdit"
        >
          保存
        </el-button>
      </template>
    </el-dialog>

    <!-- 公网 IPv6 风险确认弹窗 -->
    <IPv6RiskDialog
      v-model="ipv6DialogVisible"
      :current-enabled="listenIpv6Enabled"
      :description="listenIpv6Desc"
      :is-mobile="isMobile"
      @saved="onIpv6Saved"
    />
  </div>
</template>

<script setup>
import { ref, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { getConfigs, updateConfig } from '../../api/config'
import { message } from '@/utils/message'
import { useConfigStore } from '@/stores/config'
import IPv6RiskDialog from '@/components/admin/IPv6RiskDialog.vue'

const router = useRouter()
const configStore = useConfigStore()
function gotoAllConfigs () { router.push('/admin-configs') }

const storage = ref({ value: 1024, key: 'max_storage_mb_per_user' })
const notes = ref({ value: 1000, key: 'max_notes_per_user' })
const content = ref({ value: 1024, key: 'max_note_content_kb' })
const maxAttachmentMb = ref({ value: 30, key: 'max_attachment_mb' })
const historyPerNote = ref({ value: 50, key: 'history_max_per_note' })
const historyDays = ref({ value: 180, key: 'history_retention_days' })
const historyTotalMb = ref({ value: 2048, key: 'history_max_total_mb' })
const retention = ref({ value: 0, key: 'trash_retention_days' })
const registerEnabled = ref(true)
const listenIpv6Enabled = ref(false)
const listenIpv6Desc = ref('公网 IPv6 端口监听（默认关闭，仅监听 IPv4）')
const ipv6DialogVisible = ref(false)

const dialogVisible = ref(false)
const editingKey = ref('')
const editingLabel = ref('')
const editingStep = ref(1)
const editingHint = ref('')
const editingMin = ref(0)
const editingMax = ref(Infinity)
const editingPrecision = ref(undefined)
const editVal = ref(0)
const isMobile = ref(false)

onMounted(() => { checkMobile(); window.addEventListener('resize', checkMobile); loadLimits() })
onUnmounted(() => window.removeEventListener('resize', checkMobile))
function checkMobile () { isMobile.value = window.innerWidth <= 768 }

async function loadLimits () {
  try {
    const { data } = await getConfigs()
    for (const c of data.configs || []) {
      if (c.key === 'max_storage_mb_per_user') storage.value.value = parseInt(c.value, 10) || 0
      if (c.key === 'max_notes_per_user') notes.value.value = parseInt(c.value, 10) || 0
      if (c.key === 'max_note_content_kb') content.value.value = Math.round(parseInt(c.value, 10) / 102.4) / 10 || 0
      if (c.key === 'max_attachment_mb') {
        const n = parseInt(c.value, 10)
        if (Number.isFinite(n) && n >= 1) maxAttachmentMb.value.value = n
      }
      if (c.key === 'history_max_per_note') historyPerNote.value.value = parseInt(c.value, 10) || 0
      if (c.key === 'history_retention_days') historyDays.value.value = parseInt(c.value, 10) || 180
      if (c.key === 'history_max_total_mb') historyTotalMb.value.value = parseInt(c.value, 10) || 2048
      if (c.key === 'trash_retention_days') retention.value.value = parseInt(c.value, 10) || 0
      if (c.key === 'allow_register') registerEnabled.value = c.value === 'true'
      if (c.key === 'listen_ipv6') {
        listenIpv6Enabled.value = c.value === 'true'
        if (c.description) listenIpv6Desc.value = c.description
      }
    }
  } catch { /* silent */ }
}

function editLimit (key, refData) {
  editingKey.value = key
  editVal.value = refData.value
  const labels = {
    max_storage_mb_per_user: '存储配额（MB）',
    max_notes_per_user: '笔记数上限（条）',
    max_note_content_kb: '单篇笔记上限（MB，仅正文）',
    max_attachment_mb: '单个附件大小上限（MB）',
    history_max_per_note: '每篇笔记保留的历史版本份数（份）',
    history_retention_days: '历史版本保留天数（天）',
    history_max_total_mb: '历史版本全库总容量上限（MB）',
    trash_retention_days: '回收站清空天数（天）'
  }
  const steps = {
    max_storage_mb_per_user: 10,
    max_notes_per_user: 10,
    max_note_content_kb: 0.5,
    max_attachment_mb: 10,
    history_max_per_note: 10,
    history_retention_days: 30,
    history_max_total_mb: 256,
    trash_retention_days: 7
  }
  const hints = {
    max_storage_mb_per_user: '设为 0 表示不限制',
    max_notes_per_user: '设为 0 表示不限制',
    max_note_content_kb: '仅限正文内容（不含独立附件）；设为 0 表示不限制（系统硬上限 100MB）',
    max_attachment_mb: '范围 1~512 MB（整数，不可为 0），修改后即时生效',
    history_max_per_note: '0=停止生成新历史（已有历史保留）；范围 0~1000',
    history_retention_days: '范围 1~3650 天',
    history_max_total_mb: '范围 64~102400 MB',
    trash_retention_days: '0=永久保留；开启后超期笔记自动物理删除，不可恢复'
  }
  const mins = {
    max_attachment_mb: 1,
    history_retention_days: 1,
    history_max_total_mb: 64
  }
  const maxs = {
    max_attachment_mb: 512,
    history_max_per_note: 1000,
    history_retention_days: 3650,
    history_max_total_mb: 102400
  }
  editingLabel.value = labels[key] || key
  editingStep.value = steps[key] || 1
  editingHint.value = hints[key] || ''
  editingMin.value = mins[key] ?? 0
  editingMax.value = maxs[key] ?? Infinity
  editingPrecision.value = key === 'max_note_content_kb' ? undefined : 0
  dialogVisible.value = true
}

async function saveEdit () {
  const num = Number(editVal.value)
  if (!Number.isFinite(num)) {
    message.warning('请输入有效数值')
    return
  }
  if (editingKey.value === 'max_attachment_mb') {
    if (!Number.isInteger(num) || num < 1 || num > 512) {
      message.warning('附件大小上限需为 1~512 之间的整数（MB）')
      return
    }
  }
  try {
    const val = editingKey.value === 'max_note_content_kb' ? Math.round(num * 1024) : num
    await updateConfig(editingKey.value, String(val))
    message.success('配置更新成功')
    dialogVisible.value = false
    await loadLimits()
    if (editingKey.value === 'trash_retention_days') {
      await configStore.fetchPublicConfig()
    }
  } catch (e) {
    message.error(e?.response?.data?.error || '更新失败')
  }
}

async function toggleRegister (val) {
  try {
    await updateConfig('allow_register', val ? 'true' : 'false')
    message.success('注册已' + (val ? '开启' : '关闭'))
    await configStore.fetchPublicConfig()
  } catch {
    registerEnabled.value = !val
    message.error('更新失败')
  }
}

async function onIpv6Saved (enabled) {
  listenIpv6Enabled.value = !!enabled
  await loadLimits()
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
.admin-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 24px; }
.admin-header h2 { margin: 0; }

.limits-grid { display: grid; grid-template-columns: repeat(2, 1fr); gap: 16px; }

.limit-card {
  background: var(--card-bg);
  border-radius: var(--radius-lg);
  padding: 20px;
  border: 1px solid var(--border-color);
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.limit-header { display: flex; align-items: center; gap: 8px; }
.limit-title { font-weight: 600; font-size: 15px; color: var(--text-primary); }
.limit-desc { margin: 0; font-size: 13px; color: var(--text-secondary); }
.limit-value { display: flex; justify-content: space-between; align-items: center; gap: 12px; }
.current { font-size: 20px; font-weight: 600; color: var(--primary-color); }
.current-status { font-size: 15px; }

.limit-warning {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  color: #e6a23c;
  font-size: 12px;
  margin: 2px 0 0;
  line-height: 1.5;
}
.limit-warning-icon {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
  margin-top: 2px;
}

.all-configs-entry {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--border-light, #e5e7eb);
}
.all-configs-link { font-size: 13px; padding: 0; height: auto; }
.all-configs-hint { font-size: 12px; color: var(--text-muted); }

@media (max-width: 768px) {
  .admin-container { padding: 16px; }
  .limits-grid { grid-template-columns: 1fr; }
  .admin-header h2 { font-size: 18px; }
  .current { font-size: 16px; }
  .current-status { font-size: 14px; }
}
</style>
