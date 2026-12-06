import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import * as InstanceService from '../../bindings/datamanager/internal/service/instanceservice'
import * as BackupService from '../../bindings/datamanager/internal/service/backupservice'
import type {
  ConnectionSnippets,
  DetectedInstall,
  FormConfig,
  MySQLDatabasesResult,
  PasswordResetResult,
} from '../../bindings/datamanager/internal/adapter/models'
import type { InstanceView } from '../../bindings/datamanager/internal/config/models'
import type { RuntimeState } from '../../bindings/datamanager/internal/process/models'
import type { ExternalClientInfo } from '../../bindings/datamanager/internal/winutil/models'
import type {
  CloneInstanceRequest,
  CreateDatabaseRequest,
  DropDatabaseRequest,
  EnvTerminalInfo,
  ExternalClientLaunchResult,
  ImportLocalRequest,
  InstanceConfigBundle,
  InstanceSnapshot,
  ResetPasswordRequest,
  UpdateInstanceRequest,
} from '../../bindings/datamanager/internal/service/models'

export const useInstancesStore = defineStore('instances', () => {
  const items = ref<InstanceView[]>([])
  const externalClients = ref<ExternalClientInfo[]>([])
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

  async function getConnectionSnippets(id: string, dbName = ''): Promise<ConnectionSnippets> {
    return InstanceService.GetConnectionSnippets(id, dbName)
  }

  async function resetPassword(req: ResetPasswordRequest): Promise<PasswordResetResult> {
    const res = await InstanceService.ResetPassword(req)
    await loadInstances()
    return res
  }

  async function createDatabase(req: CreateDatabaseRequest): Promise<void> {
    await InstanceService.CreateDatabase(req)
  }

  async function dropDatabase(req: DropDatabaseRequest): Promise<void> {
    await InstanceService.DropDatabase(req)
  }

  async function listDatabases(id: string, password = ''): Promise<MySQLDatabasesResult> {
    return BackupService.ListMySQLDatabases(id, password)
  }

  async function cloneInstance(req: CloneInstanceRequest): Promise<InstanceView> {
    const created = await InstanceService.CloneInstance(req)
    await loadInstances()
    return created
  }

  async function createSnapshot(instanceId: string, label: string): Promise<InstanceSnapshot> {
    return InstanceService.CreateSnapshot(instanceId, label)
  }

  async function listSnapshots(instanceId: string): Promise<InstanceSnapshot[]> {
    const list = await InstanceService.ListSnapshots(instanceId)
    return list ?? []
  }

  async function restoreSnapshot(instanceId: string, snapshotId: string): Promise<void> {
    await InstanceService.RestoreSnapshot(instanceId, snapshotId)
    await loadInstances()
  }

  async function deleteSnapshot(instanceId: string, snapshotId: string): Promise<void> {
    await InstanceService.DeleteSnapshot(instanceId, snapshotId)
  }

  async function loadExternalClients(): Promise<ExternalClientInfo[]> {
    const list = await InstanceService.DetectExternalClients()
    externalClients.value = list ?? []
    return externalClients.value
  }

  async function openInExternalClient(
    instanceId: string,
    clientId: string
  ): Promise<ExternalClientLaunchResult> {
    return InstanceService.OpenInExternalClient(instanceId, clientId)
  }

  return {
    items,
    externalClients,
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
    getConnectionSnippets,
    resetPassword,
    createDatabase,
    dropDatabase,
    listDatabases,
    cloneInstance,
    createSnapshot,
    listSnapshots,
    restoreSnapshot,
    deleteSnapshot,
    loadExternalClients,
    openInExternalClient,
  }
})
