<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NDescriptions,
  NDescriptionsItem,
  NDrawer,
  NDrawerContent,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NRadioButton,
  NRadioGroup,
  NSelect,
  NSpace,
  NSpin,
  NSwitch,
  NTabPane,
  NTabs,
  NTag,
  NText,
  useMessage,
} from 'naive-ui'
import type { FormConfig } from '../../bindings/datamanager/internal/adapter/models'
import type { InstanceView } from '../../bindings/datamanager/internal/config/models'
import { useAppStore } from '../stores/app'
import { useInstancesStore } from '../stores/instances'
import { engineMeta, isWebEngine } from '../utils/engine'
import CodeEditor from './CodeEditor.vue'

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

const activeTab = ref<'overview' | 'form' | 'raw'>('form')
const loading = ref(false)
const savingForm = ref(false)
const savingRaw = ref(false)
const restarting = ref(false)
const needRestartHint = ref(false)
const configPath = ref('')
const rawContent = ref('')

const form = reactive<FormConfig>({
  engine: 'mysql',
  port: 3306,
  bindAddress: '127.0.0.1',
  characterSetServer: 'utf8mb4',
  maxConnections: 200,
  innodbBufferPoolSize: '128M',
  sharedBuffers: '128MB',
  requirePass: '',
  appendOnly: false,
  maxMemory: '',
  consolePort: 9001,
  rootUser: 'minioadmin',
  rootPassword: 'minioadmin',
  shutdownPort: 8005,
})

const pgBufferOptions = [
  { label: '128MB（默认）', value: '128MB' },
  { label: '256MB', value: '256MB' },
  { label: '512MB', value: '512MB' },
  { label: '1GB', value: '1GB' },
]

const charsetOptions = [
  { label: 'utf8mb4（推荐）', value: 'utf8mb4' },
  { label: 'utf8mb3', value: 'utf8mb3' },
  { label: 'latin1', value: 'latin1' },
]

const bufferPoolOptions = [
  { label: '128M（轻量默认）', value: '128M' },
  { label: '256M', value: '256M' },
  { label: '512M', value: '512M' },
  { label: '1G', value: '1G' },
]

const redisMemOptions = [
  { label: '不限制（默认）', value: '' },
  { label: '128mb', value: '128mb' },
  { label: '256mb', value: '256mb' },
  { label: '512mb', value: '512mb' },
  { label: '1gb', value: '1gb' },
]

async function loadBundle(id: string) {
  loading.value = true
  try {
    const bundle = await instancesStore.getInstanceConfig(id)
    if (props.instance?.id !== id) return
    configPath.value = bundle.configPath
    rawContent.value = bundle.raw
    Object.assign(form, bundle.form)
  } catch (err) {
    if (props.instance?.id === id) {
      message.error(`加载配置失败: ${err instanceof Error ? err.message : String(err)}`)
    }
  } finally {
    if (props.instance?.id === id || !props.show) {
      loading.value = false
    }
  }
}

watch(
  () => [props.show, props.instance?.id] as const,
  ([visible, id]) => {
    if (visible && id) {
      needRestartHint.value = false
      void loadBundle(id)
    }
  }
)

