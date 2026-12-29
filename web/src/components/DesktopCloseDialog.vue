<template>
  <Teleport to="body">
    <div
      v-if="visible"
      class="sn-close-backdrop"
      role="dialog"
      aria-modal="true"
      aria-labelledby="sn-close-dialog-title"
      @keydown.esc.stop.prevent="handleCancel"
    >
      <div class="sn-close-card">
        <div class="sn-close-header">
          <h3 id="sn-close-dialog-title">
            关闭主窗口
          </h3>
          <button
            type="button"
            class="sn-close-x"
            aria-label="取消"
            :disabled="submitting"
            @click="handleCancel"
          >
            ×
          </button>
        </div>

        <p class="sn-close-desc">
          点击右上角关闭按钮时，您希望执行哪项操作？
        </p>

        <div
          class="sn-close-options"
          role="radiogroup"
          aria-label="关闭窗口操作"
        >
          <button
            type="button"
            class="sn-close-opt"
            :class="{ active: selectedAction === DESKTOP_CLOSE_BEHAVIOR_MINIMIZE }"
            role="radio"
            :aria-checked="selectedAction === DESKTOP_CLOSE_BEHAVIOR_MINIMIZE"
            :disabled="submitting"
            @click="selectedAction = DESKTOP_CLOSE_BEHAVIOR_MINIMIZE"
          >
            <span
              class="sn-close-dot"
              aria-hidden="true"
            />
            <span class="sn-close-opt-body">
              <span class="sn-close-opt-title">
                <strong>最小化到系统托盘</strong>
                <span class="sn-close-rec">推荐</span>
              </span>
              <span class="sn-close-opt-hint">
                收起至右下角后台运行，保持笔记自动同步，点击图标随时打开
              </span>
            </span>
          </button>

          <button
            type="button"
            class="sn-close-opt"
            :class="{ active: selectedAction === DESKTOP_CLOSE_BEHAVIOR_EXIT }"
            role="radio"
            :aria-checked="selectedAction === DESKTOP_CLOSE_BEHAVIOR_EXIT"
            :disabled="submitting"
            @click="selectedAction = DESKTOP_CLOSE_BEHAVIOR_EXIT"
          >
            <span
              class="sn-close-dot"
              aria-hidden="true"
            />
            <span class="sn-close-opt-body">
              <span class="sn-close-opt-title">
                <strong>直接退出应用</strong>
              </span>
              <span class="sn-close-opt-hint">
                彻底结束程序进程，停止后台同步
              </span>
            </span>
          </button>
        </div>

        <div class="sn-close-remember">
          <el-checkbox
            v-model="rememberChoice"
            :disabled="submitting"
          >
            记住我的选择，以后不再提示
          </el-checkbox>
          <p class="sn-close-remember-tip">
            可随时在「个人设置 → 桌面设置」中修改
          </p>
        </div>

        <div class="sn-close-actions">
          <el-button
            :disabled="submitting"
            @click="handleCancel"
          >
            取消
          </el-button>
          <el-button
            type="primary"
            :loading="submitting"
            @click="handleConfirm"
          >
            确定
          </el-button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import {
  DESKTOP_CLOSE_BEHAVIOR_EXIT,
  DESKTOP_CLOSE_BEHAVIOR_MINIMIZE,
  confirmCloseAction,
  onDesktopCloseRequested
} from '@/api/local/desktopApi'

const visible = ref(false)
const submitting = ref(false)
const selectedAction = ref(DESKTOP_CLOSE_BEHAVIOR_MINIMIZE)
const rememberChoice = ref(true)

let unsubscribe = null

function openDialog (prefs) {
  if (visible.value) return
  selectedAction.value = prefs && prefs.close_behavior === DESKTOP_CLOSE_BEHAVIOR_EXIT
    ? DESKTOP_CLOSE_BEHAVIOR_EXIT
    : DESKTOP_CLOSE_BEHAVIOR_MINIMIZE
  rememberChoice.value = true
  visible.value = true
}

function handleCancel () {
  if (submitting.value) return
  visible.value = false
}

async function handleConfirm () {
  if (submitting.value) return
  submitting.value = true
  try {
    await confirmCloseAction(selectedAction.value, rememberChoice.value)
    visible.value = false
  } catch (err) {
    ElMessage.error((err && err.message) || '操作失败，请重试')
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  unsubscribe = onDesktopCloseRequested(openDialog)
})

onBeforeUnmount(() => {
  if (typeof unsubscribe === 'function') {
    unsubscribe()
    unsubscribe = null
  }
})
</script>

<style scoped>
.sn-close-backdrop {
  position: fixed;
  inset: 0;
  z-index: 10020;
  background: rgb(15 23 42 / 48%);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}

.sn-close-card {
  width: min(440px, 100%);
  padding: 22px 24px 20px;
  border-radius: 14px;
  background: var(--bg-primary, #fff);
  border: 1px solid var(--border-color, #e2e8f0);
  box-shadow: 0 22px 54px rgb(0 0 0 / 24%);
}

.sn-close-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 8px;
}

.sn-close-header h3 {
  margin: 0;
  font-size: 17px;
  font-weight: 600;
  color: var(--text-primary, #1e293b);
}

.sn-close-x {
  width: 28px;
  height: 28px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--text-muted, #64748b);
  font-size: 20px;
  line-height: 1;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.sn-close-x:hover:not(:disabled) {
  background: var(--bg-secondary, #f1f5f9);
  color: var(--text-primary, #1e293b);
}

.sn-close-desc {
  margin: 0 0 14px;
  font-size: 13px;
  line-height: 1.55;
  color: var(--text-muted, #64748b);
}

.sn-close-options {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.sn-close-opt {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  width: 100%;
  padding: 12px 14px;
  text-align: left;
  border-radius: 10px;
  border: 1px solid var(--border-color, #e2e8f0);
  background: var(--bg-primary, #fff);
  cursor: pointer;
  transition: border-color 0.16s ease, background-color 0.16s ease, box-shadow 0.16s ease;
}

.sn-close-opt:hover:not(:disabled) {
  border-color: var(--primary-color, #2563eb);
  background: var(--bg-secondary, #f8fafc);
}

.sn-close-opt.active {
  border-color: var(--primary-color, #2563eb);
  background: var(--primary-tint, rgb(37 99 235 / 6%));
  box-shadow: 0 0 0 1px var(--primary-color, #2563eb);
}

.sn-close-dot {
  width: 16px;
  height: 16px;
  margin-top: 2px;
  border-radius: 50%;
  border: 2px solid var(--border-color, #cbd5e1);
  flex-shrink: 0;
  position: relative;
  box-sizing: border-box;
}

.sn-close-opt.active .sn-close-dot {
  border-color: var(--primary-color, #2563eb);
}

.sn-close-opt.active .sn-close-dot::after {
  content: '';
  position: absolute;
  inset: 2px;
  border-radius: 50%;
  background: var(--primary-color, #2563eb);
}

.sn-close-opt-body {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.sn-close-opt-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 14px;
  color: var(--text-primary, #1e293b);
}

.sn-close-rec {
  padding: 1px 6px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 500;
  color: var(--primary-color, #2563eb);
  background: var(--primary-tint, rgb(37 99 235 / 12%));
}

.sn-close-opt-hint {
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-muted, #64748b);
}

.sn-close-remember {
  margin-top: 14px;
}

.sn-close-remember-tip {
  margin: 2px 0 0 24px;
  font-size: 12px;
  color: var(--text-muted, #64748b);
}

.sn-close-actions {
  margin-top: 18px;
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}
</style>
