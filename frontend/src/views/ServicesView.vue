<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NCard,
  NCheckbox,
  NDropdown,
  NEmpty,
  NGi,
  NGrid,
  NIcon,
  NModal,
  NRadioButton,
  NRadioGroup,
  NSpace,
  NTag,
  NText,
  useMessage,
} from 'naive-ui'
import type { DropdownMixedOption } from 'naive-ui/es/dropdown/src/interface'
import {
  AddOutline,
  CodeSlashOutline,
  CopyOutline,
  EllipsisHorizontalOutline,
  LayersOutline,
  OpenOutline,
  OptionsOutline,
  PlayOutline,
  RefreshOutline,
  StopOutline,
  TerminalOutline,
} from '@vicons/ionicons5'
import type { InstanceView } from '../../bindings/datamanager/internal/config/models'
import type { ServiceGroupView } from '../../bindings/datamanager/internal/service/models'
import { useAppStore } from '../stores/app'
import { useGroupsStore } from '../stores/groups'
import { useInstancesStore } from '../stores/instances'
import { useLogsStore } from '../stores/logs'
import { useMetricsStore } from '../stores/metrics'
import { useSettingsStore } from '../stores/settings'
import {
  ENGINE_CATEGORY_OPTIONS,
  ENGINE_FILTER_OPTIONS,
  type EngineCategoryKey,
  type EngineFilterKey,
  engineMeta,
  getEngineOptionsForCategory,
  isDatabaseEngine,
  isWebEngine,
  supportsBackup,
} from '../utils/engine'
import BackupDrawer from '../components/BackupDrawer.vue'
import CloneSnapshotModal from '../components/CloneSnapshotModal.vue'
import ConfigDrawer from '../components/ConfigDrawer.vue'
import ConnectManageModal from '../components/ConnectManageModal.vue'
import EditInstanceModal from '../components/EditInstanceModal.vue'
import GroupModal from '../components/GroupModal.vue'
import ImportLocalModal from '../components/ImportLocalModal.vue'
import ResourceMonitorCard from '../components/ResourceMonitorCard.vue'

const message = useMessage()
const appStore = useAppStore()
const groupsStore = useGroupsStore()
const instancesStore = useInstancesStore()
const logsStore = useLogsStore()
const metricsStore = useMetricsStore()
const settingsStore = useSettingsStore()

onMounted(() => {
  metricsStore.startPolling()
  void instancesStore.loadExternalClients()
})

onUnmounted(() => {
  metricsStore.stopPolling()
})

function formatCardMem(mb: number): string {
  if (!mb || mb <= 0) return '0 MB'
  if (mb >= 1024) return `${(mb / 1024).toFixed(2)} GB`
  return `${mb.toFixed(1)} MB`
}

const showImportModal = ref(false)
const showEditModal = ref(false)
const editingInstance = ref<InstanceView | null>(null)
const categoryFilter = ref<EngineCategoryKey>('all')
const engineFilter = ref<EngineFilterKey>('all')

const visibleEngineOptions = computed(() => getEngineOptionsForCategory(categoryFilter.value))

watch(categoryFilter, () => {
  const validValues = new Set(visibleEngineOptions.value.map((x) => x.value))
  if (!validValues.has(engineFilter.value)) {
    engineFilter.value = 'all'
  }
})

const filteredInstances = computed(() => {
  return instancesStore.items.filter((x) => {
    if (categoryFilter.value === 'web' && !isWebEngine(x.engine)) return false
    if (categoryFilter.value === 'database' && !isDatabaseEngine(x.engine)) return false
    if (engineFilter.value !== 'all' && x.engine !== engineFilter.value) return false
    return true
  })
})

const selectedEngineLabel = computed(() => {
  if (engineFilter.value !== 'all') {
    return ENGINE_FILTER_OPTIONS.find((opt) => opt.value === engineFilter.value)?.label ?? engineFilter.value
  }
  return ENGINE_CATEGORY_OPTIONS.find((opt) => opt.value === categoryFilter.value)?.label ?? '全部'
})
const showConfigDrawer = ref(false)
const configInstance = ref<InstanceView | null>(null)
const showBackupDrawer = ref(false)
const backupInstance = ref<InstanceView | null>(null)
const showConnectModal = ref(false)
const connectInstance = ref<InstanceView | null>(null)
const connectInitialTab = ref<'connect' | 'password' | 'databases'>('connect')
const showCloneModal = ref(false)
const cloneInstance = ref<InstanceView | null>(null)
const cloneInitialTab = ref<'clone' | 'snapshots'>('clone')
const showGroupModal = ref(false)
const editingGroup = ref<ServiceGroupView | null>(null)
const showRemoveModal = ref(false)
const removingInstance = ref<InstanceView | null>(null)
const removeDeleteFiles = ref(false)
const removingBusy = ref(false)