async function handleSaveForm() {
  if (!props.instance) return
  savingForm.value = true
  try {
    const updated = await instancesStore.saveInstanceFormConfig(props.instance.id, { ...form })
    await loadBundle(props.instance.id)
    if (updated.status === 'running') {
      needRestartHint.value = true
    }
    message.success('常用配置已保存')
  } catch (err) {
    message.error(`保存失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    savingForm.value = false
  }
}

async function handleSaveRaw() {
  if (!props.instance) return
  savingRaw.value = true
  try {
    const updated = await instancesStore.saveInstanceRawConfig(props.instance.id, rawContent.value)
    await loadBundle(props.instance.id)
    if (updated.status === 'running') {
      needRestartHint.value = true
    }
    message.success('原始配置文件已保存')
  } catch (err) {
    message.error(`保存失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    savingRaw.value = false
  }
}

async function handleRestartNow() {
  if (!props.instance) return
  restarting.value = true
  try {
    await instancesStore.restartInstance(props.instance.id)
    needRestartHint.value = false
    message.success(`${props.instance.name} 已重启并加载新配置`)
  } catch (err) {
    message.error(`重启失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    restarting.value = false
  }
}

async function handleCopyConn() {
  if (!props.instance?.connectionString) return
  try {
    await navigator.clipboard.writeText(props.instance.connectionString)
    message.success('已复制连接串')
  } catch (err) {
    message.error(`复制失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}
</script>

<template>
  <n-drawer
    :show="show"
    :width="740"
    style="max-width: 95vw"
    @update:show="(v) => emit('update:show', v)"
  >
    <n-drawer-content
      v-if="instance"
      :title="`${instance.name} · 配置与概览`"
      closable
    >
      <n-spin :show="loading">
        <n-space vertical :size="14">
          <n-alert v-if="needRestartHint" type="warning">
            <n-space align="center" justify="space-between">
              <span>配置已保存到文件，服务当前正在运行中，需要重启后生效。</span>
              <n-button size="tiny" type="warning" :loading="restarting" @click="handleRestartNow">
                立即重启生效
              </n-button>
            </n-space>
          </n-alert>

          <n-tabs v-model:value="activeTab" type="line" animated>
            <n-tab-pane name="overview" tab="概览与路径">
              <n-descriptions :column="1" bordered size="small" label-placement="left">
                <n-descriptions-item label="服务引擎">
                  <n-tag size="small" :type="engineMeta(instance.engine).tagType">
                    {{ engineMeta(instance.engine).label }} {{ instance.version }}
                  </n-tag>
                </n-descriptions-item>
                <n-descriptions-item label="连接串">
                  <n-space align="center">
                    <n-text code>{{ instance.connectionString }}</n-text>
                    <n-button size="tiny" secondary @click="handleCopyConn">复制</n-button>
                  </n-space>
                </n-descriptions-item>
                <n-descriptions-item label="安装目录">
                  <n-text code>{{ instance.resolvedInstallPath }}</n-text>
                </n-descriptions-item>
                <n-descriptions-item :label="isWebEngine(instance.engine) ? '站点目录' : '数据目录'">
                  <n-text code>{{ instance.resolvedDataPath }}</n-text>
                </n-descriptions-item>
                <n-descriptions-item label="配置文件">
                  <n-text code>{{ configPath || instance.resolvedConfigPath }}</n-text>
                </n-descriptions-item>
                <n-descriptions-item label="日志文件">
                  <n-text code>{{ instance.resolvedLogPath }}</n-text>
                </n-descriptions-item>
              </n-descriptions>
            </n-tab-pane>

            <n-tab-pane name="form" tab="常用配置（表单模式）">
              <n-form label-placement="left" label-width="145" size="small">
                <n-form-item label="服务端口">
                  <n-input-number v-model:value="form.port" :min="1" :max="65535" style="width: 180px" />
                </n-form-item>

                <n-form-item label="监听地址">
                  <n-radio-group v-model:value="form.bindAddress">
                    <n-radio-button value="127.0.0.1">仅本机 (127.0.0.1)</n-radio-button>
                    <n-radio-button value="0.0.0.0">局域网可连 (0.0.0.0)</n-radio-button>
                  </n-radio-group>
                </n-form-item>

                <template v-if="form.engine === 'mysql' || form.engine === 'mariadb'">
                  <n-form-item label="默认字符集">
                    <n-select
                      v-model:value="form.characterSetServer"
                      :options="charsetOptions"
                      style="width: 220px"
                    />
                  </n-form-item>
                  <n-form-item label="最大连接数">
                    <n-input-number
                      v-model:value="form.maxConnections"
                      :min="10"
                      :max="10000"
                      style="width: 180px"
                    />
                  </n-form-item>
                  <n-form-item label="InnoDB 缓冲池">
                    <n-select
                      v-model:value="form.innodbBufferPoolSize"
                      :options="bufferPoolOptions"
                      filterable
                      tag
                      style="width: 220px"
                    />
                  </n-form-item>
                </template>

                <template v-else-if="form.engine === 'postgresql'">
                  <n-form-item label="最大连接数">
                    <n-input-number
                      v-model:value="form.maxConnections"
                      :min="10"
                      :max="10000"
                      style="width: 180px"
                    />
                  </n-form-item>
                  <n-form-item label="shared_buffers">
                    <n-select
                      v-model:value="form.sharedBuffers"
                      :options="pgBufferOptions"
                      filterable
                      tag
                      style="width: 220px"
                    />
                  </n-form-item>
                </template>

                <template v-else-if="form.engine === 'mongodb'">
                  <n-alert type="info" style="margin-bottom: 12px">
                    MongoDB 更多存储引擎、副本集或鉴权参数，可切换到右侧「原始配置文件（源码）」编辑 YAML 格式的 mongod.cfg。
                  </n-alert>
                </template>

                <template v-else-if="form.engine === 'minio'">
                  <n-form-item label="Web 控制台端口">
                    <n-input-number v-model:value="form.consolePort" :min="1" :max="65535" style="width: 180px" />
                  </n-form-item>
                  <n-form-item label="管理员账号">
                    <n-input v-model:value="form.rootUser" placeholder="默认 minioadmin" style="max-width: 260px" />
                  </n-form-item>
                  <n-form-item label="管理员密码">
                    <n-input
                      v-model:value="form.rootPassword"
                      type="password"
                      show-password-on="click"
                      placeholder="不少于 8 位（默认 minioadmin）"
                      style="max-width: 260px"
                    />
                  </n-form-item>
                </template>

                <template v-else-if="form.engine === 'tomcat'">
                  <n-form-item label="Shutdown 端口">
                    <n-input-number v-model:value="form.shutdownPort" :min="1" :max="65535" style="width: 180px" />
                  </n-form-item>
                  <n-alert type="info" style="margin-bottom: 12px">
                    Tomcat 启动时会自动将本机 JDK（可在「设置中心」探测/指定）注入临时 JAVA_HOME；更多 Connector、虚拟主机与 UTF-8 参数可切换到「原始配置文件（源码）」编辑 <n-text code>conf/server.xml</n-text>。
                  </n-alert>
                </template>

                <template v-else-if="form.engine === 'nginx'">
                  <n-alert type="info" style="margin-bottom: 12px">
                    Nginx 的反向代理（proxy_pass）、rewrite 与静态站点 location 规则，请切换到右侧「原始配置文件（源码）」直接编辑 <n-text code>conf/nginx.conf</n-text>。
                  </n-alert>
                </template>

                <template v-else-if="form.engine === 'apache'">
                  <n-alert type="info" style="margin-bottom: 12px">
                    Apache HTTP Server 启动前会自动校验并同步 <n-text code>SRVROOT</n-text> 与站点目录；模块启用与 VirtualHost 配置可切换到右侧「原始配置文件（源码）」编辑 <n-text code>conf/httpd.conf</n-text>。
                  </n-alert>
                </template>

                <template v-else-if="form.engine === 'redis'">
                  <n-form-item label="访问密码">
                    <n-input
                      v-model:value="form.requirePass"
                      type="password"
                      show-password-on="click"
                      placeholder="留空表示无密码（本地调试推荐留空）"
                      style="max-width: 300px"
                    />
                  </n-form-item>
                  <n-form-item label="AOF 持久化">
                    <n-space align="center">
                      <n-switch v-model:value="form.appendOnly" />
                      <n-text depth="3" style="font-size: 12px">
                        {{ form.appendOnly ? '已开启 (appendonly yes)' : '关闭 (仅 RDB 快照)' }}
                      </n-text>
                    </n-space>
                  </n-form-item>
                  <n-form-item label="最大内存上限">
                    <n-select
                      v-model:value="form.maxMemory"
                      :options="redisMemOptions"
                      filterable
                      tag
                      style="width: 220px"
                    />
                  </n-form-item>
                </template>

                <n-form-item label=" ">
                  <n-button type="primary" :loading="savingForm" @click="handleSaveForm">
                    保存常用配置
                  </n-button>
                </n-form-item>
              </n-form>
            </n-tab-pane>

            <n-tab-pane name="raw" tab="原始配置文件（源码）">
              <n-space vertical :size="10">
                <n-space align="center" justify="space-between">
                  <n-text depth="3" style="font-size: 12px">
                    正在编辑：<n-text code>{{ configPath }}</n-text>
                  </n-text>
                  <n-space :size="8">
                    <n-button size="small" secondary @click="loadBundle(instance.id)">
                      重新读取
                    </n-button>
                    <n-button size="small" type="primary" :loading="savingRaw" @click="handleSaveRaw">
                      校验并保存源码
                    </n-button>
                  </n-space>
                </n-space>

                <CodeEditor v-model="rawContent" :dark="appStore.effectiveDark" />
              </n-space>
            </n-tab-pane>
          </n-tabs>
        </n-space>
      </n-spin>
    </n-drawer-content>
  </n-drawer>
</template>
