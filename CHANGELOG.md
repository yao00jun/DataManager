# 更新日志（CHANGELOG）

所有关于 **DataManager** 绿色便携版的重要功能新增与问题修复均记录在此文件中。

## [v1.2.0] - 2026-12-23

### 新增与视觉改版（Added & Improved）
- **Win11 Fluent 深浅双主题与服务卡片全面精简（M17）**：
  - 新增 **`Win11 Fluent Dark`**（深石板蓝灰画布 + 青蓝微透质感，设为新安装默认外观）与配套 **`Win11 Fluent Light`**，原有 8 套主题预设全部保留并支持无缝切换；
  - 重构服务管理主面板为宽屏双列轻量卡片：去除厚重 `n-descriptions` 表格框线，新增引擎圆角徽标与柔和内凹信息条；完整保留顶部「进程资源监控」与「项目服务组」面板；
  - 将卡片次高频操作（环境终端 PATH、连接/建库与 `.env`、克隆/快照、备份与还原、实时日志、外部桌面工具直连、编辑路径与目录、移除实例）整齐收纳进 **「⋯ 更多」** 分组菜单，正面仅保留核心主操作。

### 安全、并发与代码质量加固（Security & Fixed — Google 规范审查全量修复）
- **安全与防误删数据防线**：
  - Redis CLI 改为通过 `REDISCLI_AUTH` 环境变量传递密码，消除 `cmd.exe` 命令注入与进程命令行明文密码泄露；MySQL/MariaDB/PostgreSQL 改密 SQL 改走 `stdin` 输入并补全反斜杠转义；
  - `DeleteBackupFile` 新增符号链接解析与受管备份目录边界白名单校验；`ensureSafeDeleteDir` 拒绝删除 `appRoot` 祖先目录及系统/用户关键目录；MariaDB/PostgreSQL 首次初始化检测到非空目录时拒绝自动 `os.RemoveAll`；
  - 备份/还原 SQL 与 PostgreSQL 入口全量校验库名；`OpenExternalURL` 仅放行 `http/https`；Zip 解压与快照还原拦截软链接并加入解压字节安全上限防 Zip-bomb。
- **并发竞态、CPU 统计溢出与优雅停机修复**：
  - 为 Windows `JobHandle` 增加互斥锁消除句柄并发关闭竞态；修复 `GetProcessTimes` 误用 `Filetime.Nanoseconds()` 导致的 `int64` CPU 统计溢出；
  - `LogHub.NewStreamWriter` 改用 `bufio.Reader.ReadLine()` 避免 >256KB 单行日志阻塞子进程；修复 `StartTail`、`ProcessManager`、`SettingsStore`、`catalog.Store`、`AppController` 与 `main.go` 启动顺序并发问题；
  - MySQL/MariaDB 改密后的 `GracefulStop` 与离线改密停机支持临时认证文件优雅退出；修复 CLI 转发超时回退导致重复备份的问题并补挂离线保留策略；JDK 扫描改按数字版本号降序排序。
- **前端工程严格化与缺陷修复**：
  - 修复空「Web 服务器」分类下点击「查看全部软件」无响应与计数未区分大类的 Bug；修复 `App.vue` Wails 事件与 `matchMedia` 监听泄漏；
  - 收紧 `tsconfig.json`（开启 `noImplicitAny`、`noUnusedLocals`、`noUnusedParameters`），清理死导入与死函数，为异步抽屉/弹窗补齐 `onCleanup` 竞态防覆盖与剪贴板错误捕获，补齐图标按钮无障碍 `aria-label` 与移除 CSS `!important`。

## [v1.1.0] - 2026-12-07

### 新增功能（Added）
- **Web 服务器扩展：Nginx / Apache HTTP Server / Apache Tomcat（M16）**：
  - **软件仓库与目录兼容**：内置 `Nginx 1.28.3 / 1.26.3`、`Apache HTTP Server 2.4.71`、`Apache Tomcat 10.1.62 / 9.0.124` 已验源官方绿色包；下载器支持标准浏览器 User-Agent 请求头，并在解压 Apache Lounge 压缩包时自动提级去除内嵌 `Apache24/` 外壳目录；
  - **三款原生便携适配器**：Nginx 启动前自动将 `conf/nginx.conf` 路径规范化为正斜杠 `/` 并用 `nginx.exe -s quit` 优雅停机；Apache 自动改写 `Define SRVROOT`、`Listen` 与 `DocumentRoot` 并清理残留 `httpd.pid`；Tomcat 前台运行 `catalina.bat run` 统一采集日志与 PID，停止时通过 TCP 发送 `SHUTDOWN` 指令优雅关闭；
  - **本机 JDK 探测与绑定（`settings.json` `javaHome`）**：设置中心新增「Java / JDK 运行环境（Tomcat 所需）」面板，自动扫描 Windows 常见 JDK 安装位置、`JAVA_HOME` 与 `PATH` 并支持手动指定目录，启动 Tomcat 时自动注入临时环境变量，绝不修改系统注册表与全局环境变量；
  - **服务克隆与站点目录协同**：支持对 Nginx（`html`）、Apache（`htdocs`）、Tomcat（`webapps`）站点目录执行 `.zip` 备份与还原、环境终端注入（含 Tomcat 的 JDK `bin`），并在克隆 Tomcat 时同时避让 HTTP 端口与 `Shutdown` 端口。

