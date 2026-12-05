import { defineStore } from 'pinia'
import { ref } from 'vue'
import * as LogService from '../../bindings/datamanager/internal/service/logservice'
import type { LogBatchPayload, LogLine } from '../../bindings/datamanager/internal/process/models'

const MAX_LOG_LINES = 2000

export const useLogsStore = defineStore('logs', () => {
  const byInstance = ref<Record<string, LogLine[]>>({})
  const selectedInstanceId = ref('')

  async function loadLogs(instanceId: string) {
    if (!instanceId) return
    const list = await LogService.GetLogs(instanceId)
    byInstance.value[instanceId] = list ?? []
  }

  async function clearLogs(instanceId: string) {
    if (!instanceId) return
    await LogService.ClearLogs(instanceId)
    byInstance.value[instanceId] = []
  }

  function appendBatch(payload: LogBatchPayload) {
    if (!payload?.instanceId || !payload.lines?.length) return
    const existing = byInstance.value[payload.instanceId] ?? []
    const merged = existing.concat(payload.lines)
    if (merged.length > MAX_LOG_LINES) {
      byInstance.value[payload.instanceId] = merged.slice(merged.length - MAX_LOG_LINES)
    } else {
      byInstance.value[payload.instanceId] = merged
    }
  }

  return {
    byInstance,
    selectedInstanceId,
    loadLogs,
    clearLogs,
    appendBatch,
  }
})
