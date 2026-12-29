<template>
  <div class="desktop-settings-panel">
    <div class="panel-header">
      <el-icon
        :size="28"
        class="panel-icon"
      >
        <Setting />
      </el-icon>
      <div>
        <h3>桌面设置</h3>
        <p>仅对当前电脑生效，配置文件随程序档案保存在本机，不写入系统注册表，也不影响网页端。</p>
      </div>
    </div>

    <el-alert
      v-if="loadError"
      class="ds-alert"
      type="error"
      :closable="false"
      show-icon
      title="桌面设置读取失败"
      :description="loadError"
    />

    <section class="ds-section">
      <h4>关闭主窗口时的行为</h4>
      <p class="ds-desc">
        选择点击右上角「关闭（×）」按钮后的默认动作（点击「—」仍为最小化到任务栏）。
      </p>

      <div
        class="ds-option-list"
        role="radiogroup"
        aria-label="关闭主窗口时的行为"
      >
        <button
          type="button"
          class="ds-option-card"
          :class="{ active: prefs.close_behavior === DESKTOP_CLOSE_BEHAVIOR_MINIMIZE }"
          role="radio"
          :aria-checked="prefs.close_behavior === DESKTOP_CLOSE_BEHAVIOR_MINIMIZE"
          :disabled="saving || loading"
          @click="selectBehavior(DESKTOP_CLOSE_BEHAVIOR_MINIMIZE)"
        >
          <span
            class="ds-radio-dot"
            aria-hidden="true"
          />
          <span class="ds-option-body">
            <span class="ds-option-title">
              <strong>最小化到系统托盘</strong>
              <span class="ds-badge">推荐</span>
            </span>
            <span class="ds-option-hint">
              关闭窗口后程序收起至右下角后台运行，持续保持笔记自动同步，随时秒开。
            </span>
          </span>
        </button>

        <button
          type="button"
          class="ds-option-card"
          :class="{ active: prefs.close_behavior === DESKTOP_CLOSE_BEHAVIOR_EXIT }"
          role="radio"
          :aria-checked="prefs.close_behavior === DESKTOP_CLOSE_BEHAVIOR_EXIT"
          :disabled="saving || loading"
          @click="selectBehavior(DESKTOP_CLOSE_BEHAVIOR_EXIT)"
        >
          <span
            class="ds-radio-dot"
            aria-hidden="true"
          />
          <span class="ds-option-body">
            <span class="ds-option-title">
              <strong>直接退出应用</strong>
            </span>
            <span class="ds-option-hint">
              关闭窗口后彻底结束程序进程，停止后台自动同步。
            </span>
          </span>
        </button>
      </div>

      <div class="ds-prompt-toggle">
        <el-checkbox
          :model-value="!prefs.close_prompt_seen"
          :disabled="saving || loading"
          @change="onToggleAskBeforeClose"
        >
          每次点击关闭按钮时弹窗询问
        </el-checkbox>
        <p class="ds-prompt-sub">
          开启后，每次点击右上角「×」都会弹出确认框；取消勾选则直接按上方选项静默执行。
        </p>
      </div>
    </section>

    <section class="ds-section ds-tips">
      <h4>系统托盘使用提示</h4>
      <ul>
        <li><strong>快速恢复</strong>：左键点击右下角 Sticky note 托盘图标，即可立刻把主窗口呼出到最前。</li>
        <li><strong>右键菜单</strong>：右键托盘图标可快速选择「打开 Sticky note」「立即同步」或「退出 Sticky note」。</li>
        <li><strong>找回窗口</strong>：即使窗口收起在右下角（或折叠在系统托盘箭头内），再次双击桌面快捷方式也会直接唤醒窗口。</li>
      </ul>
    </section>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Setting } from '@element-plus/icons-vue'
import {
  DESKTOP_CLOSE_BEHAVIOR_EXIT,
  DESKTOP_CLOSE_BEHAVIOR_MINIMIZE,
  getDesktopPrefs,
  setDesktopPrefs
} from '@/api/local/desktopApi'

const loading = ref(true)
const saving = ref(false)
const loadError = ref('')
const prefs = ref({
  close_behavior: DESKTOP_CLOSE_BEHAVIOR_MINIMIZE,
  close_prompt_seen: false
})

