<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import {
  NButton,
  NCard,
  NEmpty,
  NIcon,
  NInput,
  NRadioButton,
  NRadioGroup,
  NSelect,
  NSpace,
  NSwitch,
  NTag,
  NText,
  useMessage,
} from 'naive-ui'
import { CopyOutline, TrashOutline } from '@vicons/ionicons5'
import { useInstancesStore } from '../stores/instances'
import { useLogsStore } from '../stores/logs'

const message = useMessage()
const instancesStore = useInstancesStore()
const logsStore = useLogsStore()

const keyword = ref('')
const levelFilter = ref<'all' | 'warn_error'>('all')
const autoScroll = ref(true)
const logBoxRef = ref<HTMLElement | null>(null)

const instanceOptions = computed(() =>
  instancesStore.items.map((inst) => ({
    label: `${inst.name} (${inst.engine.toUpperCase()} :${inst.port})`,
    value: inst.id,
  }))
)

const activeId = computed({
  get: () => logsStore.selectedInstanceId || instancesStore.items[0]?.id || '',
  set: (val: string) => {
    logsStore.selectedInstanceId = val
  },
})

const activeLines = computed(() => {
  const list = logsStore.byInstance[activeId.value] ?? []
  const kw = keyword.value.trim().toLowerCase()
  return list.filter((line) => {
    if (levelFilter.value === 'warn_error' && line.level === 'info') {
      return false
    }
    if (kw && !line.message.toLowerCase().includes(kw)) {
      return false
    }
    return true
  })
})

function scrollToBottom() {
  if (!autoScroll.value || !logBoxRef.value) return
  void nextTick(() => {
    if (logBoxRef.value) {
      logBoxRef.value.scrollTop = logBoxRef.value.scrollHeight
    }
  })
}

watch(
  activeId,
  async (id, _prev, onCleanup) => {
    let stale = false
    onCleanup(() => {
      stale = true
    })
    if (!id) return
    try {
      await logsStore.loadLogs(id)
      if (!stale) {
        scrollToBottom()
      }
    } catch (err) {
      if (!stale) {
        message.error(`读取日志失败: ${err instanceof Error ? err.message : String(err)}`)
      }
    }
  },
  { immediate: true }
)

watch(
  () => activeLines.value.length,
  () => scrollToBottom()
)

onMounted(() => {
  scrollToBottom()
})

async function handleCopyLogs() {
  if (!activeLines.value.length) return
  const text = activeLines.value
    .map((l) => `[${l.timestamp}] [${l.source}] [${l.level.toUpperCase()}] ${l.message}`)
    .join('\n')
  try {
    await navigator.clipboard.writeText(text)
    message.success(`已复制 ${activeLines.value.length} 行日志`)
  } catch (err) {
    message.error(`复制日志失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleClear() {
  if (!activeId.value) return
  try {
    await logsStore.clearLogs(activeId.value)
    message.info('已清空当前日志缓冲')
  } catch (err) {
    message.error(`清空日志失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

function lineColor(level: string): string {
  switch (level) {
    case 'error':
      return 'var(--dm-terminal-error)'
    case 'warn':
      return 'var(--dm-terminal-warn)'
    default:
      return 'var(--dm-terminal-text)'
  }
}
</script>

<template>
  <n-space vertical :size="14" style="height: 100%">
    <n-card size="small">
      <n-space align="center" justify="space-between" wrap>
        <n-space align="center" :size="10" wrap>
          <n-select
            v-model:value="activeId"
            :options="instanceOptions"
            placeholder="选择要查看的服务实例"
            style="width: 260px"
            size="small"
          />
          <n-input
            v-model:value="keyword"
            placeholder="关键字过滤..."
            clearable
            size="small"
            style="width: 200px"
          />
          <n-radio-group v-model:value="levelFilter" size="small">
            <n-radio-button value="all">全部</n-radio-button>
            <n-radio-button value="warn_error">仅警告/错误</n-radio-button>
          </n-radio-group>
        </n-space>

        <n-space align="center" :size="10">
          <n-space align="center" :size="6">
            <n-text depth="3" style="font-size: 12px">自动滚动</n-text>
            <n-switch v-model:value="autoScroll" size="small" />
          </n-space>
          <n-button size="small" secondary :disabled="!activeLines.length" @click="handleCopyLogs">
            <template #icon><n-icon><CopyOutline /></n-icon></template>
            复制
          </n-button>
          <n-button size="small" tertiary type="error" :disabled="!activeId" @click="handleClear">
            <template #icon><n-icon><TrashOutline /></n-icon></template>
            清空
          </n-button>
        </n-space>
      </n-space>
    </n-card>

    <n-card size="small" content-style="padding: 0">
      <div
        v-if="!activeId"
        style="padding: 40px 16px"
      >
        <n-empty description="请先在“服务管理”中导入或安装数据库 / 存储服务实例" />
      </div>
      <div
        v-else-if="activeLines.length === 0"
        style="padding: 40px 16px"
      >
        <n-empty description="当前实例暂无日志输出，点击启动后将在此实时显示" />
      </div>
      <div
        v-else
        ref="logBoxRef"
        class="dm-terminal-panel"
        style="
          height: calc(100vh - 250px);
          min-height: 320px;
          overflow-y: auto;
          padding: 12px 14px;
          font-size: 12px;
          line-height: 1.55;
        "
      >
        <div
          v-for="line in activeLines"
          :key="line.seq"
          style="display: flex; gap: 8px; word-break: break-all"
        >
          <span style="color: var(--dm-terminal-muted); flex-shrink: 0">{{ line.timestamp }}</span>
          <n-tag
            size="tiny"
            :bordered="false"
            :type="line.source === 'manager' ? 'info' : 'default'"
            style="flex-shrink: 0; height: 18px"
          >
            {{ line.source === 'manager' ? '管家' : '服务' }}
          </n-tag>
          <span :style="{ color: lineColor(line.level) }">{{ line.message }}</span>
        </div>
      </div>
    </n-card>
  </n-space>
</template>
