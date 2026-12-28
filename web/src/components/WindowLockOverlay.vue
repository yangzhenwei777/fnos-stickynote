<template>
  <Teleport to="body">
    <!-- 全屏窗口锁定遮罩（最高层级，刷新 F5 仍保持锁定） -->
    <div
      v-if="lockStore.isLocked"
      class="sn-window-lock-screen"
      role="dialog"
      aria-modal="true"
      aria-label="窗口已锁定"
    >
      <div class="sn-window-lock-card">
        <div
          class="sn-window-lock-icon"
          aria-hidden="true"
        >
          <svg
            viewBox="0 0 24 24"
            width="28"
            height="28"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
          >
            <rect
              x="5"
              y="11"
              width="14"
              height="10"
              rx="2"
            />
            <path d="M8 11V7a4 4 0 0 1 8 0v4" />
          </svg>
        </div>
        <template v-if="!confirmingForgot">
          <h2 class="sn-window-lock-title">
            窗口已锁定
          </h2>
          <p class="sn-window-lock-desc">
            请输入独立窗口锁定密码以恢复访问
          </p>

          <form
            class="sn-window-lock-form"
            @submit.prevent="handleUnlock"
          >
            <el-input
              ref="unlockInputRef"
              v-model="unlockPwd"
              type="password"
              show-password
              size="large"
              placeholder="请输入窗口锁定密码"
              autocomplete="off"
            />
            <p
              v-if="unlockError"
              class="sn-window-lock-error"
            >
              {{ unlockError }}
            </p>
            <el-button
              type="primary"
              size="large"
              native-type="submit"
              :loading="unlocking"
              class="sn-window-lock-submit"
            >
              解锁窗口
            </el-button>
          </form>

          <button
            type="button"
            class="sn-window-lock-forgot"
            @click="openForgotConfirm"
          >
            忘记锁定密码？退出登录并重置
          </button>
        </template>

        <template v-else>
          <h2 class="sn-window-lock-title">
            重置窗口锁定
          </h2>
          <p class="sn-window-lock-desc sn-window-lock-confirm-desc">
            忘记锁定密码可通过退出登录重置本机锁定状态，退出后需使用账号密码重新登录。确定继续吗？
          </p>
          <div class="sn-window-lock-confirm-actions">
            <el-button
              size="large"
              :disabled="loggingOut"
              @click="cancelForgotConfirm"
            >
              取消
            </el-button>
            <el-button
              type="danger"
              size="large"
              :loading="loggingOut"
              @click="confirmForgotLogout"
            >
              退出登录并重置
            </el-button>
          </div>
        </template>
      </div>
    </div>

    <!-- 首次锁定：设置独立锁定密码弹窗 -->
    <el-dialog
      v-model="lockStore.setupDialogVisible"
      title="设置窗口锁定密码"
      width="400px"
      :close-on-click-modal="false"
      append-to-body
    >
      <p class="sn-lock-setup-hint">
        独立于账号登录密码，仅加密保存在当前设备本地；锁定后刷新页面（F5）仍会保持锁定状态。
      </p>
      <el-form
        label-position="top"
        @submit.prevent="handleSetupSubmit"
      >
        <el-form-item label="窗口锁定密码（至少 4 位）">
          <el-input
            v-model="setupPwd"
            type="password"
            show-password
            placeholder="请输入独立锁定密码"
            autocomplete="new-password"
          />
        </el-form-item>
        <el-form-item label="确认锁定密码">
          <el-input
            v-model="setupConfirm"
            type="password"
            show-password
            placeholder="请再次输入锁定密码"
            autocomplete="new-password"
            @keyup.enter="handleSetupSubmit"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="lockStore.setupDialogVisible = false">
          取消
        </el-button>
        <el-button
          type="primary"
          :loading="setupSubmitting"
          @click="handleSetupSubmit"
        >
          设置并立即锁定
        </el-button>
      </template>
    </el-dialog>
  </Teleport>
</template>

<script setup>
import { ref, watch, nextTick } from 'vue'
import { ElMessage } from 'element-plus'
import { useWindowLockStore, WINDOW_LOCK_MIN_LEN } from '@/stores/windowLock'
import { useAuthStore } from '@/stores/auth'
import { withBase } from '@/utils/appBase'

const lockStore = useWindowLockStore()
const auth = useAuthStore()

const unlockInputRef = ref(null)
const unlockPwd = ref('')
const unlockError = ref('')
const unlocking = ref(false)
const confirmingForgot = ref(false)
const loggingOut = ref(false)

const setupPwd = ref('')
const setupConfirm = ref('')
const setupSubmitting = ref(false)

