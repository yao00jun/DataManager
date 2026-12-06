<script setup lang="ts">
import { computed, ref } from 'vue'
import {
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
} from 'naive-ui'
import {
  ChevronDownOutline,
  ChevronUpOutline,
  PauseOutline,
  PlayOutline,
  PulseOutline,
  RefreshOutline,
} from '@vicons/ionicons5'
import { useMetricsStore } from '../stores/metrics'
import { engineMeta } from '../utils/engine'

const metricsStore = useMetricsStore()
const expanded = ref(true)

function formatMemMB(mb: number): string {
  if (!mb || mb <= 0) return '0 MB'
  if (mb >= 1024) return `${(mb / 1024).toFixed(2)} GB`
  return `${mb.toFixed(1)} MB`
}

const maxInstanceMem = computed(() => {
  const list = instanceList.value
  let maxVal = 0
  for (const item of list) {
    if (item.memoryMb > maxVal) maxVal = item.memoryMb
  }
  return maxVal > 0 ? maxVal : 1
})

const instanceList = computed(() => metricsStore.snapshot?.instances ?? [])

function barColor(engine: string): string {
  switch (engine) {
    case 'mysql':
      return '#38bdf8'
    case 'mariadb':
      return '#14b8a6'
    case 'postgresql':
      return '#22c55e'
    case 'mongodb':
      return '#4ade80'
    case 'redis':
      return '#f87171'
    case 'minio':
      return '#f59e0b'
    case 'nginx':
      return '#10b981'
    case 'apache':
      return '#fb923c'
    case 'tomcat':
      return '#f43f5e'
    default:
      return '#94a3b8'
  }
}
</script>

