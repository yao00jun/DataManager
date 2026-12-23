<script setup lang="ts">
import { computed, h, onMounted, onUnmounted, ref, type Component } from 'vue'
import {
  NAlert,
  NButton,
  NCheckbox,
  NConfigProvider,
  NGlobalStyle,
  NIcon,
  NMenu,
  NMessageProvider,
  NModal,
  NPopover,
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
  ColorPaletteOutline,
  FolderOpenOutline,
  MoonOutline,
  PowerOutline,
  SearchOutline,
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
import ThemeGallery from './components/ThemeGallery.vue'
import CommandPaletteModal from './components/CommandPaletteModal.vue'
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
  const id = appStore.activePreset.id
  let nextTheme: string
  if (id === 'islands-dark') nextTheme = 'islands-light'
  else if (id === 'islands-light') nextTheme = 'islands-dark'
  else if (id === 'catppuccin-mocha') nextTheme = 'catppuccin-latte'
  else if (id === 'catppuccin-latte') nextTheme = 'catppuccin-mocha'
  else nextTheme = appStore.effectiveDark ? 'fluent-light' : 'fluent-dark'
  try {
    await settingsStore.patchSettings({ theme: nextTheme })
  } catch (err) {
    console.error('toggle theme failed:', err)
  }
}

async function handleStopAll() {
  stoppingAll.value = true
  try {
    await instancesStore.stopAllInstances()
  } catch (err) {
    console.error('stop all instances failed:', err)
  } finally {
    stoppingAll.value = false
  }
}

async function handleCloseChoice(action: 'minimize_tray' | 'stop_and_quit') {
  try {
    if (rememberCloseChoice.value) {
      await settingsStore.patchSettings({ closeBehavior: action })
    }
    rememberCloseChoice.value = false
    if (action === 'minimize_tray') {
      await appStore.hideToTray()
    } else {
      await appStore.quitApp()
    }
  } catch (err) {
    console.error('close action failed:', err)
  }
}

function handleGlobalKeydown(ev: KeyboardEvent) {
  if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === 'k') {
    ev.preventDefault()
    appStore.showCommandPalette = !appStore.showCommandPalette
  }
}

const cleanupFns: Array<() => void> = []

onMounted(async () => {
  window.addEventListener('keydown', handleGlobalKeydown)
  const media = window.matchMedia('(prefers-color-scheme: dark)')
  const handleMediaChange = (ev: MediaQueryListEvent) => {
    appStore.systemPrefersDark = ev.matches
  }
  media.addEventListener('change', handleMediaChange)
  cleanupFns.push(() => media.removeEventListener('change', handleMediaChange))

  cleanupFns.push(
    Events.On('app:close-requested', (ev: { data: number }) => {
      closeRunningCount.value = typeof ev.data === 'number' ? ev.data : instancesStore.runningCount
      rememberCloseChoice.value = false
      appStore.showCloseModal = true
    }),
    Events.On('instance:status', (ev: { data: RuntimeState }) => {
      if (ev?.data) {
        instancesStore.applyRuntimeState(ev.data)
        void groupsStore.loadGroups()
      }
    }),
    Events.On('instance:log', (ev: { data: LogBatchPayload }) => {
      if (ev?.data) {
        logsStore.appendBatch(ev.data)
      }
    }),
    Events.On('download:progress', (ev: { data: ProgressEvent }) => {
      if (ev?.data) {
        catalogStore.applyProgress(ev.data)
      }
    })
  )

  await Promise.all([
    appStore.loadAppInfo(),
    settingsStore.loadSettings(),
    instancesStore.loadInstances(),
    groupsStore.loadGroups(),
    catalogStore.loadCatalog(),
  ])
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleGlobalKeydown)
  while (cleanupFns.length > 0) {
    const fn = cleanupFns.pop()
    fn?.()
  }
})
</script>

<template>
  <n-config-provider
    :theme="currentTheme"
    :theme-overrides="appStore.themeBundle.naiveOverrides"
    :locale="zhCN"
    :date-locale="dateZhCN"
  >
    <n-message-provider>
      <n-global-style />
      <div class="dm-shell">
        <aside class="dm-island dm-sider-island">
          <div style="padding: 4px 8px 14px">
            <n-space align="center" :size="10">
              <div class="dm-brand-mark">DM</div>
              <div style="min-width: 0; flex: 1">
                <n-space align="center" justify="space-between" :size="4">
                  <span style="font-size: 15px; font-weight: 700; letter-spacing: 0.2px">DataManager</span>
                  <n-tag size="tiny" type="success" :bordered="false">绿色版</n-tag>
                </n-space>
                <n-text depth="3" style="font-size: 11px; display: block; margin-top: 2px">
                  9 引擎便携服务管家
                </n-text>
              </div>
            </n-space>
          </div>

          <n-menu v-model:value="appStore.activeNav" :options="menuOptions" style="flex: 1" />

          <n-space vertical :size="8" style="padding: 8px 4px 0">
            <n-button block secondary size="small" @click="handleToggleQuickTheme">
              <template #icon>
                <n-icon>
                  <SunnyOutline v-if="appStore.effectiveDark" />
                  <MoonOutline v-else />
                </n-icon>
              </template>
              {{ appStore.effectiveDark ? '切换浅色外观' : '切换深色外观' }}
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
        </aside>

        <div class="dm-main-column">
          <header class="dm-island dm-header-island">
            <n-space align="center" :size="10">
              <span style="font-size: 15px; font-weight: 600">
                {{ navTitles[appStore.activeNav] }}
              </span>
              <n-tag size="small" :bordered="false" type="info">
                v{{ appStore.appInfo?.version || '1.2.0' }}
              </n-tag>
            </n-space>

            <n-space align="center" :size="8">
              <n-tag
                size="small"
                :bordered="false"
                class="dm-metric-num"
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
              <n-button size="small" secondary @click="appStore.showCommandPalette = true">
                <template #icon><n-icon><SearchOutline /></n-icon></template>
                快捷命令 Ctrl+K
              </n-button>
              <n-popover trigger="click" placement="bottom-end" style="width: 420px; max-width: 92vw">
                <template #trigger>
                  <n-button size="small" secondary>
                    <template #icon>
                      <n-icon><ColorPaletteOutline /></n-icon>
                    </template>
                    {{ appStore.activePreset.name }}
                  </n-button>
                </template>
                <ThemeGallery compact />
              </n-popover>
              <n-button size="small" secondary @click="appStore.openDirectory()">
                <template #icon>
                  <n-icon><FolderOpenOutline /></n-icon>
                </template>
                打开软件目录
              </n-button>
            </n-space>
          </header>

          <main class="dm-island dm-workspace-island">
            <ServicesView v-if="appStore.activeNav === 'services'" />

            <CatalogView v-else-if="appStore.activeNav === 'catalog'" />

            <LogsView v-else-if="appStore.activeNav === 'logs'" />

            <SettingsView v-else-if="appStore.activeNav === 'settings'" />
          </main>
        </div>
      </div>

      <CommandPaletteModal v-model:show="appStore.showCommandPalette" />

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
