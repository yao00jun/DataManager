<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NModal,
  NRadioButton,
  NRadioGroup,
  NSpace,
  NTag,
  NText,
  useMessage,
} from 'naive-ui'
import type { DetectedInstall } from '../../bindings/datamanager/internal/adapter/models'
import { useAppStore } from '../stores/app'
import { useInstancesStore } from '../stores/instances'
import { useSettingsStore } from '../stores/settings'
import { engineMeta, isWebEngine } from '../utils/engine'

const props = defineProps<{
  show: boolean
}>()

const emit = defineEmits<{
  (e: 'update:show', val: boolean): void
  (e: 'imported'): void
}>()

const message = useMessage()
const appStore = useAppStore()
const instancesStore = useInstancesStore()
const settingsStore = useSettingsStore()

const inspecting = ref(false)
const submitting = ref(false)
const inspectError = ref('')
const detected = ref<DetectedInstall | null>(null)

const form = reactive({
  dirPath: '',
  preferredEngine: 'auto',
  name: '',
  port: 3306,
  bindAddress: '127.0.0.1',
  customDataPath: '',
})

watch(
  () => props.show,
  (visible) => {
    if (visible) {
      inspectError.value = ''
      detected.value = null
      form.dirPath = ''
      form.preferredEngine = 'auto'
      form.name = ''
      form.port = 3306
      form.bindAddress = '127.0.0.1'
      form.customDataPath = ''
    }
  }
)

async function runInspect(dirPath: string) {
  if (!dirPath.trim()) {
    detected.value = null
    inspectError.value = ''
    return
  }
  inspecting.value = true
  inspectError.value = ''
  try {
    const res = await instancesStore.inspectLocalDirectory(dirPath, form.preferredEngine)
    detected.value = res
    form.dirPath = res.installDir
    form.name = res.suggestedName
    form.port = res.suggestedPort
    form.customDataPath = res.suggestedDataPath
  } catch (err) {
    detected.value = null
    inspectError.value = err instanceof Error ? err.message : String(err)
  } finally {
    inspecting.value = false
  }
}