async function loadPrefs () {
  loading.value = true
  loadError.value = ''
  try {
    prefs.value = await getDesktopPrefs()
  } catch (err) {
    loadError.value = (err && err.message) || '无法读取本机桌面设置'
  } finally {
    loading.value = false
  }
}

async function selectBehavior (behavior) {
  if (saving.value) return
  if (prefs.value.close_behavior === behavior && prefs.value.close_prompt_seen) {
    return
  }
  saving.value = true
  try {
    // 用户在设置页明确选择关闭行为后，默认记为已确认（不再反复弹窗打扰）
    prefs.value = await setDesktopPrefs(behavior, true)
    ElMessage.success(
      behavior === DESKTOP_CLOSE_BEHAVIOR_MINIMIZE
        ? '已设为关闭窗口时最小化到系统托盘'
        : '已设为关闭窗口时直接退出应用'
    )
  } catch (err) {
    ElMessage.error((err && err.message) || '保存设置失败')
  } finally {
    saving.value = false
  }
}

async function onToggleAskBeforeClose (ask) {
  if (saving.value) return
  saving.value = true
  try {
    prefs.value = await setDesktopPrefs(prefs.value.close_behavior, !ask)
    ElMessage.success(ask ? '已开启关闭窗口前弹窗询问' : '已关闭弹窗询问，将按所选行为静默执行')
  } catch (err) {
    ElMessage.error((err && err.message) || '保存设置失败')
  } finally {
    saving.value = false
  }
}

onMounted(loadPrefs)
</script>

<style scoped>
.desktop-settings-panel {
  width: 100%;
  max-width: 760px;
}

.ds-alert {
  margin-bottom: 16px;
}

.ds-section {
  padding-top: 20px;
  border-top: 1px solid var(--border-light);
}

.ds-section:first-of-type {
  padding-top: 0;
  border-top: none;
}

.ds-section h4 {
  margin: 0 0 8px;
  font-size: 15px;
  font-weight: 600;
  color: var(--text-primary);
}

.ds-desc {
  margin: 0 0 14px;
  font-size: 13px;
  line-height: 1.6;
  color: var(--text-muted);
}

.ds-option-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.ds-option-card {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  width: 100%;
  padding: 14px 16px;
  text-align: left;
  border-radius: var(--radius-lg, 10px);
  border: 1px solid var(--border-color);
  background: var(--bg-primary);
  cursor: pointer;
  transition: border-color 0.16s ease, background-color 0.16s ease, box-shadow 0.16s ease;
}

.ds-option-card:hover:not(:disabled) {
  border-color: var(--primary-color);
  background: var(--bg-secondary);
}

.ds-option-card.active {
  border-color: var(--primary-color);
  background: var(--primary-tint, rgb(37 99 235 / 6%));
  box-shadow: 0 0 0 1px var(--primary-color);
}

.ds-option-card:disabled {
  opacity: 0.65;
  cursor: not-allowed;
}

.ds-radio-dot {
  width: 16px;
  height: 16px;
  margin-top: 2px;
  border-radius: 50%;
  border: 2px solid var(--border-color);
  flex-shrink: 0;
  position: relative;
  box-sizing: border-box;
  transition: border-color 0.16s ease;
}

.ds-option-card.active .ds-radio-dot {
  border-color: var(--primary-color);
}

.ds-option-card.active .ds-radio-dot::after {
  content: '';
  position: absolute;
  inset: 2px;
  border-radius: 50%;
  background: var(--primary-color);
}

.ds-option-body {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.ds-option-title {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
  color: var(--text-primary);
}

.ds-badge {
  display: inline-flex;
  align-items: center;
  padding: 1px 7px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 500;
  color: var(--primary-color);
  background: var(--primary-tint, rgb(37 99 235 / 12%));
}

.ds-option-hint {
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--text-muted);
}

.ds-prompt-toggle {
  margin-top: 16px;
  padding: 12px 14px;
  border-radius: var(--radius-md, 8px);
  background: var(--bg-secondary);
  border: 1px solid var(--border-light);
}

.ds-prompt-sub {
  margin: 4px 0 0 24px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--text-muted);
}

.ds-tips {
  margin-top: 24px;
}

.ds-tips ul {
  margin: 0;
  padding-left: 18px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 13px;
  line-height: 1.6;
  color: var(--text-muted);
}

.ds-tips strong {
  color: var(--text-primary);
}
</style>
