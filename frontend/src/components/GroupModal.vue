<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NCheckbox,
  NForm,
  NFormItem,
  NIcon,
  NInput,
  NModal,
  NSpace,
  NSwitch,
  NTag,
  NText,
  useMessage,
} from 'naive-ui'
import { ArrowDownOutline, ArrowUpOutline } from '@vicons/ionicons5'
import type { ServiceGroupView } from '../../bindings/datamanager/internal/service/models'
import { useAppStore } from '../stores/app'
import { useGroupsStore } from '../stores/groups'
import { useInstancesStore } from '../stores/instances'
import { engineMeta } from '../utils/engine'

const props = defineProps<{
  show: boolean
  group: ServiceGroupView | null
}>()

const emit = defineEmits<{
  (e: 'update:show', val: boolean): void
}>()

const message = useMessage()
const appStore = useAppStore()
const groupsStore = useGroupsStore()
const instancesStore = useInstancesStore()

const saving = ref(false)
const form = reactive({
  id: '',
  name: '',
  description: '',
  workDir: '',
  instanceIds: [] as string[],
  stopConflicts: true,
  autoStart: false,
})

watch(
  () => [props.show, props.group] as const,
  ([visible, grp]) => {
    if (!visible) return
    if (grp) {
      form.id = grp.id
      form.name = grp.name
      form.description = grp.description
      form.workDir = grp.workDir ?? ''
      form.instanceIds = [...(grp.instanceIds ?? [])]
      form.stopConflicts = grp.stopConflicts
      form.autoStart = Boolean(grp.autoStart)
    } else {
      form.id = ''
      form.name = ''
      form.description = ''
      form.workDir = ''
      form.instanceIds = []
      form.stopConflicts = true
      form.autoStart = false
    }
  }
)

async function pickWorkDir() {
  const selected = await appStore.pickDirectory('选择项目工作目录（用于打开环境终端）', form.workDir)
  if (selected) {
    form.workDir = selected
  }
}

const selectedInstances = computed(() =>
  form.instanceIds
    .map((id) => instancesStore.items.find((x) => x.id === id))
    .filter((x): x is NonNullable<typeof x> => Boolean(x))
)

function isSelected(id: string): boolean {
  return form.instanceIds.includes(id)
}

function toggleInstance(id: string, checked: boolean) {
  if (checked) {
    if (!form.instanceIds.includes(id)) {
      form.instanceIds.push(id)
    }
  } else {
    form.instanceIds = form.instanceIds.filter((x) => x !== id)
  }
}

function moveUp(idx: number) {
  if (idx <= 0) return
  const arr = [...form.instanceIds]
  ;[arr[idx - 1], arr[idx]] = [arr[idx], arr[idx - 1]]
  form.instanceIds = arr
}

function moveDown(idx: number) {
  if (idx >= form.instanceIds.length - 1) return
  const arr = [...form.instanceIds]
  ;[arr[idx], arr[idx + 1]] = [arr[idx + 1], arr[idx]]
  form.instanceIds = arr
}