watch(() => lockStore.isLocked, (locked) => {
  if (locked) {
    unlockPwd.value = ''
    unlockError.value = ''
    confirmingForgot.value = false
    loggingOut.value = false
    nextTick(() => unlockInputRef.value?.focus?.())
  }
})

watch(() => lockStore.setupDialogVisible, (open) => {
  if (open) {
    setupPwd.value = ''
    setupConfirm.value = ''
  }
})

async function handleUnlock() {
  if (!unlockPwd.value) {
    unlockError.value = '请输入窗口锁定密码'
    return
  }
  unlocking.value = true
  unlockError.value = ''
  try {
    const res = await lockStore.unlockWithPassword(unlockPwd.value)
    if (!res.ok) {
      unlockError.value = res.error || '锁定密码错误'
      unlockPwd.value = ''
      nextTick(() => unlockInputRef.value?.focus?.())
    }
  } finally {
    unlocking.value = false
  }
}

async function handleSetupSubmit() {
  if (setupPwd.value.length < WINDOW_LOCK_MIN_LEN) {
    ElMessage.warning(`锁定密码至少需要 ${WINDOW_LOCK_MIN_LEN} 位`)
    return
  }
  if (setupPwd.value !== setupConfirm.value) {
    ElMessage.warning('两次输入的锁定密码不一致')
    return
  }
  setupSubmitting.value = true
  try {
    await lockStore.setPassword(setupPwd.value, true)
    ElMessage.success('已设置锁定密码并锁定窗口')
  } catch (e) {
    ElMessage.error(e?.message || '设置失败')
  } finally {
    setupSubmitting.value = false
  }
}

function openForgotConfirm() {
  confirmingForgot.value = true
}

function cancelForgotConfirm() {
  confirmingForgot.value = false
  nextTick(() => unlockInputRef.value?.focus?.())
}

async function confirmForgotLogout() {
  if (loggingOut.value) return
  loggingOut.value = true
  try {
    lockStore.clearAll()
    try {
      await auth.logout()
    } catch { /* ignore */ }
    window.location.replace(withBase('/login'))
  } finally {
    loggingOut.value = false
    confirmingForgot.value = false
  }
}
</script>

<style scoped>
.sn-window-lock-screen {
  position: fixed;
  inset: 0;
  z-index: 9999;
  background: var(--bg-primary, #fff);
  background-image: radial-gradient(circle at 50% 25%, var(--primary-tint, rgb(37 99 235 / 8%)), transparent 65%);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}

.sn-window-lock-card {
  width: min(380px, 100%);
  padding: 32px 28px 24px;
  border-radius: 14px;
  background: var(--bg-primary, #fff);
  border: 1px solid var(--border-color, #e2e8f0);
  box-shadow: 0 20px 50px rgb(0 0 0 / 12%);
  text-align: center;
}

.sn-window-lock-icon {
  width: 56px;
  height: 56px;
  margin: 0 auto 14px;
  border-radius: 14px;
  background: var(--primary-tint, rgb(37 99 235 / 12%));
  color: var(--primary-color, #2563eb);
  display: flex;
  align-items: center;
  justify-content: center;
}

.sn-window-lock-title {
  margin: 0 0 6px;
  font-size: 19px;
  font-weight: 600;
  color: var(--text-primary, #1e293b);
}

.sn-window-lock-desc {
  margin: 0 0 20px;
  font-size: 13px;
  color: var(--text-secondary, #64748b);
}

.sn-window-lock-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.sn-window-lock-error {
  margin: -4px 0 0;
  font-size: 12.5px;
  color: var(--danger-color, #ef4444);
  text-align: left;
}

.sn-window-lock-submit {
  width: 100%;
}

.sn-window-lock-forgot {
  margin-top: 16px;
  border: none;
  background: transparent;
  color: var(--text-secondary, #64748b);
  font-size: 12.5px;
  cursor: pointer;
  padding: 4px 8px;
}

.sn-window-lock-forgot:hover {
  color: var(--primary-color, #2563eb);
  text-decoration: underline;
}

.sn-window-lock-confirm-desc {
  line-height: 1.65;
  text-align: left;
  padding: 12px 14px;
  border-radius: 8px;
  background: var(--bg-secondary, #f8fafc);
  border: 1px solid var(--border-color, #e2e8f0);
}

.sn-window-lock-confirm-actions {
  display: flex;
  gap: 10px;
}

.sn-window-lock-confirm-actions .el-button {
  flex: 1;
  margin-left: 0;
}

.sn-lock-setup-hint {
  margin: 0 0 14px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--text-secondary, #64748b);
}
</style>