### 体验优化（Improved）
- **两级分类筛选与卡片专属交互**：软件仓库与服务管理全面升级为「全部类别 / 数据库与存储 / Web 服务器」+ 具体引擎两级筛选，容纳全部 9 大引擎不拥挤；Web 服务卡片提供 **「打开访问」** 浏览器直达按钮与 **「站点目录」** 展示，连接弹窗与配置抽屉同步适配 Web 配置表单（含 Tomcat `Shutdown 端口`）与 `.env` 模板。

## [v1.0.0] - 2026-12-06

### 新增功能（Added）
- **实例凭证控制、轻量建库与 `.env` / URI 多格式导出（M11）**：
  - 新增「连接与凭证管理」弹窗：支持 MySQL/MariaDB（含停止态离线 `--skip-grant-tables` 安全重置）、PostgreSQL（含离线 `trust` 重置）、Redis（配置文件 + 在线 `CONFIG SET` 热更新）与 MinIO 一键重置管理员密码，自动保存凭据档案；
  - 支持运行中 MySQL / MariaDB / PostgreSQL 轻量新建与删除业务库（保护系统库禁删，可选 `utf8mb4` / `UTF8` 等字符集）；
  - 单实例一键复制标准 URI、JDBC 与 `.env` 环境变量片段；项目服务组卡片新增 **`.env`** 按钮一键汇总导出整组 `.env.local`。
- **定时自动备份、保留份数与 6 引擎快照兜底（M12）**：
  - 新增 MongoDB 与 MinIO 数据目录 `.zip` 归档快照及安全停机还原，备份抽屉全量覆盖全部 6 种引擎；
  - 新增每实例「定时策略与保留」配置（`data/backup_policies.json`）：支持按小时定期自动备份、停止实例前自动存一份，以及按 `maxKeep` 保留份数上限自动清理过期旧档。
- **实例快速克隆与数据基线快照回滚（M13）**：
  - 实例卡片新增「克隆/快照」弹窗：支持空配置克隆或连带 `DataDir` 完整克隆，自动避让冲突端口并重写配置文件；
  - 支持在停止状态下给实例创建带备注的 `DataDir` 基线快照，并在破坏性测试后一键回滚至指定基线状态。
- **`Ctrl + K` 全局命令面板与外部常用客户端直连（M14）**：
  - 全局按 `Ctrl + K`（或点击顶栏快捷按钮）唤起模糊检索命令面板：键盘上下键与回车即可控制实例启停、服务组批启停、打开日志、复制连接串或切换 8 套主题皮肤；
  - 设置中心支持自动探测与手动绑定 **DBeaver、HeidiSQL、Navicat、DataGrip、Redis Insight、Another Redis Desktop Manager、MongoDB Compass**，实例卡片新增「外部工具」下拉直连（DBeaver/HeidiSQL/Compass 支持直传连接参数，其余自动复制 URI）。
- **轻量命令行 `cli`、启动自拉起与仓库源测速（M15）**：
  - 支持命令行调用 `datamanager.exe cli <status|start|stop|restart|up|down|env|backup>`，主程序运行时通过本机认证控制桥直接联动桌面端执行；
  - 项目服务组支持勾选 **「打开软件自动拉起」**；软件仓库顶部新增 **「源站测速」** 并发检测可达性与延迟（`ms`）。

### 体验优化（Improved）
- **卡片防挤压双层操作区与更大默认窗口**：优化实例卡片头部为自适应两层结构（主操作置顶 + 次高频动作收纳进独立工具条），默认窗口尺寸由 `1160×760` 提升至 **`1360×820`**。

## [v0.6.0] - 2026-12-06

