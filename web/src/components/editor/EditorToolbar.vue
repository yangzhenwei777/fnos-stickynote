<!--
  文件行数豁免登记（开发纪律 §5.1）
  ─────────────────────────────────────────────────────────────
  当前行数：以机器门禁实测为准（2.3.2 基线实测 1097；本注释不再手写行数——见
           docs/技术债清单.md 2026-11-03 修正条）
  豁免原因：v21.121~123 分阶段合并的产物（撤销/重做/字号/颜色/列表/
           对齐/链接/表格/图片上传/粘贴等 10+ 类工具栏按钮的模板 +
           处理器 + scoped 样式），功能高度内聚在"编辑器工具栏"这一
           单一职责下。v21.125 刚完成 scoped 样式迁移事故修复（样式
           从 TiptapEditor.vue 完整迁出到本组件），短期内二次拆分
           风险大于收益。
  拆分计划：待下一次工具栏功能性变更（如新增按钮组）时同步拆分，候选
           按工具组切分为 ToolbarGroup* 子组件，主组件保留 editor 生
           命周期与 toolbarTick 广播。
  追踪：docs/技术债清单.md · TD-002
-->
<template>
  <div class="editor-toolbar">
    <!-- 撤销 / 恢复 -->
    <button
      class="tb-btn"
      title="撤销 (Ctrl+Z)"
      :disabled="!editor.can().undo()"
      @click="editor.chain().focus().undo().run()"
    >
      <span
        class="tb-ic"
        v-html="IC.undo"
      />
    </button>
    <button
      class="tb-btn"
      title="恢复 (Ctrl+Y / Ctrl+Shift+Z)"
      :disabled="!editor.can().redo()"
      @click="editor.chain().focus().redo().run()"
    >
      <span
        class="tb-ic"
        v-html="IC.redo"
      />
    </button>

    <span class="tb-sep" />

    <!-- 格式刷 / 清除格式 -->
    <button
      class="tb-btn"
      :class="{ active: painterActive }"
      :title="painterActive ? '格式刷已开启：选中目标文字即套用（再次点击或按 Esc 取消）' : '格式刷：先复制选中文字的格式，再刷到其他文字'"
      @click="togglePainter"
    >
      <span
        class="tb-ic"
        v-html="IC.brush"
      />
    </button>
    <button
      class="tb-btn"
      title="清除格式"
      @click="clearFormat"
    >
      <span
        class="tb-ic"
        v-html="IC.eraser"
      />
    </button>

    <span class="tb-sep" />

    <!-- 样式 -->
    <el-dropdown
      trigger="click"
      popper-class="tb-toolbar-dd"
      @command="applyBlock"
    >
      <button
        class="tb-btn tb-select"
        title="段落样式 (Ctrl+Alt+0~3)"
      >
        <span class="tb-label">{{ blockLabel }}</span>
        <span
          class="tb-caret"
          v-html="IC.caret"
        />
      </button>
      <template #dropdown>
        <el-dropdown-menu>
          <el-dropdown-item
            command="paragraph"
            title="正文 (Ctrl+Alt+0)"
          >
            <span class="tb-check">{{ isParagraph ? '✓' : '' }}</span>正文
          </el-dropdown-item>
          <el-dropdown-item
            command="h1"
            title="标题 1 (Ctrl+Alt+1)"
          >
            <span class="tb-check">{{ editor.isActive('heading', { level: 1 }) ? '✓' : '' }}</span>标题 1
          </el-dropdown-item>
          <el-dropdown-item
            command="h2"
            title="标题 2 (Ctrl+Alt+2)"
          >
            <span class="tb-check">{{ editor.isActive('heading', { level: 2 }) ? '✓' : '' }}</span>标题 2
          </el-dropdown-item>
          <el-dropdown-item
            command="h3"
            title="标题 3 (Ctrl+Alt+3)"
          >
            <span class="tb-check">{{ editor.isActive('heading', { level: 3 }) ? '✓' : '' }}</span>标题 3
          </el-dropdown-item>
        </el-dropdown-menu>
      </template>
    </el-dropdown>

    <!-- 字体（v21.220：代码块内禁用 + 提示，等宽锁定为既定设计） -->
    <el-dropdown
      trigger="click"
      popper-class="tb-toolbar-dd"
      :disabled="inCodeBlock"
      @command="applyFont"
    >
      <button
        class="tb-btn tb-select"
        :class="{ 'tb-disabled': inCodeBlock }"
        :title="inCodeBlock ? '代码块使用等宽字体，不支持更换' : '字体'"
      >
        <span class="tb-label">{{ fontLabel }}</span>
        <span
          class="tb-caret"
          v-html="IC.caret"
        />
      </button>
      <template #dropdown>
        <el-dropdown-menu>
          <el-dropdown-item
            v-for="f in FONTS"
            :key="f.value || 'default'"
            :command="f.value"
            :style="f.value ? { fontFamily: f.value } : {}"
          >
            <span class="tb-check">{{ currentFontFamily === f.value ? '✓' : '' }}</span>{{ f.label }}
          </el-dropdown-item>
        </el-dropdown-menu>
      </template>
    </el-dropdown>

    <!-- 字号（v21.220：代码块内同样禁用，textStyle mark 进不了代码块） -->
    <el-dropdown
      trigger="click"
      popper-class="tb-toolbar-dd"
      :disabled="inCodeBlock"
      @command="applySize"
    >
      <button
        class="tb-btn tb-select tb-size-select"
        :class="{ 'tb-disabled': inCodeBlock }"
        :title="inCodeBlock ? '代码块内不支持调整字号' : '字号'"
      >
        <span class="tb-label">{{ sizeLabel }}</span>
        <span
          class="tb-caret"
          v-html="IC.caret"
        />
      </button>
      <template #dropdown>
        <el-dropdown-menu>
          <el-dropdown-item
            v-for="s in FONT_SIZES"
            :key="s || 'default'"
            :command="s"
          >
            <span class="tb-check">{{ currentFontSize === s ? '✓' : '' }}</span>{{ s || '默认字号' }}
          </el-dropdown-item>
        </el-dropdown-menu>
      </template>
    </el-dropdown>

    <span class="tb-sep" />

    <!-- 粗体 / 斜体 / 下划线 / 删除线 -->
    <button
      class="tb-btn"
      :class="{ active: editor.isActive('bold') }"
      title="粗体 (Ctrl+B)"
      @mousedown.prevent
      @click="toggleInlineMark('bold')"
    >
      <span
        class="tb-ic"
        v-html="IC.bold"
      />
    </button>
    <button
      class="tb-btn"
      :class="{ active: editor.isActive('italic') }"
      title="斜体 (Ctrl+I)"
      @mousedown.prevent
      @click="toggleInlineMark('italic')"
    >
      <span
        class="tb-ic"
        v-html="IC.italic"
      />
    </button>
    <button
      class="tb-btn"
      :class="{ active: editor.isActive('underline') }"
      title="下划线 (Ctrl+U)"
      @mousedown.prevent
      @click="toggleInlineMark('underline')"
    >
      <span
        class="tb-ic"
        v-html="IC.underline"
      />
    </button>
    <button
      class="tb-btn"
      :class="{ active: editor.isActive('strike') }"
      title="删除线 (Ctrl+Shift+S)"
      @mousedown.prevent
      @click="toggleInlineMark('strike')"
    >
      <span
        class="tb-ic"
        v-html="IC.strike"
      />
    </button>

    <!-- 文字颜色（保持既有取色器样式不变；v2.7.1-5 互斥 + 点击外部关闭；v2.7.5-2 增加恢复默认颜色） -->
    <el-popover
      placement="bottom"
      :width="296"
      trigger="click"
      popper-class="tb-color-popper"
      :visible="colorPopoverVisible"
      @hide="colorPopoverVisible = false"
    >
      <template #reference>
        <button
          ref="colorBtnRef"
          class="color-btn"
          title="文字颜色"
          @click="toggleColorPopover"
        >
          <span
            class="color-btn-letter"
            :style="{ color: textColor || 'currentColor' }"
          >A</span>
          <span
            class="color-btn-bar"
            :style="{ background: textColor || '#000000' }"
          />
        </button>
      </template>
      <ColorPicker
        :model-value="textColor || '#000000'"
        clear-label="默认颜色"
        @apply="(c) => { setColor(c); colorPopoverVisible = false }"
        @clear="() => { clearColor(); colorPopoverVisible = false }"
      />
    </el-popover>

    <!-- 背景颜色（参照为知笔记：与文字颜色同款取色器，高亮底色；v2.7.1-5 互斥 + 点击外部关闭；v2.7.5-2 增加清除背景） -->
    <el-popover
      placement="bottom"
      :width="296"
      trigger="click"
      popper-class="tb-color-popper"
      :visible="bgPopoverVisible"
      @hide="bgPopoverVisible = false"
    >
      <template #reference>
        <button
          ref="bgBtnRef"
          class="color-btn"
          title="背景颜色"
          @mousedown.prevent
          @click="toggleBgPopover"
        >
          <span
            class="tb-ic color-btn-ic"
            v-html="IC.highlight"
          />
          <span
            class="color-btn-bar"
            :style="{ background: bgColor || '#fde047' }"
          />
        </button>
      </template>
      <ColorPicker
        :model-value="bgColor || '#fde047'"
        clear-label="清除背景"
        @apply="(c) => { setBgColor(c); bgPopoverVisible = false }"
        @clear="() => { clearBgColor(); bgPopoverVisible = false }"
      />
    </el-popover>

    <span class="tb-sep" />

    <!-- 列表 / 插入 -->
    <button
      class="tb-btn"
      :class="{ active: editor.isActive('bulletList') }"
      title="项目符号 (Ctrl+Shift+8)"
      @mousedown.prevent
      @click="toggleListOrQuote('bulletList')"
    >
      <span
        class="tb-ic"
        v-html="IC.bulletList"
      />
    </button>
    <button
      class="tb-btn"
      :class="{ active: editor.isActive('orderedList') }"
      title="编号列表 (Ctrl+Shift+7)"
      @mousedown.prevent
      @click="toggleListOrQuote('orderedList')"
    >
      <span
        class="tb-ic"
        v-html="IC.orderedList"
      />
    </button>
    <button
      class="tb-btn"
      :class="{ active: editor.isActive('taskList') }"
      title="插入清单 (Ctrl+Shift+9)"
      @mousedown.prevent
      @click="toggleListOrQuote('taskList')"
    >
      <span
        class="tb-ic"
        v-html="IC.taskList"
      />
    </button>
    <TableGridPicker
      :active="editor.isActive('table')"
      @open="closeColorPopovers"
      @select="insertTableWithSize"
    />
    <button
      class="tb-btn"
      title="插入图片"
      @click="triggerImageUpload"
    >
      <span
        class="tb-ic"
        v-html="IC.image"
      />
    </button>
    <button
      class="tb-btn"
      title="插入附件"
      @click="triggerAttachmentUpload"
    >
      <span
        class="tb-ic"
        v-html="IC.attachment"
      />
    </button>
    <button
      class="tb-btn"
      :class="{ active: editor.isActive('blockquote') }"
      title="插入引用 (Ctrl+Shift+B)"
      @mousedown.prevent
      @click="toggleListOrQuote('blockquote')"
    >
      <span
        class="tb-ic"
        v-html="IC.quote"
      />
    </button>
    <button
      class="tb-btn"
      :class="{ active: editor.isActive('link') }"
      title="插入链接"
      @click="insertLink"
    >
      <span
        class="tb-ic"
        v-html="IC.link"
      />
    </button>
    <button
      class="tb-btn"
      :class="{ active: editor.isActive('codeBlock') }"
      title="插入代码 (Ctrl+Alt+C)"
      @click="editor.chain().focus().toggleCodeBlock().run()"
    >
      <span
        class="tb-ic"
        v-html="IC.code"
      />
    </button>
    <button
      class="tb-btn"
      title="插入分割线"
      @click="editor.chain().focus().setHorizontalRule().run()"
    >
      <span
        class="tb-ic"
        v-html="IC.hr"
      />
    </button>

    <span class="tb-sep" />

    <!-- 缩进 -->
    <button
      class="tb-btn"
      title="增加缩进 (Tab)"
      @click="indent"
    >
      <span
        class="tb-ic"
        v-html="IC.indentIn"
      />
    </button>
    <button
      class="tb-btn"
      title="减少缩进 (Shift+Tab)"
      @click="outdent"
    >
      <span
        class="tb-ic"
        v-html="IC.indentOut"
      />
    </button>

    <!-- 对齐（下拉） -->
    <el-dropdown
      trigger="click"
      popper-class="tb-toolbar-dd"
      @command="applyAlign"
    >
      <button
        class="tb-btn"
        title="对齐方式 (Ctrl+Shift+L/E/R)"
      >
        <span
          class="tb-ic"
          v-html="alignIcon"
        />
        <span
          class="tb-caret"
          v-html="IC.caret"
        />
      </button>
      <template #dropdown>
        <el-dropdown-menu>
          <el-dropdown-item
            command="left"
            title="左对齐 (Ctrl+Shift+L)"
          >
            <span class="tb-check">{{ editor.isActive({ textAlign: 'left' }) ? '✓' : '' }}</span>左对齐
          </el-dropdown-item>
          <el-dropdown-item
            command="center"
            title="居中对齐 (Ctrl+Shift+E)"
          >
            <span class="tb-check">{{ editor.isActive({ textAlign: 'center' }) ? '✓' : '' }}</span>居中对齐
          </el-dropdown-item>
          <el-dropdown-item
            command="right"
            title="右对齐 (Ctrl+Shift+R)"
          >
            <span class="tb-check">{{ editor.isActive({ textAlign: 'right' }) ? '✓' : '' }}</span>右对齐
          </el-dropdown-item>
        </el-dropdown-menu>
      </template>
    </el-dropdown>

    <!-- v2.7.4-2 行距（下拉：默认(2.0) / 1.0(1.2) / 1.5 / 2.5） -->
    <el-dropdown
      trigger="click"
      popper-class="tb-toolbar-dd"
      @command="applyLineHeight"
    >
      <button
        class="tb-btn"
        :class="{ active: !!currentLineHeight }"
        :title="lineHeightLabel ? `行距：${lineHeightLabel}` : '行距'"
        @mousedown.prevent
      >
        <span
          class="tb-ic"
          v-html="IC.lineHeight"
        />
        <span
          class="tb-caret"
          v-html="IC.caret"
        />
      </button>
      <template #dropdown>
        <el-dropdown-menu>
          <el-dropdown-item
            v-for="lh in LINE_HEIGHTS"
            :key="lh.value || 'default'"
            :command="lh.value"
          >
            <span class="tb-check">{{ currentLineHeight === lh.value ? '✓' : '' }}</span>{{ lh.label }}
          </el-dropdown-item>
        </el-dropdown-menu>
      </template>
    </el-dropdown>

    <!-- 表格操作：仅选中表格时显示（与既有展示逻辑一致，收纳为下拉） -->
    <template v-if="editor.isActive('table')">
      <span class="tb-sep" />
      <el-dropdown
        trigger="click"
        placement="bottom-end"
        popper-class="tb-toolbar-dd"
        @command="tableOp"
      >
        <button
          class="tb-btn tb-select"
          title="表格操作"
          @mousedown.prevent
        >
          <span
            class="tb-ic"
            v-html="IC.tableOps"
          />
          <span class="tb-label">表格</span>
          <span
            class="tb-caret"
            v-html="IC.caret"
          />
        </button>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item command="rowBefore">
              上方插入行
            </el-dropdown-item>
            <el-dropdown-item command="rowAfter">
              下方插入行
            </el-dropdown-item>
            <el-dropdown-item command="colBefore">
              左侧插入列
            </el-dropdown-item>
            <el-dropdown-item command="colAfter">
              右侧插入列
            </el-dropdown-item>
            <el-dropdown-item
              command="mergeCells"
              :disabled="!canMergeCells"
              divided
            >
              合并单元格
            </el-dropdown-item>
            <el-dropdown-item
              command="splitCell"
              :disabled="!canSplitCell"
            >
              解除合并
            </el-dropdown-item>
            <el-dropdown-item
              command="deleteRow"
              divided
            >
              删除本行
            </el-dropdown-item>
            <el-dropdown-item command="deleteCol">
              删除本列
            </el-dropdown-item>
            <el-dropdown-item
              command="deleteTable"
              class="danger-item"
              divided
            >
              删除表格
            </el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
      <button
        type="button"
        class="tb-btn tb-row-height-inc"
        :title="rowHeightIncTitle"
        aria-label="增加行高"
        :disabled="!canIncreaseRowHeight"
        @mousedown.prevent
        @click="increaseTableRowHeight"
      >
        <span
          class="tb-ic"
          v-html="IC.rowHeightInc"
        />
      </button>
      <button
        type="button"
        class="tb-btn tb-row-height-dec"
        :title="rowHeightDecTitle"
        aria-label="减少行高"
        :disabled="!canDecreaseRowHeight"
        @mousedown.prevent
        @click="decreaseTableRowHeight"
      >
        <span
          class="tb-ic"
          v-html="IC.rowHeightDec"
        />
      </button>
    </template>

    <!-- v2.8.1-6 大纲按钮 + v2.7.4 查找和替换按钮 + v2.7.5-2 快捷键说明按钮（置于编辑栏最后） -->
    <span class="tb-sep" />
    <button
      v-if="showOutlineBtn"
      class="tb-btn tb-outline-btn"
      :class="{ active: outlineOpen }"
      title="笔记大纲"
      aria-label="笔记大纲"
      @mousedown.prevent
      @click="emit('toggle-outline')"
    >
      <span
        class="tb-ic"
        v-html="IC.outline"
      />
    </button>
    <button
      class="tb-btn tb-search-btn"
      :class="{ active: searchOpen }"
      title="查找和替换 (Ctrl+F / Ctrl+H)"
      @mousedown.prevent
      @click="emit('toggle-search')"
    >
      <span
        class="tb-ic"
        v-html="IC.search"
      />
    </button>
    <button
      class="tb-btn tb-shortcuts-btn"
      :class="{ active: shortcutsOpen }"
      title="快捷键说明"
      @mousedown.prevent
      @click="emit('open-shortcuts')"
    >
      <span
        class="tb-ic"
        v-html="IC.keyboard"
      />
    </button>

    <!-- B4-4c 阶段B-3 / v2.7.5：图片上传隐藏 file input（显式支持动图 gif/webp/apng 与多选） -->
    <input
      ref="imageInput"
      type="file"
      accept=".png,.jpg,.jpeg,.gif,.webp,.apng,image/*"
      multiple
      style="display:none"
      @change="handleImageSelect"
    >
    <!-- 2.7.8-2：通用非图片附件上传隐藏 file input（支持多选，白名单过滤） -->
    <input
      ref="attachmentInput"
      type="file"
      :accept="ATTACHMENT_ACCEPT_ATTR"
      multiple
      style="display:none"
      @change="handleAttachmentSelect"
    >
  </div>
