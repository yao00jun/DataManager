<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NCheckbox,
  NCheckboxGroup,
  NDrawer,
  NDrawerContent,
  NEmpty,
  NForm,
  NFormItem,
  NIcon,
  NInput,
  NPopconfirm,
  NRadioButton,
  NRadioGroup,
  NSpace,
  NSwitch,
  NTabPane,
  NTabs,
  NTag,
  NText,
  useMessage,
} from 'naive-ui'
import {
  CloudDownloadOutline,
  FolderOpenOutline,
  RefreshOutline,
  TrashOutline,
} from '@vicons/ionicons5'
import type { InstanceView } from '../../bindings/datamanager/internal/config/models'
import type { BackupRecord } from '../../bindings/datamanager/internal/service/models'
import { useAppStore } from '../stores/app'
import { useBackupStore } from '../stores/backup'
import { engineMeta, isSQLEngine } from '../utils/engine'

const props = defineProps<{
  show: boolean
  instance: InstanceView | null
}>()

const emit = defineEmits<{
  (e: 'update:show', val: boolean): void
}>()

const message = useMessage()
const appStore = useAppStore()
const backupStore = useBackupStore()

const activeTab = ref<'export' | 'restore' | 'history'>('export')
const loadingDBs = ref(false)
const exporting = ref(false)
const restoring = ref(false)
const dbList = ref<string[]>([])
const systemDBs = ref<string[]>([])
const dbLoadedOnce = ref(false)
const dbLoadError = ref('')
const scopeName = ref('')

const exportForm = reactive({
  password: '',
  databases: [] as string[],
  schemaOnly: false,
  compressGzip: true,
  outputDir: '',
})

const restoreForm = reactive({
  filePath: '',
  targetDb: '',
  password: '',
})

const isRunning = computed(() => props.instance?.status === 'running')

function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  const kb = bytes / 1024
  if (kb < 1024) return `${kb.toFixed(1)} KB`
  return `${(kb / 1024).toFixed(2)} MB`
}

async function refreshBackupFiles() {
  if (!props.instance) return
  await backupStore.loadFiles(exportForm.outputDir, props.instance.id)
}

async function handleOpenIsolatedBackupDir() {
  if (!props.instance) {
    await appStore.openDirectory(exportForm.outputDir).catch(() => {})
    return
  }
  const effective = await backupStore.getEffectiveDir(exportForm.outputDir, props.instance.id)
  try {
    await appStore.openDirectory(effective)
  } catch {
    try {
      await appStore.openDirectory(exportForm.outputDir)
    } catch (err) {
      message.warning(`备份目录尚未生成（首次导出后会自动创建）: ${err instanceof Error ? err.message : String(err)}`)
    }
  }
}

async function fetchMySQLDBs(manual = false) {
  if (!props.instance || !isSQLEngine(props.instance.engine) || !isRunning.value) return
  loadingDBs.value = true
  dbLoadError.value = ''
  try {
    const res = await backupStore.listMySQLDatabases(props.instance.id, exportForm.password)
    dbList.value = res.userDatabases
    systemDBs.value = res.systemDatabases
    dbLoadedOnce.value = true
    exportForm.databases = exportForm.databases.filter((db) => res.userDatabases.includes(db))
    if (manual) {
      if (res.userDatabases.length > 0) {
        message.success(
          `刷新成功：检测到 ${res.userDatabases.length} 个业务库（已忽略 ${res.systemDatabases.length} 个系统库）`
        )
      } else {
        message.info(
          `已连接 ${engineMeta(props.instance.engine).label}：当前暂无自建业务库（仅检测到 ${res.systemDatabases.length} 个系统库）`
        )
      }
    }
  } catch (err) {
    const errText = err instanceof Error ? err.message : String(err)
    dbLoadError.value = errText
    message.warning(`读取库列表失败: ${errText}`)
  } finally {
    loadingDBs.value = false
  }
}

watch(
  () => [props.show, props.instance?.id] as const,
  async ([visible, id]) => {
    if (!visible || !id || !props.instance) return
    activeTab.value = 'export'
    dbList.value = []
    systemDBs.value = []
    dbLoadedOnce.value = false
    dbLoadError.value = ''
    exportForm.databases = []
    backupStore.clearFiles()
    scopeName.value = await backupStore.getScopeName(props.instance.id)
    const defDir = await backupStore.loadDefaultDir()
    if (!exportForm.outputDir) {
      exportForm.outputDir = defDir
    }
    await refreshBackupFiles()
    if (isSQLEngine(props.instance.engine) && isRunning.value) {
      void fetchMySQLDBs(false)
    }
  }
)

