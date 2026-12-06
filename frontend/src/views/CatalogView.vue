<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NCard,
  NGi,
  NGrid,
  NIcon,
  NProgress,
  NRadioButton,
  NRadioGroup,
  NSpace,
  NTag,
  NText,
  useMessage,
} from 'naive-ui'
import {
  AddOutline,
  CloseOutline,
  CloudDownloadOutline,
  RefreshOutline,
  ServerOutline,
} from '@vicons/ionicons5'
import type { CatalogItemView } from '../../bindings/datamanager/internal/service/models'
import { useAppStore } from '../stores/app'
import { useCatalogStore } from '../stores/catalog'
import { useSettingsStore } from '../stores/settings'
import {
  ENGINE_CATEGORY_OPTIONS,
  type EngineCategoryKey,
  type EngineFilterKey,
  engineMeta,
  getEngineOptionsForCategory,
  isDatabaseEngine,
  isWebEngine,
} from '../utils/engine'
import ImportLocalModal from '../components/ImportLocalModal.vue'
import InstallPackageModal from '../components/InstallPackageModal.vue'

const message = useMessage()
const appStore = useAppStore()
const catalogStore = useCatalogStore()
const settingsStore = useSettingsStore()

const categoryFilter = ref<EngineCategoryKey>('all')
const engineFilter = ref<EngineFilterKey>('all')
const showInstallModal = ref(false)
const showImportModal = ref(false)
const selectedItem = ref<CatalogItemView | null>(null)

const visibleEngineOptions = computed(() => getEngineOptionsForCategory(categoryFilter.value))

watch(categoryFilter, () => {
  const validValues = new Set(visibleEngineOptions.value.map((x) => x.value))
  if (!validValues.has(engineFilter.value)) {
    engineFilter.value = 'all'
  }
})

const filteredItems = computed(() => {
  return catalogStore.items.filter((x) => {
    if (categoryFilter.value === 'web' && !isWebEngine(x.engine)) return false
    if (categoryFilter.value === 'database' && !isDatabaseEngine(x.engine)) return false
    if (engineFilter.value !== 'all' && x.engine !== engineFilter.value) return false
    return true
  })
})

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  const mb = bytes / (1024 * 1024)
  if (mb >= 1) return `${mb.toFixed(1)} MB`
  return `${(bytes / 1024).toFixed(0)} KB`
}

function stageLabel(stage: string): { text: string; type: 'info' | 'success' | 'warning' | 'error' | 'default' } {
  switch (stage) {
    case 'downloading':
      return { text: '下载中', type: 'info' }
    case 'verifying':
      return { text: '校验中', type: 'info' }
    case 'extracting':
      return { text: '解压中', type: 'warning' }
    case 'registering':
      return { text: '注册中', type: 'info' }
    case 'completed':
      return { text: '安装完成', type: 'success' }
    case 'cancelled':
      return { text: '已取消', type: 'default' }
    case 'failed':
      return { text: '失败', type: 'error' }
    default:
      return { text: stage, type: 'default' }
  }
}

function openInstall(pkg: CatalogItemView) {
  selectedItem.value = pkg
  showInstallModal.value = true
}

