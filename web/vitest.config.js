import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath, URL } from 'node:url'

// v21.54 P1-A：独立 Vitest 配置（避免 vite.config 的 PWA/ElementPlusResolver 干扰测试，
// 后者会在测试中解析 element-plus 真实组件并加载其 CSS）。
export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url))
    }
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['src/__tests__/setup.js'],
    // Wave 4 (W4-T1)：关闭测试期无谓 CSS 解析并限制并发 worker 数，加速执行且防止低内存机 OOM。
    css: false,
    maxWorkers: 2,
    include: ['src/__tests__/**/*.test.js']
  }
})