### 新增功能（Added）
- **IntelliJ IDEA Islands 桌面美化与多主题切换系统（M10）**：
  - 默认主皮肤升级为 **IntelliJ IDEA Islands Dark**：外层窗口画布与浮动圆角岛屿（左侧边栏、顶栏、工作区卡片）形成清晰层次，搭配 1px 半透明细描边、细滚动条与 `tabular-nums` 等宽数字对齐；
  - 内置 8 套开箱即用的热门开发者主题预设：**Islands Dark**、**Islands Light**、**Islands Darcula**、**Tokyo Night**、**Catppuccin Mocha**、**Catppuccin Latte**、**Nord 极地** 与 **Emerald Night**，保留 `auto` 跟随系统切换并无损兼容旧版 `"dark"` / `"light"` 配置；
  - 新增 **顶栏快捷换肤气泡** 与 **设置中心可视化主题画廊**，支持自定义主强调色（预设色板 + 任意取色器）、圆角风格（锐利 / 岛屿 / 柔和）与界面密度（紧凑 / 舒适），所有外观设置实时生效并持久化至 `data/settings.json`；
  - 日志终端、CodeMirror 配置编辑器、实例状态微光点与资源监控卡片全部接入 `--dm-*` 设计令牌，彻底消除深浅主题切换穿帮。

## [v0.5.1] - 2026-12-06

### 体验优化（Improved）
- **服务管理页面增加引擎类型筛选**：
  - 在「服务管理」页的 **已纳管服务实例** 头部卡片下方新增与「软件仓库」一致的引擎类型筛选条（`全部软件` / `MySQL` / `MariaDB` / `PostgreSQL` / `MongoDB` / `Redis` / `MinIO`）；
  - 抽取公共 `ENGINE_FILTER_OPTIONS` 与 `EngineFilterKey` 至 `frontend/src/utils/engine.ts` 统一维护，筛选时标题同步显示 `匹配数 / 总数`，空分类下支持一键切回全部软件或前往软件仓库下载。

## [v0.5.0] - 2026-12-06

### 新增功能（Added）
- **轻量化进程资源监控面板（M9）**：
  - 后端纯 Go 调用 Win32 API（`GetProcessMemoryInfo`、`GetProcessTimes`、`GlobalMemoryStatusEx`、`JobObjectBasicProcessIdList`）按需采样托管实例进程树，零 CGO 与零外部监控进程开销；
  - 服务管理主面板顶部新增可折叠 **“进程资源监控”** 看板：实时显示运行中服务总 CPU%、托管服务总内存、**DataManager 自身轻量占用**、整机物理内存负载以及按内存排序的实例进度条；
  - 支持 `2s` / `5s` 采样周期切换与暂停/继续控制，窗口隐藏到系统托盘或不可见时自动停表节能；运行中实例卡片同步展示 `CPU% · 内存 · 运行时长` 胶囊标签。

## [v0.4.0] - 2026-12-06

### 新增功能（Added）
- **四大全新引擎适配器（M8）**：
  - **MariaDB (`mariadb`)**：内置 `11.4.5 LTS` / `10.11.11 LTS` 仓库源与自动识别，支持 `mariadb-install-db` 初始化、`my.ini` 表单/源码编辑、`mariadb-admin shutdown` 优雅停止、`mariadb.exe` CLI、版本隔离 SQL 导出与还原（`backups/mariadb-<version>/`）；
  - **PostgreSQL (`postgresql`)**：内置 `17.4` / `16.8` EDB 官方二进制包与识别，支持 `initdb`（`-E UTF8 --locale=C`，适配中文 Windows 并清理残留）自动初始化、外置 `postgresql.conf` 表单/源码编辑、`pg_ctl -m fast` 优雅退出、`psql.exe` CLI，以及 `pg_dump` / `pg_dumpall` / `psql` 导出与还原；
  - **MongoDB (`mongodb`)**：内置 `8.0.4` / `7.0.15` 官方社区绿色包，支持 YAML 格式 `mongod.cfg` 维护、端口/监听地址配置、`mongosh` 优雅停机与无控制台秒级安全停机，及环境终端 `PATH` 注入；
  - **MinIO (`minio`)**：内置开源社区版 `MinIO RELEASE.2025-09-07`，扩展下载器直接支持单 `.exe` 校验与部署，支持 `minio.env` 配置与 `/minio/health/live` 就绪探活，提供卡片纯净 API 地址、浏览器直达 **“控制台”** 按钮与秒停托管；
  - 全部 6 种引擎均已贯通软件仓库筛选、本地自动识别导入、项目服务组批启停及临时终端 `PATH` 一键切换。

## [v0.3.0] - 2026-12-06

### 新增功能（Added）
- **临时终端 PATH 一键切换（M7）**：
  - 单实例 **“环境终端”** 按钮与下拉菜单：支持直接打开 CMD 或 PowerShell（通过子进程环境块安全前置当前版本的工具目录到 `PATH`，绝不改写 Windows 注册表），支持指定工作目录，或一键复制 `set "PATH=..."` / `$env:Path = ...` 命令粘贴到 VS Code 等内置终端；
  - 项目服务组支持可选配置 **“项目工作目录”**，服务组卡片新增 **“环境终端”** 入口：一键打开目标项目目录并将组内全部 MySQL/Redis 版本工具目录按顺序同时注入 `PATH`。