async function handleRefresh() {
  try {
    await catalogStore.refreshCatalog()
    message.success('软件清单已刷新')
  } catch (err) {
    message.error(`刷新失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleProbeMirrors() {
  try {
    const list = await catalogStore.probeMirrors()
    const okCount = list.filter((x) => x.reachable).length
    message.success(`源站测速完成：${okCount} / ${list.length} 个下载源当前可达`)
  } catch (err) {
    message.error(`源站测速失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleCancelTask(taskId: string) {
  try {
    await catalogStore.cancelInstall(taskId)
    message.info('正在取消任务...')
  } catch (err) {
    message.error(`取消失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}
</script>

<template>
  <n-space vertical :size="16">
    <n-card size="small">
      <n-space align="center" justify="space-between" wrap>
        <n-space vertical :size="8">
          <n-space align="center" :size="10" wrap>
            <n-radio-group v-model:value="categoryFilter" size="small">
              <n-radio-button
                v-for="cat in ENGINE_CATEGORY_OPTIONS"
                :key="cat.value"
                :value="cat.value"
              >
                {{ cat.label }}
              </n-radio-button>
            </n-radio-group>
            <n-text depth="3" style="font-size: 12px">
              默认存放：<n-text code>{{ settingsStore.current?.resolvedDefaultInstallDir || '-' }}</n-text>
              （每次安装均可改到其他盘符）
            </n-text>
          </n-space>

          <n-radio-group v-model:value="engineFilter" size="small">
            <n-radio-button
              v-for="opt in visibleEngineOptions"
              :key="opt.value"
              :value="opt.value"
            >
              {{ opt.label }}
            </n-radio-button>
          </n-radio-group>
        </n-space>

        <n-space :size="8">
          <n-button size="small" secondary :loading="catalogStore.probingMirrors" @click="handleProbeMirrors">
            源站测速
          </n-button>
          <n-button size="small" secondary :loading="catalogStore.refreshing" @click="handleRefresh">
            <template #icon><n-icon><RefreshOutline /></n-icon></template>
            刷新清单
          </n-button>
          <n-button size="small" secondary @click="showImportModal = true">
            <template #icon><n-icon><AddOutline /></n-icon></template>
            导入本地目录
          </n-button>
        </n-space>
      </n-space>
    </n-card>

    <n-card v-if="catalogStore.taskList.length > 0" title="下载与安装任务" size="small">
      <n-space vertical :size="12">
        <div
          v-for="task in catalogStore.taskList"
          :key="task.taskId"
          class="dm-surface-tile"
          style="padding: 10px 12px"
        >
          <n-space align="center" justify="space-between" style="margin-bottom: 6px">
            <n-space align="center" :size="8">
              <span style="font-weight: 600">{{ task.name }}</span>
              <n-tag size="tiny" :type="stageLabel(task.stage).type" :bordered="false">
                {{ stageLabel(task.stage).text }}
              </n-tag>
              <n-text depth="3" style="font-size: 12px">
                <n-text code>{{ task.installDir }}</n-text>
              </n-text>
            </n-space>

            <n-space align="center" :size="8">
              <n-text v-if="task.stage === 'downloading'" depth="3" style="font-size: 12px">
                {{ formatBytes(task.downloaded) }} / {{ formatBytes(task.totalBytes) }}
                <template v-if="task.speedBytes > 0"> · {{ formatBytes(task.speedBytes) }}/s</template>
              </n-text>
              <n-button
                v-if="task.stage === 'downloading' || task.stage === 'extracting'"
                size="tiny"
                tertiary
                type="error"
                @click="handleCancelTask(task.taskId)"
              >
                <template #icon><n-icon><CloseOutline /></n-icon></template>
                取消
              </n-button>
              <n-button
                v-else-if="task.stage === 'completed'"
                size="tiny"
                type="primary"
                @click="appStore.activeNav = 'services'"
              >
                <template #icon><n-icon><ServerOutline /></n-icon></template>
                去服务管理启动
              </n-button>
              <n-button
                v-else
                size="tiny"
                secondary
                @click="catalogStore.dismissTask(task.taskId)"
              >
                清除记录
              </n-button>
            </n-space>
          </n-space>

          <n-progress
            type="line"
            :percentage="Number(task.percent.toFixed(1))"
            :status="task.stage === 'failed' ? 'error' : task.stage === 'completed' ? 'success' : 'default'"
            :processing="task.stage === 'downloading' || task.stage === 'extracting'"
            :height="8"
          />

          <n-text
            v-if="task.error || task.message"
            :type="task.stage === 'failed' ? 'error' : 'default'"
            depth="3"
            style="font-size: 12px; display: block; margin-top: 4px"
          >
            {{ task.error || task.message }}
          </n-text>
        </div>
      </n-space>
    </n-card>

    <n-alert v-if="catalogStore.error" type="error">
      {{ catalogStore.error }}
    </n-alert>

    <n-grid :cols="2" :x-gap="14" :y-gap="14" responsive="screen" item-responsive>
      <n-gi v-for="pkg in filteredItems" :key="pkg.id" span="2 m:1">
        <n-card size="small" style="height: 100%">
          <template #header>
            <n-space align="center" :size="8" wrap>
              <n-tag size="small" :type="engineMeta(pkg.engine).tagType">
                {{ engineMeta(pkg.engine).label }}
              </n-tag>
              <span style="font-weight: 600">{{ pkg.displayName }}</span>
              <n-tag v-if="pkg.recommended" size="tiny" type="success" :bordered="false">
                推荐
              </n-tag>
            </n-space>
          </template>

          <template #header-extra>
            <n-space align="center" :size="6">
              <n-tag
                v-if="catalogStore.mirrorProbes[pkg.id]"
                size="tiny"
                :bordered="false"
                class="dm-metric-num"
                :type="
                  !catalogStore.mirrorProbes[pkg.id].reachable
                    ? 'error'
                    : catalogStore.mirrorProbes[pkg.id].latencyMs < 600
                      ? 'success'
                      : 'warning'
                "
              >
                {{
                  catalogStore.mirrorProbes[pkg.id].reachable
                    ? `${catalogStore.mirrorProbes[pkg.id].latencyMs} ms`
                    : '不可达'
                }}
              </n-tag>
              <n-tag size="tiny" :bordered="false">
                {{ formatBytes(pkg.sizeBytes) }}
              </n-tag>
            </n-space>
          </template>

          <n-space vertical :size="12" justify="space-between" style="height: 100%">
            <n-text depth="2" style="font-size: 13px; line-height: 1.55">
              {{ pkg.description }}
            </n-text>

            <n-space align="center" justify="space-between">
              <n-space align="center" :size="6">
                <n-tag size="tiny" :bordered="false">默认端口 {{ pkg.defaultPort }}</n-tag>
                <n-tag v-if="pkg.installedCount > 0" size="tiny" type="info" :bordered="false">
                  已装 {{ pkg.installedCount }} 个
                </n-tag>
              </n-space>

              <n-button size="small" type="primary" @click="openInstall(pkg)">
                <template #icon><n-icon><CloudDownloadOutline /></n-icon></template>
                下载安装（可选路径）
              </n-button>
            </n-space>
          </n-space>
        </n-card>
      </n-gi>
    </n-grid>

    <InstallPackageModal v-model:show="showInstallModal" :item="selectedItem" />
    <ImportLocalModal v-model:show="showImportModal" />
  </n-space>
</template>
