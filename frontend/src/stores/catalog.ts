import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import * as CatalogService from '../../bindings/datamanager/internal/service/catalogservice'
import type { ProgressEvent } from '../../bindings/datamanager/internal/downloader/models'
import type {
  CatalogItemView,
  InstallPackageRequest,
  InstallPathSuggestion,
  MirrorProbeResult,
} from '../../bindings/datamanager/internal/service/models'
import { useInstancesStore } from './instances'

export const useCatalogStore = defineStore('catalog', () => {
  const items = ref<CatalogItemView[]>([])
  const tasks = ref<Record<string, ProgressEvent>>({})
  const mirrorProbes = ref<Record<string, MirrorProbeResult>>({})
  const loading = ref(false)
  const refreshing = ref(false)
  const probingMirrors = ref(false)
  const error = ref('')

  const taskList = computed(() =>
    Object.values(tasks.value).sort((a, b) => b.taskId.localeCompare(a.taskId))
  )

  const activeTaskCount = computed(
    () =>
      taskList.value.filter(
        (t) =>
          t.stage === 'downloading' ||
          t.stage === 'verifying' ||
          t.stage === 'extracting' ||
          t.stage === 'registering'
      ).length
  )

  async function loadCatalog() {
    loading.value = true
    error.value = ''
    try {
      const [list, currentTasks] = await Promise.all([
        CatalogService.ListCatalog(),
        CatalogService.ListTasks(),
      ])
      items.value = list ?? []
      for (const t of currentTasks ?? []) {
        tasks.value[t.taskId] = t
      }
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
    } finally {
      loading.value = false
    }
  }

  async function refreshCatalog() {
    refreshing.value = true
    error.value = ''
    try {
      const list = await CatalogService.RefreshCatalog()
      items.value = list ?? []
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      refreshing.value = false
    }
  }

  async function suggestInstallPaths(catalogId: string): Promise<InstallPathSuggestion> {
    return CatalogService.SuggestInstallPaths(catalogId)
  }

  async function startInstall(req: InstallPackageRequest): Promise<string> {
    return CatalogService.StartInstall(req)
  }

  async function cancelInstall(taskId: string) {
    await CatalogService.CancelInstall(taskId)
  }

  function applyProgress(ev: ProgressEvent) {
    if (!ev?.taskId) return
    tasks.value[ev.taskId] = ev
    if (ev.stage === 'completed') {
      const instancesStore = useInstancesStore()
      void instancesStore.loadInstances()
      void loadCatalog()
    }
  }

  function dismissTask(taskId: string) {
    delete tasks.value[taskId]
  }

  async function probeMirrors(): Promise<MirrorProbeResult[]> {
    probingMirrors.value = true
    try {
      const list = await CatalogService.ProbeCatalogMirrors()
      const nextMap: Record<string, MirrorProbeResult> = {}
      for (const item of list ?? []) {
        nextMap[item.catalogId] = item
      }
      mirrorProbes.value = nextMap
      return list ?? []
    } finally {
      probingMirrors.value = false
    }
  }

  return {
    items,
    tasks,
    taskList,
    activeTaskCount,
    mirrorProbes,
    loading,
    refreshing,
    probingMirrors,
    error,
    loadCatalog,
    refreshCatalog,
    suggestInstallPaths,
    startInstall,
    cancelInstall,
    applyProgress,
    dismissTask,
    probeMirrors,
  }
})
