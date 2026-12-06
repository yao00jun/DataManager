import { defineStore } from 'pinia'
import { computed, ref, watch } from 'vue'
import * as AppService from '../../bindings/datamanager/internal/service/appservice'
import type { AppInfo } from '../../bindings/datamanager/internal/service/models'
import type { EnvCheckResult, JDKInfo } from '../../bindings/datamanager/internal/winutil/models'
import {
  buildThemeBundle,
  normalizeThemeSetting,
  resolveThemePreset,
} from '../themes/presets'
import { useSettingsStore } from './settings'

export type NavKey = 'services' | 'catalog' | 'logs' | 'settings'

export const useAppStore = defineStore('app', () => {
  const activeNav = ref<NavKey>('services')
  const appInfo = ref<AppInfo | null>(null)
  const envCheck = ref<EnvCheckResult | null>(null)
  const checkingEnv = ref(false)
  const detectedJDKs = ref<JDKInfo[]>([])
  const detectingJDKs = ref(false)
  const loadingInfo = ref(false)
  const infoError = ref('')
  const showCloseModal = ref(false)
  const showCommandPalette = ref(false)
  const systemPrefersDark = ref(
    typeof window !== 'undefined' && window.matchMedia('(prefers-color-scheme: dark)').matches
  )

  const themeSetting = computed(() => {
    const settingsStore = useSettingsStore()
    return normalizeThemeSetting(settingsStore.current?.theme)
  })

  const activePreset = computed(() => {
    const settingsStore = useSettingsStore()
    return resolveThemePreset(settingsStore.current?.theme, systemPrefersDark.value)
  })

  const effectiveDark = computed(() => activePreset.value.isDark)

  const themeBundle = computed(() => {
    const settingsStore = useSettingsStore()
    return buildThemeBundle(activePreset.value, {
      accent: settingsStore.current?.themeAccent,
      radius: settingsStore.current?.themeRadius,
      density: settingsStore.current?.themeDensity,
    })
  })

  watch(
    [themeBundle, activePreset],
    ([bundle, preset]) => {
      if (typeof document === 'undefined') return
      const root = document.documentElement
      root.style.colorScheme = preset.isDark ? 'dark' : 'light'
      root.dataset.theme = preset.id
      root.dataset.themeMode = preset.isDark ? 'dark' : 'light'
      for (const [key, val] of Object.entries(bundle.cssVars)) {
        root.style.setProperty(key, val)
      }
    },
    { immediate: true }
  )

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

  async function pickExecutableFile(title: string, defaultDir = '') {
    return AppService.SelectExecutableFile(title, defaultDir)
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

  async function detectJavaJDKs(configuredJavaHome = '') {
    detectingJDKs.value = true
    try {
      const list = await AppService.DetectJavaJDKs(configuredJavaHome)
      detectedJDKs.value = list ?? []
      return detectedJDKs.value
    } finally {
      detectingJDKs.value = false
    }
  }

  return {
    activeNav,
    appInfo,
    envCheck,
    checkingEnv,
    detectedJDKs,
    detectingJDKs,
    loadingInfo,
    infoError,
    showCloseModal,
    showCommandPalette,
    systemPrefersDark,
    themeSetting,
    activePreset,
    effectiveDark,
    themeBundle,
    loadAppInfo,
    pickDirectory,
    pickBackupFile,
    pickExecutableFile,
    openDirectory,
    hideToTray,
    quitApp,
    checkEnvironment,
    openExternalURL,
    detectJavaJDKs,
  }
})
