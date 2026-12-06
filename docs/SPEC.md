# DataManager 技术架构与工程规格说明书（SPEC）

> **关联需求文档**：[PRD.md](./PRD.md)  
> **目标平台**：Windows 10 / Windows 11（x64 绿色便携版）  
> **已验证本机工具链**：`Go 1.26.5 (windows/amd64)` · `Wails CLI v3.1.0` · `Node.js v26.14.0` · `pnpm 12.6.0`  

---

## 1. 技术选型与依赖基线

### 1.1 核心框架与语言
| 层级 | 选型 | 说明 |
| :--- | :--- | :--- |
| **桌面外壳 & 运行时** | **Wails v3 (`v3.1.0`)** | 借用 Windows 原生 Edge WebView2 渲染前端；原生内置 `SystemTray`、多窗口、隐藏启动及类型安全 Go-TS 绑定 |
| **后端业务语言** | **Go (`1.26.5`, 纯 Go 免 cgo)** | 单二进制编译输出，自带标准库 `net/http`、`archive/zip`、`os/exec`，通过 `golang.org/x/sys/windows` 调用 Win32 API |
| **前端框架** | **Vue 3 + TypeScript + Vite** | 基于 `wails3 init -n DataManager -t vue` 标准模板初始化 |
| **UI 组件库** | **Naive UI** | 原生支持亮/暗双主题、卡片、抽屉、表格、消息通知与表单校验，适合开发者桌面端工具 |
| **状态管理** | **Pinia** | 管理实例运行态缓存、下载任务进度、全局设置与日志流状态 |
| **配置文本编辑器** | **CodeMirror 6** | 轻量高亮编辑器（相比 Monaco 体积小得多），用于直接编辑 `my.ini` 与 `redis.windows.conf` |

### 1.2 关键 Go 依赖建议
- `github.com/wailsapp/wails/v3`：桌面应用核心框架；
- `golang.org/x/sys/windows`：Win32 原生能力（Named Mutex 单实例锁、Job Object 进程树托管、DLL/运行库探测）；
- `gopkg.in/ini.v1`：稳健读写 MySQL `my.ini` 分节配置，保留已有未知配置项不被覆盖；
- `github.com/redis/go-redis/v9`（可选轻量探测/优雅停机）：在停止带密码的 Redis 时，直接连接发送 `AUTH` + `SHUTDOWN SAVE` 比拼装命令行更可靠。

---

## 2. 绿色便携目录规范与自定义路径模型

### 2.1 运行时磁盘目录结构（绿色版发布形态）

```text
DataManager-Portable/                 # 用户可任意移动的绿色根目录 (AppRoot)
├── DataManager.exe                   # Wails v3 编译出的主程序单文件
├── data/                             # 管家自身元数据目录（固定跟随 AppRoot）
│   ├── settings.json                 # 全局设置（默认安装路径、默认备份路径、代理、关闭行为、主题）
│   ├── instances.json                # 已纳管的所有服务实例清单
│   ├── groups.json                   # 项目服务组配置（v0.2.0 M5 新增：分组编排与端口互斥切换）
│   ├── catalog_cache.json            # 本地缓存的远端软件版本清单
│   └── logs/                         # 管家自身运行调试日志
│       └── app.log
├── downloads/                        # 下载临时目录（解压成功后自动清理 .zip/.tmp）
├── backups/                          # 默认备份根目录（v0.2.0 M6 新增，可在设置中心自定义）
│   ├── mysql-8.4.13.1/               # 按软件与版本隔离存放（同版本多实例继续按端口/ID 隔离）
│   ├── mysql-5.7.44/
│   └── redis-7.4.7/
└── services/                         # 默认软件安装根目录 (DefaultSoftwareRoot，可在设置中改到 D:\ 等任意盘符)
    ├── mysql-8.4.3/                  # 示例：使用默认路径安装的 MySQL
    │   ├── bin/
    │   ├── data/                     # 若未自定义 DataDir，则放在实例内部
    │   ├── logs/
    │   └── my.ini
    └── redis-7.4.1/
        ├── redis-server.exe
        ├── redis-cli.exe
        ├── data/
        ├── logs/
        └── redis.windows.conf

# 同时允许用户把具体软件装到任意自定义盘符（完全独立于 AppRoot）：
E:\MyCustomDB\mysql-8.0.40\
F:\Cache\redis-7.2\
```

### 2.2 路径存储与便携迁移解析算法（核心设计）

为兼顾 **“移动主目录不失效”** 与 **“自定义任意盘符路径”** 两大需求，所有持久化的路径字段均采用 **双态存储规范**：

1. **写入规则（`NormalizeStoragePath(appRoot, targetAbsPath)`）**：
   - 先用 `filepath.Abs` 与 `filepath.Clean` 规范化；
   - 判断 `targetAbsPath` 是否位于 `appRoot` 目录树内部（Windows 下大小写不敏感比较前缀）；
   - **在 `appRoot` 内部**：计算相对路径（如 `services\mysql-8.4.3`）并标记存储（推荐直接存相对路径字符串，不以盘符开头）；
   - **在 `appRoot` 外部（用户自定义到其他盘符/文件夹）**：存储完整绝对路径（如 `E:\MyCustomDB\mysql-8.0.40`）。
2. **读取解析规则（`ResolvePath(appRoot, storedPath)`）**：
   - 若 `filepath.IsAbs(storedPath)` 为真：直接返回该绝对路径；
   - 若为相对路径：实时拼接 `filepath.Join(appRoot, storedPath)`。