function isBusy(inst: InstanceView): boolean {
  return (
    Boolean(instancesStore.busyIds[inst.id]) ||
    inst.status === 'starting' ||
    inst.status === 'stopping'
  )
}

function isActive(inst: InstanceView): boolean {
  return inst.status === 'running' || inst.status === 'starting' || inst.status === 'stopping'
}

function statusMeta(status: string): {
  label: string
  type: 'default' | 'info' | 'success' | 'warning' | 'error'
  dotColor: string
  glow: string
} {
  switch (status) {
    case 'running':
      return {
        label: '运行中',
        type: 'success',
        dotColor: '#22c55e',
        glow: '0 0 8px rgba(34, 197, 94, 0.85)',
      }
    case 'starting':
      return {
        label: '启动中',
        type: 'info',
        dotColor: '#38bdf8',
        glow: '0 0 8px rgba(56, 189, 248, 0.8)',
      }
    case 'stopping':
      return {
        label: '停止中',
        type: 'warning',
        dotColor: '#f59e0b',
        glow: '0 0 8px rgba(245, 158, 11, 0.8)',
      }
    case 'error':
      return {
        label: '异常',
        type: 'error',
        dotColor: '#ef4444',
        glow: '0 0 8px rgba(239, 68, 68, 0.85)',
      }
    default:
      return {
        label: '已停止',
        type: 'default',
        dotColor: '#6b7280',
        glow: 'none',
      }
  }
}

function openEdit(inst: InstanceView) {
  editingInstance.value = inst
  showEditModal.value = true
}

function openConfig(inst: InstanceView) {
  configInstance.value = inst
  showConfigDrawer.value = true
}

function openBackup(inst: InstanceView) {
  backupInstance.value = inst
  showBackupDrawer.value = true
}

function openCreateGroup() {
  editingGroup.value = null
  showGroupModal.value = true
}

function openEditGroup(grp: ServiceGroupView) {
  editingGroup.value = grp
  showGroupModal.value = true
}

async function handleStartGroup(grp: ServiceGroupView) {
  try {
    const res = await groupsStore.startGroup(grp.id)
    const parts: string[] = []
    if (res.stoppedConflicts?.length) {
      parts.push(`已自动停止冲突实例: ${res.stoppedConflicts.join(', ')}`)
    }
    if (res.startedNames?.length) {
      parts.push(`已启动: ${res.startedNames.join(', ')}`)
    }
    if (!parts.length) {
      parts.push('组内服务已在运行中')
    }
    message.success(`${grp.name}：${parts.join('；')}`, { duration: 5000 })
  } catch (err) {
    message.error(`启动服务组失败: ${err instanceof Error ? err.message : String(err)}`, { duration: 6000 })
  }
}

