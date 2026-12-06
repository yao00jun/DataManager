<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { NEmpty, NIcon, NInput, NModal, NTag, NText, useMessage } from 'naive-ui'
import {
  ColorPaletteOutline,
  LayersOutline,
  PlayOutline,
  SearchOutline,
  ServerOutline,
  TerminalOutline,
} from '@vicons/ionicons5'
import { useAppStore } from '../stores/app'
import { useGroupsStore } from '../stores/groups'
import { useInstancesStore } from '../stores/instances'
import { useLogsStore } from '../stores/logs'
import { useSettingsStore } from '../stores/settings'
import { THEME_PRESETS } from '../themes/presets'

interface PaletteCommand {
  id: string
  category: '实例' | '服务组' | '导航' | '皮肤'
  title: string
  subtitle: string
  keywords: string
  badge?: string
  badgeType?: 'default' | 'info' | 'success' | 'warning' | 'error'
  run: () => Promise<void> | void
}

const props = defineProps<{
  show: boolean
}>()

const emit = defineEmits<{
  (e: 'update:show', val: boolean): void
}>()

const message = useMessage()
const appStore = useAppStore()
const instancesStore = useInstancesStore()
const groupsStore = useGroupsStore()
const logsStore = useLogsStore()
const settingsStore = useSettingsStore()

const query = ref('')
const activeIndex = ref(0)
const inputRef = ref<{ focus: () => void } | null>(null)

const allCommands = computed<PaletteCommand[]>(() => {
  const list: PaletteCommand[] = []

  // Instance actions
  for (const inst of instancesStore.items) {
    const running = inst.status === 'running'
    list.push({
      id: `toggle-${inst.id}`,
      category: '实例',
      title: `${running ? '停止' : '启动'} ${inst.name}`,
      subtitle: `${inst.engine.toUpperCase()} v${inst.version} · :${inst.port}`,
      keywords: `${inst.name} ${inst.engine} ${inst.port} ${running ? 'stop 停止' : 'start 启动'}`,
      badge: running ? '运行中' : '已停止',
      badgeType: running ? 'success' : 'default',
      run: async () => {
        if (running) {
          await instancesStore.stopInstance(inst.id)
          message.info(`${inst.name} 已停止`)
        } else {
          await instancesStore.startInstance(inst.id)
          message.success(`${inst.name} 启动成功`)
        }
      },
    })
    list.push({
      id: `conn-${inst.id}`,
      category: '实例',
      title: `复制连接串 · ${inst.name}`,
      subtitle: inst.connectionString || `${inst.bindAddress}:${inst.port}`,
      keywords: `${inst.name} copy conn connection string uri 复制连接 ${inst.port}`,
      badge: '复制',
      badgeType: 'info',
      run: async () => {
        const text = inst.connectionString || `${inst.bindAddress}:${inst.port}`
        await navigator.clipboard.writeText(text)
        message.success(`已复制 ${text}`)
      },
    })
    list.push({
      id: `logs-${inst.id}`,
      category: '实例',
      title: `查看日志 · ${inst.name}`,
      subtitle: inst.resolvedLogPath,
      keywords: `${inst.name} log 日志 ${inst.engine}`,
      run: () => {
        logsStore.selectedInstanceId = inst.id
        appStore.activeNav = 'logs'
      },
    })
  }

  // Group actions
  for (const grp of groupsStore.items) {
    list.push({
      id: `grp-start-${grp.id}`,
      category: '服务组',
      title: grp.allRunning ? `停止服务组 · ${grp.name}` : `一键启动服务组 · ${grp.name}`,
      subtitle: `包含 ${grp.totalCount} 个成员 (${grp.runningCount} 运行中)`,
      keywords: `${grp.name} group 服务组 批启停`,
      badge: grp.allRunning ? '运行中' : '服务组',
      badgeType: grp.allRunning ? 'success' : 'info',
      run: async () => {
        if (grp.allRunning) {
          await groupsStore.stopGroup(grp.id)
          message.info(`服务组「${grp.name}」已停止`)
        } else {
          await groupsStore.startGroup(grp.id)
          message.success(`服务组「${grp.name}」已启动`)
        }
      },
    })
    list.push({
      id: `grp-env-${grp.id}`,
      category: '服务组',
      title: `复制整组 .env · ${grp.name}`,
      subtitle: '合并组内成员环境变量片段',
      keywords: `${grp.name} env dotenv 环境变量`,
      run: async () => {
        const env = await groupsStore.buildGroupEnvSnippet(grp.id)
        await navigator.clipboard.writeText(env)
        message.success(`已复制服务组「${grp.name}」.env`)
      },
    })
  }

  // Navigation
  const navs: Array<{ key: 'services' | 'catalog' | 'logs' | 'settings'; label: string; kw: string }> = [
    { key: 'services', label: '前往：服务管理主面板', kw: 'services home 主页 服务管理' },
    { key: 'catalog', label: '前往：软件仓库下载与导入', kw: 'catalog download 软件仓库 下载' },
    { key: 'logs', label: '前往：运行日志监控', kw: 'logs 日志' },
    { key: 'settings', label: '前往：设置中心与外观', kw: 'settings config 设置 主题' },
  ]
  for (const n of navs) {
    list.push({
      id: `nav-${n.key}`,
      category: '导航',
      title: n.label,
      subtitle: '切换主工作区页面',
      keywords: n.kw,
      run: () => {
        appStore.activeNav = n.key
      },
    })
  }

  // Themes
  for (const preset of THEME_PRESETS) {
    list.push({
      id: `theme-${preset.id}`,
      category: '皮肤',
      title: `切换主题：${preset.name}`,
      subtitle: preset.subtitle,
      keywords: `theme skin 主题 换肤 ${preset.name} ${preset.id}`,
      badge: preset.isDark ? '暗色' : '亮色',
      badgeType: preset.isDark ? 'info' : 'warning',
      run: async () => {
        await settingsStore.patchSettings({ theme: preset.id })
        message.success(`已切换至 ${preset.name}`)
      },
    })
  }

  return list
})

