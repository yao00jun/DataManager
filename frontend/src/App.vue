<script setup lang="ts">
import { computed, h, onMounted, ref, type Component } from 'vue'
import {
  NAlert,
  NButton,
  NCard,
  NCheckbox,
  NConfigProvider,
  NEmpty,
  NGlobalStyle,
  NIcon,
  NLayout,
  NLayoutContent,
  NLayoutHeader,
  NLayoutSider,
  NMenu,
  NMessageProvider,
  NModal,
  NSpace,
  NTag,
  NText,
  darkTheme,
  dateZhCN,
  zhCN,
  type MenuOption,
} from 'naive-ui'
import {
  CloudDownloadOutline,
  FolderOpenOutline,
  MoonOutline,
  PowerOutline,
  ServerOutline,
  SettingsOutline,
  StopOutline,
  SunnyOutline,
  TerminalOutline,
} from '@vicons/ionicons5'
import { Events } from '@wailsio/runtime'
import type { ProgressEvent } from '../bindings/datamanager/internal/downloader/models'
import type { LogBatchPayload, RuntimeState } from '../bindings/datamanager/internal/process/models'
import { useAppStore, type NavKey } from './stores/app'
import { useCatalogStore } from './stores/catalog'
import { useGroupsStore } from './stores/groups'
import { useInstancesStore } from './stores/instances'
import { useLogsStore } from './stores/logs'
import { useSettingsStore } from './stores/settings'
import CatalogView from './views/CatalogView.vue'
import LogsView from './views/LogsView.vue'
import ServicesView from './views/ServicesView.vue'
import SettingsView from './views/SettingsView.vue'

const appStore = useAppStore()
const settingsStore = useSettingsStore()
const instancesStore = useInstancesStore()
const groupsStore = useGroupsStore()
const catalogStore = useCatalogStore()
const logsStore = useLogsStore()

const rememberCloseChoice = ref(false)
const closeRunningCount = ref(0)
const stoppingAll = ref(false)
const currentTheme = computed(() => (appStore.effectiveDark ? darkTheme : null))

function renderIcon(icon: Component) {
  return () => h(NIcon, null, { default: () => h(icon) })
}

const menuOptions: MenuOption[] = [
  { label: '服务管理', key: 'services', icon: renderIcon(ServerOutline) },
  { label: '软件仓库', key: 'catalog', icon: renderIcon(CloudDownloadOutline) },
  { label: '运行日志', key: 'logs', icon: renderIcon(TerminalOutline) },
  { label: '设置中心', key: 'settings', icon: renderIcon(SettingsOutline) },
]

const navTitles: Record<NavKey, string> = {
  services: '服务管理 · 主面板',
  catalog: '软件仓库 · 下载与导入',
  logs: '运行日志 · 实时监控',
  settings: '设置中心 · 路径与偏好',
}

async function handleToggleQuickTheme() {
  const cur = settingsStore.current
  const nextTheme = appStore.effectiveDark ? 'light' : 'dark'
  if (cur) {
    await settingsStore.saveSettings({
      schemaVersion: cur.schemaVersion,
      defaultInstallDir: cur.defaultInstallDir,
      defaultBackupDir: cur.defaultBackupDir,
      closeBehavior: cur.closeBehavior,
      theme: nextTheme,
      proxy: cur.proxy,
      catalogSourceUrl: cur.catalogSourceUrl,
      autoCheckPortBeforeStart: cur.autoCheckPortBeforeStart,
    })
  }
}

async function handleStopAll() {
  stoppingAll.value = true
  try {
    await instancesStore.stopAllInstances()
  } finally {
    stoppingAll.value = false
  }
}

async function handleCloseChoice(action: 'minimize_tray' | 'stop_and_quit') {
  if (rememberCloseChoice.value && settingsStore.current) {
    const cur = settingsStore.current
    await settingsStore.saveSettings({
      schemaVersion: cur.schemaVersion,
      defaultInstallDir: cur.defaultInstallDir,
      defaultBackupDir: cur.defaultBackupDir,
      closeBehavior: action,
      theme: cur.theme,
      proxy: cur.proxy,
      catalogSourceUrl: cur.catalogSourceUrl,
      autoCheckPortBeforeStart: cur.autoCheckPortBeforeStart,
    })
  }
  rememberCloseChoice.value = false
  if (action === 'minimize_tray') {
    await appStore.hideToTray()
  } else {
    await appStore.quitApp()
  }
}

onMounted(async () => {
  const media = window.matchMedia('(prefers-color-scheme: dark)')
  media.addEventListener('change', (ev) => {
    appStore.systemPrefersDark = ev.matches
  })

  await Promise.all([
    appStore.loadAppInfo(),
    settingsStore.loadSettings(),
    instancesStore.loadInstances(),
    groupsStore.loadGroups(),
    catalogStore.loadCatalog(),
  ])

  Events.On('app:close-requested', (ev: { data: number }) => {
    closeRunningCount.value = typeof ev.data === 'number' ? ev.data : instancesStore.runningCount
    rememberCloseChoice.value = false
    appStore.showCloseModal = true
  })

  Events.On('instance:status', (ev: { data: RuntimeState }) => {
    if (ev?.data) {
      instancesStore.applyRuntimeState(ev.data)
      void groupsStore.loadGroups()
    }
  })

  Events.On('instance:log', (ev: { data: LogBatchPayload }) => {
    if (ev?.data) {
      logsStore.appendBatch(ev.data)
    }
  })

  Events.On('download:progress', (ev: { data: ProgressEvent }) => {
    if (ev?.data) {
      catalogStore.applyProgress(ev.data)
    }
  })
})
</script>

