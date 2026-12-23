# DataManager · 绿色数据库与 Web 服务管家

**DataManager** 是一款专为 Windows 10 / Windows 11（x64）打造的**轻量级、纯绿色便携版开源本地开发环境服务管家**，基于 `Wails v3 + Go + Vue 3 + TypeScript + Naive UI` 构建。

无需系统安装向导、不写 Windows 注册表、不污染全局环境变量，即可在一台电脑甚至随身移动硬盘上同时管理多版本 **MySQL、MariaDB、PostgreSQL、MongoDB、Redis、MinIO、Nginx、Apache HTTP Server 与 Apache Tomcat** 共 9 大引擎。

---

## 核心特性（v1.2.0）

- **纯绿色便携与自定义路径**：
  - 位于主程序根目录内的路径自动以相对路径保存，整体复制或改盘符后再次启动依然可用；
  - 支持自定义默认安装目录、默认备份目录，也可在安装或导入单个实例时指定跨盘符目录与独立 `DataDir`。
- **在线软件仓库与本地包导入**：
  - 支持「全部类别 / 数据库与存储 / Web 服务器」两级筛选，内置 **MySQL**（8.4 LTS / 8.0 / 5.7）、**MariaDB**（11.4 LTS / 10.11 LTS）、**PostgreSQL**（17.4 / 16.8）、**MongoDB**（8.0 / 7.0）、**Redis**（8.12 / 7.4 / 5.0）、**MinIO** 开源社区版，以及 **Nginx**（1.28 / 1.26）、**Apache HTTP Server**（2.4.71）、**Apache Tomcat**（10.1 / 9.0），支持 `.zip` 自动提级解压与单 `.exe` 校验部署；
  - 支持系统代理与手动 HTTP 代理、下载取消、SHA256 校验与 ZipSlip 安全解压；
  - 支持自动识别并导入电脑本地已解压的任意上述 9 类服务文件夹。
- **服务生命周期与安全托管**：
  - MySQL / MariaDB 自动初始化与 `mysqladmin` / `mariadb-admin` 优雅停止；PostgreSQL 自动 `initdb`（UTF8 + `locale=C`）与 `pg_ctl -m fast` 停机；Redis 支持 `PING` 与 `SHUTDOWN SAVE`；MongoDB 与 MinIO 支持秒级进程托管；
  - Nginx / Apache / Tomcat 自动同步路径与双端口配置，支持本机 JDK 自动探测或手动指定，Web 卡片一键「打开访问」直达本地站点；
  - MinIO 卡片直接展示 S3 API 端点与一键跳转浏览器 **“控制台”** 按钮；
  - 启动前自动探测端口占用，配合 Windows Job Object 托管进程树，退出主程序“停止服务并退出”后不留后台僵尸进程。
- **项目服务组一键批启停（M5）**：
  - 按业务项目自由组合 MySQL 与 Redis 实例，支持设定启动顺序与“端口互斥自动切换”（例如在同一 `3306` 端口上从 MySQL 8.4 一键切换为 MySQL 5.7）；
  - 系统托盘右键菜单同步列出服务组开关，不打开主窗口也能一键启停整组。
- **软件版本隔离的 SQL 与 Redis 快照备份还原（M6）**：
  - 每个实例按 `<engine>-<version>` 自动分目录隔离存放（如 `backups/mysql-8.4.13.1/`、`backups/mysql-5.7.44/`、`backups/redis-7.4.7/`），历史备份列表互不混淆；
  - MySQL 支持刷新展示业务库与系统库连接状态，调用 `mysqldump.exe` 热备不锁表导出 `.sql` / `.sql.gz`，支持勾选特定库或仅导表结构，并可直接一键还原导入（支持自动建库）；
  - Redis 支持触发 `BGSAVE` 并安全导出带版本与时间戳的 `.rdb` 快照。
- **临时终端 PATH 一键切换（M7）**：
  - 不修改 Windows 注册表与永久系统环境变量，支持从任意实例卡片或项目服务组直接打开 **CMD / PowerShell 环境终端**，自动将对应版本的 MySQL/Redis 工具目录前置到 `PATH`；
  - 支持为项目服务组配置默认“项目工作目录”，并支持一键复制 `$env:Path` / `set "PATH=..."` 片段直接粘贴到 VS Code 等内置终端中使用。
- **轻量化进程资源监控面板（M9）**：
  - 后端零外部依赖直接调用 Windows Win32 API 采样托管实例进程树、DataManager 自身占用及整机物理内存；
  - 主面板可折叠资源看板支持 `2s`/`5s` 频率与暂停切换、按内存占用排序进度条，运行中卡片实时显示 `CPU% · 内存 · 运行时长`，窗口隐藏托盘后自动停表节能。