async function handleBrowseOutputDir() {
  const selected = await appStore.pickDirectory('选择备份文件保存目录', exportForm.outputDir)
  if (selected) {
    exportForm.outputDir = selected
    await refreshBackupFiles()
  }
}

async function handleExportMySQL() {
  if (!props.instance) return
  exporting.value = true
  try {
    const rec = await backupStore.exportMySQL({
      instanceId: props.instance.id,
      databases: exportForm.databases,
      schemaOnly: exportForm.schemaOnly,
      compressGzip: exportForm.compressGzip,
      password: exportForm.password,
      outputDir: exportForm.outputDir,
    })
    message.success(`备份成功：${rec.fileName} (${formatSize(rec.sizeBytes)})`, { duration: 5000 })
  } catch (err) {
    message.error(`备份失败: ${err instanceof Error ? err.message : String(err)}`, { duration: 6000 })
  } finally {
    exporting.value = false
  }
}

async function handleBackupRedis() {
  if (!props.instance) return
  exporting.value = true
  try {
    const rec = await backupStore.backupRedis(props.instance.id, exportForm.outputDir)
    message.success(`Redis 快照已导出：${rec.fileName} (${formatSize(rec.sizeBytes)})`)
  } catch (err) {
    message.error(`Redis 快照导出失败: ${err instanceof Error ? err.message : String(err)}`)
  } finally {
    exporting.value = false
  }
}

async function handlePickSQLFile() {
  const startDir = props.instance
    ? await backupStore.getEffectiveDir(exportForm.outputDir, props.instance.id)
    : exportForm.outputDir
  const picked = await appStore.pickBackupFile(
    '选择要还原的 .sql 或 .sql.gz 文件',
    startDir
  )
  if (picked) {
    restoreForm.filePath = picked
  }
}

async function handleRestoreMySQL() {
  if (!props.instance || !restoreForm.filePath) return
  restoring.value = true
  try {
    await backupStore.restoreMySQL({
      instanceId: props.instance.id,
      filePath: restoreForm.filePath,
      targetDb: restoreForm.targetDb,
      password: restoreForm.password || exportForm.password,
    })
    message.success('SQL 数据还原导入完成！')
    void fetchMySQLDBs()
  } catch (err) {
    message.error(`还原失败: ${err instanceof Error ? err.message : String(err)}`, { duration: 6000 })
  } finally {
    restoring.value = false
  }
}

function quickRestoreFromHistory(rec: BackupRecord) {
  restoreForm.filePath = rec.filePath
  activeTab.value = 'restore'
}

async function handleDeleteFile(rec: BackupRecord) {
  try {
    await backupStore.deleteBackupFile(
      rec.filePath,
      exportForm.outputDir,
      props.instance?.id ?? ''
    )
    message.info(`已删除 ${rec.fileName}`)
  } catch (err) {
    message.error(`删除失败: ${err instanceof Error ? err.message : String(err)}`)
  }
}
</script>

