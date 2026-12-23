<template>
  <!-- v21.86 竖向分割线：鼠标按住拖动自定义相邻侧栏宽度（min/max 钳制）。
       移动端由父组件控制不渲染（触屏拖动易误触）。 -->
  <div
    class="drag-resizer"
    title="拖动调整宽度"
    @mousedown="onMouseDown"
  />
</template>

<script setup>
const props = defineProps({
  min: { type: Number, default: 200 },
  max: { type: Number, default: 600 },
  modelValue: { type: Number, required: true }
})
const emit = defineEmits(['update:modelValue', 'resize-end'])

function onMouseDown(e) {
  e.preventDefault()
  const startX = e.clientX
  const startWidth = props.modelValue
  document.body.style.cursor = 'col-resize'
  document.body.style.userSelect = 'none'
  const onMove = (ev) => {
    const w = Math.min(props.max, Math.max(props.min, startWidth + ev.clientX - startX))
    emit('update:modelValue', Math.round(w))
  }
  const onUp = () => {
    document.removeEventListener('mousemove', onMove)
    document.removeEventListener('mouseup', onUp)
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
    emit('resize-end')
  }
  document.addEventListener('mousemove', onMove)
  document.addEventListener('mouseup', onUp)
}
</script>

<style scoped>
/* v2.7.7-1：列间拖动分割线——负边距消除原 5px 透明占位露出的底层实心色块，
   紧贴左侧 1px border-right 向右投射 10px 浅蓝色平滑渐变阴影（不拦截右侧点击），
   hover/拖动时高亮主题蓝提示条。 */
.drag-resizer {
  position: relative;
  width: 5px;
  margin-right: -5px;
  flex-shrink: 0;
  cursor: col-resize;
  background: transparent;
  z-index: 10;
}

.drag-resizer::before {
  content: '';
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
  width: 3px;
  background: transparent;
  transition: background 0.18s ease;
  pointer-events: none;
}

.drag-resizer::after {
  content: '';
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
  width: 10px;
  background: linear-gradient(
    to right,
    var(--resizer-shadow-start, rgba(37, 99, 235, 0.11)) 0%,
    var(--resizer-shadow-mid, rgba(37, 99, 235, 0.045)) 42%,
    transparent 100%
  );
  pointer-events: none;
}

.drag-resizer:hover::before,
.drag-resizer:active::before {
  background: var(--primary-color);
}
</style>