## [v0.2.0] - 2026-12-06

### 新增功能（Added）
- **项目服务组一键批启停（M5）**：
  - 新增 `data/groups.json` 持久化，支持按业务项目新建服务组、勾选 MySQL/Redis 成员并调整启动顺序；
  - 支持 **“端口互斥自动切换”**：启动某项目服务组前，自动优雅停掉占用相同端口的其他托管实例（方便 MySQL 5.7 与 8.4 共用 `3306` 一键切换）；
  - 系统托盘右键菜单同步列出服务组，支持在托盘直接一键启动整组或停止整组。
- **一键导出/备份与还原 SQL 及 Redis 快照（M6）**：
  - 设置中心新增“默认备份存放目录”配置（默认 `./backups` 相对便携路径，也可自定义任意盘符）；
  - **软件 + 版本级别目录与历史隔离**：每个实例按 `<engine>-<version>` 自动存入独立子目录（如 `backups/mysql-8.4.13.1/`、`backups/mysql-5.7.44/`、`backups/redis-7.4.7/`；同版本多实例会进一步按端口与实例 ID 后缀区分），文件名自动带上软件版本与端口前缀；抽屉内的“历史备份”严格仅显示当前实例对应的备份，避免 MySQL 8 与 MySQL 5 或 Redis 混淆；
  - MySQL 卡片新增 **“备份”** 抽屉：刷新库列表时分离正常输出与警告错误，区分业务库与 4 个系统库并给出明确的已连接/空库/报错反馈；调用自带 `mysqldump.exe` 热备不锁表（`--single-transaction --routines --triggers --events --default-character-set=utf8mb4`），支持仅导表结构或完整备份、支持生成 `.sql` 或 `.sql.gz` 压缩归档；
  - 支持直接从当前实例历史备份或通过“选择文件”浏览磁盘任意 `.sql`/`.sql.gz` 一键导入还原到指定目标库（不存在可自动建库）；
  - Redis 卡片支持一键发送 `BGSAVE` 并安全复制出带版本与时间戳的 `.rdb` 快照备份。

## [v0.1.0] - 2026-12-06

### 新增功能（Added）
- **轻量化桌面架构**：基于 `Wails v3` + `Go 1.26` + `Vue 3` + `Naive UI` 构建，单文件主程序约 `13.15 MB`，支持亮/暗/跟随系统主题与右下角系统托盘常驻（含托盘动态启停菜单）。
- **双态便携路径与自定义存储**：
  - 主程序内嵌路径自动存为相对路径，随文件夹迁移或拷入移动硬盘不失效；
  - 支持全局默认安装路径设置，也支持在下载或导入任意软件时单独指定跨盘符安装目录与独立 `DataDir` 数据目录。
- **在线软件仓库与安全下载解压**：
  - 内置 `MySQL 8.4.13.1 LTS`、`MySQL 8.0.46`、`MySQL 5.7.44` 官方绿色包及 `Redis 8.12.1`、`7.4.7`、`5.0.14.1` Windows 开源构建包；
  - 支持自动读取 Windows 系统代理或自定义 HTTP 代理、实时网速进度条、随时取消清理临时文件、ZipSlip 路径穿越防护与自动剥离外层嵌套目录；
  - 支持导入电脑本地已解压的 MySQL / Redis 文件夹及从列表移除/彻底清理本地目录。
- **数据库与缓存生命周期引擎**：
  - MySQL 首次启动自动执行 `--initialize-insecure` 初始化，每次启动前自动刷新 `my.ini` 真实路径，优先 `mysqladmin shutdown` 优雅停止；
  - Redis 兼容 MSYS2/MSVC 路径传参与 `redis.conf` 同步，支持带密码 `PING` 就绪探测与 `SHUTDOWN SAVE` 存盘退出；
  - 启动前 TCP 端口冲突探测与占用进程 PID/名称定位、Windows Job Object 防孤儿进程托管。
- **配置管理、日志流与系统辅助**：
  - 2000 行环形实时日志查看器（支持关键词与级别过滤、复制、清空）；
  - 三合一配置抽屉：支持“常用配置表单”与 `CodeMirror 6` 原始配置源码编辑（带 INI 语法校验及改后一键重启生效）；
  - 一键拉起独立控制台窗口运行 `mysql.exe` / `redis-cli.exe`、一键复制连接串；
  - Wails v3 原生单实例防多开唤醒，以及 VC++ x64 运行库与 Edge WebView2 环境自检。