<template>
  <n-drawer
    :show="show"
    :width="680"
    style="max-width: 95vw"
    @update:show="(v) => emit('update:show', v)"
  >
    <n-drawer-content
      v-if="instance"
      :title="`${instance.name} · 备份与还原`"
      closable
    >
      <n-space vertical :size="14">
        <n-alert v-if="!isRunning" type="warning">
          当前实例未运行。你可以先浏览或管理历史备份文件；若要执行实时导出或导入还原，请先启动该服务。
        </n-alert>

        <n-form label-placement="left" label-width="110" size="small">
          <n-form-item label="备份存放目录">
            <div style="width: 100%">
              <div style="display: flex; gap: 8px; width: 100%">
                <n-input v-model:value="exportForm.outputDir" @blur="refreshBackupFiles" />
                <n-button secondary @click="handleBrowseOutputDir">自定义路径</n-button>
                <n-button secondary @click="handleOpenIsolatedBackupDir">
                  <template #icon><n-icon><FolderOpenOutline /></n-icon></template>
                </n-button>
              </div>
              <n-text depth="3" style="font-size: 12px; display: block; margin-top: 4px">
                已按软件版本隔离：当前实例独立读写 {{ scopeName || `${instance.engine}-${instance.version}` }} 子目录（不同版本历史备份互不混用）。
              </n-text>
            </div>
          </n-form-item>
        </n-form>

        <n-tabs v-model:value="activeTab" type="line" animated>
          <n-tab-pane name="export" :tab="isSQLEngine(instance.engine) ? '一键导出 SQL' : '导出 RDB 快照'">
            <template v-if="isSQLEngine(instance.engine)">
              <n-form label-placement="left" label-width="110" size="small">
                <n-form-item :label="instance.engine === 'postgresql' ? 'postgres 密码' : 'root 密码'">
                  <n-space align="center">
                    <n-input
                      v-model:value="exportForm.password"
                      type="password"
                      show-password-on="click"
                      placeholder="无密码（trust/空密）直接留空"
                      style="width: 220px"
                    />
                    <n-button
                      size="small"
                      secondary
                      :loading="loadingDBs"
                      :disabled="!isRunning"
                      @click="fetchMySQLDBs(true)"
                    >
                      <template #icon><n-icon><RefreshOutline /></n-icon></template>
                      刷新库列表
                    </n-button>
                  </n-space>
                </n-form-item>

                <n-form-item label="选择数据库">
                  <div style="width: 100%">
                    <template v-if="loadingDBs">
                      <n-text depth="3" style="font-size: 12px">正在连接数据库查询列表...</n-text>
                    </template>
                    <template v-else-if="dbLoadError">
                      <n-text type="error" style="font-size: 12px; display: block">
                        {{ dbLoadError }}
                      </n-text>
                      <n-text depth="3" style="font-size: 12px">
                        若设置了管理员密码，请先在上方填写后再点击「刷新库列表」。
                      </n-text>
                    </template>
                    <template v-else-if="dbList.length > 0">
                      <n-checkbox-group v-model:value="exportForm.databases">
                        <n-space wrap>
                          <n-checkbox v-for="db in dbList" :key="db" :value="db" :label="db" />
                        </n-space>
                      </n-checkbox-group>
                      <n-text depth="3" style="font-size: 12px; display: block; margin-top: 6px">
                        已发现 {{ dbList.length }} 个业务库（已忽略 {{ systemDBs.length }} 个系统库）；不勾选则默认导出全部数据库。
                      </n-text>
                    </template>
                    <template v-else-if="dbLoadedOnce">
                      <n-space vertical :size="6">
                        <n-space align="center" :size="6" wrap>
                          <n-tag size="small" type="success">
                            已连接 {{ engineMeta(instance.engine).label }}（端口 {{ instance.port }}）
                          </n-tag>
                          <n-text depth="2" style="font-size: 12px">当前暂无自建业务库</n-text>
                        </n-space>
                        <n-space v-if="systemDBs.length > 0" align="center" :size="6" wrap>
                          <n-text depth="3" style="font-size: 12px">系统内置库（已跳过）：</n-text>
                          <n-tag v-for="sdb in systemDBs" :key="sdb" size="tiny" :bordered="false">
                            {{ sdb }}
                          </n-tag>
                        </n-space>
                        <n-text depth="3" style="font-size: 12px">
                          可直接点击下方「立即导出 SQL 备份」进行整库备份；若在终端/CLI 新建了业务库，再点「刷新库列表」即可勾选导出。
                        </n-text>
                      </n-space>
                    </template>
                    <template v-else>
                      <n-text depth="3" style="font-size: 12px">
                        请先启动 MySQL 实例，或点击上方「刷新库列表」读取数据库。
                      </n-text>
                    </template>
                  </div>
                </n-form-item>

                <n-form-item label="导出内容">
                  <n-radio-group v-model:value="exportForm.schemaOnly">
                    <n-radio-button :value="false">结构 + 全部数据（完整备份）</n-radio-button>
                    <n-radio-button :value="true">仅导出表结构（不含数据）</n-radio-button>
                  </n-radio-group>
                </n-form-item>

                <n-form-item label="压缩归档">
                  <n-space align="center">
                    <n-switch v-model:value="exportForm.compressGzip" />
                    <n-text depth="3" style="font-size: 12px">
                      生成 .sql.gz 压缩包（通常可节省 80% 体积，本软件可直接还原）
                    </n-text>
                  </n-space>
                </n-form-item>

                <n-form-item label=" ">
                  <n-button
                    type="primary"
                    :loading="exporting"
                    :disabled="!isRunning"
                    @click="handleExportMySQL"
                  >
                    <template #icon><n-icon><CloudDownloadOutline /></n-icon></template>
                    立即导出 SQL 备份
                  </n-button>
                </n-form-item>
              </n-form>
            </template>

            <template v-else>
              <n-space vertical :size="12">
                <n-alert type="info">
                  将向正在运行的 Redis 发送 <code>BGSAVE</code> 命令等待后台落盘，再安全复制出带时间戳的 <code>.rdb</code> 快照文件到备份目录。
                </n-alert>
                <n-button
                  type="primary"
                  :loading="exporting"
                  :disabled="!isRunning"
                  @click="handleBackupRedis"
                >
                  立即导出 Redis RDB 快照
                </n-button>
              </n-space>
            </template>
          </n-tab-pane>

          <n-tab-pane v-if="isSQLEngine(instance.engine)" name="restore" tab="导入还原 SQL">
            <n-form label-placement="left" label-width="110" size="small">
              <n-form-item label="SQL 备份文件">
                <div style="display: flex; gap: 8px; width: 100%">
                  <n-input
                    v-model:value="restoreForm.filePath"
                    placeholder="支持 .sql 或 .sql.gz 文件"
                  />
                  <n-button secondary @click="handlePickSQLFile">选择文件</n-button>
                </div>
              </n-form-item>

              <n-form-item label="目标数据库">
                <n-input
                  v-model:value="restoreForm.targetDb"
                  placeholder="可选：留空按 SQL 内建库语句执行；填写则自动建库并导入"
                />
              </n-form-item>

              <n-form-item :label="instance.engine === 'postgresql' ? 'postgres 密码' : 'root 密码'">
                <n-input
                  v-model:value="restoreForm.password"
                  type="password"
                  show-password-on="click"
                  placeholder="空密码请直接留空"
                  style="width: 220px"
                />
              </n-form-item>

              <n-form-item label=" ">
                <n-popconfirm @positive-click="handleRestoreMySQL">
                  <template #trigger>
                    <n-button
                      type="warning"
                      :loading="restoring"
                      :disabled="!isRunning || !restoreForm.filePath.trim()"
                    >
                      开始导入还原 SQL
                    </n-button>
                  </template>
                  导入 SQL 可能会覆盖目标库中的同名表数据，确定继续执行还原吗？
                </n-popconfirm>
              </n-form-item>
            </n-form>
          </n-tab-pane>

          <n-tab-pane name="history" :tab="`历史备份 (${backupStore.files.length})`">
            <n-space vertical :size="10">
              <n-space justify="end">
                <n-button size="tiny" secondary :loading="backupStore.loadingFiles" @click="refreshBackupFiles">
                  <template #icon><n-icon><RefreshOutline /></n-icon></template>
                  刷新列表
                </n-button>
              </n-space>

              <n-empty
                v-if="backupStore.files.length === 0"
                :description="
                  isSQLEngine(instance.engine)
                    ? '当前目录下暂无 .sql / .sql.gz 备份文件'
                    : '当前目录下暂无 .rdb 快照文件'
                "
              />

              <div
                v-for="rec in backupStore.files"
                :key="rec.filePath"
                style="display: flex; align-items: center; justify-content: space-between; padding: 8px 10px; border: 1px solid rgba(128,128,128,0.2); border-radius: 6px"
              >
                <div style="min-width: 0">
                  <n-space align="center" :size="6">
                    <n-tag size="tiny" :type="rec.kind === 'rdb' ? 'error' : 'info'">{{ rec.kind }}</n-tag>
                    <span style="font-weight: 500; font-size: 13px">{{ rec.fileName }}</span>
                  </n-space>
                  <n-text depth="3" style="font-size: 12px">
                    {{ formatSize(rec.sizeBytes) }} · {{ rec.modTime }}
                  </n-text>
                </div>

                <n-space :size="6">
                  <n-button
                    v-if="isSQLEngine(instance.engine) && rec.kind !== 'rdb'"
                    size="tiny"
                    type="primary"
                    secondary
                    @click="quickRestoreFromHistory(rec)"
                  >
                    去还原
                  </n-button>
                  <n-popconfirm @positive-click="handleDeleteFile(rec)">
                    <template #trigger>
                      <n-button size="tiny" tertiary type="error">
                        <template #icon><n-icon><TrashOutline /></n-icon></template>
                      </n-button>
                    </template>
                    确认永久删除备份文件 {{ rec.fileName }}？
                  </n-popconfirm>
                </n-space>
              </div>
            </n-space>
          </n-tab-pane>
        </n-tabs>
      </n-space>
    </n-drawer-content>
  </n-drawer>
</template>