<template>
  <n-config-provider :theme="currentTheme" :locale="zhCN" :date-locale="dateZhCN">
    <n-message-provider>
      <n-global-style />
      <n-layout has-sider style="height: 100vh">
        <n-layout-sider
          bordered
          :width="216"
          content-style="display: flex; flex-direction: column; height: 100%; padding: 14px 10px; box-sizing: border-box;"
        >
          <div style="padding: 6px 10px 16px">
            <n-space align="center" justify="space-between">
              <span style="font-size: 16px; font-weight: 700; letter-spacing: 0.3px">DataManager</span>
              <n-tag size="small" type="success" :bordered="false">绿色版</n-tag>
            </n-space>
            <n-text depth="3" style="font-size: 12px; display: block; margin-top: 4px">
              MySQL & Redis 便携管家
            </n-text>
          </div>

          <n-menu v-model:value="appStore.activeNav" :options="menuOptions" style="flex: 1" />

          <n-space vertical :size="8" style="padding: 8px 6px 0">
            <n-button block secondary size="small" @click="handleToggleQuickTheme">
              <template #icon>
                <n-icon>
                  <SunnyOutline v-if="appStore.effectiveDark" />
                  <MoonOutline v-else />
                </n-icon>
              </template>
              {{ appStore.effectiveDark ? '切换浅色模式' : '切换深色模式' }}
            </n-button>
            <n-button block secondary size="small" @click="appStore.hideToTray">
              隐藏到系统托盘
            </n-button>
            <n-button block tertiary type="error" size="small" @click="appStore.quitApp">
              <template #icon>
                <n-icon><PowerOutline /></n-icon>
              </template>
              停止服务并退出
            </n-button>
          </n-space>
        </n-layout-sider>

        <n-layout content-style="display: flex; flex-direction: column; height: 100vh">
          <n-layout-header
            bordered
            style="height: 54px; padding: 0 20px; display: flex; align-items: center; justify-content: space-between; flex-shrink: 0"
          >
            <n-space align="center" :size="12">
              <span style="font-size: 15px; font-weight: 600">
                {{ navTitles[appStore.activeNav] }}
              </span>
              <n-tag size="small" :bordered="false" type="info">
                {{ appStore.appInfo?.version || '0.1.0-m2' }}
              </n-tag>
            </n-space>

            <n-space align="center" :size="8">
              <n-tag
                size="small"
                :bordered="false"
                :type="instancesStore.runningCount > 0 ? 'success' : 'default'"
              >
                {{ instancesStore.items.length }} 个实例 · {{ instancesStore.runningCount }} 运行中
              </n-tag>
              <n-button
                v-if="instancesStore.runningCount > 0"
                size="small"
                type="error"
                secondary
                :loading="stoppingAll"
                @click="handleStopAll"
              >
                <template #icon><n-icon><StopOutline /></n-icon></template>
                全部停止
              </n-button>
              <n-button size="small" secondary @click="appStore.openDirectory()">
                <template #icon>
                  <n-icon><FolderOpenOutline /></n-icon>
                </template>
                打开软件目录
              </n-button>
            </n-space>
          </n-layout-header>

          <n-layout-content content-style="padding: 20px; overflow-y: auto">
            <ServicesView v-if="appStore.activeNav === 'services'" />

            <CatalogView v-else-if="appStore.activeNav === 'catalog'" />

            <LogsView v-else-if="appStore.activeNav === 'logs'" />

            <SettingsView v-else-if="appStore.activeNav === 'settings'" />
          </n-layout-content>
        </n-layout>
      </n-layout>

      <n-modal
        v-model:show="appStore.showCloseModal"
        preset="card"
        title="关闭主窗口"
        style="width: 440px; max-width: 90vw"
      >
        <n-space vertical :size="12">
          <n-alert v-if="closeRunningCount > 0" type="warning">
            当前仍有 {{ closeRunningCount }} 个服务正在运行。若直接退出程序，DataManager 会先优雅停止全部服务以保护数据安全。
          </n-alert>
          <n-text>你希望将 DataManager 最小化到右下角系统托盘继续运行服务，还是彻底退出？</n-text>
          <n-checkbox v-model:checked="rememberCloseChoice">
            记住我的选择（可在“设置中心”随时更改）
          </n-checkbox>
        </n-space>
        <template #footer>
          <n-space justify="end">
            <n-button secondary @click="handleCloseChoice('minimize_tray')">最小化到托盘</n-button>
            <n-button type="error" @click="handleCloseChoice('stop_and_quit')">
              {{ closeRunningCount > 0 ? '停止服务并退出' : '退出程序' }}
            </n-button>
          </n-space>
        </template>
      </n-modal>
    </n-message-provider>
  </n-config-provider>
</template>
