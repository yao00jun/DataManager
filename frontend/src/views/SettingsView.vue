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
import { useInstancesStore } from '../stores/instances'
import { useSettingsStore } from '../stores/settings'
import ThemeGallery from '../components/ThemeGallery.vue'

const message = useMessage()
const appStore = useAppStore()
const instancesStore = useInstancesStore()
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
    await settingsStore.patchSettings({
      defaultInstallDir: form.defaultInstallDir,
      defaultBackupDir: form.defaultBackupDir,
      closeBehavior: form.closeBehavior,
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

async function handlePickClientExe(clientId: string, clientName: string) {
  try {
    const selected = await appStore.pickExecutableFile(`选择 ${clientName} 主程序 (.exe)`)
    if (!selected) return
    const nextMap = { ...(settingsStore.current?.externalClients || {}), [clientId]: selected }
    await settingsStore.patchSettings({ externalClients: nextMap })
    await instancesStore.loadExternalClients()
    message.success(`已绑定 ${clientName} 路径`)
  } catch (err) {
    message.error(`设置路径失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleClearClientExe(clientId: string, clientName: string) {
  try {
    const nextMap = { ...(settingsStore.current?.externalClients || {}) }
    delete nextMap[clientId]
    await settingsStore.patchSettings({ externalClients: nextMap })
    await instancesStore.loadExternalClients()
    message.info(`已清除 ${clientName} 自定义路径，改用自动探测`)
  } catch (err) {
    message.error(`清除失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleRefreshJDKs() {
  try {
    const list = await appStore.detectJavaJDKs(settingsStore.current?.javaHome || '')
    message.success(`JDK 扫描完成，共发现 ${list.length} 个可用环境`)
  } catch (err) {
    message.error(`JDK 扫描失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handlePickJavaHome() {
  try {
    const selected = await appStore.pickDirectory(
      '选择 JDK 安装根目录（目录内应包含 bin\\java.exe）',
      settingsStore.current?.javaHome || ''
    )
    if (!selected) return
    await settingsStore.patchSettings({ javaHome: selected })
    await appStore.detectJavaJDKs(selected)
    message.success('已保存自定义 JDK 路径（仅供软件内 Tomcat 运行使用）')
  } catch (err) {
    message.error(`设置 JDK 失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleUseDetectedJDK(home: string) {
  try {
    await settingsStore.patchSettings({ javaHome: home })
    await appStore.detectJavaJDKs(home)
    message.success(`已绑定默认 JDK：${home}`)
  } catch (err) {
    message.error(`绑定失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleClearJavaHome() {
  try {
    await settingsStore.patchSettings({ javaHome: '' })
    await appStore.detectJavaJDKs('')
    message.info('已切回自动探测本机 JDK')
  } catch (err) {
    message.error(`清除失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

onMounted(() => {
  if (!appStore.envCheck) {
    void appStore.checkEnvironment()
  }
  void instancesStore.loadExternalClients()
  void appStore.detectJavaJDKs(settingsStore.current?.javaHome || '')
})
</script>

<template>
  <n-space vertical :size="16">
    <n-card title="外观主题与桌面质感（IntelliJ Islands）" size="small">
      <template #header-extra>
        <n-tag size="tiny" :bordered="false" type="info">实时生效并自动保存</n-tag>
      </template>
      <ThemeGallery />
    </n-card>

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

        <n-descriptions-item label="轻量 CLI 命令行">
          <n-space align="center" :size="8" wrap>
            <n-text code>datamanager.exe cli status</n-text>
            <n-text code>datamanager.exe cli up &lt;服务组&gt;</n-text>
            <n-text depth="3" style="font-size: 12px">（主程序运行时直接联动控制面）</n-text>
          </n-space>
        </n-descriptions-item>
      </n-descriptions>
    </n-card>

    <n-card title="Java / JDK 运行环境（Tomcat 所需）" size="small">
      <template #header-extra>
        <n-space :size="6">
          <n-button size="tiny" secondary :loading="appStore.detectingJDKs" @click="handleRefreshJDKs">
            重新探测 JDK
          </n-button>
          <n-button size="tiny" secondary @click="handlePickJavaHome">
            手动指定目录
          </n-button>
          <n-button
            v-if="settingsStore.current?.javaHome"
            size="tiny"
            tertiary
            type="warning"
            @click="handleClearJavaHome"
          >
            改回自动探测
          </n-button>
        </n-space>
      </template>

      <n-space vertical :size="8">
        <n-space align="center" :size="8" wrap>
          <n-tag size="small" :bordered="false" :type="settingsStore.current?.javaHome ? 'info' : 'default'">
            {{ settingsStore.current?.javaHome ? '当前已指定 JDK' : '当前模式：自动探测本机 JDK' }}
          </n-tag>
          <n-text v-if="settingsStore.current?.javaHome" code style="font-size: 12px">
            {{ settingsStore.current.javaHome }}
          </n-text>
          <n-text v-else depth="3" style="font-size: 12px">
            启动 Tomcat 时自动注入临时 JAVA_HOME，不修改 Windows 系统环境变量。
          </n-text>
        </n-space>

        <n-alert v-if="appStore.detectedJDKs.length === 0" type="warning">
          未在本机常见目录检测到 JDK（Java 8~21）。如果您需要使用 Apache Tomcat，请先在本机安装 JDK 或点击右上角「手动指定目录」（目录内需包含 <n-text code>bin\java.exe</n-text>）。
        </n-alert>

        <div
          v-for="jdk in appStore.detectedJDKs"
          :key="jdk.home"
          class="dm-surface-tile"
          style="display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 8px 10px"
        >
          <div style="min-width: 0; flex: 1">
            <n-space align="center" :size="6">
              <span style="font-weight: 600; font-size: 13px">JDK {{ jdk.version || '未知版本' }}</span>
              <n-tag
                size="tiny"
                :bordered="false"
                :type="jdk.source === 'configured' || settingsStore.current?.javaHome === jdk.home ? 'success' : 'default'"
              >
                {{
                  jdk.source === 'configured' || settingsStore.current?.javaHome === jdk.home
                    ? '当前启用'
                    : jdk.source === 'env'
                      ? 'JAVA_HOME'
                      : jdk.source === 'path'
                        ? 'PATH'
                        : '扫描发现'
                }}
              </n-tag>
            </n-space>
            <div style="font-size: 11px; margin-top: 2px; word-break: break-all">
              <n-text code>{{ jdk.home }}</n-text>
            </div>
          </div>

          <n-button
            v-if="settingsStore.current?.javaHome !== jdk.home"
            size="tiny"
            secondary
            @click="handleUseDetectedJDK(jdk.home)"
          >
            设为 Tomcat 默认
          </n-button>
        </div>
      </n-space>
    </n-card>

    <n-card title="外部桌面客户端直连（DBeaver / Navicat / HeidiSQL / RedisInsight 等）" size="small">
      <template #header-extra>
        <n-button size="tiny" secondary @click="instancesStore.loadExternalClients()">
          重新扫描探测
        </n-button>
      </template>

      <n-space vertical :size="8">
        <n-text depth="3" style="font-size: 12px">
          绑定本地数据库 GUI 工具后，可在服务卡片直接一键打开（DBeaver / HeidiSQL / MongoDB Compass 支持直传连接参数，其余工具自动复制 URI 方便粘贴）。
        </n-text>

        <div
          v-for="cli in instancesStore.externalClients"
          :key="cli.id"
          class="dm-surface-tile"
          style="display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 8px 10px"
        >
          <div style="min-width: 0; flex: 1">
            <n-space align="center" :size="6">
              <span style="font-weight: 600; font-size: 13px">{{ cli.name }}</span>
              <n-tag size="tiny" :bordered="false" :type="cli.available ? 'success' : 'default'">
                {{ cli.available ? (cli.configuredPath ? '已手动绑定' : '已自动探测') : '未检测到' }}
              </n-tag>
              <n-tag v-if="cli.supportsConnArg" size="tiny" :bordered="false" type="info">
                支持直传连接参数
              </n-tag>
            </n-space>
            <div style="font-size: 11px; margin-top: 2px; word-break: break-all">
              <n-text v-if="cli.effectivePath" code>{{ cli.effectivePath }}</n-text>
              <n-text v-else depth="3">未在默认目录检测到，可点击右侧手动选择 .exe</n-text>
            </div>
          </div>

          <n-space :size="6" style="flex-shrink: 0">
            <n-button size="tiny" secondary @click="handlePickClientExe(cli.id, cli.name)">
              选择 .exe
            </n-button>
            <n-button
              v-if="cli.configuredPath"
              size="tiny"
              tertiary
              type="warning"
              @click="handleClearClientExe(cli.id, cli.name)"
            >
              重置
            </n-button>
          </n-space>
        </div>
      </n-space>
    </n-card>
  </n-space>
</template>