async function handleStopGroup(grp: ServiceGroupView) {
  try {
    const res = await groupsStore.stopGroup(grp.id)
    message.info(
      res.stoppedNames?.length
        ? `${grp.name} 已停止：${res.stoppedNames.join(', ')}`
        : `${grp.name} 组内没有正在运行的服务`
    )
  } catch (err) {
    message.error(`停止服务组失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleDeleteGroup(grp: ServiceGroupView) {
  try {
    await groupsStore.deleteGroup(grp.id)
    message.info(`已删除服务组“${grp.name}”`)
  } catch (err) {
    message.error(`删除失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

function openLogs(inst: InstanceView) {
  logsStore.selectedInstanceId = inst.id
  appStore.activeNav = 'logs'
}

async function handleStart(inst: InstanceView) {
  try {
    await instancesStore.startInstance(inst.id)
    message.success(`${inst.name} 启动成功（端口 ${inst.port}）`)
  } catch (err) {
    message.error(`${inst.name} 启动失败: ${err instanceof Error ? err.message : String(err)}`, {
      duration: 6000,
    })
  }
}

async function handleStop(inst: InstanceView) {
  try {
    await instancesStore.stopInstance(inst.id)
    message.info(`${inst.name} 已停止`)
  } catch (err) {
    message.error(`停止失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleRestart(inst: InstanceView) {
  try {
    await instancesStore.restartInstance(inst.id)
    message.success(`${inst.name} 已重启`)
  } catch (err) {
    message.error(`重启失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleCopyConn(inst: InstanceView) {
  if (!inst.connectionString) return
  try {
    await navigator.clipboard.writeText(inst.connectionString)
    message.success(`已复制连接串：${inst.connectionString}`)
  } catch (err) {
    message.error(`复制失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

function openConnectModal(inst: InstanceView, tab: 'connect' | 'password' | 'databases' = 'connect') {
  connectInstance.value = inst
  connectInitialTab.value = tab
  showConnectModal.value = true
}

function openCloneModal(inst: InstanceView, tab: 'clone' | 'snapshots' = 'clone') {
  cloneInstance.value = inst
  cloneInitialTab.value = tab
  showCloneModal.value = true
}

async function handleCopyGroupEnv(grp: ServiceGroupView) {
  try {
    const snippet = await groupsStore.buildGroupEnvSnippet(grp.id)
    await navigator.clipboard.writeText(snippet)
    message.success(`已复制服务组「${grp.name}」的 .env.local 环境变量`)
  } catch (err) {
    message.error(`生成 .env 失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleOpenDir(path: string) {
  try {
    await appStore.openDirectory(path)
  } catch (err) {
    message.error(`打开目录失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

const instanceTerminalOptions: DropdownMixedOption[] = [
  { label: '打开 CMD（前置当前版本 PATH）', key: 'cmd' },
  { label: '打开 PowerShell（前置当前版本 PATH）', key: 'powershell' },
  { label: '选目录打开 PowerShell...', key: 'pick_powershell' },
  { label: '选目录打开 CMD...', key: 'pick_cmd' },
  { type: 'divider', key: 'd1' },
  { label: '复制 PowerShell PATH 切换命令', key: 'copy_ps' },
  { label: '复制 CMD PATH 切换命令', key: 'copy_cmd' },
]

const groupTerminalOptions = [
  { label: '打开 PowerShell（注入整组 PATH）', key: 'powershell' },
  { label: '打开 CMD（注入整组 PATH）', key: 'cmd' },
  { label: '选目录打开 PowerShell...', key: 'pick_powershell' },
  { label: '选目录打开 CMD...', key: 'pick_cmd' },
  { type: 'divider', key: 'd1' },
  { label: '复制 PowerShell PATH 切换命令', key: 'copy_ps' },
  { label: '复制 CMD PATH 切换命令', key: 'copy_cmd' },
]

async function handleInstanceTerminalAction(inst: InstanceView, key: string) {
  try {
    if (key === 'cmd' || key === 'powershell') {
      await instancesStore.openEnvTerminal(inst.id, key, '')
      return
    }
    if (key === 'pick_powershell' || key === 'pick_cmd') {
      const picked = await appStore.pickDirectory('选择要在其中激活环境终端的目录')
      if (!picked) return
      const shell = key === 'pick_powershell' ? 'powershell' : 'cmd'
      await instancesStore.openEnvTerminal(inst.id, shell, picked)
      return
    }
    if (key === 'copy_ps' || key === 'copy_cmd') {
      const info = await instancesStore.getEnvTerminalInfo(inst.id)
      const snippet = key === 'copy_ps' ? info.powerShellSnippet : info.cmdSnippet
      await navigator.clipboard.writeText(snippet)
      message.success(`已复制 ${key === 'copy_ps' ? 'PowerShell' : 'CMD'} 临时 PATH 命令（关闭原终端即失效）`)
    }
  } catch (err) {
    message.error(`操作失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleGroupTerminalAction(grp: ServiceGroupView, key: string) {
  try {
    if (key === 'cmd' || key === 'powershell') {
      await groupsStore.openEnvTerminal(grp.id, key, '')
      return
    }
    if (key === 'pick_powershell' || key === 'pick_cmd') {
      const picked = await appStore.pickDirectory('选择项目目录并打开服务组环境终端', grp.resolvedWorkDir)
      if (!picked) return
      const shell = key === 'pick_powershell' ? 'powershell' : 'cmd'
      await groupsStore.openEnvTerminal(grp.id, shell, picked)
      return
    }
    if (key === 'copy_ps' || key === 'copy_cmd') {
      const info = await groupsStore.getEnvTerminalInfo(grp.id)
      const snippet = key === 'copy_ps' ? info.powerShellSnippet : info.cmdSnippet
      await navigator.clipboard.writeText(snippet)
      message.success(`已复制「${grp.name}」整组 ${key === 'copy_ps' ? 'PowerShell' : 'CMD'} 临时 PATH 命令`)
    }
  } catch (err) {
    message.error(`打开环境终端失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleOpenClientCLI(inst: InstanceView) {
  try {
    await instancesStore.openClientCLI(inst.id)
  } catch (err) {
    message.error(`打开客户端失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

function externalClientOptions(inst: InstanceView) {
  const matched = instancesStore.externalClients.filter((c) =>
    (c.engines ?? []).includes(inst.engine)
  )
  const opts = matched.map((c) => ({
    label: c.available ? `${c.name}（已就绪）` : `${c.name}（未配置）`,
    key: c.id,
  }))
  opts.push({ label: '去设置中心绑定客户端...', key: '__settings__' })
  return opts
}

async function handleSelectExternalClient(inst: InstanceView, key: string) {
  if (key === '__settings__') {
    appStore.activeNav = 'settings'
    return
  }
  try {
    const res = await instancesStore.openInExternalClient(inst.id, key)
    if (res.clipboardText) {
      await navigator.clipboard.writeText(res.clipboardText).catch(() => {})
    }
    message.success(res.message)
  } catch (err) {
    message.error(`直连失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

function instanceMoreOptions(inst: InstanceView): DropdownMixedOption[] {
  const active = isActive(inst)
  const items: DropdownMixedOption[] = [
    { label: isWebEngine(inst.engine) ? '访问地址与 .env' : '连接 / 建库与 .env', key: 'connect' },
    { label: '克隆 / 基线快照', key: 'clone' },
  ]
  if (supportsBackup(inst.engine)) {
    items.push({ label: '备份与还原', key: 'backup' })
  }
  items.push({ label: '实时运行日志', key: 'logs' })
  items.push({
    label: '环境终端 (PATH)',
    key: 'terminal_group',
    children: instanceTerminalOptions,
  })
  if (inst.engine !== 'minio' && !isWebEngine(inst.engine)) {
    items.push({
      label: '外部桌面工具直连',
      key: 'external_group',
      children: externalClientOptions(inst).map((opt) => ({
        label: opt.label,
        key: `ext:${opt.key}`,
      })),
    })
  }
  items.push({ type: 'divider', key: 'd_paths' })
  items.push({ label: '编辑路径与端口', key: 'edit', disabled: active })
  items.push({ label: '打开安装目录', key: 'open_install' })
  items.push({ label: isWebEngine(inst.engine) ? '打开站点目录' : '打开数据目录', key: 'open_data' })
  items.push({ type: 'divider', key: 'd_remove' })
  items.push({
    label: '移除实例...',
    key: 'remove',
    disabled: active,
    props: active ? undefined : { style: 'color: var(--dm-error)' },
  })
  return items
}

async function handleInstanceMoreAction(inst: InstanceView, key: string) {
  if (key === 'connect') {
    openConnectModal(inst, 'connect')
  } else if (key === 'clone') {
    openCloneModal(inst, 'clone')
  } else if (key === 'backup') {
    openBackup(inst)
  } else if (key === 'logs') {
    openLogs(inst)
  } else if (key === 'edit') {
    openEdit(inst)
  } else if (key === 'open_install') {
    await handleOpenDir(inst.resolvedInstallPath)
  } else if (key === 'open_data') {
    await handleOpenDir(inst.resolvedDataPath)
  } else if (key === 'remove') {
    openRemoveModal(inst)
  } else if (key.startsWith('ext:')) {
    await handleSelectExternalClient(inst, key.slice(4))
  } else if (
    key === 'cmd' ||
    key === 'powershell' ||
    key === 'pick_powershell' ||
    key === 'pick_cmd' ||
    key === 'copy_ps' ||
    key === 'copy_cmd'
  ) {
    await handleInstanceTerminalAction(inst, key)
  }
}

async function handleOpenConsole(inst: InstanceView) {
  if (!inst.consoleUrl) return
  if (inst.status !== 'running') {
    message.warning(`请先启动 ${inst.name} 再打开网页控制台`)
    return
  }
  try {
    await appStore.openExternalURL(inst.consoleUrl)
  } catch (err) {
    message.error(`打开控制台失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleOpenWebURL(inst: InstanceView) {
  const url = inst.connectionString || `http://127.0.0.1:${inst.port}`
  if (inst.status !== 'running') {
    message.warning(`请先启动 ${inst.name} 再在浏览器中打开访问`)
    return
  }
  try {
    await appStore.openExternalURL(url)
  } catch (err) {
    message.error(`打开访问地址失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

function openRemoveModal(inst: InstanceView) {
  removingInstance.value = inst
  removeDeleteFiles.value = false
  showRemoveModal.value = true
}

async function confirmRemove() {
  if (!removingInstance.value) return
  removingBusy.value = true
  try {
    const target = removingInstance.value
    await instancesStore.removeInstance(target.id, removeDeleteFiles.value)
    message.success(
      removeDeleteFiles.value
        ? `已移除 ${target.name} 并清理本地安装目录`
        : `已从管理列表移除 ${target.name}（本地文件已保留）`
    )
    showRemoveModal.value = false
  } catch (err) {
    message.error(`移除失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    removingBusy.value = false
  }
}
</script>

<template>
  <n-space vertical :size="16">
    <ResourceMonitorCard />

    <n-card size="small">
      <n-space align="center" justify="space-between">
        <div>
          <div style="font-weight: 600; font-size: 14px">
            项目服务组（{{ groupsStore.items.length }}）
          </div>
          <n-text depth="3" style="font-size: 12px">
            按业务项目把 MySQL + Redis 捆绑成套餐开关，支持端口互斥一键切换
          </n-text>
        </div>
        <n-button
          size="small"
          secondary
          :disabled="instancesStore.items.length === 0"
          @click="openCreateGroup"
        >
          <template #icon><n-icon><LayersOutline /></n-icon></template>
          新建服务组
        </n-button>
      </n-space>

      <div v-if="groupsStore.items.length > 0" style="margin-top: 12px; display: flex; flex-wrap: wrap; gap: 10px">
        <div
          v-for="grp in groupsStore.items"
          :key="grp.id"
          :style="{
            flex: '1 1 280px',
            padding: '10px 12px',
            borderRadius: '8px',
            border: grp.allRunning ? '1px solid rgba(34, 197, 94, 0.55)' : '1px solid rgba(128, 128, 128, 0.25)',
            background: grp.allRunning ? 'rgba(34, 197, 94, 0.06)' : 'transparent',
          }"
        >
          <n-space align="center" justify="space-between" wrap style="margin-bottom: 6px">
            <n-space align="center" :size="6" wrap>
              <span style="font-weight: 600">{{ grp.name }}</span>
              <n-tag size="tiny" :type="grp.allRunning ? 'success' : 'default'" :bordered="false">
                {{ grp.runningCount }}/{{ grp.totalCount }} 运行中
              </n-tag>
              <n-tag v-if="grp.autoStart" size="tiny" type="info" :bordered="false">自启</n-tag>
            </n-space>

            <n-space :size="4" wrap>
              <n-button
                v-if="!grp.allRunning"
                size="tiny"
                type="primary"
                :loading="groupsStore.busyGroupId === grp.id"
                @click="handleStartGroup(grp)"
              >
                一键启动
              </n-button>
              <n-button
                v-if="grp.runningCount > 0"
                size="tiny"
                type="error"
                secondary
                :loading="groupsStore.busyGroupId === grp.id"
                @click="handleStopGroup(grp)"
              >
                停止整组
              </n-button>
              <n-dropdown
                trigger="click"
                :options="groupTerminalOptions"
                @select="(k) => handleGroupTerminalAction(grp, String(k))"
              >
                <n-button size="tiny" secondary>
                  <template #icon><n-icon><TerminalOutline /></n-icon></template>
                  环境终端
                </n-button>
              </n-dropdown>
              <n-button size="tiny" secondary @click="handleCopyGroupEnv(grp)">
                <template #icon><n-icon><CopyOutline /></n-icon></template>
                .env
              </n-button>
              <n-button size="tiny" quaternary @click="openEditGroup(grp)">编辑</n-button>
              <n-button size="tiny" quaternary type="error" @click="handleDeleteGroup(grp)">删</n-button>
            </n-space>
          </n-space>

          <n-space :size="4" wrap>
            <n-tag
              v-for="m in grp.members || []"
              :key="m.id"
              size="tiny"
              :bordered="false"
              :type="m.status === 'running' ? 'success' : 'default'"
            >
              {{ m.name }} (:{{ m.port }})
            </n-tag>
          </n-space>
          <n-text v-if="grp.workDir" depth="3" style="font-size: 11px; display: block; margin-top: 4px">
            工作目录: {{ grp.resolvedWorkDir }}
          </n-text>
        </div>
      </div>
    </n-card>

    <n-card size="small">
      <n-space vertical :size="10">
        <n-space align="center" justify="space-between">
          <div>
            <div style="font-weight: 600; font-size: 14px">
              已纳管服务实例（{{
                categoryFilter === 'all' && engineFilter === 'all'
                  ? instancesStore.items.length
                  : `${filteredInstances.length} / ${instancesStore.items.length}`
              }}）
            </div>
            <n-text depth="3" style="font-size: 12px">
              当前默认软件目录：<n-text code>{{ settingsStore.current?.resolvedDefaultInstallDir || appStore.appInfo?.defaultServicesDir }}</n-text>
              <n-tag
                v-if="settingsStore.current?.isDefaultInstallPortable"
                size="tiny"
                type="success"
                :bordered="false"
                style="margin-left: 6px"
              >
                相对便携路径
              </n-tag>
            </n-text>
          </div>

          <n-space>
            <n-button size="small" secondary :loading="instancesStore.loading" @click="instancesStore.loadInstances">
              <template #icon><n-icon><RefreshOutline /></n-icon></template>
              刷新
            </n-button>
            <n-button size="small" type="primary" @click="showImportModal = true">
              <template #icon><n-icon><AddOutline /></n-icon></template>
              导入本地服务目录
            </n-button>
          </n-space>
        </n-space>

        <n-space :size="8" align="center" wrap>
          <n-radio-group v-model:value="categoryFilter" size="small">
            <n-radio-button
              v-for="cat in ENGINE_CATEGORY_OPTIONS"
              :key="cat.value"
              :value="cat.value"
            >
              {{ cat.label }}
            </n-radio-button>
          </n-radio-group>

          <n-radio-group v-model:value="engineFilter" size="small">
            <n-radio-button
              v-for="opt in visibleEngineOptions"
              :key="opt.value"
              :value="opt.value"
            >
              {{ opt.label }}
            </n-radio-button>
          </n-radio-group>
        </n-space>
      </n-space>
    </n-card>

    <n-alert v-if="instancesStore.error" type="error">
      {{ instancesStore.error }}
    </n-alert>

    <n-card v-if="instancesStore.items.length === 0 && !instancesStore.loading" size="small">
      <n-empty description="还没有任何已纳管的数据库或存储服务实例">
        <template #extra>
          <n-space>
            <n-button size="small" type="primary" @click="appStore.activeNav = 'catalog'">
              前往软件仓库下载
            </n-button>
            <n-button size="small" secondary @click="showImportModal = true">
              导入本地已有绿色文件夹
            </n-button>
            <n-button size="small" secondary @click="appStore.activeNav = 'settings'">
              先修改默认存放路径
            </n-button>
          </n-space>
        </template>
      </n-empty>
    </n-card>

    <n-card v-else-if="filteredInstances.length === 0 && !instancesStore.loading" size="small">
      <n-empty :description="`「${selectedEngineLabel}」分类下暂无已纳管服务实例`">
        <template #extra>
          <n-space>
            <n-button
              size="small"
              type="primary"
              @click="
                () => {
                  categoryFilter = 'all'
                  engineFilter = 'all'
                }
              "
            >
              查看全部软件
            </n-button>
            <n-button size="small" secondary @click="appStore.activeNav = 'catalog'">
              前往软件仓库下载
            </n-button>
          </n-space>
        </template>
      </n-empty>
    </n-card>

    <n-grid v-else :cols="2" :x-gap="12" :y-gap="12" responsive="screen" item-responsive>
      <n-gi v-for="inst in filteredInstances" :key="inst.id" span="2 l:1">
        <n-card
          size="small"
          class="dm-svc-card"
          :class="{ 'is-running': inst.status === 'running' }"
        >
          <!-- Card Header: Badge + Name + Status + Metrics -->
          <div style="display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; margin-bottom: 10px">
            <div style="display: flex; align-items: center; gap: 10px; min-width: 0; flex: 1">
              <div
                class="dm-engine-badge"
                :style="{
                  backgroundColor: engineMeta(inst.engine).badgeBg,
                  color: engineMeta(inst.engine).badgeColor,
                }"
              >
                {{ engineMeta(inst.engine).short }}
              </div>
              <div style="min-width: 0; flex: 1">
                <div style="display: flex; align-items: center; gap: 6px; min-width: 0">
                  <span style="font-weight: 600; font-size: 14px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap">
                    {{ inst.name }}
                  </span>
                  <n-tag v-if="!inst.exeExists" size="tiny" type="error">主程序缺失</n-tag>
                </div>
                <div class="dm-metric-num" style="display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--dm-text-muted); margin-top: 2px">
                  <span>{{ engineMeta(inst.engine).label }} {{ inst.version }}</span>
                  <span>·</span>
                  <span>:{{ inst.port }}</span>
                  <template v-if="inst.pid > 0">
                    <span>·</span>
                    <span>PID {{ inst.pid }}</span>
                  </template>
                </div>
              </div>
            </div>

            <div style="display: flex; flex-direction: column; align-items: flex-end; gap: 4px; flex-shrink: 0">
              <n-tag size="small" round :type="statusMeta(inst.status).type" :bordered="false">
                <span style="display: inline-flex; align-items: center; gap: 5px">
                  <span
                    :style="{
                      display: 'inline-block',
                      width: '7px',
                      height: '7px',
                      borderRadius: '50%',
                      backgroundColor: statusMeta(inst.status).dotColor,
                      boxShadow: statusMeta(inst.status).glow,
                    }"
                  />
                  {{ statusMeta(inst.status).label }}
                </span>
              </n-tag>
              <span
                v-if="inst.status === 'running' && metricsStore.byInstanceId[inst.id]"
                class="dm-metric-num"
                style="font-size: 11px; color: var(--dm-text-secondary)"
              >
                {{ metricsStore.byInstanceId[inst.id].cpuPercent.toFixed(1) }}% ·
                {{ formatCardMem(metricsStore.byInstanceId[inst.id].memoryMb) }}
              </span>
            </div>
          </div>

          <n-alert v-if="inst.lastError" type="error" style="margin-bottom: 10px">
            <n-space align="center" justify="space-between">
              <span>{{ inst.lastError }}</span>
              <n-space :size="6">
                <n-button size="tiny" secondary @click="openLogs(inst)">查看日志</n-button>
                <n-button size="tiny" secondary :disabled="isActive(inst)" @click="openEdit(inst)">改端口/配置</n-button>
              </n-space>
            </n-space>
          </n-alert>

          <!-- Clean Recessed Fluent Metadata Tile -->
          <div class="dm-svc-meta-box">
            <div class="dm-svc-info-row">
              <span class="dm-svc-info-label">{{ isWebEngine(inst.engine) ? '访问地址' : '连接端点' }}</span>
              <div class="dm-svc-info-value">
                <span
                  class="dm-svc-code-ellipsis"
                  :title="inst.connectionString || `${inst.bindAddress}:${inst.port}`"
                >
                  {{ inst.connectionString || `${inst.bindAddress}:${inst.port}` }}
                </span>
                <n-button text size="tiny" title="复制连接地址" aria-label="复制连接地址" @click="handleCopyConn(inst)">
                  <template #icon><n-icon><CopyOutline /></n-icon></template>
                </n-button>
                <n-button text size="tiny" type="primary" @click="openConnectModal(inst, 'connect')">
                  .env
                </n-button>
              </div>
            </div>

            <div v-if="inst.consoleUrl" class="dm-svc-info-row">
              <span class="dm-svc-info-label">控制台</span>
              <div class="dm-svc-info-value">
                <span class="dm-svc-code-ellipsis" :title="inst.consoleUrl">{{ inst.consoleUrl }}</span>
                <n-button text size="tiny" type="primary" @click="handleOpenConsole(inst)">打开网页</n-button>
              </div>
            </div>

            <div class="dm-svc-info-row">
              <span class="dm-svc-info-label">{{ isWebEngine(inst.engine) ? '站点目录' : '数据目录' }}</span>
              <div class="dm-svc-info-value">
                <n-tag
                  size="tiny"
                  :bordered="false"
                  :type="inst.isPortableRelative ? 'success' : 'warning'"
                  style="flex-shrink: 0"
                >
                  {{ inst.isPortableRelative ? '相对' : '自定义' }}
                </n-tag>
                <span class="dm-svc-code-ellipsis" :title="inst.resolvedDataPath">
                  {{ inst.resolvedDataPath }}
                </span>
                <n-button text size="tiny" @click="handleOpenDir(inst.resolvedDataPath)">打开</n-button>
              </div>
            </div>
          </div>

          <!-- Streamlined Primary Actions + More Dropdown -->
          <div class="dm-svc-actions">
            <n-button
              v-if="inst.status !== 'running'"
              size="small"
              type="primary"
              style="flex: 1"
              :loading="isBusy(inst)"
              :disabled="!inst.exeExists || isBusy(inst)"
              @click="handleStart(inst)"
            >
              <template #icon><n-icon><PlayOutline /></n-icon></template>
              启动
            </n-button>
            <template v-else>
              <n-button
                size="small"
                type="error"
                secondary
                style="flex: 1"
                :loading="isBusy(inst)"
                @click="handleStop(inst)"
              >
                <template #icon><n-icon><StopOutline /></n-icon></template>
                停止
              </n-button>
              <n-button
                size="small"
                type="warning"
                secondary
                title="重启服务"
                aria-label="重启服务"
                :loading="isBusy(inst)"
                @click="handleRestart(inst)"
              >
                <template #icon><n-icon><RefreshOutline /></n-icon></template>
              </n-button>
            </template>

            <n-button
              v-if="inst.engine === 'minio'"
              size="small"
              secondary
              type="primary"
              @click="handleOpenConsole(inst)"
            >
              <template #icon><n-icon><OpenOutline /></n-icon></template>
              控制台
            </n-button>
            <n-button
              v-else-if="isWebEngine(inst.engine)"
              size="small"
              secondary
              type="primary"
              @click="handleOpenWebURL(inst)"
            >
              <template #icon><n-icon><OpenOutline /></n-icon></template>
              打开访问
            </n-button>
            <n-button v-else size="small" secondary @click="handleOpenClientCLI(inst)">
              <template #icon><n-icon><CodeSlashOutline /></n-icon></template>
              CLI
            </n-button>

            <n-button size="small" secondary @click="openConfig(inst)">
              <template #icon><n-icon><OptionsOutline /></n-icon></template>
              配置
            </n-button>

            <n-dropdown
              trigger="click"
              :options="instanceMoreOptions(inst)"
              @select="(k) => handleInstanceMoreAction(inst, String(k))"
            >
              <n-button
                size="small"
                secondary
                title="更多操作（日志 / 终端 / 克隆 / 备份 / 路径 / 移除）"
                aria-label="更多操作"
              >
                <template #icon><n-icon><EllipsisHorizontalOutline /></n-icon></template>
              </n-button>
            </n-dropdown>
          </div>
        </n-card>
      </n-gi>
    </n-grid>

    <ImportLocalModal v-model:show="showImportModal" />
    <EditInstanceModal v-model:show="showEditModal" :instance="editingInstance" />
    <ConfigDrawer v-model:show="showConfigDrawer" :instance="configInstance" />
    <BackupDrawer v-model:show="showBackupDrawer" :instance="backupInstance" />
    <ConnectManageModal
      v-model:show="showConnectModal"
      :instance="connectInstance"
      :initial-tab="connectInitialTab"
    />
    <CloneSnapshotModal
      v-model:show="showCloneModal"
      :instance="cloneInstance"
      :initial-tab="cloneInitialTab"
    />
    <GroupModal v-model:show="showGroupModal" :group="editingGroup" />

    <n-modal
      v-model:show="showRemoveModal"
      preset="card"
      title="移除 / 卸载服务实例"
      style="width: 460px; max-width: 92vw"
    >
      <n-space v-if="removingInstance" vertical :size="12">
        <n-text>
          确认要从 DataManager 中移除 <strong>{{ removingInstance.name }}</strong> 吗？
        </n-text>
        <n-checkbox v-model:checked="removeDeleteFiles">
          同时彻底删除本地安装目录（不可恢复）
        </n-checkbox>
        <n-alert v-if="removeDeleteFiles" type="warning">
          将会永久删除以下目录及其中文件：<n-text code>{{ removingInstance.resolvedInstallPath }}</n-text>
          <div v-if="removingInstance.resolvedDataPath !== removingInstance.resolvedInstallPath + '\\data'" style="margin-top: 4px">
            独立数据目录 <n-text code>{{ removingInstance.resolvedDataPath }}</n-text> 会保留，避免误删跨盘业务数据。
          </div>
        </n-alert>
      </n-space>
      <template #footer>
        <n-space justify="end">
          <n-button @click="showRemoveModal = false">取消</n-button>
          <n-button type="error" :loading="removingBusy" @click="confirmRemove">
            {{ removeDeleteFiles ? '移除并删除文件' : '仅从列表移除' }}
          </n-button>
        </n-space>
      </template>
    </n-modal>
  </n-space>
</template>
