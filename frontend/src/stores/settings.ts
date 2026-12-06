import { defineStore } from 'pinia'
import { ref } from 'vue'
import * as SettingsService from '../../bindings/datamanager/internal/service/settingsservice'
import type { SettingsView } from '../../bindings/datamanager/internal/service/models'
import type { PathValidation, Settings } from '../../bindings/datamanager/internal/config/models'

export const useSettingsStore = defineStore('settings', () => {
  const current = ref<SettingsView | null>(null)
  const loading = ref(false)
  const saving = ref(false)
  const error = ref('')

  async function loadSettings() {
    loading.value = true
    error.value = ''
    try {
      current.value = await SettingsService.GetSettings()
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
    } finally {
      loading.value = false
    }
  }

  async function saveSettings(next: Settings): Promise<SettingsView> {
    saving.value = true
    error.value = ''
    try {
      const saved = await SettingsService.SaveSettings(next)
      current.value = saved
      return saved
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      saving.value = false
    }
  }

  async function patchSettings(patch: Partial<Settings>): Promise<SettingsView | null> {
    if (!current.value) return null
    const cur = current.value
    return saveSettings({
      schemaVersion: cur.schemaVersion,
      defaultInstallDir: patch.defaultInstallDir ?? cur.defaultInstallDir,
      defaultBackupDir: patch.defaultBackupDir ?? cur.defaultBackupDir,
      closeBehavior: patch.closeBehavior ?? cur.closeBehavior,
      theme: patch.theme ?? cur.theme,
      themeAccent: patch.themeAccent !== undefined ? patch.themeAccent : cur.themeAccent,
      themeRadius: patch.themeRadius ?? cur.themeRadius,
      themeDensity: patch.themeDensity ?? cur.themeDensity,
      externalClients:
        patch.externalClients !== undefined ? patch.externalClients : cur.externalClients,
      javaHome: patch.javaHome !== undefined ? patch.javaHome : cur.javaHome,
      proxy: patch.proxy ?? cur.proxy,
      catalogSourceUrl: patch.catalogSourceUrl ?? cur.catalogSourceUrl,
      autoCheckPortBeforeStart:
        patch.autoCheckPortBeforeStart !== undefined
          ? patch.autoCheckPortBeforeStart
          : cur.autoCheckPortBeforeStart,
    })
  }

  async function resetSettings(): Promise<SettingsView> {
    saving.value = true
    error.value = ''
    try {
      const saved = await SettingsService.ResetSettings()
      current.value = saved
      return saved
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      saving.value = false
    }
  }

  async function validateDirectory(rawPath: string): Promise<PathValidation> {
    return SettingsService.ValidateDirectory(rawPath)
  }

  return {
    current,
    loading,
    saving,
    error,
    loadSettings,
    saveSettings,
    patchSettings,
    resetSettings,
    validateDirectory,
  }
})