</template>

<script setup>
// 评审 B4-4c：工具栏呈现层与「纯 editor 命令」处理器由 TiptapEditor.vue 外提至此。
// 2026-11-03 巨型 Vue 拆分 刀5：全部工具栏逻辑再抽至 useToolbarController.js
// （script 体机械搬移，零行为变化）；本文件保留模板 + scoped 样式 + 模板直接引用的
// IC/FONTS/FONT_SIZES/ColorPicker。editor 实例与工具栏重渲染 tick 仍由父组件传入
// （editor 非响应式，事务后父组件递增 toolbarTick → computeds 依赖 tick 失效重算）。
import ColorPicker from '../ColorPicker.vue'
import TableGridPicker from './TableGridPicker.vue'
import { IC } from './icons'
import { FONTS, FONT_SIZES, LINE_HEIGHTS } from './constants'
import { ATTACHMENT_ACCEPT_ATTR } from '@/utils/attachments'
import { useToolbarController } from './useToolbarController'

const props = defineProps({
  editor: {
    type: Object,
    required: true
  },
  // 工具栏状态响应式信号：父组件 onTransaction 中递增，驱动本组件重算高亮/禁用态。
  tick: {
    type: Number,
    default: 0
  },
  searchOpen: {
    type: Boolean,
    default: false
  },
  shortcutsOpen: {
    type: Boolean,
    default: false
  },
  showOutlineBtn: {
    type: Boolean,
    default: false
  },
  outlineOpen: {
    type: Boolean,
    default: false
  }
})

const emit = defineEmits(['toggle-search', 'open-shortcuts', 'toggle-outline'])

const {
  painterActive, togglePainter, clearFormat, insertLink,
  toggleInlineMark, toggleListOrQuote,
  colorPopoverVisible, bgPopoverVisible, colorBtnRef, bgBtnRef,
  toggleColorPopover, toggleBgPopover, closeColorPopovers, textColor, bgColor,
  isParagraph, blockLabel, applyBlock,
  inCodeBlock, fontLabel, sizeLabel, applyFont, applySize,
  alignIcon, applyAlign, currentLineHeight, lineHeightLabel, applyLineHeight,
  canMergeCells, canSplitCell, indent, outdent, tableOp,
  canIncreaseRowHeight, canDecreaseRowHeight, rowHeightIncTitle, rowHeightDecTitle,
  increaseTableRowHeight, decreaseTableRowHeight,
  setColor, clearColor, setBgColor, clearBgColor, insertTableWithSize,
  imageInput, triggerImageUpload, handleImageSelect,
  attachmentInput, triggerAttachmentUpload, handleAttachmentSelect
} = useToolbarController(props)
</script>

<style src="@/styles/editor-toolbar.css" scoped></style>