- **Win11 Fluent 深浅视觉与多主题系统（M10 / M17）**：
  - 默认采用 **Win11 Fluent Dark** 深石板蓝灰微透质感，配套 **Win11 Fluent Light** 及 **IntelliJ Islands / Darcula / Tokyo Night / Catppuccin / Nord / Emerald Night** 共 10 套主题预设，支持跟随系统与顶栏快捷换肤；
  - 服务管理主面板采用双列轻量卡片与「⋯ 更多」分组操作菜单，去掉厚重表格框线，保留顶部进程资源监控与服务编排组，支持主强调色、圆角与界面密度实时微调。
- **一键改密、轻量建库与多格式连接（M11）**：
  - 支持 MySQL/MariaDB（含离线安全模式）、PostgreSQL、Redis、MinIO 一键重设密码；支持 SQL 引擎在线建库/保护删库；单实例支持 URI / JDBC / `.env` 复制，服务组支持整组 `.env.local` 一键导出。
- **定时备份与 6 引擎全覆盖（M12）**：
  - 在 SQL 与 Redis 备份基础上补齐 MongoDB / MinIO 数据目录 `.zip` 快照备份与还原；支持按小时定时备份、停前自动备份与保留份数自动淘汰。
- **快速克隆与基线快照回滚（M13）**：
  - 3 秒克隆新实例并自动分配空闲端口（可选空库或连带数据克隆）；支持为测试库打基线快照并一键回滚还原。
- **`Ctrl+K` 命令面板与外部工具直连（M14）**：
  - 按 `Ctrl+K` 键盘模糊检索直达全部实例/服务组/日志/主题操作；自动探测或绑定 DBeaver、HeidiSQL、Navicat、DataGrip、RedisInsight 等常用桌面端一键打开。
- **轻量 CLI 与自启测速（M15）**：
  - 支持 `datamanager.exe cli` 命令行操控与环境变量输出；支持服务组打开即自启及软件仓库源站并发测速。
- **Web 服务器扩展与本机 JDK 探测（M16）**：
  - 全量覆盖 Nginx、Apache HTTP Server 与 Apache Tomcat 下载、自动修正配置、日志流采集与 `.zip` 站点目录快照备份还原；设置中心内置本机 JDK 自动探测与手动指定（仅作用于软件内 Tomcat 启动）。
- **常用辅助与桌面集成**：
  - 2000 行环形实时日志查看、表单 + `CodeMirror 6` 源码双模式配置编辑器、一键拉起独立 `mysql.exe` / `redis-cli.exe` 终端窗口；
  - Wails v3 原生单实例防多开唤醒、系统托盘常驻、VC++ x64 运行库与 WebView2 环境自检。

---

## 便携目录结构

```text
DataManager/
├── bin/
│   └── datamanager.exe         # 编译生成的单文件主程序
├── data/                       # 管家配置与实例清单（随主目录迁移）
│   ├── settings.json           # 全局设置（默认安装/备份目录、代理、主题、关窗行为）
│   ├── instances.json          # 已纳管服务实例列表
│   ├── groups.json             # 项目服务组配置
│   └── logs/                   # 管家自身日志
├── backups/                    # 默认备份根目录（按软件+版本分目录隔离）
│   ├── mysql-8.4.13.1/
│   ├── mysql-5.7.44/
│   └── redis-7.4.7/
├── downloads/                  # 下载临时目录（完成解压后清理）
└── services/                   # 默认软件安装目录
```

---

## 技术栈

- **桌面运行时**：Wails CLI `v3.1.0`（Windows 原生 Edge WebView2）
- **后端**：Go `1.26`（`golang.org/x/sys/windows`、`gopkg.in/ini.v1`）
- **前端**：Vue 3 + TypeScript + Vite + Pinia + Naive UI + CodeMirror 6

---

## 本地开发与构建

### 环境要求
- Go `1.26+`
- Node.js & npm
- Wails CLI `v3.1.0`

### 常用命令

```powershell
# 运行后端全量单元测试
go test -count=1 ./...

# 仅重新生成 Go -> TypeScript 绑定
wails3 generate bindings -ts -clean

# 启动热重载开发模式
wails3 dev

# 编译生产版本（输出到 bin/datamanager.exe）
wails3 build
```

---

## 相关文档

- [产品需求文档（PRD）](./docs/PRD.md)
- [技术架构与规格说明书（SPEC）](./docs/SPEC.md)
- [开发进度追踪（PROGRESS）](./docs/PROGRESS.md)
- [版本更新日志（CHANGELOG）](./CHANGELOG.md)
