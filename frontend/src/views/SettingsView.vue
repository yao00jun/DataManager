<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NCard,
  NDescriptions,
  NDescriptionsItem,
  NDivider,
  NForm,
  NFormItem,
  NInput,
  NRadioButton,
  NRadioGroup,
  NSpace,
  NSwitch,
  NTag,
  NText,
  useMessage,
} from 'naive-ui'
import type { PathValidation } from '../../bindings/datamanager/internal/config/models'
import { useAppStore } from '../stores/app'
import { useSettingsStore } from '../stores/settings'

const message = useMessage()
const appStore = useAppStore()
const settingsStore = useSettingsStore()

const pathCheck = ref<PathValidation | null>(null)

const form = reactive({
  schemaVersion: 1,
  defaultInstallDir: 'services',
  defaultBackupDir: 'backups',
  closeBehavior: 'ask',
  theme: 'dark',
  proxyMode: 'system',
  proxyCustomUrl: '',
  catalogSourceUrl: '',
  autoCheckPortBeforeStart: true,
})

watch(
  () => settingsStore.current,
  (val) => {
    if (!val) return
    form.schemaVersion = val.schemaVersion
    form.defaultInstallDir = val.defaultInstallDir
    form.defaultBackupDir = val.defaultBackupDir || 'backups'
    form.closeBehavior = val.closeBehavior
    form.theme = val.theme
    form.proxyMode = val.proxy?.mode || 'system'
    form.proxyCustomUrl = val.proxy?.customUrl || ''
    form.catalogSourceUrl = val.catalogSourceUrl || ''
    form.autoCheckPortBeforeStart = val.autoCheckPortBeforeStart
    pathCheck.value = val.pathValidation
  },
  { immediate: true }
)

async function checkDir(rawPath: string) {
  if (!rawPath.trim()) {
    pathCheck.value = null
    return
  }
  try {
    pathCheck.value = await settingsStore.validateDirectory(rawPath)
  } catch (err) {
    console.error(err)
  }
}