async function handleBrowseInstallDir() {
  try {
    const defaultStart =
      form.dirPath ||
      settingsStore.current?.resolvedDefaultInstallDir ||
      appStore.appInfo?.defaultServicesDir ||
      ''
    const selected = await appStore.pickDirectory('选择已解压的本地服务文件夹', defaultStart)
    if (selected) {
      form.dirPath = selected
      await runInspect(selected)
    }
  } catch (err) {
    message.error(`选择目录失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleBrowseDataDir() {
  try {
    const selected = await appStore.pickDirectory(
      '选择自定义数据存放目录 (DataDir)',
      form.customDataPath || form.dirPath
    )
    if (selected) {
      form.customDataPath = selected
    }
  } catch (err) {
    message.error(`选择数据目录失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleEngineChange() {
  if (form.dirPath.trim()) {
    await runInspect(form.dirPath)
  }
}

async function handleConfirmImport() {
  if (!detected.value) {
    message.warning('请先选择一个有效的本地软件文件夹')
    return
  }
  submitting.value = true
  try {
    await instancesStore.importLocalInstance({
      dirPath: form.dirPath,
      preferredEngine: form.preferredEngine,
      name: form.name,
      port: form.port,
      bindAddress: form.bindAddress,
      customDataPath: form.customDataPath,
    })
    message.success(`已导入 ${form.name}`)
    emit('imported')
    emit('update:show', false)
  } catch (err) {
    message.error(`导入失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <n-modal
    :show="show"
    preset="card"
    title="导入本地绿色版服务文件夹"
    style="width: 660px; max-width: 94vw"
    :mask-closable="false"
    @update:show="(v) => emit('update:show', v)"
  >
    <n-space vertical :size="14">
      <n-form label-placement="left" label-width="115" size="small">
        <n-form-item label="服务类型">
          <n-radio-group v-model:value="form.preferredEngine" size="small" @update:value="handleEngineChange">
            <n-radio-button value="auto">自动识别</n-radio-button>
            <n-radio-button value="mysql">MySQL</n-radio-button>
            <n-radio-button value="mariadb">MariaDB</n-radio-button>
            <n-radio-button value="postgresql">PostgreSQL</n-radio-button>
            <n-radio-button value="mongodb">MongoDB</n-radio-button>
            <n-radio-button value="redis">Redis</n-radio-button>
            <n-radio-button value="minio">MinIO</n-radio-button>
            <n-radio-button value="nginx">Nginx</n-radio-button>
            <n-radio-button value="apache">Apache</n-radio-button>
            <n-radio-button value="tomcat">Tomcat</n-radio-button>
          </n-radio-group>
        </n-form-item>

        <n-form-item label="软件文件夹">
          <div style="display: flex; width: 100%; gap: 8px">
            <n-input
              v-model:value="form.dirPath"
              placeholder="例如 D:\Tools\postgresql-17.4 或 E:\Cache\redis-7.4"
              @blur="runInspect(form.dirPath)"
            />
            <n-button secondary :loading="inspecting" @click="handleBrowseInstallDir">
              浏览目录
            </n-button>
          </div>
        </n-form-item>

        <n-alert v-if="inspectError" type="error" style="margin-bottom: 12px">
          {{ inspectError }}
        </n-alert>

        <template v-if="detected">
          <n-alert type="success" style="margin-bottom: 12px">
            <n-space align="center" :size="8">
              <span>识别成功：</span>
              <n-tag size="small" :type="engineMeta(detected.engine).tagType">
                {{ engineMeta(detected.engine).label }}
              </n-tag>
              <span>版本 {{ detected.version }}</span>
              <n-tag v-if="detected.engine === 'mysql'" size="small" :type="detected.initialized ? 'success' : 'warning'">
                {{ detected.initialized ? 'data 已初始化' : '未初始化（将在启动时初始化）' }}
              </n-tag>
            </n-space>
            <div style="margin-top: 4px; font-size: 12px">
              主程序：<n-text code>{{ detected.exePath }}</n-text>
            </div>
          </n-alert>

          <n-alert
            v-for="(warn, idx) in detected.warnings || []"
            :key="idx"
            type="warning"
            style="margin-bottom: 12px"
          >
            {{ warn }}
          </n-alert>

          <n-form-item label="实例别名">
            <n-input v-model:value="form.name" placeholder="给这个服务起个好记的名字" />
          </n-form-item>

          <n-form-item label="服务端口">
            <n-input-number v-model:value="form.port" :min="1" :max="65535" style="width: 160px" />
          </n-form-item>

          <n-form-item label="监听地址">
            <n-radio-group v-model:value="form.bindAddress">
              <n-radio-button value="127.0.0.1">仅本机 (127.0.0.1)</n-radio-button>
              <n-radio-button value="0.0.0.0">局域网可连 (0.0.0.0)</n-radio-button>
            </n-radio-group>
          </n-form-item>

          <n-form-item :label="isWebEngine(detected.engine) ? '站点目录' : '数据目录'">
            <div style="display: flex; width: 100%; gap: 8px">
              <n-input
                v-model:value="form.customDataPath"
                placeholder="默认在软件目录下的 data 文件夹，也可单独改到其他盘"
              />
              <n-button secondary @click="handleBrowseDataDir">自定义</n-button>
            </div>
          </n-form-item>
        </template>
      </n-form>
    </n-space>

    <template #footer>
      <n-space justify="end">
        <n-button @click="emit('update:show', false)">取消</n-button>
        <n-button
          type="primary"
          :disabled="!detected"
          :loading="submitting"
          @click="handleConfirmImport"
        >
          确认导入
        </n-button>
      </n-space>
    </template>
  </n-modal>
</template>