3. **路径安全与兼容性校验（`ValidatePath`）**：
   - 检测目标目录或父目录写权限（尝试创建/删除探针文件）；
   - 校验磁盘剩余空间（下载前预留至少压缩包体积 × 3.5 的空间）；
   - 检测路径是否包含**非 ASCII 中文字符**或**空格**：
     - 允许使用，但对 MySQL 5.7 等老版本提示“含中文路径可能影响部分组件兼容性”；
     - 所有生成到 `my.ini`、`redis.windows.conf` 或命令行参数的路径，统一转成正斜杠 `/` 或使用双引号安全转义。

---

## 3. 系统分层架构

```text
┌────────────────────────────────────────────────────────────────────┐
│                     Frontend (Vue 3 + Naive UI)                    │
│  [主面板 ServiceList] [软件仓库 Catalog] [日志台 Logs] [设置 Settings] │
│  [Pinia Stores]  <── Wails v3 Bindings (TS) / Events.On ──>        │
└───────────────────────────────────┬────────────────────────────────┘
                                    │ IPC (Wails v3 Runtime)
┌───────────────────────────────────▼────────────────────────────────┐
│                  Go Application & Service Layer                    │
│  ┌──────────────┐ ┌──────────────┐ ┌──────────────┐ ┌───────────┐  │
│  │ConfigService │ │CatalogService│ │InstanceService│ │LogService │  │
│  └──────┬───────┘ └──────┬───────┘ └──────┬───────┘ └─────┬─────┘  │
└─────────┼────────────────┼────────────────┼───────────────┼────────┘
          │                │                │               │
┌─────────▼────────────────▼────────────────▼───────────────▼────────┐
│                       Core Domain & Engine Layer                   │
│  ┌──────────────┐ ┌──────────────┐ ┌──────────────┐ ┌───────────┐  │
│  │  Downloader  │ │ ZipExtractor │ │ServiceAdapter│ │ LogTailer │  │
│  │ (HTTP/Proxy) │ │  (ZipSlip防护)│ │(MySQL / Redis)│ │(RingBuffer)│ │
│  └──────────────┘ └──────────────┘ └──────┬───────┘ └───────────┘  │
└───────────────────────────────────────────┼────────────────────────┘
                                            │
┌───────────────────────────────────────────▼────────────────────────┐
│                 Windows OS & Process Control Layer                 │
│  • Windows Named Mutex (单实例互斥)                                 │
│  • Windows Job Object (防孤儿进程树)                                │
│  • Net/TCP Port Probe + Win32 PID占用查询                          │
│  • Wails v3 SystemTray (系统托盘常驻与菜单)                         │
└────────────────────────────────────────────────────────────────────┘
```

### 3.1 Wails v3 服务注册与事件通信约定
- 在 `main.go` 中通过 `application.New(application.Options{ Services: [...] })` 注入以下暴露给前端的 Go Service：
  1. `AppService`：应用元信息、路径选择器对话框（调用 Wails 原生目录选择）、环境自检（VC++ Runtime / WebView2 检测）、退出行为执行。
  2. `SettingsService`：读取/保存 `settings.json`、校验并修改默认安装目录。
  3. `CatalogService`：获取软件版本列表、刷新远端清单、发起/取消下载安装任务。
  4. `InstanceService`：导入本地目录、列出全部实例、启动/停止/重启/删除实例、打开目录/终端、读取与保存配置（表单字段 & 原始文本）。
  5. `LogService`：订阅/取消订阅某个实例的实时日志流、读取历史尾部行、清空视图。
- **后端主动推送事件（`app.Event.Emit` -> 前端 `Events.On`）**：
  - `download:progress`：下载与解压进度（节流 ≥ 200ms 一次）；
  - `instance:status`：实例状态变更（`stopped` / `starting` / `running` / `stopping` / `error`）、PID、运行时长、报错摘要；
  - `instance:log`：增量日志行批量推送（最多每 100ms 或每 50 行聚合推送一次，防止刷屏卡死 WebView）；
  - `app:close-requested`：用户点击主窗口关闭按钮且设置为“每次询问”时，通知前端弹出退出确认框。

---

## 4. 核心数据模型（Schema）

### 4.1 `data/settings.json`
```json
{
  "schemaVersion": 1,
  "defaultInstallDir": "services",
  "closeBehavior": "ask",
  "theme": "auto",
  "proxy": {
    "mode": "system",
    "customUrl": ""
  },
  "catalogSourceUrl": "",
  "autoCheckPortBeforeStart": true
}
```
- `closeBehavior` 枚举：`"ask"`（每次询问） | `"minimize_tray"`（最小化到托盘） | `"stop_and_quit"`（停止全部服务并退出）。
- `proxy.mode` 枚举：`"system"` | `"direct"` | `"custom"`。

### 4.2 `data/instances.json`
```json
{
  "schemaVersion": 1,
  "instances": [
    {
      "id": "inst_mysql_843_3306",
      "name": "MySQL 8.4 默认库",
      "engine": "mysql",
      "version": "8.4.3",
      "source": "downloaded",
      "installPath": "services\\mysql-8.4.3",
      "dataPath": "services\\mysql-8.4.3\\data",
      "configPath": "services\\mysql-8.4.3\\my.ini",
      "logPath": "services\\mysql-8.4.3\\logs\\error.log",
      "port": 3306,
      "bindAddress": "127.0.0.1",
      "initialized": true,
      "createdAt": "2026-12-05T19:20:00+08:00"
    },
    {
      "id": "inst_redis_741_6379",
      "name": "项目本地 Redis",
      "engine": "redis",
      "version": "7.4.1",
      "source": "imported",
      "installPath": "E:\\PortableTools\\redis-7.4.1",
      "dataPath": "E:\\PortableTools\\redis-7.4.1\\data",
      "configPath": "E:\\PortableTools\\redis-7.4.1\\redis.windows.conf",
      "logPath": "E:\\PortableTools\\redis-7.4.1\\logs\\redis.log",
      "port": 6379,
      "bindAddress": "127.0.0.1",
      "initialized": true,
      "createdAt": "2026-12-05T19:25:00+08:00"
    }
  ]
}
```
> **注意**：`instances.json` **不持久化运行态（`status`、`pid`）**，运行态仅存于内存与对应 `.pid` 文件；软件启动时自动校验历史 `.pid` 文件，恢复或清理状态。

