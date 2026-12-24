<template>
  <div class="profile-shares-panel">
    <div class="panel-header">
      <div>
        <h3>我的分享</h3>
        <p class="panel-desc">
          管理所有正在生效中的分享链接。勾选「允许下载」后实时生效，取消分享后链接立即失效。
        </p>
      </div>
      <el-button
        size="small"
        :loading="loading"
        @click="loadShares"
      >
        刷新
      </el-button>
    </div>

    <div
      v-if="errorMsg"
      class="shares-error"
    >
      <span>{{ errorMsg }}</span>
      <el-button
        size="small"
        @click="loadShares"
      >
        重试
      </el-button>
    </div>

    <el-table
      v-else
      v-loading="loading"
      :data="shares"
      class="shares-table"
      empty-text="暂无正在分享中的笔记"
    >
      <el-table-column
        prop="note_title"
        label="笔记名称"
        min-width="150"
        show-overflow-tooltip
      >
        <template #default="{ row }">
          <span class="share-note-title">{{ row.note_title || '无标题' }}</span>
        </template>
      </el-table-column>

      <el-table-column
        label="笔记链接"
        min-width="230"
      >
        <template #default="{ row }">
          <div
            v-if="row.token"
            class="share-link-cell"
          >
            <span
              class="share-link-text"
              :title="fullLink(row)"
            >{{ fullLink(row) }}</span>
            <button
              type="button"
              class="share-copy-btn"
              @click="copyLink(row)"
            >
              复制
            </button>
          </div>
          <span
            v-else
            class="share-link-legacy"
          >旧链接（创建时可见）</span>
        </template>
      </el-table-column>

      <el-table-column
        label="到期时间"
        width="165"
      >
        <template #default="{ row }">
          <span class="share-time">{{ formatDate(row.expires_at) }}</span>
        </template>
      </el-table-column>

      <el-table-column
        label="附件"
        width="120"
      >
        <template #default="{ row }">
          <el-checkbox
            :model-value="!!row.allow_attachment_download"
            :disabled="updatingIds.has(row.id)"
            @change="(val) => onToggleDownload(row, val)"
          >
            允许下载
          </el-checkbox>
        </template>
      </el-table-column>

      <el-table-column
        label="操作"
        width="105"
        align="center"
      >
        <template #default="{ row }">
          <button
            type="button"
            class="share-revoke-btn"
            :disabled="revokingIds.has(row.id)"
            @click="onRevoke(row)"
          >
            取消分享
          </button>
        </template>
      </el-table-column>
    </el-table>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { ElMessageBox } from 'element-plus'
import { listMyShares, updateMyShare, revokeMyShare } from '@/api/share'
import { IS_DESKTOP } from '@/api/local/transport'
import { detectBase } from '@/utils/appBase'
import { shareLink } from '@/utils/share'
import { formatDate } from '@/utils/note'
import { message } from '@/utils/message'

const loading = ref(false)
const errorMsg = ref('')
const shares = ref([])
const serverUrl = ref('')
const updatingIds = ref(new Set())
const revokingIds = ref(new Set())

function fullLink(row) {
  if (!row?.token) return ''
  if (IS_DESKTOP && serverUrl.value) {
    return shareLink(row.token, serverUrl.value.replace(/\/+$/, ''))
  }
  const base = detectBase()
  const origin = `${window.location.origin}${base}`.replace(/\/+$/, '')
  return shareLink(row.token, origin)
}

async function loadShares() {
  loading.value = true
  errorMsg.value = ''
  try {
    const { data } = await listMyShares()
    shares.value = Array.isArray(data?.shares) ? data.shares : []
    serverUrl.value = data?.server_url || ''
  } catch (e) {
    errorMsg.value = e?.response?.data?.error || '获取我的分享列表失败'
  } finally {
    loading.value = false
  }
}

async function copyLink(row) {
  const url = fullLink(row)
  if (!url) return
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(url)
      message.success('已复制分享链接')
      return
    }
  } catch { /* HTTP 非安全上下文降级到 execCommand */ }
  try {
    const ta = document.createElement('textarea')
    ta.value = url
    ta.setAttribute('readonly', '')
    ta.style.position = 'fixed'
    ta.style.left = '-9999px'
    ta.style.top = '0'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.focus()
    ta.select()
    ta.setSelectionRange(0, url.length)
    const ok = document.execCommand('copy')
    document.body.removeChild(ta)
    if (ok) {
      message.success('已复制分享链接')
      return
    }
  } catch { /* ignore */ }
  message.warning('复制失败，请手动复制')
}

async function onToggleDownload(row, val) {
  const next = !!val
  const prev = !!row.allow_attachment_download
  row.allow_attachment_download = next
  updatingIds.value.add(row.id)
  try {
    await updateMyShare(row.id, next)
    message.success(next ? '已开启附件下载' : '已关闭附件下载')
  } catch (e) {
    row.allow_attachment_download = prev
    message.error(e?.response?.data?.error || '更新附件下载权限失败')
  } finally {
    updatingIds.value.delete(row.id)
  }
}

async function onRevoke(row) {
  try {
    await ElMessageBox.confirm(
      `取消分享「${row.note_title || '无标题'}」后，该分享链接将立即失效，确定取消分享吗？`,
      '取消分享',
      {
        type: 'warning',
        confirmButtonText: '确认取消分享',
        cancelButtonText: '暂不取消',
        confirmButtonClass: 'el-button--danger'
      }
    )
  } catch {
    return
  }

  revokingIds.value.add(row.id)
  try {
    await revokeMyShare(row.id)
    shares.value = shares.value.filter((item) => item.id !== row.id)
    message.success('已取消分享')
  } catch (e) {
    message.error(e?.response?.data?.error || '取消分享失败')
  } finally {
    revokingIds.value.delete(row.id)
  }
}

onMounted(() => {
  loadShares()
})
</script>

<style scoped>
.profile-shares-panel {
  width: 100%;
}

.panel-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 18px;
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
  color: var(--text-secondary);
}

.shares-error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 14px 16px;
  border-radius: var(--radius-md);
  border: 1px solid var(--border-color);
  background: var(--bg-secondary);
  color: var(--text-secondary);
  font-size: 13px;
}

.shares-table {
  width: 100%;
}

.share-note-title {
  font-weight: 500;
  color: var(--text-primary);
}

.share-link-cell {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.share-link-text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12.5px;
  color: var(--text-secondary);
}

.share-copy-btn {
  flex: 0 0 auto;
  border: 1px solid var(--border-color);
  background: transparent;
  color: var(--primary-color);
  border-radius: 4px;
  padding: 2px 8px;
  font-size: 12px;
  cursor: pointer;
}

.share-copy-btn:hover {
  background: var(--primary-tint);
}

.share-link-legacy {
  font-size: 12.5px;
  color: var(--text-muted);
}

.share-time {
  font-size: 12.5px;
  color: var(--text-secondary);
}

.share-revoke-btn {
  background: transparent;
  border: none;
  padding: 4px 6px;
  font-size: 13px;
  font-weight: 500;
  color: var(--danger-text-color, #dc2626);
  cursor: pointer;
}

.share-revoke-btn:hover {
  opacity: 0.8;
  text-decoration: underline;
}

.share-revoke-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
</style>