async function handleBrowseDefaultDir() {
  try {
    const startDir =
      pathCheck.value?.resolvedPath ||
      settingsStore.current?.resolvedDefaultInstallDir ||
      appStore.appInfo?.appRoot ||
      ''
    const selected = await appStore.pickDirectory('选择默认软件安装根目录', startDir)
    if (selected) {
      form.defaultInstallDir = selected
      await checkDir(selected)
    }
  } catch (err) {
    message.error(`选择目录失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleBrowseBackupDir() {
  try {
    const startDir = settingsStore.current?.resolvedDefaultBackupDir || appStore.appInfo?.appRoot || ''
    const selected = await appStore.pickDirectory('选择默认备份存放目录', startDir)
    if (selected) {
      form.defaultBackupDir = selected
    }
  } catch (err) {
    message.error(`选择目录失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleSave() {
  try {
    await settingsStore.saveSettings({
      schemaVersion: form.schemaVersion,
      defaultInstallDir: form.defaultInstallDir,
      defaultBackupDir: form.defaultBackupDir,
      closeBehavior: form.closeBehavior,
      theme: form.theme,
      proxy: {
        mode: form.proxyMode,
        customUrl: form.proxyCustomUrl,
      },
      catalogSourceUrl: form.catalogSourceUrl,
      autoCheckPortBeforeStart: form.autoCheckPortBeforeStart,
    })
    message.success('全局设置已保存（写入 data/settings.json）')
  } catch (err) {
    message.error(`保存失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleReset() {
  try {
    await settingsStore.resetSettings()
    message.info('已恢复默认设置')
  } catch (err) {
    message.error(`重置失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

onMounted(() => {
  if (!appStore.envCheck) {
    void appStore.checkEnvironment()
  }
})
</script>

<template>
  <n-space vertical :size="16">
    <n-card title="存储路径与便携策略" size="small">
      <n-form label-placement="left" label-width="140" size="small">
        <n-form-item label="默认软件安装目录">
          <div style="width: 100%">
            <div style="display: flex; gap: 8px; width: 100%">
              <n-input
                v-model:value="form.defaultInstallDir"
                placeholder="例如 services 或 D:\MyServices"
                @blur="checkDir(form.defaultInstallDir)"
              />
              <n-button secondary @click="handleBrowseDefaultDir">浏览选择</n-button>
              <n-button
                v-if="pathCheck?.exists"
                secondary
                @click="appStore.openDirectory(pathCheck.resolvedPath)"
              >
                打开
              </n-button>
            </div>

            <div style="margin-top: 8px; font-size: 12px">
              <n-space align="center" :size="8">
                <n-text depth="3">实际路径：</n-text>
                <n-text code>{{ pathCheck?.resolvedPath || '-' }}</n-text>
                <n-tag
                  v-if="settingsStore.current"
                  size="tiny"
                  :type="settingsStore.current.isDefaultInstallPortable ? 'success' : 'warning'"
                  :bordered="false"
                >
                  {{ settingsStore.current.isDefaultInstallPortable ? '跟随软件目录相对存储' : '外部自定义绝对路径' }}
                </n-tag>
                <n-tag v-if="pathCheck?.writable" size="tiny" type="info" :bordered="false">
                  可写 · 剩余 {{ pathCheck.freeGB.toFixed(1) }} GB
                </n-tag>
              </n-space>
            </div>

            <n-alert v-if="pathCheck?.error" type="error" style="margin-top: 8px">
              {{ pathCheck.error }}
            </n-alert>
            <n-alert
              v-for="(w, idx) in pathCheck?.warnings || []"
              :key="idx"
              type="warning"
              style="margin-top: 8px"
            >
              {{ w }}
            </n-alert>
            <n-text depth="3" style="font-size: 12px; display: block; margin-top: 6px">
              修改默认目录仅影响之后新下载的软件，不会强制移动已安装或已导入的旧实例。
            </n-text>
          </div>
        </n-form-item>

        <n-form-item label="默认备份存放目录">
          <div style="width: 100%">
            <div style="display: flex; gap: 8px; width: 100%">
              <n-input
                v-model:value="form.defaultBackupDir"
                placeholder="例如 backups 或 D:\DB_Backups"
              />
              <n-button secondary @click="handleBrowseBackupDir">浏览选择</n-button>
              <n-button
                v-if="settingsStore.current?.resolvedDefaultBackupDir"
                secondary
                @click="appStore.openDirectory(settingsStore.current.resolvedDefaultBackupDir)"
              >
                打开
              </n-button>
            </div>
            <n-text depth="3" style="font-size: 12px; display: block; margin-top: 4px">
              当前解析：<n-text code>{{ settingsStore.current?.resolvedDefaultBackupDir || '-' }}</n-text>
            </n-text>
          </div>
        </n-form-item>

        <n-divider style="margin: 12px 0" />

        <n-form-item label="关闭主窗口时">
          <n-radio-group v-model:value="form.closeBehavior">
            <n-radio-button value="ask">每次询问我</n-radio-button>
            <n-radio-button value="minimize_tray">最小化到系统托盘</n-radio-button>
            <n-radio-button value="stop_and_quit">退出程序</n-radio-button>
          </n-radio-group>
        </n-form-item>

        <n-form-item label="界面外观">
          <n-radio-group v-model:value="form.theme">
            <n-radio-button value="auto">跟随系统</n-radio-button>
            <n-radio-button value="dark">深色</n-radio-button>
            <n-radio-button value="light">浅色</n-radio-button>
          </n-radio-group>
        </n-form-item>

        <n-form-item label="启动前端口检测">
          <n-space align="center">
            <n-switch v-model:value="form.autoCheckPortBeforeStart" />
            <n-text depth="3" style="font-size: 12px">
              启动服务前先排查端口是否已被占用（M2 启停引擎生效）
            </n-text>
          </n-space>
        </n-form-item>

        <n-divider style="margin: 12px 0" />

        <n-form-item label="下载网络代理">
          <div style="width: 100%">
            <n-radio-group v-model:value="form.proxyMode">
              <n-radio-button value="system">跟随系统代理</n-radio-button>
              <n-radio-button value="direct">直连（无代理）</n-radio-button>
              <n-radio-button value="custom">自定义代理</n-radio-button>
            </n-radio-group>
            <n-input
              v-if="form.proxyMode === 'custom'"
              v-model:value="form.proxyCustomUrl"
              placeholder="例如 http://127.0.0.1:7890"
              style="margin-top: 8px; max-width: 360px"
            />
          </div>
        </n-form-item>
      </n-form>

      <template #footer>
        <n-space justify="end">
          <n-button secondary :loading="settingsStore.saving" @click="handleReset">
            恢复默认
          </n-button>
          <n-button type="primary" :loading="settingsStore.saving" @click="handleSave">
            保存设置
          </n-button>
        </n-space>
      </template>
    </n-card>

    <n-card title="Windows 运行环境自检" size="small">
      <template #header-extra>
        <n-button size="tiny" secondary :loading="appStore.checkingEnv" @click="appStore.checkEnvironment">
          重新检测
        </n-button>
      </template>

      <n-descriptions v-if="appStore.envCheck" bordered :column="1" size="small" label-placement="left">
        <n-descriptions-item label="VC++ x64 运行库">
          <n-space align="center" justify="space-between">
            <n-space align="center">
              <n-tag size="small" :type="appStore.envCheck.vcRuntimeOk ? 'success' : 'error'">
                {{ appStore.envCheck.vcRuntimeOk ? '已就绪' : '缺少依赖 DLL' }}
              </n-tag>
              <n-text v-if="appStore.envCheck.vcRuntimeOk" depth="3" style="font-size: 12px">
                MySQL 8.x 所需运行库完整（{{ appStore.envCheck.systemDir }}）
              </n-text>
              <n-text v-else type="error" style="font-size: 12px">
                缺失：{{ (appStore.envCheck.missingDlls || []).join(', ') }}
              </n-text>
            </n-space>
            <n-button
              v-if="!appStore.envCheck.vcRuntimeOk"
              size="tiny"
              type="warning"
              @click="appStore.openExternalURL(appStore.envCheck.vcDownloadUrl)"
            >
              前往微软官网下载 VC++ x64
            </n-button>
          </n-space>
        </n-descriptions-item>

        <n-descriptions-item label="Edge WebView2">
          <n-space align="center">
            <n-tag size="small" :type="appStore.envCheck.webView2Ok ? 'success' : 'warning'">
              {{ appStore.envCheck.webView2Ok ? `已就绪 v${appStore.envCheck.webView2Version}` : '未检测到注册表项' }}
            </n-tag>
            <n-text depth="3" style="font-size: 12px">
              DataManager 界面渲染内核
            </n-text>
          </n-space>
        </n-descriptions-item>

        <n-descriptions-item label="程序绿色根目录">
          <n-text code>{{ appStore.appInfo?.appRoot || '-' }}</n-text>
        </n-descriptions-item>
      </n-descriptions>
    </n-card>
  </n-space>
</template>