### 4.3 软件仓库清单 `CatalogItem`
```json
{
  "id": "redis-7.4.1-win-x64",
  "engine": "redis",
  "displayName": "Redis 7.4.1 (Windows 开源编译版)",
  "version": "7.4.1",
  "arch": "windows-amd64",
  "archiveType": "zip",
  "sizeBytes": 12582912,
  "sha256": "<hex>",
  "urls": [
    "https://github.com/redis-windows/redis-windows/releases/download/...",
    "https://mirror.example.com/..."
  ],
  "defaultPort": 6379,
  "stripTopDir": true,
  "detectExeRelativePath": "redis-server.exe"
}
```
- **Windows Redis 来源说明**：Redis 官方不直接分发原生 Windows 二进制包，仓库清单默认对接社区主流开源构建（如 `redis-windows/redis-windows` 覆盖 6.x–8.x、`tporadowski/redis` 覆盖 5.x/8.10），并支持用户在清单或设置中配置镜像/代理。
- **MySQL 来源说明**：对接 MySQL 官方 Windows x64 ZIP 归档包（`mysql-8.4.x-winx64.zip`、`mysql-8.0.x-winx64.zip` 等）。

---

## 5. 关键底层机制设计（Engineering Details）

### 5.1 服务适配器接口（`ServiceAdapter`）
采用统一接口隔离不同数据库/缓存引擎的差异，方便第一版跑通 MySQL 与 Redis，后续无缝扩展 MariaDB / PostgreSQL：

```go
type ServiceAdapter interface {
    Engine() string
    DetectInstall(absInstallDir string) (DetectedInfo, error) // 校验 exe 是否存在及尝试探测版本
    EnsureInitialized(ctx context.Context, inst ResolvedInstance) (InitResult, error)
    PrepareConfigBeforeStart(inst ResolvedInstance) error     // 启动前同步真实路径进配置文件
    BuildStartCmd(inst ResolvedInstance) (*exec.Cmd, error)
    CheckReady(ctx context.Context, inst ResolvedInstance) error
    GracefulStop(ctx context.Context, inst ResolvedInstance, pid int) error
    ReadFormConfig(inst ResolvedInstance) (FormConfig, error)
    WriteFormConfig(inst ResolvedInstance, form FormConfig) error
}
```

### 5.2 MySQL 引擎实现规格
1. **目录识别**：检查 `<installDir>\bin\mysqld.exe` 与 `<installDir>\bin\mysqladmin.exe`。
2. **首次初始化（`EnsureInitialized`）**：
   - 判断 `dataPath` 下是否存在 `mysql` 系统库目录或 `ibdata1`；
   - 若未初始化：执行 `mysqld.exe --defaults-file="<configPath>" --initialize-insecure --console`（空密码初始化，最适合本地开发开箱即用；可选参数支持设置随机密码）；
   - 记录 `initialized = true` 并写入 `instances.json`。
3. **启动前配置同步（`PrepareConfigBeforeStart`）**：
   - 若 `my.ini` 不存在则生成标准模板；
   - 用 `ini` 解析器更新 `[mysqld]` 段的 `basedir`、`datadir`、`port`、`bind-address`、`log-error`、`character-set-server=utf8mb4`、`pid-file`，保留用户手动添加的其它优化参数（如 `innodb_buffer_pool_size`）；
   - 所有路径统一转换为 `/`（MySQL 在 Windows 下对 `my.ini` 中的正斜杠路径兼容最佳，可避免 `\n` `\t` 转义灾难）。
4. **启动与就绪探测**：
   - `cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}` 隐藏黑框；
   - 启动后轮询 TCP 连接 `127.0.0.1:<port>` 并检查进程未退出（超时 30s），就绪后切为 `running`。
5. **优雅关闭（`GracefulStop`）**：
   - 优先调用 `mysqladmin.exe -h 127.0.0.1 -P <port> -u root [-p<pass>] shutdown`（不带明文密码告警或通过临时 `--defaults-extra-file` 传密）；
   - 等待主进程退出（超时 15s）；若 `mysqladmin` 因密码未知失败，退化为发送终止信号并提示用户；若超时未退，才调用 Job Object 终止。

