<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NEmpty,
  NForm,
  NFormItem,
  NIcon,
  NInput,
  NInputNumber,
  NModal,
  NPopconfirm,
  NSpace,
  NSwitch,
  NTabPane,
  NTabs,
  NTag,
  NText,
  useMessage,
} from 'naive-ui'
import {
  CameraOutline,
  CopyOutline,
  RefreshOutline,
  TrashOutline,
} from '@vicons/ionicons5'
import type { InstanceView } from '../../bindings/datamanager/internal/config/models'
import type { InstanceSnapshot } from '../../bindings/datamanager/internal/service/models'
import { useAppStore } from '../stores/app'
import { useInstancesStore } from '../stores/instances'

const props = defineProps<{
  show: boolean
  instance: InstanceView | null
  initialTab?: 'clone' | 'snapshots'
}>()

const emit = defineEmits<{
  (e: 'update:show', val: boolean): void
}>()

const message = useMessage()
const appStore = useAppStore()
const instancesStore = useInstancesStore()

const activeTab = ref<'clone' | 'snapshots'>('clone')
const cloning = ref(false)
const cloneForm = reactive({
  newName: '',
  newPort: 0,
  withData: false,
  targetParentDir: '',
})

const snapshots = ref<InstanceSnapshot[]>([])
const loadingSnaps = ref(false)
const creatingSnap = ref(false)
const restoringId = ref('')
const snapLabel = ref('')

const isRunning = computed(() => props.instance?.status === 'running')

function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  const kb = bytes / 1024
  if (kb < 1024) return `${kb.toFixed(1)} KB`
  return `${(kb / 1024).toFixed(2)} MB`
}

