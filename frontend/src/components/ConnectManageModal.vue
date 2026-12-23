<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NIcon,
  NInput,
  NModal,
  NPopconfirm,
  NSelect,
  NSpace,
  NTabPane,
  NTabs,
  NTag,
  NText,
  useMessage,
} from 'naive-ui'
import {
  AddOutline,
  CopyOutline,
  EyeOffOutline,
  EyeOutline,
  KeyOutline,
  RefreshOutline,
  ServerOutline,
  TrashOutline,
} from '@vicons/ionicons5'
import type { ConnectionSnippets, MySQLDatabasesResult } from '../../bindings/datamanager/internal/adapter/models'
import type { InstanceView } from '../../bindings/datamanager/internal/config/models'
import { useInstancesStore } from '../stores/instances'
import { isSQLEngine, isWebEngine } from '../utils/engine'

const props = defineProps<{
  show: boolean
  instance: InstanceView | null
  initialTab?: 'connect' | 'password' | 'databases'
}>()

const emit = defineEmits<{
  (e: 'update:show', val: boolean): void
}>()

const message = useMessage()
const instancesStore = useInstancesStore()

const activeTab = ref<'connect' | 'password' | 'databases'>('connect')
const dbNameInput = ref('')
const snippets = ref<ConnectionSnippets | null>(null)
const loadingSnippets = ref(false)
const revealPass = ref(false)

// Password reset form
const oldPassword = ref('')
const newPassword = ref('')
const resettingPass = ref(false)
const resetNotice = ref('')

// Database manager form
const databases = ref<MySQLDatabasesResult>({ userDatabases: [], systemDatabases: [] })
const userDBList = computed(() => databases.value.userDatabases ?? [])
const systemDBList = computed(() => databases.value.systemDatabases ?? [])
const loadingDBs = ref(false)
const newDBName = ref('')
const newDBCharset = ref('utf8mb4')
const creatingDB = ref(false)

const isSQL = computed(() => (props.instance ? isSQLEngine(props.instance.engine) : false))
const isWeb = computed(() => (props.instance ? isWebEngine(props.instance.engine) : false))
const isRunning = computed(() => props.instance?.status === 'running')
const supportsPassReset = computed(() => {
  const e = props.instance?.engine
  return e === 'mysql' || e === 'mariadb' || e === 'postgresql' || e === 'redis' || e === 'minio'
})

const charsetOptions = computed(() => {
  if (props.instance?.engine === 'postgresql') {
    return [
      { label: 'UTF8（推荐）', value: 'UTF8' },
      { label: 'LATIN1', value: 'LATIN1' },
      { label: 'SQL_ASCII', value: 'SQL_ASCII' },
    ]
  }
  return [
    { label: 'utf8mb4（推荐）', value: 'utf8mb4' },
    { label: 'utf8mb3', value: 'utf8mb3' },
    { label: 'latin1', value: 'latin1' },
  ]
})