<template>
  <n-card size="small">
    <n-space align="center" justify="space-between" wrap>
      <n-space align="center" :size="8" wrap>
        <n-icon size="16" color="#22c55e"><PulseOutline /></n-icon>
        <span style="font-weight: 600; font-size: 14px">进程资源监控</span>
        <n-tag v-if="metricsStore.snapshot?.sampledAt" size="tiny" :bordered="false">
          {{ metricsStore.paused ? '已暂停' : `采样 ${metricsStore.snapshot.sampledAt}` }}
        </n-tag>
        <n-text depth="3" style="font-size: 12px">
          Win32 原生按需采样 · 隐藏到托盘自动停表
        </n-text>
      </n-space>

      <n-space align="center" :size="6" wrap>
        <n-radio-group
          :value="metricsStore.intervalMs"
          size="small"
          @update:value="(v) => metricsStore.setIntervalMs(v)"
        >
          <n-radio-button :value="2000">2s</n-radio-button>
          <n-radio-button :value="5000">5s</n-radio-button>
        </n-radio-group>

        <n-button size="tiny" secondary @click="metricsStore.togglePaused">
          <template #icon>
            <n-icon><component :is="metricsStore.paused ? PlayOutline : PauseOutline" /></n-icon>
          </template>
          {{ metricsStore.paused ? '继续' : '暂停' }}
        </n-button>

        <n-button size="tiny" secondary @click="metricsStore.refreshOnce">
          <template #icon><n-icon><RefreshOutline /></n-icon></template>
          采样
        </n-button>

        <n-button size="tiny" quaternary @click="expanded = !expanded">
          <template #icon>
            <n-icon><component :is="expanded ? ChevronUpOutline : ChevronDownOutline" /></n-icon>
          </template>
          {{ expanded ? '收起' : '展开' }}
        </n-button>
      </n-space>
    </n-space>

    <div v-if="metricsStore.snapshot" style="margin-top: 10px">
      <n-grid :cols="4" :x-gap="10" :y-gap="8" responsive="screen" item-responsive>
        <n-gi span="4 s:2 m:1">
          <div class="dm-surface-tile" style="padding: 8px 10px">
            <n-text depth="3" style="font-size: 11px">运行中服务 CPU</n-text>
            <div class="dm-metric-num" style="font-weight: 600; font-size: 15px; margin-top: 2px">
              {{ metricsStore.snapshot.totalServicesCpuPercent.toFixed(1) }}%
              <n-text depth="3" style="font-size: 12px; font-weight: 400">
                · {{ metricsStore.snapshot.runningCount }} 个运行中
              </n-text>
            </div>
          </div>
        </n-gi>

        <n-gi span="4 s:2 m:1">
          <div class="dm-surface-tile" style="padding: 8px 10px">
            <n-text depth="3" style="font-size: 11px">托管服务总内存</n-text>
            <div class="dm-metric-num" style="font-weight: 600; font-size: 15px; margin-top: 2px; color: var(--dm-success)">
              {{ formatMemMB(metricsStore.snapshot.totalServicesMemoryMb) }}
            </div>
          </div>
        </n-gi>

        <n-gi span="4 s:2 m:1">
          <div class="dm-surface-tile" style="padding: 8px 10px">
            <n-text depth="3" style="font-size: 11px">DataManager 自身占用</n-text>
            <div class="dm-metric-num" style="font-weight: 600; font-size: 15px; margin-top: 2px">
              {{ formatMemMB(metricsStore.snapshot.selfMemoryMb) }}
              <n-text depth="3" style="font-size: 12px; font-weight: 400">
                · CPU {{ metricsStore.snapshot.selfCpuPercent.toFixed(1) }}%
              </n-text>
            </div>
          </div>
        </n-gi>

        <n-gi span="4 s:2 m:1">
          <div class="dm-surface-tile" style="padding: 8px 10px">
            <n-space justify="space-between" align="center">
              <n-text depth="3" style="font-size: 11px">整机物理内存</n-text>
              <n-text depth="3" class="dm-metric-num" style="font-size: 11px">
                {{ formatMemMB(metricsStore.snapshot.systemMemoryUsedMb) }} / {{ formatMemMB(metricsStore.snapshot.systemMemoryTotalMb) }}
              </n-text>
            </n-space>
            <n-progress
              type="line"
              :percentage="Number(metricsStore.snapshot.systemMemoryUsedPercent.toFixed(1))"
              :status="metricsStore.snapshot.systemMemoryUsedPercent > 88 ? 'error' : metricsStore.snapshot.systemMemoryUsedPercent > 75 ? 'warning' : 'success'"
              :height="8"
              style="margin-top: 6px"
            />
          </div>
        </n-gi>
      </n-grid>

      <div v-if="expanded" style="margin-top: 10px">
        <div
          v-if="instanceList.length === 0"
          style="font-size: 12px; opacity: 0.68; padding-top: 2px"
        >
          当前暂无运行中的服务实例；启动任一 MySQL / MariaDB / PostgreSQL / MongoDB / Redis / MinIO 后即可实时查看占用排行。
        </div>

        <div v-else style="display: flex; flex-direction: column; gap: 6px">
          <div
            v-for="item in instanceList"
            :key="item.instanceId"
            class="dm-surface-tile"
            style="padding: 7px 10px"
          >
            <n-space align="center" justify="space-between" wrap>
              <n-space align="center" :size="6">
                <n-tag size="tiny" :type="engineMeta(item.engine).tagType">
                  {{ engineMeta(item.engine).label }}
                </n-tag>
                <span style="font-weight: 500; font-size: 12px">{{ item.name }}</span>
                <n-tag size="tiny" :bordered="false">:{{ item.port }}</n-tag>
                <n-text depth="3" class="dm-metric-num" style="font-size: 11px">
                  PID {{ item.pid }}<template v-if="item.processCount > 1">（共 {{ item.processCount }} 进程）</template>
                </n-text>
              </n-space>

              <n-space align="center" :size="10">
                <n-text depth="3" class="dm-metric-num" style="font-size: 11px">运行 {{ item.uptimeText }}</n-text>
                <n-tag size="tiny" :bordered="false" class="dm-metric-num">CPU {{ item.cpuPercent.toFixed(1) }}%</n-tag>
                <span class="dm-metric-num" style="font-weight: 600; font-size: 12px; min-width: 68px; text-align: right">
                  {{ formatMemMB(item.memoryMb) }}
                </span>
              </n-space>
            </n-space>

            <div
              style="height: 4px; width: 100%; border-radius: 999px; background: var(--dm-border); margin-top: 6px; overflow: hidden"
            >
              <div
                :style="{
                  height: '100%',
                  width: `${Math.max(3, Math.min(100, (item.memoryMb / maxInstanceMem) * 100))}%`,
                  background: barColor(item.engine),
                  transition: 'width 0.35s ease',
                }"
              />
            </div>
          </div>
        </div>
      </div>
    </div>
  </n-card>
</template>