async function handleSave() {
  saving.value = true
  try {
    await groupsStore.saveGroup({
      id: form.id,
      name: form.name,
      description: form.description,
      workDir: form.workDir,
      instanceIds: form.instanceIds,
      stopConflicts: form.stopConflicts,
      autoStart: form.autoStart,
    })
    message.success('服务组已保存')
    emit('update:show', false)
  } catch (err) {
    message.error(`保存失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <n-modal
    :show="show"
    preset="card"
    :title="form.id ? '编辑项目服务组' : '新建项目服务组'"
    style="width: 580px; max-width: 92vw"
    @update:show="(v) => emit('update:show', v)"
  >
    <n-form label-placement="left" label-width="115" size="small">
      <n-form-item label="服务组名称">
        <n-input v-model:value="form.name" placeholder="例如：电商新项目、老政企维护组" />
      </n-form-item>

      <n-form-item label="备注说明">
        <n-input v-model:value="form.description" placeholder="可选：记录该组对应的业务项目" />
      </n-form-item>

      <n-form-item label="项目工作目录">
        <div style="width: 100%">
          <div style="display: flex; gap: 8px; width: 100%">
            <n-input v-model:value="form.workDir" placeholder="可选：留空则默认定位到主程序目录" />
            <n-button secondary @click="pickWorkDir">选择目录</n-button>
          </div>
          <n-text depth="3" style="font-size: 12px; display: block; margin-top: 4px">
            点击服务组「环境终端」时，会直接定位到此目录，并把组内所有 MySQL/Redis 工具加入临时 PATH。
          </n-text>
        </div>
      </n-form-item>

      <n-form-item label="端口互斥切换">
        <n-space align="center">
          <n-switch v-model:value="form.stopConflicts" />
          <n-text depth="3" style="font-size: 12px">
            启动本组前，自动优雅停止占用相同端口的其它托管实例（适合 5.7/8.4 共用 3306 切换）
          </n-text>
        </n-space>
      </n-form-item>

      <n-form-item label="打开软件自动拉起">
        <n-space align="center">
          <n-switch v-model:value="form.autoStart" />
          <n-text depth="3" style="font-size: 12px">
            每次启动 DataManager 主程序时，自动按序启动本组全部成员实例
          </n-text>
        </n-space>
      </n-form-item>

      <n-form-item label="勾选成员实例">
        <n-space vertical :size="6" style="width: 100%">
          <n-alert v-if="instancesStore.items.length === 0" type="warning">
            暂无可选实例，请先导入或下载 MySQL / Redis。
          </n-alert>
          <div
            v-for="inst in instancesStore.items"
            :key="inst.id"
            style="display: flex; align-items: center; justify-content: space-between; padding: 4px 8px; border: 1px solid rgba(128,128,128,0.2); border-radius: 6px"
          >
            <n-checkbox
              :checked="isSelected(inst.id)"
              @update:checked="(val) => toggleInstance(inst.id, val)"
            >
              <n-space align="center" :size="6">
                <n-tag size="tiny" :type="engineMeta(inst.engine).tagType">
                  {{ engineMeta(inst.engine).label }}
                </n-tag>
                <span>{{ inst.name }}</span>
                <n-tag size="tiny" :bordered="false">:{{ inst.port }}</n-tag>
              </n-space>
            </n-checkbox>
          </div>
        </n-space>
      </n-form-item>

      <n-form-item v-if="selectedInstances.length > 1" label="启动顺序">
        <n-space vertical :size="4" style="width: 100%">
          <div
            v-for="(inst, idx) in selectedInstances"
            :key="inst.id"
            style="display: flex; align-items: center; justify-content: space-between; padding: 3px 8px; background: rgba(128,128,128,0.08); border-radius: 6px"
          >
            <span style="font-size: 12px">{{ idx + 1 }}. {{ inst.name }} (:{{ inst.port }})</span>
            <n-space :size="4">
              <n-button size="tiny" quaternary :disabled="idx === 0" @click="moveUp(idx)">
                <template #icon><n-icon><ArrowUpOutline /></n-icon></template>
              </n-button>
              <n-button
                size="tiny"
                quaternary
                :disabled="idx === selectedInstances.length - 1"
                @click="moveDown(idx)"
              >
                <template #icon><n-icon><ArrowDownOutline /></n-icon></template>
              </n-button>
            </n-space>
          </div>
        </n-space>
      </n-form-item>
    </n-form>

    <template #footer>
      <n-space justify="end">
        <n-button @click="emit('update:show', false)">取消</n-button>
        <n-button
          type="primary"
          :loading="saving"
          :disabled="!form.name.trim() || form.instanceIds.length === 0"
          @click="handleSave"
        >
          保存服务组
        </n-button>
      </n-space>
    </template>
  </n-modal>
</template>