const filteredCommands = computed(() => {
  const kw = query.value.trim().toLowerCase()
  if (!kw) return allCommands.value.slice(0, 14)
  const parts = kw.split(/\s+/).filter(Boolean)
  return allCommands.value
    .filter((cmd) => {
      const hay = `${cmd.title} ${cmd.subtitle} ${cmd.keywords} ${cmd.category}`.toLowerCase()
      return parts.every((p) => hay.includes(p))
    })
    .slice(0, 16)
})

watch(
  () => props.show,
  (visible) => {
    if (!visible) return
    query.value = ''
    activeIndex.value = 0
    void nextTick(() => {
      inputRef.value?.focus()
    })
  }
)

watch(filteredCommands, (list) => {
  if (activeIndex.value >= list.length) {
    activeIndex.value = Math.max(0, list.length - 1)
  }
})

async function executeCommand(cmd: PaletteCommand) {
  emit('update:show', false)
  try {
    await cmd.run()
  } catch (err) {
    message.error(`执行失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

function handleKeydown(ev: KeyboardEvent) {
  const len = filteredCommands.value.length
  if (ev.key === 'ArrowDown') {
    ev.preventDefault()
    if (len > 0) activeIndex.value = (activeIndex.value + 1) % len
  } else if (ev.key === 'ArrowUp') {
    ev.preventDefault()
    if (len > 0) activeIndex.value = (activeIndex.value - 1 + len) % len
  } else if (ev.key === 'Enter') {
    ev.preventDefault()
    const chosen = filteredCommands.value[activeIndex.value]
    if (chosen) {
      void executeCommand(chosen)
    }
  }
}
</script>

<template>
  <n-modal
    :show="show"
    preset="card"
    :bordered="false"
    style="width: 580px; max-width: 92vw; margin-top: 8vh"
    :content-style="{ padding: '12px 14px' }"
    @update:show="emit('update:show', $event)"
  >
    <div @keydown="handleKeydown">
      <n-input
        ref="inputRef"
        v-model:value="query"
        size="large"
        clearable
        placeholder="输入实例名、服务组、页面或主题名称快速执行（↑↓ 移动，Enter 确认）"
      >
        <template #prefix>
          <n-icon><SearchOutline /></n-icon>
        </template>
      </n-input>

      <div style="margin-top: 10px; max-height: 360px; overflow-y: auto; display: flex; flex-direction: column; gap: 4px">
        <n-empty v-if="filteredCommands.length === 0" description="没有匹配的快捷命令" style="padding: 24px 0" />

        <button
          v-for="(cmd, idx) in filteredCommands"
          :key="cmd.id"
          type="button"
          class="dm-cmd-item"
          :class="{ 'is-active': idx === activeIndex }"
          @mouseenter="activeIndex = idx"
          @click="executeCommand(cmd)"
        >
          <div style="display: flex; align-items: center; gap: 10px; min-width: 0">
            <n-icon size="16" style="opacity: 0.8; flex-shrink: 0">
              <ServerOutline v-if="cmd.category === '实例'" />
              <LayersOutline v-else-if="cmd.category === '服务组'" />
              <ColorPaletteOutline v-else-if="cmd.category === '皮肤'" />
              <TerminalOutline v-else-if="cmd.id === 'nav-logs'" />
              <PlayOutline v-else />
            </n-icon>
            <div style="min-width: 0; text-align: left">
              <div style="font-size: 13px; font-weight: 600; color: var(--dm-text-primary); white-space: nowrap; overflow: hidden; text-overflow: ellipsis">
                {{ cmd.title }}
              </div>
              <div style="font-size: 11px; color: var(--dm-text-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis">
                {{ cmd.subtitle }}
              </div>
            </div>
          </div>

          <div style="display: flex; align-items: center; gap: 6px; flex-shrink: 0">
            <n-tag v-if="cmd.badge" size="tiny" :type="cmd.badgeType || 'default'" :bordered="false">
              {{ cmd.badge }}
            </n-tag>
            <n-tag size="tiny" :bordered="false">{{ cmd.category }}</n-tag>
          </div>
        </button>
      </div>

      <div style="margin-top: 8px; padding-top: 8px; border-top: 1px solid var(--dm-border); display: flex; justify-content: space-between; font-size: 11px">
        <n-text depth="3">快捷键：<n-text code>Ctrl + K</n-text> 随时唤起</n-text>
        <n-text depth="3"><n-text code>↑/↓</n-text> 选择 · <n-text code>Enter</n-text> 执行 · <n-text code>Esc</n-text> 关闭</n-text>
      </div>
    </div>
  </n-modal>
</template>

<style scoped>
.dm-cmd-item {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 10px;
  border-radius: var(--dm-radius-control);
  border: 1px solid transparent;
  background: transparent;
  color: inherit;
  cursor: pointer;
  transition: background-color 0.12s ease, border-color 0.12s ease;
}

.dm-cmd-item:hover,
.dm-cmd-item.is-active {
  background-color: var(--dm-accent-soft);
  border-color: var(--dm-border-strong);
}
</style>
