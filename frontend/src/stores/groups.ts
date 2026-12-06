import { defineStore } from 'pinia'
import { ref } from 'vue'
import * as GroupService from '../../bindings/datamanager/internal/service/groupservice'
import type {
  EnvTerminalInfo,
  GroupBatchResult,
  SaveGroupRequest,
  ServiceGroupView,
} from '../../bindings/datamanager/internal/service/models'
import { useInstancesStore } from './instances'

export const useGroupsStore = defineStore('groups', () => {
  const items = ref<ServiceGroupView[]>([])
  const loading = ref(false)
  const busyGroupId = ref('')
  const error = ref('')

  async function loadGroups() {
    loading.value = true
    error.value = ''
    try {
      const list = await GroupService.ListGroups()
      items.value = list ?? []
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
    } finally {
      loading.value = false
    }
  }

  async function saveGroup(req: SaveGroupRequest): Promise<ServiceGroupView> {
    const saved = await GroupService.SaveGroup(req)
    await loadGroups()
    return saved
  }

  async function deleteGroup(id: string) {
    await GroupService.DeleteGroup(id)
    await loadGroups()
  }

  async function startGroup(id: string): Promise<GroupBatchResult> {
    busyGroupId.value = id
    try {
      const res = await GroupService.StartGroup(id)
      const instancesStore = useInstancesStore()
      await Promise.all([instancesStore.loadInstances(), loadGroups()])
      return res
    } finally {
      busyGroupId.value = ''
    }
  }

  async function stopGroup(id: string): Promise<GroupBatchResult> {
    busyGroupId.value = id
    try {
      const res = await GroupService.StopGroup(id)
      const instancesStore = useInstancesStore()
      await Promise.all([instancesStore.loadInstances(), loadGroups()])
      return res
    } finally {
      busyGroupId.value = ''
    }
  }

  async function openEnvTerminal(id: string, shell = 'powershell', customWorkDir = '') {
    await GroupService.OpenGroupEnvTerminal(id, shell, customWorkDir)
  }

  async function getEnvTerminalInfo(id: string): Promise<EnvTerminalInfo> {
    return GroupService.GetGroupEnvTerminalInfo(id)
  }

  async function buildGroupEnvSnippet(id: string): Promise<string> {
    return GroupService.BuildGroupEnvSnippet(id)
  }

  return {
    items,
    loading,
    busyGroupId,
    error,
    loadGroups,
    saveGroup,
    deleteGroup,
    startGroup,
    stopGroup,
    openEnvTerminal,
    getEnvTerminalInfo,
    buildGroupEnvSnippet,
  }
})
