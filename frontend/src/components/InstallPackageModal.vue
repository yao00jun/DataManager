<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NCheckbox,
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
import type { PathValidation } from '../../bindings/datamanager/internal/config/models'
import type { CatalogItemView } from '../../bindings/datamanager/internal/service/models'
import { useAppStore } from '../stores/app'
import { useCatalogStore } from '../stores/catalog'
import { engineMeta, isWebEngine } from '../utils/engine'
import { useSettingsStore } from '../stores/settings'

const props = defineProps<{
  show: boolean
  item: CatalogItemView | null
}>()

const emit = defineEmits<{
  (e: 'update:show', val: boolean): void
  (e: 'started', taskId: string): void
}>()

const message = useMessage()
const appStore = useAppStore()
const catalogStore = useCatalogStore()
const settingsStore = useSettingsStore()

const loadingSuggestion = ref(false)
const submitting = ref(false)
const separateDataDir = ref(false)
const pathCheck = ref<PathValidation | null>(null)

const form = reactive({
  catalogId: '',
  name: '',
  installDir: '',
  customDataDir: '',
  port: 3306,
  bindAddress: '127.0.0.1',
})

function formatMB(bytes: number): string {
  if (!bytes) return '未知'
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

watch(
  () => [props.show, props.item] as const,
  async ([visible, pkg]) => {
    if (!visible || !pkg) return
    separateDataDir.value = false
    loadingSuggestion.value = true
    try {
      const sug = await catalogStore.suggestInstallPaths(pkg.id)
      form.catalogId = sug.catalogId
      form.name = sug.defaultName
      form.installDir = sug.defaultInstallDir
      form.customDataDir = sug.defaultDataDir
      form.port = sug.defaultPort
      form.bindAddress = '127.0.0.1'
      pathCheck.value = sug.pathValidation
    } catch (err) {
      message.error(`初始化安装路径失败: ${err instanceof Error ? err.message : String(err)}`)
    } finally {
      loadingSuggestion.value = false
    }
  }
)

watch(
  () => form.installDir,
  (val) => {
    if (!separateDataDir.value && val) {
      const sep = val.includes('/') && !val.includes('\\') ? '/' : '\\'
      form.customDataDir = `${val.replace(/[\\/]+$/, '')}${sep}data`
    }
  }
)

async function validateInstallDir(raw: string) {
  if (!raw.trim()) {
    pathCheck.value = null
    return
  }
  pathCheck.value = await settingsStore.validateDirectory(raw)
}

async function handleBrowseInstallDir() {
  try {
    const selected = await appStore.pickDirectory(
      '选择软件安装目录（建议新建或选空文件夹）',
      form.installDir
    )
    if (selected) {
      // If user picks a general parent dir like D:\DevServices, append engine-version subfolder automatically?
      // Respect user's exact choice if they created/selected a folder; validate directly.
      form.installDir = selected
      await validateInstallDir(selected)
    }
  } catch (err) {
    message.error(`选择目录失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleBrowseDataDir() {
  try {
    const selected = await appStore.pickDirectory(
      '选择单独存放数据库文件的目录 (DataDir)',
      form.customDataDir || form.installDir
    )
    if (selected) {
      form.customDataDir = selected
    }
  } catch (err) {
    message.error(`选择目录失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleSubmit() {
  if (!props.item) return
  submitting.value = true
  try {
    const taskId = await catalogStore.startInstall({
      catalogId: form.catalogId,
      name: form.name,
      installDir: form.installDir,
      customDataDir: separateDataDir.value ? form.customDataDir : '',
      port: form.port,
      bindAddress: form.bindAddress,
    })
    message.success(`已开始下载安装 ${form.name}`)
    emit('started', taskId)
    emit('update:show', false)
  } catch (err) {
    message.error(`无法开始安装: ${err instanceof Error ? err.message : String(err)}`, {
      duration: 5000,
    })
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <n-modal
    :show="show"
    preset="card"
    :title="item ? `安装 ${item.displayName}` : '安装软件'"
    style="width: 640px; max-width: 92vw"
    :mask-closable="false"
    @update:show="(v) => emit('update:show', v)"
  >
    <n-space v-if="item" vertical :size="14">
      <n-alert type="info">
        <n-space align="center" :size="8">
          <n-tag size="small" :type="engineMeta(item.engine).tagType">
            {{ engineMeta(item.engine).label }} {{ item.version }}
          </n-tag>
          <span>{{ item.packageFormat === 'exe' ? '单文件程序约' : '压缩包约' }} {{ formatMB(item.sizeBytes) }}</span>
          <n-text depth="3" style="font-size: 12px">
            {{ item.packageFormat === 'exe' ? '下载校验 PE 头后直接部署' : '解压后自动剥离外层嵌套目录' }}
          </n-text>
        </n-space>
      </n-alert>

      <n-form label-placement="left" label-width="120" size="small" :disabled="loadingSuggestion">
        <n-form-item label="实例名称">
          <n-input v-model:value="form.name" placeholder="例如：测试库 MySQL 8.4" />
        </n-form-item>

        <n-form-item label="安装目标路径">
          <div style="width: 100%">
            <div style="display: flex; gap: 8px; width: 100%">
              <n-input
                v-model:value="form.installDir"
                placeholder="例如 D:\MyServices\mysql-8.4"
                @blur="validateInstallDir(form.installDir)"
              />
              <n-button secondary @click="handleBrowseInstallDir">自定义路径</n-button>
            </div>
            <div style="margin-top: 6px; font-size: 12px">
              <n-space align="center" :size="8">
                <n-tag v-if="pathCheck?.writable" size="tiny" type="success" :bordered="false">
                  可写 · 磁盘剩余 {{ pathCheck.freeGB.toFixed(1) }} GB
                </n-tag>
                <n-text depth="3">可填写或浏览任意盘符（如 D:\、E:\）的新建/空文件夹</n-text>
              </n-space>
            </div>
            <n-alert v-if="pathCheck?.error" type="error" style="margin-top: 6px">
              {{ pathCheck.error }}
            </n-alert>
            <n-alert
              v-for="(w, idx) in pathCheck?.warnings || []"
              :key="idx"
              type="warning"
              style="margin-top: 6px"
            >
              {{ w }}
            </n-alert>
          </div>
        </n-form-item>

        <n-form-item :label="item && isWebEngine(item.engine) ? '站点目录分离' : '数据目录分离'">
          <div style="width: 100%">
            <n-checkbox v-model:checked="separateDataDir">
              {{
                item && isWebEngine(item.engine)
                  ? '将网站/应用根目录单独存放在另一路径'
                  : '将数据库/缓存数据目录 (DataDir) 单独存放在另一路径'
              }}
            </n-checkbox>
            <div v-if="separateDataDir" style="display: flex; gap: 8px; width: 100%; margin-top: 8px">
              <n-input v-model:value="form.customDataDir" placeholder="例如 E:\DBData\mysql8" />
              <n-button secondary @click="handleBrowseDataDir">浏览</n-button>
            </div>
          </div>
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
      </n-form>
    </n-space>

    <template #footer>
      <n-space justify="end">
        <n-button @click="emit('update:show', false)">取消</n-button>
        <n-button
          type="primary"
          :loading="submitting"
          :disabled="loadingSuggestion || !form.installDir.trim()"
          @click="handleSubmit"
        >
          开始下载并安装
        </n-button>
      </n-space>
    </template>
  </n-modal>
</template>
