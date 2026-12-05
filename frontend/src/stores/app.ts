import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import * as AppService from '../../bindings/datamanager/internal/service/appservice'
import type { AppInfo } from '../../bindings/datamanager/internal/service/models'
import type { EnvCheckResult } from '../../bindings/datamanager/internal/winutil/models'
import { useSettingsStore } from './settings'

export type NavKey = 'services' | 'catalog' | 'logs' | 'settings'

export const useAppStore = defineStore('app', () => {
  const activeNav = ref<NavKey>('services')
  const appInfo = ref<AppInfo | null>(null)
  const envCheck = ref<EnvCheckResult | null>(null)
  const checkingEnv = ref(false)
  const loadingInfo = ref(false)
  const infoError = ref('')
  const showCloseModal = ref(false)
  const systemPrefersDark = ref(
    typeof window !== 'undefined' && window.matchMedia('(prefers-color-scheme: dark)').matches
  )

  const effectiveDark = computed(() => {
    const settingsStore = useSettingsStore()
    const theme = settingsStore.current?.theme ?? 'dark'
    if (theme === 'auto') {
      return systemPrefersDark.value
    }
    return theme === 'dark'
  })

  async function loadAppInfo() {
    loadingInfo.value = true
    infoError.value = ''
    try {
      appInfo.value = await AppService.GetAppInfo()
    } catch (err) {
      infoError.value = err instanceof Error ? err.message : String(err)
    } finally {
      loadingInfo.value = false
    }
  }

  async function pickDirectory(title: string, defaultDir = '') {
    return AppService.SelectDirectory(
      title,
      defaultDir || appInfo.value?.defaultServicesDir || appInfo.value?.appRoot || ''
    )
  }

  async function pickBackupFile(title: string, defaultDir = '') {
    return AppService.SelectBackupFile(
      title,
      defaultDir || appInfo.value?.appRoot || ''
    )
  }

  async function openDirectory(path?: string) {
    await AppService.OpenDirectory(path ?? appInfo.value?.appRoot ?? '')
  }

  async function hideToTray() {
    showCloseModal.value = false
    await AppService.HideToTray()
  }

  async function quitApp() {
    showCloseModal.value = false
    await AppService.QuitApp()
  }

  async function checkEnvironment() {
    checkingEnv.value = true
    try {
      envCheck.value = await AppService.CheckEnvironment()
    } finally {
      checkingEnv.value = false
    }
  }

  async function openExternalURL(url: string) {
    await AppService.OpenExternalURL(url)
  }

  return {
    activeNav,
    appInfo,
    envCheck,
    checkingEnv,
    loadingInfo,
    infoError,
    showCloseModal,
    systemPrefersDark,
    effectiveDark,
    loadAppInfo,
    pickDirectory,
    pickBackupFile,
    openDirectory,
    hideToTray,
    quitApp,
    checkEnvironment,
    openExternalURL,
  }
})
