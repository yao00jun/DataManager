# DataManager 开发进度追踪（PROGRESS）

> **项目定位**：Windows 绿色便携版开源数据库与缓存服务管家（Wails v3 + Go + Vue 3 + Naive UI）  
> **关联文档**：[需求文档 PRD.md](./PRD.md) · [技术规格 SPEC.md](./SPEC.md)  
> **当前阶段**：**`v1.2.0`（`M17` Win11 Fluent UI 改版与谷歌开发规范全量安全并发加固）已完成全量验收并封版归档！**  
> **最后更新**：2026-12-23 23:45

---

## 1. 当前指针（Next Action）

- **当前状态**：`M17（v1.2.0）` 全量任务与真机验收均已通过，版本已升级至 `1.2.0`，完成 Git `v1.2.0` 标签及 `release/` 双包归档。
- **当前下一步**：可在当前 `v1.2.0` 稳定基线上按需开启下一阶段特性演进。
- **已核查最终测试基线**：`gofmt` 零偏差、`go vet ./...` 零告警、严格模式 `vue-tsc` + `vite build` 通过、`go test -count=1 ./...` 全部 8 个 Go 包通过、`wails3 build` 产出 `v1.2.0` 版 [datamanager.exe](file:///E:/WorkSpace/DataManager/bin/datamanager.exe)。

---

## 2. 里程碑总览（Milestones）

> **状态约定**：
> - `⬜ 待开始`：尚未动手
> - `🟦 进行中`：正在开发或调试
> - `🟨 待真机验证`：代码已写完，但还未完成 Windows 实测或退出门核验
> - `✅ 已完成`：代码完成且**已留下可核查的测试/实机运行证据**

| 阶段 | 名称 | 核心目标 | 状态 | 进度 | 验证证据 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **P0** | 需求与技术规划 | 技术选型、PRD、SPEC 与进度表落盘 | ✅ 已完成 | 100% | 已生成 `PRD.md`、`SPEC.md`、`PROGRESS.md` |
| **M0** | 骨架与系统托盘 | Wails v3 + Vue 3 + Naive UI 跑通，支持最小化到托盘 | ✅ 已完成 | 100% | 驾驶员已验收通过 |
| **M1** | 存储规范与本地导入 | 双态路径解析、JSON 原子读写、全局设置与本地包导入 | ✅ 已完成 | 100% | 驾驶员已验收通过 |
| **M2** | 服务启停与实时日志 | MySQL/Redis 适配器、端口冲突探测、Job Object 防孤儿、日志流 | ✅ 已完成 | 100% | 真实 MySQL 8.4.13.1 & Redis 7.4.7 启停、CLI、终端全部验收通过 |
| **M3** | 在线仓库与自定义安装 | 清单加载、自定义路径安装弹窗、断点取消、SHA256 与安全解压 | ✅ 已完成 | 100% | 在线下载解压注册及真实运行验证通过 |
| **M4** | 配置编辑器与绿色打包 | 表单/源码双模式配置、VC++ 缺库检测、单实例互斥、`wails3 build` 打包 | ✅ 已完成 | 100% | 全量 7 包单测 + `wails3 build` + 驾驶员真机全部验收通过 |
| **M5** | 项目服务组一键批启停 | `data/groups.json` 分组编排、按序批启停、端口互斥切换、托盘快捷组菜单 | ✅ 已完成 | 100% | 全量单测 + 驾驶员真机验收通过 |
| **M6** | 软件版本隔离备份与还原 | 按 `<engine>-<version>` 隔离导出/还原 `.sql`/`.sql.gz` 与 Redis `.rdb` 快照 | ✅ 已完成 | 100% | 全量单测 + 版本隔离与库列表刷新真机验收通过 |
| **M7** | 临时终端 PATH 一键切换 | 单实例/服务组前置 `PATH` 环境终端、CMD/PowerShell 双壳、复制 `PATH` 命令 | ✅ 已完成 | 100% | 全量单测 + `wails3 build` + 驾驶员真机全部验收通过 |
| **M8** | 四引擎扩展适配器 | 新增 PostgreSQL / MariaDB / MongoDB / MinIO 适配器、下载安装与全链路协同 | ✅ 已完成 | 100% | 全量单测 + `wails3 build` + 驾驶员真机全部验收通过 |
| **M9** | 轻量化进程资源监控面板 | 纯 Win32 API 采样内存/CPU/时长、可折叠汇总面板与卡片实时徽章 | ✅ 已完成 | 100% | 全量单测 + `wails3 build` + 驾驶员真机全部验收通过 |
| **M10** | Islands 美化与主题切换系统 | IntelliJ Islands 默认主题、8 套热门预设、微调配置与全界面岛屿重构 | ✅ 已完成 | 100% | 全量单测 + `wails3 build` + 驾驶员真机全部验收通过 |
| **M11** | 凭证控制、轻量建库与 `.env` 导出 | 一键重置密码、MySQL/MariaDB/PG 建删库、URI/JDBC/`.env` 多格式连接导出 | ✅ 已完成 | 100% | 全量单测 + `wails3 build` + 驾驶员真机全部验收通过 |
| **M12** | 定时自动备份与全引擎快照 | 定时/停前备份策略、保留份数清理、MongoDB/MinIO 快照补齐 | ✅ 已完成 | 100% | 全量单测 + `wails3 build` + 驾驶员真机全部验收通过 |
| **M13** | 实例快速克隆与数据基线快照 | 一键克隆配置/数据端口顺延、DataDir 基线打点与一键回滚 | ✅ 已完成 | 100% | 全量单测 + `wails3 build` + 驾驶员真机全部验收通过 |
| **M14** | `Ctrl+K` 命令面板与外部直连 | 键盘命令中心、常见桌面数据库客户端探测与直连打开 | ✅ 已完成 | 100% | 全量单测 + `wails3 build` + 驾驶员真机全部验收通过 |
| **M15** | 轻量 CLI、自拉起与源测速 | `cli` 命令行控制、启动自动拉起服务组、软件仓库镜像延迟测速 | ✅ 已完成 | 100% | 全量单测 + `wails3 build` + 驾驶员真机全部验收通过 |
| **M16** | Web 服务器扩展与细节优化 | Nginx / Apache / Tomcat 适配器、JDK 探测、Apache24 解压提级及分类筛选 | ✅ 已完成 | 100% | 全量 8 个 Go 包单测、`vue-tsc`、`wails3 build` 与驾驶员真机验收全部通过 |
| **M17** | Win11 Fluent UI 改版与谷歌规范加固 | Win11 Fluent 深浅主题、双列精简卡片+更多菜单、4 批安全/并发/TS 严格加固 | ✅ 已完成 | 100% | `gofmt` + `go vet` + 8 包单测 + 严格 `vue-tsc` + `wails3 build` + 驾驶员真机验收全部通过 |

---

## 3. 详细任务拆解清单

### M0：骨架与系统托盘（预计核心基座）
- [x] **M0.1 初始化 Wails v3 工程**：用 `wails3 init -n DataManager -t vue` 生成工程（保留已有 `docs/`，模块改名为 `datamanager`）
- [x] **M0.2 配置前端基座**：安装 `naive-ui`、`pinia`、`@vicons/ionicons5`，搭建左侧 4 栏导航 + 右侧工作区布局与亮/暗主题切换
- [x] **M0.3 接通 Go-TS 服务绑定**：编写 `AppService`（含 `GetAppInfo`、`SelectDirectory`、`OpenDirectory`、`HideToTray`、`QuitApp`），零警告生成 TS 绑定并在首页卡片展示绑定信息
- [x] **M0.4 系统托盘与关闭拦截**：接入 Wails v3 `app.SystemTray` 与 `events.Common.WindowClosing`，实现托盘左键恢复、右键菜单与关窗缩入托盘
- [x] **M0.5 退出门实测**：需驾驶员亲手运行 `bin/datamanager.exe`，确认界面显示、亮暗切换、关窗缩入托盘、托盘唤起与彻底退出全部正常

### M1：便携路径模型与本地导入
- [x] **M1.1 便携目录与原子存储 (`internal/config`)**：实现 `AppRoot` 定位、`./data` 自动创建、以及先写临时文件再替换的原子 JSON 读写
- [x] **M1.2 双态路径解析算法 (`NormalizeStoragePath` / `ResolvePath`)**：实现内部子目录存相对路径、外部自定义盘符存绝对路径，以及目录移动后的自动重定位；编写单元测试覆盖边界用例（空格、中文、大小写盘符）
- [x] **M1.3 全局设置服务 (`SettingsService`)**：实现 `settings.json` 读写与设置页 UI，支持调用系统原生目录选择器修改“默认安装路径”、配置 HTTP 代理、主题与关闭窗口策略
- [x] **M1.4 本地软件目录检测与导入 (`InstanceService`)**：实现 MySQL（检查 `bin/mysqld.exe`）和 Redis（检查 `redis-server.exe`）本地目录识别、端口预设、自定义别名与自定义数据目录并写入 `instances.json`
- [x] **M1.5 退出门实测**：路径算法单测已全过；待驾驶员实机更换全局路径后保存重启确认不丢失，并导入本地目录在主面板验证展示卡片

### M2：核心启停引擎、防孤儿进程与实时日志
- [x] **M2.1 端口占用探测 (`internal/process`)**：启动前探测 TCP 端口占用，冲突时解析出占用进程的 `PID` 与进程名并清晰提示前端
- [x] **M2.2 Windows Job Object 托管**：为受管服务分配带 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` 的 Job Object，配合 `.pid` 文件与 DataDir 互斥防重复拉起
- [x] **M2.3 MySQL 适配器 (`internal/adapter/mysql`)**：
  - 首次启动自动检测 `data` 目录并执行 `mysqld --initialize-insecure`；
  - 启动前动态覆写 `my.ini` 的 `basedir`、`datadir`、`port`、`log-error`（路径转正斜杠）；
  - 静默无黑框启动（`HideWindow`），轮询端口就绪；
  - 优先调用 `mysqladmin shutdown` 优雅停止，超时兜底清理
- [x] **M2.4 Redis 适配器 (`internal/adapter/redis`)**：
  - 启动前动态同步 `redis.windows.conf` 的 `port`、`dir`、`logfile`、`daemonize no`；
  - 启动后发 RESP `PING` 校验就绪（兼容 `requirepass` 场景）；
  - 停止时优先发送 `SHUTDOWN SAVE` 确保数据持久化后退出
- [x] **M2.5 实时日志追踪 (`LogHub`)**：实现 2000 行环形缓冲区 + stdout/stderr 流式捕获 + 增量文件监听（推 `instance:log`），完成前端日志页（过滤、滚动到底、复制、清空）
- [x] **M2.6 快捷操作与托盘联动**：一键打开实例目录/数据目录、终端、客户端 CLI（`mysql.exe`/`redis-cli.exe`）、复制连接串；托盘菜单动态同步各服务运行状态与快捷启停
- [x] **M2.7 退出门实测**：待驾驶员用真实本地 MySQL 与 Redis 二进制包执行启动/重启/停止、CLI 连接读写、端口冲突提示与退出零残留验证

### M3：在线软件仓库与自定义路径安装
- [x] **M3.1 清单加载与内置兜底 (`internal/catalog`)**：创建 `assets/catalog.default.json`（含实测可用的 MySQL 8.4.13.1/8.0.46 官方 CDN 绿色包与 Redis 8.12.1/7.4.7/5.0.14.1 社区 Windows 绿色包），支持远端清单刷新
- [x] **M3.2 流式下载器 (`internal/downloader`)**：支持 `context.Context` 取消、自动读取 Windows 系统代理或自定义代理、流式计算 SHA256 与 200ms 节流进度推送，取消/失败自动清理 `.tmp` 文件
- [x] **M3.3 安全解压引擎**：实现 ZipSlip 路径穿越防护、自动剥离压缩包单层冗余根目录，以及“先解压到 `.staging` 再原子重命名”的防半成品机制
- [x] **M3.4 软件仓库 UI 与自定义安装弹窗**：点击“下载安装”弹窗展示版本与包体积，**显式提供本次“自定义安装路径”与“单独分离 DataDir 数据目录”选择器**、磁盘空间/中文路径风险提示，以及实时进度条
- [x] **M3.5 实例卸载/清理**：升级移除弹窗，支持“仅从列表移除”或勾选“同时彻底删除本地安装目录”（运行中禁止删除并保护跨盘独立数据目录）
- [x] **M3.6 退出门实测**：待驾驶员在“软件仓库”把 Redis 或 MySQL 在线下载到**非默认盘符的自定义目录**，解压后一键初始化并启动成功（同时完成 M2.7 真实二进制启停验证）

### M4：配置编辑器、环境自检与绿色打包发布
- [x] **M4.1 可视化配置表单**：为 MySQL（端口、绑定地址、字符集、最大连接数、InnoDB 缓冲池）和 Redis（端口、密码、AOF 开关、最大内存）提供表单读取与安全回写，修改后若服务运行中提示一键重启
- [x] **M4.2 原始配置文件编辑器**：前端集成轻量 `CodeMirror 6`，支持语法高亮直接编辑 `my.ini` / `redis.windows.conf`，保存时做语法校验并同步端口元数据
- [x] **M4.3 Windows 单实例锁与环境自检**：实现 Named Mutex 防止重复多开（二次双击直接唤醒已有主窗口，哪怕在托盘隐藏中）；实现 VC++ Runtime（`vcruntime140_1.dll` 等）与 WebView2 状态检测及缺失引导
- [x] **M4.4 关窗三态交互**：有运行中服务时按设置执行“最小化托盘 / 停止全部并退出 / 弹窗询问”
- [x] **M4.5 绿色版编译与全量验收**：已完成全量 7 包单测与 `wails3 build` 生成 `bin/datamanager.exe`（13.15 MB），并经驾驶员完成真机全部验收

---

## 4. 第一版（MVP）最终验收检查表（对应 PRD 第 7 节）

- [x] **AC-1 绿色便携**：绿色包放到任意目录双击可用，不写系统强制安装项
- [x] **AC-2 自定义路径**：修改全局路径 + 单次安装手动指定其他盘符路径，均能成功下载解压并启动
- [x] **AC-3 本地导入**：导入本地已有绿色版 MySQL / Redis 文件夹并一键拉起成功
- [x] **AC-4 MySQL 闭环**：新装 MySQL 首次启动自动初始化，无黑框，`mysql.exe` 连接执行 `SHOW DATABASES;` 正常，停止后干净退出
- [x] **AC-5 Redis 闭环**：启动后 `redis-cli.exe` 返回 `PONG`，改端口/密码重启生效，停止后数据持久化不丢
- [x] **AC-6 异常保护**：制造 `3306` 端口冲突能准确报出占用进程；选择“停止全部并退出”后任务管理器零残留
- [x] **AC-7 目录迁移**：将含相对路径实例的整个绿色目录重命名/移动后重新打开，自动刷新配置路径并正常启动

---

## 5. 已知问题 / Bug 记录与后续想法暂存

### 已知问题 / Bug
*(暂无，进入 M0 实施后按出现顺序登记)*

| 编号 | 发现阶段 | 问题描述 | 状态 | 处理记录 |
| :--- | :--- | :--- | :--- | :--- |
| B-01 | M3 联测 | MSYS2 版 Redis 启动传 Windows 盘符绝对路径报错 `can't open config file` | ✅ 已修复 | `BuildStartCmd` 优先传相对路径 `redis.conf` 或 `/盘符/...` |
| B-02 | M3 联测 | GUI 模式下 `os/exec` 绑定 `Stdin=NUL` 导致 `CREATE_NEW_CONSOLE` 闪退 | ✅ 已修复 | 改为隐藏外层 cmd + `SysProcAttr.CmdLine` 保留标题双引号 `start` 派生独立终端 |
| B-03 | M3 联测 | 主面板运行状态缺少一眼可见的发光圆点指示灯 | ✅ 已修复 | 卡片标题左侧新增 10px 发光状态圆点及运行中左侧绿色高亮条 |
| B-04 | M4 终验 | 缩入托盘后二次双击唤起原窗口出现黑屏 | ✅ 已修复 | 改用 Wails v3 原生 `SingleInstanceOptions`，由主进程内 `ShowMainWindow()` 同步恢复 WebView2 |
| B-05 | M6 联测 | 历史备份未按软件与版本隔离，Redis 与 MySQL 5.7 列表出现 MySQL 8.4 备份 | ✅ 已修复 | `BackupService` 按 `<engine>-<version>`（同版本多实例附端口/ID 后缀）分目录读写，前端按 `instance.id` 独立过滤展示 |
| B-06 | M6 联测 | MySQL 仅含系统库时点击“刷新库列表”无反馈且未展示库状态 | ✅ 已修复 | `ListMySQLDatabases` 分离 `stdout`/`stderr` 并同时返回业务库与系统库；抽屉显示已连接徽标、系统库标签与刷新提示 |
| B-07 | M8 联测 | MinIO 单文件无 CLI 客户端且停止等待 10s 超时；PostgreSQL 中文环境 `initdb` 编码风险 | ✅ 已修复 | MinIO 卡片 `CLI` 改为浏览器直达 **“控制台”** 按钮、分离纯净 API 地址并引入 `ErrTerminateViaJob` 秒停；PostgreSQL 改用 `-E UTF8 --locale=C` 与 `lc_messages='C'` |

### 暂存想法（Growth Tracks / 后续迭代候选）
- 支持 MariaDB、PostgreSQL、MongoDB、MinIO 适配器
- 临时终端 `PATH` 环境变量切换

---

## 6. v0.2.0 扩展阶段任务（已验收完成）

### M5：项目服务组一键批启停
- [x] **M5.1 服务组存储 (`internal/config/groups.go`)**：实现 `data/groups.json` 原子读写与分组配置管理
- [x] **M5.2 批量启停与端口互斥切换 (`GroupService`)**：按序启动组内全部实例，支持“自动停止端口冲突的其他托管实例”、整组优雅停止及托盘菜单分组快捷切换
- [x] **M5.3 服务组前端界面 (`ServicesView` + `GroupModal`)**：服务管理页展示项目服务组快捷条，支持新建/编辑/排序/一键启停切换

### M6：一键导出/备份与还原 SQL（及 Redis 快照）
- [x] **M6.1 备份路径设置与 MySQL 枚举/导出/还原 (`internal/adapter/backup.go`)**：支持 `SHOW DATABASES`（区分业务库与系统库、分离 `stdout`/`stderr`）、`mysqldump`（防锁表 + `--routines --triggers --events` + 可选 `.sql.gz` 压缩）、`mysql` 导入还原（支持建库）
- [x] **M6.2 Redis RDB 快照备份**：发送 `BGSAVE` 等待落盘并导出带版本与时间戳 `.rdb` 文件
- [x] **M6.3 软件版本隔离备份服务与前端抽屉 (`BackupService` + `BackupDrawer`)**：按 `<engine>-<version>` 子目录隔离存储与历史查看、支持自定义目录、刷新状态提示、一键导出与一键还原
- [x] **M5/M6 真机实测验收**：已完成服务组批启停与切换、版本隔离备份目录/列表展示、MySQL 库列表刷新与导出还原、Redis `BGSAVE` 快照真机验收

---

## 7. v0.3.0 迭代阶段：M7 临时终端 PATH 一键切换

- [x] **M7.1 后端进程环境注入与工具目录解析 (`internal/service/env_terminal.go`)**：实现 `resolveInstanceToolDir`、`prependPathEnv`（去重前置 `PATH`）、`buildEnvTerminalCmd`（支持 `cmd` / `powershell`）与 `buildShellPathSnippet`（生成可粘贴到集成终端的临时命令），补充含中文与空格路径单元测试
- [x] **M7.2 实例与服务组能力接入 (`InstanceService` + `GroupService` + `groups.go`)**：单实例支持以当前工具 `PATH` 打开 CMD/PowerShell 与复制切换命令；`ServiceGroup` 支持可选 `WorkDir` 并支持为整组同时注入多个成员工具目录后启动环境终端
- [x] **M7.3 前端界面入口 (`ServicesView` + `GroupModal`)**：服务组弹窗新增可选工作目录设置；服务组卡片与实例卡片接入环境终端下拉/快捷操作（支持 CMD、PowerShell、复制 PowerShell/CMD 切换脚本）
- [x] **M7.4 编译与真机验收**：已跑通 `go test -count=1 ./...` 与 `wails3 build`（`13.31 MB`），驾驶员已在真机完成单实例、服务组工作目录及 CMD/PowerShell/片段复制全项验收

---

## 8. v0.4.0 迭代阶段：M8 多引擎适配器扩展（PostgreSQL / MariaDB / MongoDB / MinIO）

- [x] **M8.1 四个引擎适配器实现 (`mariadb.go`, `postgres.go`, `mongodb.go`, `minio.go`)**：完整实现目录路径解析、`EnsureInitialized`、`PrepareConfigBeforeStart`、`BuildStartCmd`、`CheckReady`、`GracefulStop`、`ConnectionString`
- [x] **M8.2 目录识别、配置表单与备份/CLI/环境终端扩展 (`detect.go`, `config_editor.go`, `backup.go`, `instance_service.go`, `env_terminal.go`)**：支持 6 引擎自动识别与导入、各自核心参数表单与源码编辑器（`my.ini` / `postgresql.conf` / `mongod.cfg` / `minio.env`）、`mariadb`/`psql` CLI 启动与环境终端注入、MariaDB/PostgreSQL SQL 导出还原
- [x] **M8.3 仓库清单与单二进制下载兼容 (`catalog.default.json`, `downloader`, `CatalogService`)**：录入已实测可达的 MariaDB 11.4/10.11、PostgreSQL 17/16、MongoDB 8.0/7.0、MinIO 社区开源版包源；支持单 `.exe` 直接下载验证与安装注册
- [x] **M8.4 前端 6 引擎视图协同 (`CatalogView`, `ServicesView`, `ImportLocalModal`, `ConfigDrawer`, `BackupDrawer`)**：完善筛选标签、引擎配色徽章、差异化配置项表单、MinIO 控制台提示与 SQL/Redis 备份入口适配
- [x] **M8.5 全量单测、`wails3 build` 与真机验收**：已跑通全量测试与 `wails3 build`（`13.44 MB`），完成 MinIO 网页控制台直达/秒停及四引擎真机实测验收

---

## 9. v0.5.0 迭代阶段：M9 轻量化进程资源监控面板

- [x] **M9.1 Win32 轻量资源采样器 (`internal/process/metrics_windows.go`)**：调用 `GetProcessMemoryInfo`、`GetProcessTimes`、`GlobalMemoryStatusEx` 实现跨采样 CPU%、内存 working set / private MB、整机内存统计及 `metrics_test.go` 单测
- [x] **M9.2 监控服务层与绑定暴露 (`MetricsService` + `main.go`)**：统计所有托管运行中实例、服务总资源及 DataManager 自进程内存/CPU，清理失效采样状态并注册到 Wails 服务容器
- [x] **M9.3 前端监控面板与节能策略 (`stores/metrics.ts` + `ServicesView.vue`)**：新增可折叠轻量监控面板（4 项汇总卡 + 按内存占比排行条 + 2s/5s 频率与暂停开关），并在运行中实例卡片显示实时 `CPU · 内存 · 时长` 胶囊标签；窗口隐藏自动暂停采样
- [x] **M9.4 全量测试、编译与真机验收**：已跑通 `go test -count=1 ./...` 与 `wails3 build`（`13.48 MB`），驾驶员已在真机完成主面板监控看板、卡片指标胶囊及隐藏节能验收

---

## 10. v0.6.0 迭代阶段：M10 IntelliJ Islands 美化与多主题切换系统

- [x] **M10.1 后端主题设置扩展 (`internal/config/settings.go`)**：扩展 `Theme` 合法预设列表并保留 `auto`/`dark`/`light` 兼容，新增 `ThemeAccent`、`ThemeRadius`、`ThemeDensity` 配置及 `storage_test.go` 单测覆盖
- [x] **M10.2 前端主题引擎与设计令牌 (`frontend/src/themes/`, `styles/theme.css`)**：实现 **IntelliJ Islands Dark / Light / Darcula**、**Tokyo Night**、**Catppuccin Mocha / Latte**、**Nord**、**Emerald Night** 共 8 套预设色板与 `--dm-*` 变量体系，动态生成 Naive UI `GlobalThemeOverrides`
- [x] **M10.3 Islands 岛屿壳子与多端换肤入口 (`App.vue`, `ThemeGallery.vue`, `SettingsView.vue`)**：重构主窗口画布与浮动岛屿结构、更新侧栏导航/顶栏快捷换肤与设置页主题画廊预览
- [x] **M10.4 全页面视觉细节联动与真机验收**：已消除硬编码色块，统一日志终端、代码编辑器、状态微光点、细滚动条与 `tabular-nums` 对齐，全量单测与 `wails3 build`（`13.49 MB`）通过，驾驶员已在真机完成默认 Islands 质感、8 套主题联动及外观微调持久化验收

---

## 11. 后续演进任务清单（M11–M15）

### M11（v0.7.0）：实例凭证控制、轻量建库与 `.env`/URI 多格式导出
- [x] **M11.1 一键重置管理员密码**：已实现 MySQL/MariaDB、PostgreSQL、Redis、MinIO 管理员密码重置（含离线安全模式）、实例凭据同步与 `db_ops_test.go` 单测
- [x] **M11.2 轻量建库 / 删库面板**：已实现 MySQL/MariaDB/PostgreSQL 创建数据库（字符集可选）及系统库保护删除
- [x] **M11.3 多格式连接串与 `.env` 导出**：已实现单实例 URI / JDBC / `.env` 生成及项目服务组一键导出 `.env.local`
- [x] **M11.4 前端面板接入与真机验收**：`ConnectManageModal.vue`、服务组 `.env` 按钮与单测/`wails3 build` 通过，驾驶员已真机验收通过

### M12（v0.8.0）：定时自动备份、保留份数与 6 引擎快照兜底
- [x] **M12.1 定时备份策略与调度器**：已实现 `backup_policies.json`、后台定时/停前钩子与超 `maxKeep` 自动裁剪
- [x] **M12.2 补齐 MongoDB 与 MinIO 快照**：已实现 `snapshot_zip.go` 与 MongoDB/MinIO 数据归档及安全还原，全引擎接入备份抽屉
- [x] **M12.3 前端定时策略 UI 与真机验收**：`BackupDrawer.vue` 定时策略表单与单测/`wails3 build` 通过，驾驶员已真机验收通过

### M13（v0.9.0）：实例快速克隆与数据基线快照回滚
- [x] **M13.1 实例克隆 (`CloneInstance`)**：已实现空配置/全数据克隆、端口自动避让分配与目录复制
- [x] **M13.2 数据基线快照与安全回滚**：已实现 `snapshots.json` 索引、快照创建/列表与原子回滚
- [x] **M13.3 前端克隆与快照真机验收**：`CloneSnapshotModal.vue`、卡片入口与单测/`wails3 build` 通过，驾驶员已真机验收通过

### M14（v0.10.0）：`Ctrl+K` 全局命令面板与外部常用客户端直连
- [x] **M14.1 外部桌面客户端探测与直连**：已实现 DBeaver/HeidiSQL/Navicat/DataGrip/RedisInsight/ARDM/Compass 探测、路径绑定与启动传参
- [x] **M14.2 全局 `Ctrl+K` 命令面板**：已实现 `CommandPaletteModal.vue` 键盘模糊搜索与快速执行启停/日志/换肤/连接复制
- [x] **M14.3 设置入口与真机验收**：设置页客户端绑定与卡片菜单单测/`wails3 build` 通过，驾驶员已真机验收通过

### M15（v1.0.0）：轻量命令行 `dmctl`、启动自拉起与仓库源测速增强
- [x] **M15.1 轻量 CLI 子命令模式**：已实现 `internal/cli` 与本地认证控制桥，支持 `datamanager.exe cli <status|start|stop|up|down|env|backup>`
- [x] **M15.2 启动软件自动拉起服务组**：已实现 `ServiceGroup.AutoStart` 与启动自拉起编排及弹窗开关
- [x] **M15.3 仓库镜像测速与真机验收**：已实现 `ProbeCatalogMirrors` 并发测速与延迟标签；全量 8 包单测与 `wails3 build` 通过，驾驶员已真机验收通过

---

## 12. v1.1.0 迭代阶段：M16 Web 服务器扩展（Nginx / Apache / Tomcat）

- [x] **M16.1 下载与解压兼容性升级 (`internal/downloader/`)**：已实现标准浏览器 User-Agent / Referer 请求头与 `Apache24` 等内嵌子目录自动提级解压逻辑及单测
- [x] **M16.2 本机 JDK 探测与设置持久化 (`internal/winutil/jdk.go`, `config/settings.go`)**：已实现 Windows JDK 自动扫描及 `Settings.JavaHome` 持久化配置
- [x] **M16.3 Nginx / Apache / Tomcat 三引擎适配器 (`internal/adapter/`)**：已实现目录识别、配置读取/改写（正斜杠 / `SRVROOT` / `server.xml` 双端口）、优雅停机、Web 地址生成及单测
- [x] **M16.4 服务层、仓库清单与 CLI/备份协同 (`catalog.default.json`, `service/`)**：已录入 5 个已验证官方绿色包源；补齐 `.zip` 站点目录备份与 Tomcat 克隆双端口避让逻辑
- [x] **M16.5 两级分类筛选与前端交互升级 (`frontend/src/`)**：已升级「全部类别 / 数据库与存储 / Web 服务器」两级筛选、卡片「打开访问」与「站点目录」、设置页 JDK 绑定，全量测试、`wails3 build` 与驾驶员真机验收均已通过，已封版归档 `v1.1.0`

---

## 13. v1.2.0 迭代阶段：M17 Win11 Fluent UI 改版与谷歌规范全量加固

- [x] **M17.1 Win11 Fluent 深浅双主题与双列精简卡片 (`presets.ts`, `theme.css`, `ServicesView.vue`, `settings.go`)**：新增 `Win11 Fluent Dark / Light` 预设与微透层次，重构服务管理主面板为双列轻量卡片并将次高频操作收进「⋯ 更多」菜单，完整保留进程资源监控与服务组
- [x] **M17.2 安全防线与防误删数据修复**：Redis CLI 改用 `REDISCLI_AUTH` 环境变量、`DeleteBackupFile` 目录白名单校验、`ensureSafeDeleteDir` 祖先与系统目录保护、MariaDB/PG 禁自动清空非空目录、SQL 备份库名校验与外链/Tomcat 路径校验
- [x] **M17.3 并发竞态、CPU 溢出与优雅停机修复**：`JobHandle` 加锁、`Filetime` CPU 耗时换算修复溢出、`LogHub` 超长行防死锁、MySQL/MariaDB 改密后优雅停机、Store/Controller/`main.go` 并发加固
- [x] **M17.4 前端工程严格化与全仓扫尾**：收紧 `tsconfig.json` 并清理 9 处死符号、修复分类筛选重置 Bug 与 `App.vue` 监听泄漏、补齐异步 `watch` 竞态与无障碍标签、CLI 转发防重复备份、Zip-bomb/软链接防护、JDK 数字排序与全仓 `gofmt`；驾驶员已真机验收通过并封版归档 `v1.2.0`
