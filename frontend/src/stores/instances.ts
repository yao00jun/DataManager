import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import * as InstanceService from '../../bindings/datamanager/internal/service/instanceservice'
import type { DetectedInstall, FormConfig } from '../../bindings/datamanager/internal/adapter/models'
import type { InstanceView } from '../../bindings/datamanager/internal/config/models'
import type { RuntimeState } from '../../bindings/datamanager/internal/process/models'
import type {
  EnvTerminalInfo,
  ImportLocalRequest,
  InstanceConfigBundle,
  UpdateInstanceRequest,
} from '../../bindings/datamanager/internal/service/models'

export const useInstancesStore = defineStore('instances', () => {
  const items = ref<InstanceView[]>([])
  const loading = ref(false)
  const error = ref('')
  const busyIds = ref<Record<string, boolean>>({})

  const runningCount = computed(
    () =>
      items.value.filter(
        (x) => x.status === 'running' || x.status === 'starting' || x.status === 'stopping'
      ).length
  )

  async function loadInstances() {
    loading.value = true
    error.value = ''
    try {
      const list = await InstanceService.ListInstances()
      items.value = list ?? []
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
    } finally {
      loading.value = false
    }
  }

  function applyRuntimeState(st: RuntimeState) {
    const idx = items.value.findIndex((item) => item.id === st.instanceId)
    if (idx === -1) return
    items.value[idx] = {
      ...items.value[idx],
      status: st.status,
      pid: st.pid,
      startedAt: st.startedAt,
      lastError: st.lastError,
    }
  }

  function replaceItem(updated: InstanceView) {
    const idx = items.value.findIndex((item) => item.id === updated.id)
    if (idx >= 0) {
      items.value[idx] = updated
    } else {
      items.value.push(updated)
    }
  }

  async function startInstance(id: string): Promise<InstanceView> {
    busyIds.value[id] = true
    try {
      const updated = await InstanceService.StartInstance(id)
      replaceItem(updated)
      return updated
    } finally {
      delete busyIds.value[id]
      await loadInstances()
    }
  }

  async function stopInstance(id: string): Promise<InstanceView> {
    busyIds.value[id] = true
    try {
      const updated = await InstanceService.StopInstance(id)
      replaceItem(updated)
      return updated
    } finally {
      delete busyIds.value[id]
      await loadInstances()
    }
  }

  async function restartInstance(id: string): Promise<InstanceView> {
    busyIds.value[id] = true
    try {
      const updated = await InstanceService.RestartInstance(id)
      replaceItem(updated)
      return updated
    } finally {
      delete busyIds.value[id]
      await loadInstances()
    }
  }

  async function stopAllInstances() {
    await InstanceService.StopAllInstances()
    await loadInstances()
  }

  async function inspectLocalDirectory(
    dirPath: string,
    preferredEngine = 'auto'
  ): Promise<DetectedInstall> {
    return InstanceService.InspectLocalDirectory(dirPath, preferredEngine)
  }

  async function importLocalInstance(req: ImportLocalRequest): Promise<InstanceView> {
    const created = await InstanceService.ImportLocalInstance(req)
    await loadInstances()
    return created
  }

  async function updateInstance(req: UpdateInstanceRequest): Promise<InstanceView> {
    const updated = await InstanceService.UpdateInstance(req)
    await loadInstances()
    return updated
  }

  async function removeInstance(id: string, deleteFiles = false) {
    await InstanceService.RemoveInstance(id, deleteFiles)
    await loadInstances()
  }

  async function openTerminal(id: string) {
    await InstanceService.OpenInstanceTerminal(id)
  }

  async function openEnvTerminal(id: string, shell = 'cmd', customWorkDir = '') {
    await InstanceService.OpenInstanceEnvTerminal(id, shell, customWorkDir)
  }

  async function getEnvTerminalInfo(id: string): Promise<EnvTerminalInfo> {
    return InstanceService.GetInstanceEnvTerminalInfo(id)
  }

  async function openClientCLI(id: string) {
    await InstanceService.OpenInstanceClientCLI(id)
  }

  async function getInstanceConfig(id: string): Promise<InstanceConfigBundle> {
    return InstanceService.GetInstanceConfig(id)
  }

  async function saveInstanceFormConfig(id: string, form: FormConfig): Promise<InstanceView> {
    const updated = await InstanceService.SaveInstanceFormConfig(id, form)
    replaceItem(updated)
    return updated
  }

  async function saveInstanceRawConfig(id: string, rawContent: string): Promise<InstanceView> {
    const updated = await InstanceService.SaveInstanceRawConfig(id, rawContent)
    replaceItem(updated)
    return updated
  }

  return {
    items,
    loading,
    error,
    busyIds,
    runningCount,
    loadInstances,
    applyRuntimeState,
    startInstance,
    stopInstance,
    restartInstance,
    stopAllInstances,
    inspectLocalDirectory,
    importLocalInstance,
    updateInstance,
    removeInstance,
    openTerminal,
    openEnvTerminal,
    getEnvTerminalInfo,
    openClientCLI,
    getInstanceConfig,
    saveInstanceFormConfig,
    saveInstanceRawConfig,
  }
})
