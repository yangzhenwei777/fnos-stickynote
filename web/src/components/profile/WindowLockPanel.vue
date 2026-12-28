<template>
  <div class="profile-panel">
    <h3>窗口锁定</h3>
    <p class="panel-desc">
      为当前设备设置独立的窗口锁定密码。点击左下角个人中心菜单中的「锁定窗口」即可一键暂离锁屏，刷新页面（F5）仍保持锁定。
    </p>

    <div class="lock-status-bar">
      <span
        class="lock-status-dot"
        :class="{ active: lockStore.hasPassword }"
      />
      <span>{{ lockStore.hasPassword ? '已设置本机窗口锁定密码' : '尚未设置本机窗口锁定密码' }}</span>
      <el-button
        v-if="lockStore.hasPassword"
        size="small"
        type="primary"
        plain
        class="lock-now-btn"
        @click="lockStore.lockNow()"
      >
        立即锁定窗口
      </el-button>
    </div>

    <el-form
      v-if="!lockStore.hasPassword"
      label-position="top"
      class="lock-form"
      @submit.prevent="handleCreate"
    >
      <el-form-item label="设置锁定密码（至少 4 位）">
        <el-input
          v-model="newPwd"
          type="password"
          show-password
          placeholder="请输入独立锁定密码"
          autocomplete="new-password"
        />
      </el-form-item>
      <el-form-item label="确认锁定密码">
        <el-input
          v-model="confirmPwd"
          type="password"
          show-password
          placeholder="请再次输入锁定密码"
          autocomplete="new-password"
        />
      </el-form-item>
      <el-button
        type="primary"
        :loading="submitting"
        @click="handleCreate"
      >
        保存锁定密码
      </el-button>
    </el-form>

    <template v-else>
      <el-form
        label-position="top"
        class="lock-form"
        @submit.prevent="handleChange"
      >
        <el-form-item label="当前锁定密码">
          <el-input
            v-model="oldPwd"
            type="password"
            show-password
            placeholder="请输入当前锁定密码"
            autocomplete="off"
          />
        </el-form-item>
        <el-form-item label="新锁定密码（至少 4 位）">
          <el-input
            v-model="newPwd"
            type="password"
            show-password
            placeholder="请输入新锁定密码"
            autocomplete="new-password"
          />
        </el-form-item>
        <el-form-item label="确认新锁定密码">
          <el-input
            v-model="confirmPwd"
            type="password"
            show-password
            placeholder="请再次输入新锁定密码"
            autocomplete="new-password"
          />
        </el-form-item>
        <div class="lock-form-actions">
          <el-button
            type="primary"
            :loading="submitting"
            @click="handleChange"
          >
            修改锁定密码
          </el-button>
          <el-button
            type="danger"
            plain
            :loading="submitting"
            @click="handleRemove"
          >
            清除锁定密码
          </el-button>
        </div>
      </el-form>
    </template>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useWindowLockStore, WINDOW_LOCK_MIN_LEN } from '@/stores/windowLock'

const lockStore = useWindowLockStore()
const oldPwd = ref('')
const newPwd = ref('')
const confirmPwd = ref('')
const submitting = ref(false)

function resetInputs() {
  oldPwd.value = ''
  newPwd.value = ''
  confirmPwd.value = ''
}

async function handleCreate() {
  if (newPwd.value.length < WINDOW_LOCK_MIN_LEN) {
    ElMessage.warning(`锁定密码至少需要 ${WINDOW_LOCK_MIN_LEN} 位`)
    return
  }
  if (newPwd.value !== confirmPwd.value) {
    ElMessage.warning('两次输入的锁定密码不一致')
    return
  }
  submitting.value = true
  try {
    await lockStore.setPassword(newPwd.value, false)
    resetInputs()
    ElMessage.success('窗口锁定密码已保存')
  } catch (e) {
    ElMessage.error(e?.message || '保存失败')
  } finally {
    submitting.value = false
  }
}

async function handleChange() {
  if (!oldPwd.value) {
    ElMessage.warning('请输入当前锁定密码')
    return
  }
  if (newPwd.value.length < WINDOW_LOCK_MIN_LEN) {
    ElMessage.warning(`新锁定密码至少需要 ${WINDOW_LOCK_MIN_LEN} 位`)
    return
  }
  if (newPwd.value !== confirmPwd.value) {
    ElMessage.warning('两次输入的新锁定密码不一致')
    return
  }
  submitting.value = true
  try {
    await lockStore.changePassword(oldPwd.value, newPwd.value)
    resetInputs()
    ElMessage.success('窗口锁定密码已修改')
  } catch (e) {
    ElMessage.error(e?.message || '修改失败')
  } finally {
    submitting.value = false
  }
}

async function handleRemove() {
  if (!oldPwd.value) {
    ElMessage.warning('请先在上方输入当前锁定密码以验证清除')
    return
  }
  submitting.value = true
  try {
    await lockStore.removePassword(oldPwd.value)
    resetInputs()
    ElMessage.success('已清除本机窗口锁定密码')
  } catch (e) {
    ElMessage.error(e?.message || '清除失败')
  } finally {
    submitting.value = false
  }
}
</script>

<style scoped>
.panel-desc {
  margin: 0 0 16px;
  font-size: 13px;
  line-height: 1.6;
  color: var(--text-secondary);
}

.lock-status-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  margin-bottom: 18px;
  border-radius: 8px;
  background: var(--bg-secondary);
  border: 1px solid var(--border-color);
  font-size: 13px;
  color: var(--text-primary);
}

.lock-status-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--text-muted, #94a3b8);
  flex-shrink: 0;
}

.lock-status-dot.active {
  background: #22c55e;
}

.lock-now-btn {
  margin-left: auto;
}

.lock-form {
  max-width: 400px;
}

.lock-form-actions {
  display: flex;
  align-items: center;
  gap: 10px;
}
</style>
