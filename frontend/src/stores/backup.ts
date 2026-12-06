import { defineStore } from 'pinia'
import { ref } from 'vue'
import * as BackupService from '../../bindings/datamanager/internal/service/backupservice'
import type { BackupPolicy } from '../../bindings/datamanager/internal/config/models'
import type {
  BackupRecord,
  ExportMySQLRequest,
  RestoreMySQLRequest,
} from '../../bindings/datamanager/internal/service/models'

export interface MySQLDBQueryResult {
  userDatabases: string[]
  systemDatabases: string[]
}

export const useBackupStore = defineStore('backup', () => {
  const defaultDir = ref('')
  const files = ref<BackupRecord[]>([])
  const loadingFiles = ref(false)

  async function loadDefaultDir(): Promise<string> {
    defaultDir.value = await BackupService.DefaultBackupDir()
    return defaultDir.value
  }

  function clearFiles() {
    files.value = []
  }

  async function loadFiles(dirPath = '', instanceId = '') {
    loadingFiles.value = true
    try {
      const list = await BackupService.ListBackups(dirPath, instanceId)
      files.value = list ?? []
    } finally {
      loadingFiles.value = false
    }
  }

  async function getScopeName(instanceId: string): Promise<string> {
    return await BackupService.InstanceBackupScopeName(instanceId)
  }

  async function getEffectiveDir(dirPath: string, instanceId: string): Promise<string> {
    return await BackupService.EffectiveBackupDir(dirPath, instanceId)
  }

  async function listMySQLDatabases(
    instanceId: string,
    password = ''
  ): Promise<MySQLDBQueryResult> {
    const res = await BackupService.ListMySQLDatabases(instanceId, password)
    return {
      userDatabases: res?.userDatabases ?? [],
      systemDatabases: res?.systemDatabases ?? [],
    }
  }

  async function exportMySQL(req: ExportMySQLRequest): Promise<BackupRecord> {
    const rec = await BackupService.ExportMySQL(req)
    await loadFiles(req.outputDir, req.instanceId)
    return rec
  }

  async function restoreMySQL(req: RestoreMySQLRequest) {
    await BackupService.RestoreMySQL(req)
  }

  async function backupRedis(instanceId: string, outputDir = ''): Promise<BackupRecord> {
    const rec = await BackupService.BackupRedis(instanceId, outputDir)
    await loadFiles(outputDir, instanceId)
    return rec
  }

  async function backupDataZip(instanceId: string, outputDir = ''): Promise<BackupRecord> {
    const rec = await BackupService.BackupDataZip(instanceId, outputDir)
    await loadFiles(outputDir, instanceId)
    return rec
  }

  async function restoreDataZip(instanceId: string, filePath: string) {
    await BackupService.RestoreDataZip(instanceId, filePath)
  }

  async function getBackupPolicy(instanceId: string): Promise<BackupPolicy> {
    return BackupService.GetBackupPolicy(instanceId)
  }

  async function saveBackupPolicy(policy: BackupPolicy): Promise<BackupPolicy> {
    return BackupService.SaveBackupPolicy(policy)
  }

  async function runBackupNow(instanceId: string, outputDir = ''): Promise<BackupRecord> {
    const rec = await BackupService.RunBackupNow(instanceId, outputDir)
    await loadFiles(outputDir, instanceId)
    return rec
  }

  async function deleteBackupFile(filePath: string, currentDir = '', instanceId = '') {
    await BackupService.DeleteBackupFile(filePath)
    await loadFiles(currentDir, instanceId)
  }

  return {
    defaultDir,
    files,
    loadingFiles,
    loadDefaultDir,
    clearFiles,
    loadFiles,
    getScopeName,
    getEffectiveDir,
    listMySQLDatabases,
    exportMySQL,
    restoreMySQL,
    backupRedis,
    backupDataZip,
    restoreDataZip,
    getBackupPolicy,
    saveBackupPolicy,
    runBackupNow,
    deleteBackupFile,
  }
})