async function loadSnippets() {
  if (!props.instance) return
  loadingSnippets.value = true
  try {
    snippets.value = await instancesStore.getConnectionSnippets(props.instance.id, dbNameInput.value)
  } catch (err) {
    message.error(`加载连接模板失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    loadingSnippets.value = false
  }
}

async function loadDBList() {
  if (!props.instance || !isSQL.value || !isRunning.value) return
  loadingDBs.value = true
  try {
    databases.value = await instancesStore.listDatabases(props.instance.id, '')
  } catch (err) {
    message.error(`查询数据库失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    loadingDBs.value = false
  }
}

watch(
  () => [props.show, props.instance?.id] as const,
  async ([visible], _prev, onCleanup) => {
    let stale = false
    onCleanup(() => {
      stale = true
    })
    if (!visible || !props.instance) return
    activeTab.value = props.initialTab || 'connect'
    dbNameInput.value = ''
    oldPassword.value = ''
    newPassword.value = ''
    resetNotice.value = ''
    newDBName.value = ''
    newDBCharset.value = props.instance.engine === 'postgresql' ? 'UTF8' : 'utf8mb4'
    await loadSnippets()
    if (stale) return
    if (isSQL.value && isRunning.value) {
      await loadDBList()
    } else {
      databases.value = { userDatabases: [], systemDatabases: [] }
    }
  }
)

watch(activeTab, async (tab) => {
  if (tab === 'databases' && isSQL.value && isRunning.value && userDBList.value.length === 0) {
    await loadDBList()
  }
})

async function copyText(label: string, val?: string) {
  if (!val) return
  try {
    await navigator.clipboard.writeText(val)
    message.success(`已复制 ${label}`)
  } catch (err) {
    message.error(`复制失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleStartAndLoadDBs() {
  if (!props.instance) return
  try {
    await instancesStore.startInstance(props.instance.id)
    await loadDBList()
  } catch (err) {
    message.error(`启动失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}

async function handleResetPassword() {
  if (!props.instance) return
  if (props.instance.engine === 'minio' && newPassword.value.trim().length < 8) {
    message.warning('MinIO 管理员密码至少需要 8 位字符')
    return
  }
  resettingPass.value = true
  resetNotice.value = ''
  try {
    const res = await instancesStore.resetPassword({
      instanceId: props.instance.id,
      oldPassword: oldPassword.value,
      newPassword: newPassword.value,
    })
    resetNotice.value = res.message
    message.success(res.message)
    oldPassword.value = ''
    await loadSnippets()
  } catch (err) {
    message.error(`改密失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    resettingPass.value = false
  }
}

async function handleCreateDB() {
  if (!props.instance) return
  const name = newDBName.value.trim()
  if (!name) {
    message.warning('请输入要创建的数据库名称')
    return
  }
  creatingDB.value = true
  try {
    await instancesStore.createDatabase({
      instanceId: props.instance.id,
      dbName: name,
      charset: newDBCharset.value,
      password: '',
    })
    message.success(`数据库「${name}」创建成功`)
    newDBName.value = ''
    dbNameInput.value = name
    await Promise.all([loadDBList(), loadSnippets()])
  } catch (err) {
    message.error(`建库失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    creatingDB.value = false
  }
}

async function handleDropDB(name: string) {
  if (!props.instance) return
  try {
    await instancesStore.dropDatabase({
      instanceId: props.instance.id,
      dbName: name,
      password: '',
    })
    message.success(`已删除数据库「${name}」`)
    if (dbNameInput.value === name) {
      dbNameInput.value = ''
    }
    await Promise.all([loadDBList(), loadSnippets()])
  } catch (err) {
    message.error(`删库失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}
</script>

<template>
  <n-modal
    :show="show"
    preset="card"
    :title="instance ? `连接与凭证管理 · ${instance.name}` : '连接与凭证管理'"
    style="width: 660px; max-width: 94vw"
    @update:show="emit('update:show', $event)"
  >
    <n-tabs v-if="instance" v-model:value="activeTab" type="line" animated>
      <n-tab-pane name="connect" :tab="isWeb ? '访问地址与 .env' : '连接串与 .env'">
        <n-space vertical :size="12">
          <div v-if="!isWeb" style="display: flex; gap: 8px; align-items: center">
            <n-input
              v-model:value="dbNameInput"
              size="small"
              placeholder="可选：目标数据库名（如 shop_dev），用于生成 URI 与 .env"
              @keyup.enter="loadSnippets"
            />
            <n-button size="small" secondary :loading="loadingSnippets" @click="loadSnippets">
              生成模板
            </n-button>
          </div>

          <div v-if="snippets" class="dm-surface-tile" style="padding: 10px 12px">
            <n-space align="center" justify="space-between" wrap>
              <n-space align="center" :size="10" wrap>
                <n-tag size="small" :bordered="false" class="dm-metric-num">
                  {{ snippets.host }}:{{ snippets.port }}
                </n-tag>
                <n-text v-if="isWeb" depth="3" style="font-size: 12px">
                  本地 Web 服务器 HTTP 访问地址
                </n-text>
                <template v-else>
                  <n-text depth="2" style="font-size: 12px">
                    用户：<n-text code>{{ snippets.user || '-' }}</n-text>
                  </n-text>
                  <n-space align="center" :size="4">
                    <n-text depth="2" style="font-size: 12px">
                      密码：
                      <n-text code>
                        {{
                          snippets.password
                            ? revealPass
                              ? snippets.password
                              : '••••••••'
                            : '(空密码)'
                        }}
                      </n-text>
                    </n-text>
                    <n-button
                      v-if="snippets.password"
                      text
                      size="tiny"
                      :title="revealPass ? '隐藏密码' : '显示密码'"
                      :aria-label="revealPass ? '隐藏密码' : '显示密码'"
                      @click="revealPass = !revealPass"
                    >
                      <template #icon>
                        <n-icon><EyeOffOutline v-if="revealPass" /><EyeOutline v-else /></n-icon>
                      </template>
                    </n-button>
                  </n-space>
                </template>
              </n-space>
              <n-button
                v-if="supportsPassReset"
                size="tiny"
                secondary
                @click="activeTab = 'password'"
              >
                <template #icon><n-icon><KeyOutline /></n-icon></template>
                修改 / 重置密码
              </n-button>
            </n-space>
          </div>

          <template v-if="snippets">
            <div>
              <n-space align="center" justify="space-between" style="margin-bottom: 4px">
                <n-text depth="2" style="font-size: 12px; font-weight: 600">标准 URI</n-text>
                <n-button text size="tiny" type="primary" @click="copyText('URI 连接串', snippets.uri)">
                  <template #icon><n-icon><CopyOutline /></n-icon></template>
                  复制 URI
                </n-button>
              </n-space>
              <div class="dm-terminal-panel" style="padding: 8px 10px; font-size: 12px; word-break: break-all">
                {{ snippets.uri }}
              </div>
            </div>

            <div v-if="snippets.jdbc">
              <n-space align="center" justify="space-between" style="margin-bottom: 4px">
                <n-text depth="2" style="font-size: 12px; font-weight: 600">JDBC 连接串</n-text>
                <n-button text size="tiny" type="primary" @click="copyText('JDBC 连接串', snippets.jdbc)">
                  <template #icon><n-icon><CopyOutline /></n-icon></template>
                  复制 JDBC
                </n-button>
              </n-space>
              <div class="dm-terminal-panel" style="padding: 8px 10px; font-size: 12px; word-break: break-all">
                {{ snippets.jdbc }}
              </div>
            </div>

            <div>
              <n-space align="center" justify="space-between" style="margin-bottom: 4px">
                <n-text depth="2" style="font-size: 12px; font-weight: 600">.env 环境变量片段</n-text>
                <n-button text size="tiny" type="primary" @click="copyText('.env 片段', snippets.env)">
                  <template #icon><n-icon><CopyOutline /></n-icon></template>
                  复制 .env
                </n-button>
              </n-space>
              <pre
                class="dm-terminal-panel"
                style="margin: 0; padding: 8px 10px; font-size: 12px; white-space: pre-wrap; word-break: break-all"
              >{{ snippets.env }}</pre>
            </div>
          </template>
        </n-space>
      </n-tab-pane>

      <n-tab-pane v-if="supportsPassReset" name="password" tab="重置管理员密码">
        <n-space vertical :size="12">
          <n-alert type="info">
            <template v-if="instance.engine === 'mysql' || instance.engine === 'mariadb'">
              当前为<strong>{{ isRunning ? '运行中（在线改密）' : '已停止（离线安全模式改密）' }}</strong>：
              忘记旧密码时，先停止实例再提交新密码，管家会自动以安全模式重置 root 密码并记录到实例档案。
            </template>
            <template v-else-if="instance.engine === 'postgresql'">
              当前为<strong>{{ isRunning ? '运行中（在线 ALTER USER）' : '已停止（临时本地 trust 模式改密）' }}</strong>：
              留空新密码可恢复无密码状态（仅限本地 trust 测试）。
            </template>
            <template v-else-if="instance.engine === 'redis'">
              会同步更新配置文件 <n-text code>requirepass</n-text>；若 Redis 正在运行，还会发送 <n-text code>CONFIG SET</n-text> 立即生效。留空即取消密码。
            </template>
            <template v-else-if="instance.engine === 'minio'">
              会更新 <n-text code>minio.env</n-text> 中的管理员密码（至少 8 位）；若正在运行，重启后生效。
            </template>
          </n-alert>

          <n-input
            v-if="isRunning && (instance.engine === 'mysql' || instance.engine === 'mariadb' || instance.engine === 'postgresql' || instance.engine === 'redis')"
            v-model:value="oldPassword"
            type="password"
            show-password-on="click"
            size="small"
            placeholder="旧密码（若之前在管家改过或为空密码，可直接留空）"
          />

          <n-input
            v-model:value="newPassword"
            type="password"
            show-password-on="click"
            size="small"
            :placeholder="instance.engine === 'minio' ? '请输入新密码（至少 8 位字符）' : '请输入新密码（留空表示清为空密码）'"
          />

          <n-alert v-if="resetNotice" type="success">
            {{ resetNotice }}
          </n-alert>

          <n-space justify="end">
            <n-button type="primary" size="small" :loading="resettingPass" @click="handleResetPassword">
              <template #icon><n-icon><KeyOutline /></n-icon></template>
              立即重置密码
            </n-button>
          </n-space>
        </n-space>
      </n-tab-pane>

      <n-tab-pane v-if="isSQL" name="databases" tab="轻量建库 / 删库">
        <n-space vertical :size="12">
          <n-alert v-if="!isRunning" type="warning">
            <n-space align="center" justify="space-between">
              <span>请先启动 <strong>{{ instance.name }}</strong>，才能直接在线查看和创建数据库。</span>
              <n-button size="tiny" type="primary" @click="handleStartAndLoadDBs">
                立即启动
              </n-button>
            </n-space>
          </n-alert>

          <template v-else>
            <div class="dm-surface-tile" style="padding: 10px 12px">
              <n-space align="center" :size="8" wrap>
                <n-input
                  v-model:value="newDBName"
                  size="small"
                  style="width: 220px"
                  placeholder="新数据库名（如 shop_dev）"
                  @keyup.enter="handleCreateDB"
                />
                <n-select
                  v-model:value="newDBCharset"
                  size="small"
                  style="width: 150px"
                  :options="charsetOptions"
                />
                <n-button size="small" type="primary" :loading="creatingDB" @click="handleCreateDB">
                  <template #icon><n-icon><AddOutline /></n-icon></template>
                  新建数据库
                </n-button>
                <n-button size="small" secondary :loading="loadingDBs" @click="loadDBList">
                  <template #icon><n-icon><RefreshOutline /></n-icon></template>
                  刷新列表
                </n-button>
              </n-space>
            </div>

            <div>
              <n-text depth="3" style="font-size: 12px; display: block; margin-bottom: 6px">
                业务数据库（{{ userDBList.length }}）
              </n-text>
              <div v-if="userDBList.length === 0" style="font-size: 12px; opacity: 0.7">
                当前暂无自定义业务库，可在上方快速创建一个。
              </div>
              <n-space v-else vertical :size="6">
                <div
                  v-for="db in userDBList"
                  :key="db"
                  class="dm-surface-tile"
                  style="display: flex; align-items: center; justify-content: space-between; padding: 6px 10px"
                >
                  <n-space align="center" :size="8">
                    <n-icon size="14"><ServerOutline /></n-icon>
                    <n-text code>{{ db }}</n-text>
                  </n-space>
                  <n-space :size="6">
                    <n-button
                      size="tiny"
                      secondary
                      @click="dbNameInput = db; activeTab = 'connect'; loadSnippets()"
                    >
                      生成连接串
                    </n-button>
                    <n-popconfirm @positive-click="handleDropDB(db)">
                      <template #trigger>
                        <n-button size="tiny" tertiary type="error">
                          <template #icon><n-icon><TrashOutline /></n-icon></template>
                          删除
                        </n-button>
                      </template>
                      确认永久删除数据库「{{ db }}」吗？此操作不可恢复。
                    </n-popconfirm>
                  </n-space>
                </div>
              </n-space>
            </div>

            <div v-if="systemDBList.length > 0">
              <n-text depth="3" style="font-size: 12px; display: block; margin-bottom: 4px">
                受保护系统库（禁止删除）
              </n-text>
              <n-space :size="6" wrap>
                <n-tag v-for="sdb in systemDBList" :key="sdb" size="tiny" :bordered="false">
                  {{ sdb }}
                </n-tag>
              </n-space>
            </div>
          </template>
        </n-space>
      </n-tab-pane>
    </n-tabs>
  </n-modal>
</template>
