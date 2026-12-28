<template>
  <div class="profile-devices-panel">
    <div class="panel-header">
      <div>
        <h3>设备管理</h3>
        <p class="panel-desc">
          查看并管理当前账号所有已登录设备。在线设备点击「下线」将立即退出登录；离线设备将在首次连接服务后立即切换为离线未登录状态，且不同步任何信息。
        </p>
      </div>
      <div class="header-actions">
        <el-button
          v-if="otherDevicesCount > 0"
          size="small"
          type="danger"
          plain
          :loading="revokingOthers"
          @click="onRevokeOthers"
        >
          下线其他设备 ({{ otherDevicesCount }})
        </el-button>
        <el-button
          size="small"
          :loading="loading"
          @click="loadSessions"
        >
          刷新
        </el-button>
      </div>
    </div>

    <div
      v-if="notLinkedMsg"
      class="devices-empty-card"
    >
      <p>{{ notLinkedMsg }}</p>
      <el-button
        size="small"
        @click="loadSessions"
      >
        重新检测
      </el-button>
    </div>

    <div
      v-else-if="errorMsg"
      class="devices-error"
    >
      <span>{{ errorMsg }}</span>
      <el-button
        size="small"
        @click="loadSessions"
      >
        重试
      </el-button>
    </div>

    <div
      v-else
      v-loading="loading"
      class="devices-list"
    >
      <div
        v-if="!loading && sortedSessions.length === 0"
        class="devices-empty-card"
      >
        <p>暂无已登录设备记录</p>
      </div>

      <div
        v-for="item in sortedSessions"
        :key="item.family_id"
        class="device-card"
        :class="{ 'is-current': item.is_current }"
      >
        <div class="device-main">
          <div
            class="device-icon"
            :class="item.client_type === 'desktop' ? 'is-desktop' : 'is-web'"
          >
            <el-icon :size="20">
              <Monitor v-if="item.client_type === 'desktop'" />
              <Iphone v-else-if="isMobilePlatform(item.platform)" />
              <ChromeFilled v-else />
            </el-icon>
          </div>

          <div class="device-info">
            <div class="device-title-row">
              <span class="device-name">{{ item.device_name || item.platform || '未知设备' }}</span>
              <span
                v-if="item.is_current"
                class="badge badge-current"
              >当前设备</span>
              <span
                class="badge"
                :class="item.online ? 'badge-online' : 'badge-offline'"
              >
                <i class="status-dot" />
                {{ item.online ? '在线' : '离线' }}
              </span>
            </div>

            <div class="device-meta">
              <span>{{ item.client_type === 'desktop' ? '桌面客户端' : 'Web 端' }}</span>
              <span v-if="item.platform && item.platform !== item.device_name">{{ item.platform }}</span>
              <span v-if="item.ip_address">IP：{{ item.ip_address }}</span>
              <span>最近活跃：{{ formatTime(item.last_active_at) }}</span>
              <span>登录时间：{{ formatTime(item.created_at) }}</span>
            </div>
          </div>
        </div>

        <div class="device-actions">
          <el-button
            v-if="item.is_current"
            size="small"
            plain
            :loading="revokingIds.has(item.family_id)"
            @click="onLogoutSelf(item)"
          >
            退出登录
          </el-button>
          <el-button
            v-else
            size="small"
            type="danger"
            plain
            :loading="revokingIds.has(item.family_id)"
            @click="onRevokeDevice(item)"
          >
            下线
          </el-button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { Monitor, Iphone, ChromeFilled } from '@element-plus/icons-vue'
import api from '@/api/request'
import { IS_DESKTOP } from '@/api/local/transport'
import { useAuthStore } from '@/stores/auth'
import { message } from '@/utils/message'

const router = useRouter()
const authStore = useAuthStore()

const loading = ref(false)
const revokingOthers = ref(false)
const sessions = ref([])
const errorMsg = ref('')
const notLinkedMsg = ref('')
const revokingIds = ref(new Set())

const sortedSessions = computed(() => {
  return [...sessions.value].sort((a, b) => {
    if (a.is_current && !b.is_current) return -1
    if (!a.is_current && b.is_current) return 1
    if (a.online && !b.online) return -1
    if (!a.online && b.online) return 1
    return (b.last_active_at || 0) - (a.last_active_at || 0)
  })
})

const otherDevicesCount = computed(() =>
  sessions.value.filter(s => !s.is_current).length
)

function isMobilePlatform(platform) {
  const s = String(platform || '').toLowerCase()
  return s.includes('ios') || s.includes('android') || s.includes('harmony')
}