### 5.3 Redis 引擎实现规格
1. **目录识别**：检查 `<installDir>\redis-server.exe`（兼容位于根目录或 `bin\` 下）及 `redis-cli.exe`。
2. **启动前配置同步**：
   - 生成或按行安全更新 `redis.windows.conf` 中的 `port`、`bind`、`dir`（指向实例 `dataPath`）、`logfile`、`appendonly`、`requirepass`（若配置为空则注释掉 `requirepass`）；
   - 注意 Windows 版 Redis 对 `dir` 路径格式和权限的要求：确保 `dataPath` 目录提前 `os.MkdirAll` 创建好。
3. **就绪探测与优雅关闭**：
   - 启动后轮询向 `127.0.0.1:<port>` 发送 `PING`（带可选 `AUTH`），返回 `PONG` 即为 `running`；
   - 停止时优先通过 `go-redis` 或 `redis-cli.exe` 发送 `SHUTDOWN SAVE`（确保 RDB/AOF 落盘后进程主动退出），等待 10s 内进程结束。

### 5.4 Windows 进程树与防孤儿机制（ProcessManager）
1. **Windows Job Object**：
   - 为整个管家创建一个主 Job Object（设置 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`），或为每个受管实例创建独立 Job Object：
     - **推荐方案**：为**每个实例单独创建 Job Object**，句柄由 `ProcessManager` 持有。
     - 好处：平时可以单独停止某一个实例而不影响其它实例；当用户选择“停止全部并退出”时依次优雅停机并关闭所有 Job 句柄；当 `DataManager.exe` 意外崩溃时，Windows 内核自动关闭进程持有的所有未关闭 Job 句柄，触发操作系统自动清理所有后台 `mysqld.exe` / `redis-server.exe`，绝不留僵尸进程！
     - 注意：如果用户选择“最小化到托盘”，`DataManager.exe` 并未退出，Job 句柄保持开启，服务继续稳定运行。
2. **单实例互斥锁（Single Instance Mutex）**：
   - 程序启动最早期调用 `windows.CreateMutex(nil, false, windows.StringToUTF16Ptr("Local\\DataManager_SingleInstance_Mutex"))`；
   - 若返回 `ERROR_ALREADY_EXISTS`，查找已有主窗口句柄或通过本地 Named Pipe / Wails 单实例机制发送 `"SHOW_WINDOW"` 指令后直接退出。

### 5.5 端口占用检测与进程定位
- 启动实例前先执行 `net.Listen("tcp", fmt.Sprintf("%s:%d", bindAddr, port))` 并立即关闭：
  - 若失败（端口已被占用），在 Windows 上通过执行并解析 `netstat -ano -p tcp`（或调用 `iphlpapi.dll` 的 `GetExtendedTcpTable`）获取监听该端口的 `PID`，再通过 `windows.OpenProcess` + `QueryFullProcessImageName` 解析出占用进程的名称与路径，明确返回给前端展示。

