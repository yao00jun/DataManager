<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import {
  NButton,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NModal,
  NRadioButton,
  NRadioGroup,
  NSpace,
  useMessage,
} from 'naive-ui'
import type { InstanceView } from '../../bindings/datamanager/internal/config/models'
import { useAppStore } from '../stores/app'
import { useInstancesStore } from '../stores/instances'

const props = defineProps<{
  show: boolean
  instance: InstanceView | null
}>()

const emit = defineEmits<{
  (e: 'update:show', val: boolean): void
}>()

const message = useMessage()
const appStore = useAppStore()
const instancesStore = useInstancesStore()

const saving = ref(false)
const form = reactive({
  id: '',
  name: '',
  port: 3306,
  bindAddress: '127.0.0.1',
  dataPath: '',
})

watch(
  () => [props.show, props.instance] as const,
  ([visible, inst]) => {
    if (visible && inst) {
      form.id = inst.id
      form.name = inst.name
      form.port = inst.port
      form.bindAddress = inst.bindAddress || '127.0.0.1'
      form.dataPath = inst.resolvedDataPath || inst.dataPath
    }
  }
)

async function handleBrowseDataDir() {
  try {
    const selected = await appStore.pickDirectory('选择数据目录 (DataDir)', form.dataPath)
    if (selected) {
      form.dataPath = selected
    }
  } catch (err) {
    message.error(`选择目录失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleSave() {
  saving.value = true
  try {
    await instancesStore.updateInstance({
      id: form.id,
      name: form.name,
      port: form.port,
      bindAddress: form.bindAddress,
      dataPath: form.dataPath,
    })
    message.success('实例信息已更新')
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
    title="编辑实例配置"
    style="width: 540px; max-width: 92vw"
    @update:show="(v) => emit('update:show', v)"
  >
    <n-form label-placement="left" label-width="100" size="small">
      <n-form-item label="实例别名">
        <n-input v-model:value="form.name" />
      </n-form-item>
      <n-form-item label="服务端口">
        <n-input-number v-model:value="form.port" :min="1" :max="65535" style="width: 160px" />
      </n-form-item>
      <n-form-item label="监听地址">
        <n-radio-group v-model:value="form.bindAddress">
          <n-radio-button value="127.0.0.1">仅本机 (127.0.0.1)</n-radio-button>
          <n-radio-button value="0.0.0.0">局域网 (0.0.0.0)</n-radio-button>
        </n-radio-group>
      </n-form-item>
      <n-form-item label="数据目录">
        <div style="display: flex; width: 100%; gap: 8px">
          <n-input v-model:value="form.dataPath" />
          <n-button secondary @click="handleBrowseDataDir">浏览</n-button>
        </div>
      </n-form-item>
    </n-form>

    <template #footer>
      <n-space justify="end">
        <n-button @click="emit('update:show', false)">取消</n-button>
        <n-button type="primary" :loading="saving" @click="handleSave">保存</n-button>
      </n-space>
    </template>
  </n-modal>
</template>