function formatTime(unixSec) {
  if (!unixSec) return '-'
  const d = new Date(Number(unixSec) * 1000)
  if (Number.isNaN(d.getTime())) return '-'
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

async function loadSessions() {
  loading.value = true
  errorMsg.value = ''
  notLinkedMsg.value = ''
  try {
    const { data } = await api.get('/auth/sessions')
    sessions.value = Array.isArray(data?.sessions) ? data.sessions : []
  } catch (err) {
    const code = err.response?.data?.code
    const msg = err.response?.data?.error || err.message || '加载已登录设备失败'
    if (code === 'SESSION_NOT_LINKED') {
      notLinkedMsg.value = msg
      sessions.value = []
    } else {
      errorMsg.value = msg
    }
  } finally {
    loading.value = false
  }
}

async function onRevokeDevice(item) {
  const name = item.device_name || item.platform || '该设备'
  const ok = await message.confirm(
    `确定将「${name}」强制下线吗？\n\n在线设备会立即退出登录；离线设备将在下次联网时立即切换为离线未登录状态，且不同步任何数据。`,
    { title: '确认下线设备', confirmButtonText: '确认下线', cancelButtonText: '取消', type: 'warning' }
  )
  if (!ok) return

  revokingIds.value = new Set([...revokingIds.value, item.family_id])
  try {
    await api.delete(`/auth/sessions/${encodeURIComponent(item.family_id)}`)
    sessions.value = sessions.value.filter(s => s.family_id !== item.family_id)
    message.success('设备已下线')
  } catch (err) {
    message.error(err.response?.data?.error || '下线设备失败')
  } finally {
    const next = new Set(revokingIds.value)
    next.delete(item.family_id)
    revokingIds.value = next
  }
}

async function onLogoutSelf(item) {
  const ok = await message.confirm(
    '确定退出当前设备的登录状态吗？（不会影响其他已登录设备）',
    { title: '退出当前设备', confirmButtonText: '退出登录', cancelButtonText: '取消', type: 'warning' }
  )
  if (!ok) return

  revokingIds.value = new Set([...revokingIds.value, item.family_id])
  try {
    await authStore.logout()
    message.success('已退出当前设备')
    if (IS_DESKTOP) {
      notLinkedMsg.value = '请先在「账号与设备」中连接服务端后再管理登录设备'
      sessions.value = []
    } else {
      router.replace('/login')
    }
  } catch (err) {
    message.error(err.response?.data?.error || err.message || '退出登录失败')
  } finally {
    const next = new Set(revokingIds.value)
    next.delete(item.family_id)
    revokingIds.value = next
  }
}

async function onRevokeOthers() {
  const ok = await message.confirm(
    `确定下线除当前设备外的其他 ${otherDevicesCount.value} 台设备吗？`,
    { title: '下线其他所有设备', confirmButtonText: '全部下线', cancelButtonText: '取消', type: 'warning' }
  )
  if (!ok) return

  revokingOthers.value = true
  try {
    await api.post('/auth/sessions/revoke-others')
    sessions.value = sessions.value.filter(s => s.is_current)
    message.success('已下线其他所有设备')
  } catch (err) {
    message.error(err.response?.data?.error || '操作失败')
  } finally {
    revokingOthers.value = false
  }
}

onMounted(() => {
  loadSessions()
})
</script>

<style scoped>
.profile-devices-panel {
  width: 100%;
}

.panel-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 20px;
}

.panel-header h3 {
  margin: 0 0 6px;
  font-size: 18px;
  font-weight: 600;
  color: var(--text-primary);
}

.panel-desc {
  margin: 0;
  font-size: 13px;
  line-height: 1.6;
  color: var(--text-secondary);
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.devices-error,
.devices-empty-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 18px 20px;
  border-radius: var(--radius-md);
  border: 1px solid var(--border-light);
  background: var(--bg-secondary);
  color: var(--text-secondary);
  font-size: 13px;
}

.devices-empty-card p {
  margin: 0;
}

.devices-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 80px;
}

.device-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 16px 18px;
  border-radius: var(--radius-lg, 12px);
  border: 1px solid var(--border-light);
  background: var(--bg-secondary);
  transition: border-color 0.2s, background-color 0.2s;
}

.device-card.is-current {
  border-color: var(--primary-color);
  background: var(--bg-primary);
}

.device-main {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  min-width: 0;
  flex: 1;
}

.device-icon {
  width: 40px;
  height: 40px;
  border-radius: 10px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  background: var(--bg-tertiary);
  color: var(--text-secondary);
}

.device-icon.is-desktop {
  color: var(--primary-color);
  background: var(--primary-tint);
}

.device-info {
  min-width: 0;
  flex: 1;
}

.device-title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 6px;
}

.device-name {
  font-size: 15px;
  font-weight: 600;
  color: var(--text-primary);
  word-break: break-word;
}

.badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 500;
  line-height: 1.4;
}

.badge-current {
  background: var(--primary-tint);
  color: var(--primary-ink, var(--primary-color));
}

.badge-online {
  background: rgba(103, 194, 58, 0.14);
  color: var(--el-color-success, #529b2e);
}

.badge-offline {
  background: rgba(144, 147, 153, 0.16);
  color: var(--text-muted, #909399);
}

.status-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}

.device-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 14px;
  font-size: 12px;
  color: var(--text-muted);
}

.device-actions {
  flex-shrink: 0;
}

@media (max-width: 768px) {
  .panel-header {
    flex-direction: column;
    align-items: stretch;
  }

  .header-actions {
    justify-content: flex-end;
  }

  .device-card {
    flex-direction: column;
    align-items: stretch;
  }

  .device-actions {
    display: flex;
    justify-content: flex-end;
    padding-top: 4px;
    border-top: 1px solid var(--border-light);
  }
}
</style>