async function refreshSnapshots() {
  if (!props.instance) return
  const targetId = props.instance.id
  loadingSnaps.value = true
  try {
    const list = await instancesStore.listSnapshots(targetId)
    if (props.instance?.id === targetId) {
      snapshots.value = list
    }
  } catch (err) {
    message.error(`加载快照列表失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    loadingSnaps.value = false
  }
}

async function handleStopBeforeSnapshot() {
  if (!props.instance) return
  try {
    await instancesStore.stopInstance(props.instance.id)
  } catch (err) {
    message.error(`停止实例失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

watch(
  () => [props.show, props.instance?.id] as const,
  async ([visible]) => {
    if (!visible || !props.instance) return
    activeTab.value = props.initialTab || 'clone'
    cloneForm.newName = `${props.instance.name} (测试副本)`
    cloneForm.newPort = 0
    cloneForm.withData = false
    cloneForm.targetParentDir = ''
    snapLabel.value = ''
    await refreshSnapshots()
  }
)

async function handlePickParentDir() {
  const picked = await appStore.pickDirectory('选择克隆实例存放目录', cloneForm.targetParentDir)
  if (picked) {
    cloneForm.targetParentDir = picked
  }
}

async function handleClone() {
  if (!props.instance) return
  cloning.value = true
  try {
    const created = await instancesStore.cloneInstance({
      sourceInstanceId: props.instance.id,
      newName: cloneForm.newName,
      newPort: cloneForm.newPort || 0,
      withData: cloneForm.withData,
      targetParentDir: cloneForm.targetParentDir,
    })
    message.success(`克隆成功：「${created.name}」已分配端口 ${created.port}`)
    emit('update:show', false)
  } catch (err) {
    message.error(`克隆失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    cloning.value = false
  }
}

async function handleCreateSnapshot() {
  if (!props.instance) return
  creatingSnap.value = true
  try {
    const snap = await instancesStore.createSnapshot(props.instance.id, snapLabel.value)
    message.success(`基线快照「${snap.label}」创建成功`)
    snapLabel.value = ''
    await refreshSnapshots()
  } catch (err) {
    message.error(`创建快照失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    creatingSnap.value = false
  }
}

async function handleRestoreSnapshot(snap: InstanceSnapshot) {
  if (!props.instance) return
  restoringId.value = snap.id
  try {
    await instancesStore.restoreSnapshot(props.instance.id, snap.id)
    message.success(`已将数据回滚到「${snap.label}」`)
  } catch (err) {
    message.error(`回滚失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    restoringId.value = ''
  }
}

async function handleDeleteSnapshot(snap: InstanceSnapshot) {
  if (!props.instance) return
  try {
    await instancesStore.deleteSnapshot(props.instance.id, snap.id)
    message.info(`已删除快照「${snap.label}」`)
    await refreshSnapshots()
  } catch (err) {
    message.error(`删除快照失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}
</script>

<template>
  <n-modal
    :show="show"
    preset="card"
    :title="instance ? `克隆与基线快照 · ${instance.name}` : '克隆与基线快照'"
    style="width: 640px; max-width: 94vw"
    @update:show="emit('update:show', $event)"
  >
    <n-tabs v-if="instance" v-model:value="activeTab" type="line" animated>
      <n-tab-pane name="clone" tab="快速克隆实例">
        <n-space vertical :size="12">
          <n-alert type="info">
            快速复制一套独立运行环境到新目录并分配独立端口（避免与源实例端口冲突）。
          </n-alert>

          <n-form label-placement="left" label-width="130" size="small">
            <n-form-item label="新实例名称">
              <n-input v-model:value="cloneForm.newName" placeholder="例如 MySQL 8.4 (测试副本)" />
            </n-form-item>

            <n-form-item label="分配端口">
              <n-space align="center" :size="8">
                <n-input-number v-model:value="cloneForm.newPort" :min="0" :max="65535" style="width: 150px" />
                <n-text depth="3" style="font-size: 12px">填 0 表示自动避让分配空闲端口</n-text>
              </n-space>
            </n-form-item>

            <n-form-item label="复制现有数据">
              <n-space align="center">
                <n-switch v-model:value="cloneForm.withData" />
                <n-text depth="3" style="font-size: 12px">
                  {{ cloneForm.withData ? '连同 DataDir 数据一并复制（需先停止源实例）' : '仅复制程序与配置，建立全新空库' }}
                </n-text>
              </n-space>
            </n-form-item>

            <n-form-item label="存放目录（可选）">
              <div style="display: flex; gap: 8px; width: 100%">
                <n-input v-model:value="cloneForm.targetParentDir" placeholder="留空放到默认软件根目录" />
                <n-button secondary @click="handlePickParentDir">浏览</n-button>
              </div>
            </n-form-item>
          </n-form>

          <n-alert v-if="cloneForm.withData && isRunning" type="warning">
            带数据克隆需要先停止源实例「{{ instance.name }}」以确保磁盘数据完整。
          </n-alert>

          <n-space justify="end">
            <n-button
              type="primary"
              size="small"
              :loading="cloning"
              :disabled="cloneForm.withData && isRunning"
              @click="handleClone"
            >
              <template #icon><n-icon><CopyOutline /></n-icon></template>
              立即克隆实例
            </n-button>
          </n-space>
        </n-space>
      </n-tab-pane>

      <n-tab-pane name="snapshots" :tab="`基线快照 (${snapshots.length})`">
        <n-space vertical :size="12">
          <n-alert v-if="isRunning" type="warning">
            <n-space align="center" justify="space-between">
              <span>创建或回滚 DataDir 基线快照前，请先停止「{{ instance.name }}」。</span>
              <n-button size="tiny" type="error" @click="handleStopBeforeSnapshot">
                停止实例
              </n-button>
            </n-space>
          </n-alert>
          <n-alert v-else type="info">
            适合在导入初始种子数据后打一个基线快照；跑完破坏性测试可一键回滚回干净数据状态。
          </n-alert>

          <div class="dm-surface-tile" style="padding: 10px 12px">
            <n-space align="center" :size="8" wrap>
              <n-input
                v-model:value="snapLabel"
                size="small"
                style="width: 280px"
                placeholder="快照备注（如：初始化种子数据 v1）"
                @keyup.enter="handleCreateSnapshot"
              />
              <n-button
                size="small"
                type="primary"
                :loading="creatingSnap"
                :disabled="isRunning"
                @click="handleCreateSnapshot"
              >
                <template #icon><n-icon><CameraOutline /></n-icon></template>
                创建基线快照
              </n-button>
              <n-button
                size="small"
                secondary
                title="刷新快照列表"
                aria-label="刷新快照列表"
                :loading="loadingSnaps"
                @click="refreshSnapshots"
              >
                <template #icon><n-icon><RefreshOutline /></n-icon></template>
              </n-button>
            </n-space>
          </div>

          <n-empty v-if="snapshots.length === 0" description="暂无基线快照，点击上方“创建基线快照”留存当前数据状态" />

          <n-space v-else vertical :size="6">
            <div
              v-for="snap in snapshots"
              :key="snap.id"
              class="dm-surface-tile"
              style="display: flex; align-items: center; justify-content: space-between; padding: 8px 10px"
            >
              <div>
                <n-space align="center" :size="6">
                  <span style="font-weight: 600; font-size: 13px">{{ snap.label }}</span>
                  <n-tag size="tiny" :bordered="false" class="dm-metric-num">{{ formatSize(snap.sizeBytes) }}</n-tag>
                </n-space>
                <n-text depth="3" class="dm-metric-num" style="font-size: 11px">
                  {{ snap.createdAt }} · {{ snap.fileName }}
                </n-text>
              </div>

              <n-space :size="6">
                <n-popconfirm @positive-click="handleRestoreSnapshot(snap)">
                  <template #trigger>
                    <n-button
                      size="tiny"
                      type="warning"
                      secondary
                      :disabled="isRunning"
                      :loading="restoringId === snap.id"
                    >
                      一键回滚
                    </n-button>
                  </template>
                  确定使用「{{ snap.label }}」覆盖当前 DataDir 数据目录吗？
                </n-popconfirm>
                <n-popconfirm @positive-click="handleDeleteSnapshot(snap)">
                  <template #trigger>
                    <n-button size="tiny" tertiary type="error">
                      <template #icon><n-icon><TrashOutline /></n-icon></template>
                    </n-button>
                  </template>
                  确定删除快照「{{ snap.label }}」吗？
                </n-popconfirm>
              </n-space>
            </div>
          </n-space>
        </n-space>
      </n-tab-pane>
    </n-tabs>
  </n-modal>
</template>