### 5.6 安全下载与解压（Downloader & ZipExtractor）
- **下载器**：支持 `context.Context` 取消、断点/分块流式写入 `.tmp` 文件（不把几十上百 MB 压缩包全读进内存），使用 `io.TeeReader` 边下边算 `SHA256` 与字节计数，每 `200ms` 节流发一次 `download:progress` 事件。
- **Zip 解压防呆**：
  1. **ZipSlip 防护**：逐个 Entry 校验 `filepath.Clean` 后的目标路径必须严格以 `destDir + string(os.PathSeparator)` 为前缀，否则立即中止并删除临时目录。
  2. **自动剥离单层外壳目录**：先扫描 Zip 内所有路径，若 100% 条目共享同一个顶层目录（如 `mysql-8.4.3-winx64/`），解压时自动去掉这第一层目录，使内容直接落入用户指定的目标文件夹，避免出现 `mysql-8.4.3\mysql-8.4.3-winx64\bin\` 的套娃结构。
  3. **事务性落盘**：先解压到 `<目标父目录>\.staging-<id>`，全部成功后再原子重命名为最终目标路径；失败则回滚清理。

### 5.7 日志实时追踪（LogTailer）
- 对运行中的服务维护环形缓冲区（最多保留最近 **2000 行**）：
  - 服务启动前记录文件当前偏移量（或最后 100 行）；
  - 每 `250ms` 检查一次日志文件 `Stat().Size()`（处理日志轮转/截断情况：若 `Size < offset` 则重置 `offset = 0`），增量读取新行通过 `instance:log` 推送前端；
  - 仅在前端打开了“日志视图”或该实例详情时高频推送，避免后台无意义消耗 CPU。

### 5.8 VC++ 运行库与 WebView2 环境自检
- Windows 下官方编译的 MySQL 8.x 通常依赖 **Microsoft Visual C++ Redistributable (x64)**（如 `vcruntime140_1.dll`）。
- 在启动 MySQL 前或软件“环境自检”页中，检测系统 `System32` 下是否存在关键 DLL；若缺失且 MySQL 启动报错退出（例如常见退出码 `-1073741515 / 0xC0000135`），立即在 UI 给出中文明确引导和官方下载链接，避免用户一脸懵。

### 5.9 临时终端 PATH 一键注入（M7 设计）
- **进程环境块直接继承（防转义破坏）**：
  - 在 `InstanceService` 与 `GroupService` 构造独立终端命令时，使用 `prependPathEnv(os.Environ(), dirs)` 生成去重且保持成员顺序的前置 `PATH` 环境变量数组直接赋值给 `cmd.Env`，再通过 `cmd.exe /c start "<标题>" ...` 派生新终端窗口。
  - 新开窗口天然继承完整的 UTF-16 `CreateProcessW` 环境变量块，避免在命令行里拼接超长 `set PATH=...` 时遇到 `&`、`(`、`)`、空格或中文路径导致的引号截断问题。
- **双壳支持与 IDE 片段生成**：
  - `shell` 支持 `"cmd"` 与 `"powershell"`：CMD 使用 `cmd.exe /K` 展示 `[DataManager 环境]` 激活横幅；PowerShell 使用 `powershell.exe -NoExit -Command` 输出青/绿激活提示与已注入版本清单。
  - `buildShellPathSnippet(dirs, shell)` 为复制按钮生成经过安全引号转义的 `set "PATH=...;%PATH%"`（CMD）与 `$env:Path = '...' + ';' + $env:Path`（PowerShell）指令，供用户在 VS Code 等集成终端内直接粘贴切换。
- **单实例与服务组工作目录**：
  - `config.ServiceGroup` 新增可选 `WorkDir string`（遵循 `NormalizeStoragePath` 双态便携路径存储）；打开服务组环境终端时优先进入 `WorkDir`（若留空则回退主目录 `AppRoot`），也可通过临时选择目录打开。

### 5.10 多引擎适配器与单二进制包下载规格（M8 设计）
- **通用引擎抽象与统一调度**：
  - `ServiceAdapter` 保持统一生命周期契约，新增 `mariadb.go`、`postgres.go`、`mongodb.go`、`minio.go`（与对应单元测试 `engines_test.go`），在 `adapter.GetAdapter(engine)` 与 `ResolveInstance` 注册。
  - `InspectLocalDirectory` 识别优先级：`mariadb`（`bin\mariadbd.exe` 或 `mysqld.exe --version` 含 `MariaDB`）→ `mysql` → `postgresql`（`bin\postgres.exe`）→ `mongodb`（`bin\mongod.exe`）→ `redis` → `minio`（`minio.exe`）。
- **四引擎核心差异与兼容处理**：
  - **MariaDB (`mariadb`)**：初始化前若 `dataDir` 存在残余未完成文件先清理再运行 `mariadb-install-db.exe --datadir=<dataDir> --port=<port>`（并清理其在 `dataDir` 内附带生成的冗余 `my.ini`，保持外置配置单一来源）；关闭优先 `mariadb-admin.exe`；备份/还原支持 `mariadb-dump.exe`/`mysqldump.exe` 与 `mariadb.exe`/`mysql.exe`，并独立归入 `backups/mariadb-<version>/`。
  - **PostgreSQL (`postgresql`)**：配置 `postgresql.conf` 置于安装根目录（保持首次启动前 `<dataDir>` 完全为空，满足 `initdb.exe -D <dataDir> -U postgres -A trust -E UTF8 --locale=C` 要求，规避中文 Windows CP936/GBK 编码冲突并清理失败残留），同时设置 `lc_messages = 'C'`、`data_directory`、`hba_file`、`ident_file`；启停通过 `postgres.exe -D <dataDir> -c config_file=<configPath>` 与 `pg_ctl.exe -D <dataDir> -m fast -w stop`；备份引擎支持 `pg_dump.exe` 与 `psql.exe`（归入 `backups/postgresql-<version>/`）。
  - **MongoDB (`mongodb`)**：采用 YAML 格式 `mongod.cfg`（`storage.dbPath`、`systemLog.destination: file`、`systemLog.path`、`net.port`、`net.bindIp`）；使用 `mongod.exe --config <configPath>` 启动，有 `mongosh.exe`/`mongo.exe` 时走 `shutdownServer`，无外部客户端时通过 `ErrTerminateViaJob` 立即交由 Job Object 安全停机。
  - **MinIO (`minio`)**：通过 `minio.env` 管理 `MINIO_ROOT_USER`、`MINIO_ROOT_PASSWORD`、`MINIO_ADDRESS`、`MINIO_CONSOLE_ADDRESS`（默认 API `:9000` / 控制台 `:9001`）；启动命令注入环境变量后运行 `minio.exe server <dataDir>`；就绪检测探测 HTTP `/minio/health/live`；卡片展示纯净 S3 API 连接串并提供直达浏览器 **“控制台”** 按钮，停止时通过 `ErrTerminateViaJob` 秒级退出。
- **单文件 `.exe` 与 Zip 下载双形态支持**：
  - `CatalogService.runInstallTask` 与 `downloader` 根据源 URL（如 `.exe` 或 `.exe/download`）自动区分压缩包解压与单二进制直接落盘（使用非 HTML 默认 `User-Agent` 并校验 PE 文件头 `MZ`），解压/落盘完成后统一进入注册流程。

### 5.11 轻量化进程资源监控（M9 设计）
- **纯 Go Win32 系统调用采样 (`internal/process/metrics_windows.go`)**：
  - 通过 `golang.org/x/sys/windows` 与 `psapi.dll` / `kernel32.dll` 原生查询：
    - `GetProcessMemoryInfo` 读取 `PROCESS_MEMORY_COUNTERS_EX`（工作集 `WorkingSetSize` 与专用提交内存 `PrivateUsage`）；
    - `windows.GetProcessTimes` 读取进程 `KernelTime + UserTime`，结合 `cpuSampler` 缓存的上次采样时间间隔与 `runtime.NumCPU()` 计算进程级 CPU 利用率（%）；
    - `GlobalMemoryStatusEx` 读取整机总物理内存与当前内存使用率；
    - 全程使用 `PROCESS_QUERY_LIMITED_INFORMATION` 句柄，无需提权管理员，单次采样耗时极低。
- **按需暴露 (`MetricsService`) 与自动节能策略**：
  - `MetricsService.SampleMetrics()` 汇总运行中托管实例、`DataManager` 自进程及整机内存快照，并自动清理已停止实例的历史采样点。
  - 前端 `useMetricsStore` 在 `ServicesView` 可见且浏览器视图未隐藏（`!document.hidden`）时按 `2s` / `5s` 轮询；窗口缩入托盘或切换到其他页签时自动清除定时器，彻底保持后台静默。

### 5.12 桌面视觉重塑与主题切换引擎（M10 设计）
- **配置模型与向后兼容 (`internal/config/settings.go`)**：
  - 扩展 `Settings` 结构体与 `sanitizeSettings`：
    - `Theme` 默认值由 `"dark"` 升级为 `"islands-dark"`，支持 `"auto"`、`"dark"`、`"light"` 以及预设 ID（`"islands-dark"` / `"islands-light"` / `"islands-darcula"` / `"tokyo-night"` / `"catppuccin-mocha"` / `"catppuccin-latte"` / `"nord"` / `"emerald-dark"`）；向后保留旧配置 `"dark"` / `"light"` 并在前端映射对应 Islands 主题，不破坏老用户 `settings.json`。
    - 新增可选外观微调字段 `ThemeAccent`（如 `""` 跟随预设或 `"#3574F0"` 等强调色）、`ThemeRadius`（`"sharp"` | `"islands"` | `"soft"`，默认 `"islands"`）与 `ThemeDensity`（`"compact"` | `"comfortable"`，默认 `"comfortable"`）。
- **设计令牌与主题映射引擎 (`frontend/src/themes/` + `frontend/src/styles/theme.css`)**：
  - 每一套 `ThemePreset` 声明两层样式输出：
    1. **CSS 设计令牌（`--dm-*`）**：包含 `--dm-canvas-bg`（外层画布底色）、`--dm-island-bg`（导航与侧边栏岛屿底色）、`--dm-card-bg`（卡片底色）、`--dm-elevated-bg`（悬浮/嵌套块底色）、`--dm-border` / `--dm-border-strong`、`--dm-text-primary` / `--dm-text-secondary` / `--dm-text-muted`、`--dm-accent` / `--dm-accent-hover` / `--dm-accent-pressed` / `--dm-accent-soft`、`--dm-terminal-bg` / `--dm-terminal-text`、`--dm-scrollbar-thumb`、`--dm-radius-island` / `--dm-radius-control`、`--dm-shadow-island`；
    2. **Naive UI 动态覆写（`GlobalThemeOverrides`）**：由当前预设 + 用户微调（强调色/圆角/密度）实时计算生成 `common` 与核心组件（`Layout`、`Card`、`Menu`、`Button`、`Tag`、`Input`、`Select`、`Modal`、`Drawer`、`Radio`、`Descriptions`、`Alert`）的覆写对象注入 `<n-config-provider>`。
  - **CodeMirror 与终端日志联动**：日志视图改用 `--dm-terminal-*` 令牌；`CodeEditor.vue` 根据当前激活皮肤明暗与背景变量重构 `EditorView.theme(...)`，浅色主题使用柔和浅底语法高亮、深色主题自动匹配暗色背景，消除白底突兀黑框或暗底看不清问题。
  - **Islands 空间结构**：`App.vue` 外层采用 `--dm-canvas-bg` 画布配合 `padding / gap` 间距把左侧边栏、顶部工具条与主内容工作区塑造成圆角独立岛屿（`.dm-island`），辅以极细滚动条与 `tabular-nums` 等宽数字样式。

### 5.13 后续五大阶段核心架构设计（M11–M15）
- **M11 凭证与建库管理 (`internal/service/db_ops.go` + `ServiceInstance`)**：
  - `ServiceInstance` 与请求模型支持管理默认登录用户名/密码元信息（本地开发用途明文或掩码展示），`ResetInstancePassword` 按引擎分发安全改密（MySQL/MariaDB 离线 `--init-file` + 临时进程改密或在线 SQL；PostgreSQL 通过 `pg_hba.conf` 本地 `trust` 重载执行 `ALTER USER` 后恢复；Redis 写 `requirepass` + 热更新 `CONFIG SET`；MinIO 更新 `minio.env`）。
  - `ListDatabases` / `CreateDatabase` / `DropDatabase` 统一扩展至 MySQL、MariaDB、PostgreSQL，内置系统库只读保护白名单；`BuildConnectionSnippets` 生成 URI / JDBC / `.env` 与服务组聚合 `.env.local`。
- **M12 定时备份调度与全引擎快照 (`internal/config/backup_policy.go` + `internal/service/backup_scheduler.go`)**：
  - `backup_policies.json` 保存实例级 `enabled`、`intervalHours`、`backupOnStop`、`maxKeep`；`BackupScheduler` 后台轻量 Ticker 每分钟检查到期策略并触发异步备份，同时按修改时间倒序裁剪超出 `maxKeep` 的旧归档。
  - 扩展 `adapter/backup.go` 与 `BackupService` 支持 MongoDB 与 MinIO 数据目录隔离 `.zip` 快照（支持停机冷备/安全还原，统一归档至 `backups/<engine>-<version>/`）。
- **M13 实例快速克隆与基线快照 (`internal/service/snapshot_service.go`)**：
  - `CloneInstance` 支持 `withData` 开关：创建新实例目录、复制配置文件并重写端口/数据目录/日志路径、`FindAvailablePort` 自动避让占用端口。
  - `Snapshots` 存放于 `backups/<instance>/snapshots/`（或 `snapshots/<instanceId>/`），回滚前强制停止实例并备份现场 `.pre-rollback` 后再原子替换目录内容。
- **M14 `Ctrl+K` 命令面板与外部客户端桥接 (`CommandPaletteModal.vue` + `internal/winutil/clients.go`)**：
  - `DetectExternalClients` 扫描常见 Program Files / AppData / Scoop 路径并写入 `Settings.ExternalClients`；`OpenInExternalClient` 按对应工具 CLI 传参拉起或自动注入连接串剪贴板。
  - 前端全局监听 `Ctrl+K` / `Cmd+K` 唤醒模糊检索命令面板。
- **M15 轻量 CLI、自拉起与源测速 (`internal/cli/runner.go` + `Settings.AutoStartGroups`)**：
  - `main.go` 启动入口最优先检查 `os.Args` 是否以 `cli` / `ctl` 开头，若匹配则绕过 GUI 窗口直接初始化底层 Stores/Adapters（或向运行中的实例通过本地控制端点转发）执行子命令并输出结构化结果。
  - `CatalogService.ProbeCatalogMirrors` 并发执行 `HEAD` 耗时探测，返回延迟毫秒数供前端排序高亮。
- **M16 Web 服务器扩展与 JDK 注入 (`nginx.go`, `apache.go`, `tomcat.go`, `winutil/jdk.go`)**：
  - `downloader/zip_extract.go` 扩展目录提级检测：支持去除单层公共外壳，且当根目录包含 `Apache24/bin/httpd.exe` 等知名内嵌子目录时自动提级解压至目标根路径，修复 Apache Lounge 压缩包附带说明文档引起的套娃问题；下载与测速请求统一附带标准 `User-Agent` 避免 403 拦截。
  - 新增 `NginxAdapter`（`nginx.conf` 正斜杠重写与 `logs/`/`temp/` 自动补建、`nginx -p ... -s quit` 停机）、`ApacheAdapter`（动态刷新 `Define SRVROOT`、`Listen`、`DocumentRoot`、前台运行 `httpd.exe -f` 并交由 Job Object / 控制信号干净退出）、`TomcatAdapter`（基于 `winutil.DetectJDKs` 注入 `JAVA_HOME`/`CATALINA_HOME`/`CATALINA_BASE`，`catalina.bat run` 前台输出实时日志并支持基于 `conf/server.xml` 改写 HTTP + Shutdown 双端口）。
  - `Settings` 新增 `JavaHome`（`json:"javaHome,omitempty"`）可选自定义 JDK 路径；`BackupService` 与 `CloneInstance` 将 Web 服务器 `DataPath` 映射为站点根/应用目录（`html` / `htdocs` / `webapps`），直接复用 `.zip` 归档与端口顺延克隆。

---

## 6. 建议代码仓库结构

```text
e:\WorkSpace\DataManager\
├── build/                          # Wails v3 打包配置、应用图标 (.ico)、manifest
├── docs/
│   ├── PRD.md                      # 产品需求文档
│   └── SPEC.md                     # 本技术规格说明书
├── frontend/                       # Wails v3 Vue + TS + Vite 前端工程
│   ├── bindings/                   # Wails v3 自动生成的 Go->TS 类型绑定（勿手改）
│   ├── src/
│   │   ├── components/             # 实例卡片、安装弹窗、路径选择器、日志查看器、配置编辑器、服务组弹窗、备份抽屉、主题选择器
│   │   ├── stores/                 # Pinia 状态仓库 (app, instances, downloads, settings, groups, backup, metrics)
│   │   ├── styles/                 # 全局设计令牌样式、桌面精细滚动条与 Islands 岛屿容器样式
│   │   ├── themes/                 # IntelliJ Islands / Tokyo Night / Catppuccin / Nord 等主题预设与 Naive UI 覆写生成
│   │   ├── views/                  # ServicesView, CatalogView, LogsView, SettingsView
│   │   └── App.vue
│   └── package.json
├── internal/
│   ├── adapter/                    # ServiceAdapter 接口、mysql / redis 实现与 SQL/RDB 备份底层能力
│   ├── catalog/                    # 远端/内置版本清单加载、镜像与代理策略
│   ├── config/                     # AppRoot/便携路径解析、atomic JSON 读写、settings/instances/groups
│   ├── downloader/                 # HTTP 流式下载、SHA256 校验、防 ZipSlip 安全解压
│   ├── process/                    # Windows Job Object、PortProbe、ProcessManager、LogTailer
│   ├── service/                    # 暴露给 Wails v3 前端绑定的 Service 层（含 GroupService / BackupService）
│   └── winutil/                    # Mutex 单实例锁、VC++ 运行库检测、打开资源管理器/终端
├── assets/
│   ├── catalog.default.json        # 内置基础软件版本清单（离线兜底）
│   └── tray_icon.ico               # 系统托盘图标
├── main.go                         # 入口：单实例锁 -> 初始化容器 -> 注册 Wails v3 Services & SystemTray
├── go.mod
└── Taskfile.yml / wails.json       # Wails v3 构建脚本
```

---

## 7. 分阶段实施路线图与退出门（Milestones）

采用小步闭环推进，每完成一个里程碑都经过真实运行验证再进入下一阶段：

| 里程碑 | 目标范围 | 退出门（必须见到的真实证据） |
| :--- | :--- | :--- |
| **M0：骨架与双端跑通** | 用 `wails3 init -n DataManager -t vue` 初始化工程，接入 Naive UI，打通 `AppService` 绑定与基础系统托盘 | `wails3 dev` 正常启动窗口；点击关闭可最小化到托盘；菜单能唤起和退出软件 |
| **M1：存储与本地导入** | 实现 `settings.json` / `instances.json` 原子读写、自定义路径双态解析、本地 MySQL/Redis 文件夹导入 | 修改全局默认路径保存生效；成功导入本地一个 MySQL 或 Redis 目录并展示版本与路径 |
| **M2：启停与防孤儿进程** | 实现 MySQL/Redis 适配器（动态写配置、首次初始化、端口检测、Job Object、优雅关闭）与日志实时追踪 | 一键启动/停止本地导入的 MySQL 8 和 Redis；用 `mysql.exe` / `redis-cli.exe` 连上验证；主程序退出后任务管理器无残留进程 |
| **M3：在线仓库与自定义路径安装** | 实现版本清单展示、安装弹窗自定义路径、断点取消、SHA256 校验与防套娃解压 | 在线下载安装一个 Redis 或 MySQL 到**自定义盘符路径**（如 `D:\Test\`），解压后可直接一键启动 |
| **M4：配置编辑器与收尾打包** | 接入可视化配置表单 + CodeMirror 6 原始编辑、VC++ 缺库检测、单实例互斥、正式编译绿色版产物 | `wails3 build` 生成可独立拷贝的绿色版产物，完整跑通 PRD 第 7 节全部 7 条验收清单 |
| **M5：项目服务组一键批启停** | 实现 `data/groups.json` 分组管理、`GroupService` 批量按序启停与端口互斥切换、系统托盘组快捷菜单 | 按项目新建 MySQL+Redis 服务组，可一键启停整组并在冲突端口间自动切换 |
| **M6：软件版本隔离备份与还原** | 实现 `BackupService` 与 `BackupDrawer`，按 `<engine>-<version>` 目录隔离导出/还原 `.sql`/`.sql.gz` 与 Redis `.rdb` 快照 | MySQL 8.4/5.7 与 Redis 历史备份互不混淆；MySQL 可刷新展示业务库/系统库状态，导出导入与 RDB 快照均可用 |
| **M7：临时终端 PATH 一键切换** | 增强实例/服务组终端注入前置 `PATH`，支持 CMD/PowerShell、服务组 `WorkDir` 与一键复制切换脚本 | 新开终端直接运行对应版本 `mysql`/`redis-cli`，系统永久 `PATH` 无改动 |
| **M8：四引擎扩展适配器** | 新增 `MariaDB`、`PostgreSQL`、`MongoDB`、`MinIO` 适配器、仓库包清单（含单 `.exe` 下载支持）、表单/YAML/env 配置与导入识别 | 四引擎均可下载/本地导入、编辑配置、安全启停、加入服务组与切换环境终端（MariaDB/PostgreSQL 同步支持 SQL 备份还原） |
| **M9：轻量化进程资源监控面板** | 基于纯 Go Win32 API 采样内存/CPU/时长，提供主面板资源汇总条与实例实时指标徽章，隐藏/切换时自动节能 | 主面板实时展示各服务内存/CPU/运行时长、自进程占用与整机内存；隐藏托盘无轮询浪费 |
| **M10：Islands 美化与主题切换系统** | 落地 IntelliJ IDEA Islands 默认视觉、8 套热门主题预设、强调色/圆角/密度微调及全页面令牌化 | 默认呈现清晰岛屿层次；可一键或画廊切换 8 套深/浅皮肤，配置持久化且 CodeMirror/日志/卡片全联动 |
| **M11：凭证控制、轻量建库与 `.env` 导出** | 实现密码安全重置、MySQL/MariaDB/PG 轻量建删库与 URI/JDBC/`.env` 多格式连接导出 | 一键改密后凭新密码连接成功；可在 UI 直接建删测试库；单实例及服务组 `.env` 导出准确 |
| **M12：定时自动备份与全引擎快照** | 实现 `BackupPolicy` 定时/停前备份、旧备份裁剪与 MongoDB/MinIO 快照补齐 | 到期或停前自动产生产物，超份数旧文件自动淘汰，6 引擎均可备份还原 |
| **M13：实例快速克隆与数据基线快照** | 支持带/不带数据克隆实例改端口、以及 DataDir 基线快照打点与一键回滚 | 3 秒克隆可独立启动的副实例；数据改乱后可一键回滚回指定快照 |
| **M14：`Ctrl+K` 命令面板与外部工具直连** | 全局键盘命令中心、常见桌面客户端（DBeaver/Navicat/RedisInsight 等）探测与直连 | 按 `Ctrl+K` 键盘闭环启停与切页；可直拉本机数据库桌面客户端 |
| **M15：轻量 CLI、自拉起与仓库测速** | 增加 `cli` 子命令模式、开机/启动软件自动拉起服务组、仓库镜像延迟测速 | 命令行执行启停与查状态正常；启动软件自动拉起预设服务组；源站延迟可见 |
| **M16：Web 服务器扩展与细节优化** | 新增 Nginx / Apache / Tomcat 适配器、JDK 自动探测、Apache24 解压提级及两级分类筛选 | 三款 Web 服务可下载/导入、自动适配路径/JDK 并启停访问，10 引擎筛选清晰不挤压 |

---

## 8. 主要技术风险与兜底对策

1. **风险：MySQL 不同小版本压缩包目录或默认密码行为差异**
   - *对策*：先锁死经过实测的 LTS 版本（如 MySQL 8.0.x、8.4.x）作为仓库首推版本；本地导入功能允许用户手动指定 exe 路径兜底。
2. **风险：部分国内网络直连 GitHub / MySQL 官网下载极慢或超时**
   - *对策*：支持在设置中配置系统/手动 HTTP 代理，同时在 `CatalogItem.urls` 支持配置多备用镜像 URL 自动顺延或手动切换。
3. **风险：精简版 Windows 缺少 WebView2 或 VC++ Redistributable**
   - *对策*：提供清晰的错误提示卡片与官方下载引导页，不在静默失败后让用户盲猜原因。
