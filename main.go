package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"datamanager/internal/catalog"
	"datamanager/internal/cli"
	"datamanager/internal/config"
	"datamanager/internal/downloader"
	"datamanager/internal/process"
	"datamanager/internal/service"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var trayIcon []byte

//go:embed assets/catalog.default.json
var defaultCatalogJSON []byte

const appVersion = "1.2.0"
const mainWindowTitle = "DataManager - 绿色数据库与缓存服务管家"

func init() {
	application.RegisterEvent[string]("app:minimized-to-tray")
	application.RegisterEvent[int]("app:close-requested")
	application.RegisterEvent[process.RuntimeState]("instance:status")
	application.RegisterEvent[process.LogBatchPayload]("instance:log")
	application.RegisterEvent[downloader.ProgressEvent]("download:progress")
}

func main() {
	if err := run(); err != nil {
		log.Printf("fatal: %v", err)
		os.Exit(1)
	}
}

func run() error {
	paths := config.ResolveAppPaths()
	if len(os.Args) > 1 && (os.Args[1] == "cli" || os.Args[1] == "ctl") {
		os.Exit(cli.RunCLI(paths, os.Args[2:]))
	}

	settingsStore, err := config.NewSettingsStore(paths)
	if err != nil {
		return fmt.Errorf("init settings store failed: %w", err)
	}
	instancesStore, err := config.NewInstancesStore(paths)
	if err != nil {
		return fmt.Errorf("init instances store failed: %w", err)
	}
	groupsStore, err := config.NewGroupsStore(paths)
	if err != nil {
		return fmt.Errorf("init groups store failed: %w", err)
	}
	policyStore, err := config.NewBackupPoliciesStore(paths)
	if err != nil {
		return fmt.Errorf("init backup policies store failed: %w", err)
	}
	catalogStore, err := catalog.NewStore(paths, defaultCatalogJSON)
	if err != nil {
		return fmt.Errorf("init catalog store failed: %w", err)
	}

	logHub := process.NewLogHub(nil)
	procMgr := process.NewProcessManager(logHub, nil, nil)

	var rebuildTrayFn func()
	var emitProgressFn func(downloader.ProgressEvent)
	onListChanged := func() {
		if rebuildTrayFn != nil {
			rebuildTrayFn()
		}
	}

	controller := service.NewAppController()
	appService := service.NewAppService(appVersion, controller)
	settingsService := service.NewSettingsService(paths, settingsStore)
	instanceService := service.NewInstanceService(paths, instancesStore, settingsStore, procMgr, onListChanged)
	groupService := service.NewGroupService(groupsStore, instancesStore, instanceService, procMgr, onListChanged)
	backupService := service.NewBackupService(paths, instancesStore, settingsStore, procMgr)
	service.AttachPolicyStore(backupService, policyStore)
	service.AttachBeforeStopHook(instanceService, backupService.OnBeforeStop)
	schedCtx, schedCancel := context.WithCancel(context.Background())
	defer schedCancel()
	service.StartBackupScheduler(schedCtx, backupService)

	catalogService := service.NewCatalogService(paths, catalogStore, settingsStore, instancesStore, onListChanged, func(ev downloader.ProgressEvent) {
		if emitProgressFn != nil {
			emitProgressFn(ev)
		}
	})
	logService := service.NewLogService(logHub)
	metricsService := service.NewMetricsService(instancesStore, procMgr)

	app := application.New(application.Options{
		Name:        "DataManager",
		Description: "Windows 绿色便携版开源数据库与缓存服务管家",
		Services: []application.Service{
			application.NewService(appService),
			application.NewService(settingsService),
			application.NewService(instanceService),
			application.NewService(groupService),
			application.NewService(backupService),
			application.NewService(catalogService),
			application.NewService(logService),
			application.NewService(metricsService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.datamanager.portable",
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				controller.ShowMainWindow()
			},
		},
	})

	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            mainWindowTitle,
		Width:            1360,
		Height:           820,
		MinWidth:         980,
		MinHeight:        660,
		BackgroundColour: application.NewRGB(43, 45, 48),
		URL:              "/",
	})

	controller.Bind(app, mainWindow, func() {
		instanceService.StopAllInstances()
	})

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip("DataManager - 绿色数据库与缓存管家")
	tray.OnClick(func() {
		controller.ShowMainWindow()
	})

	var trayMu sync.Mutex
	rebuildTrayMenu := func() {
		trayMu.Lock()
		defer trayMu.Unlock()

		instances := instanceService.ListInstances()
		runningCount := instanceService.RunningCount()
		tray.SetTooltip(fmt.Sprintf("DataManager - %d 个服务运行中", runningCount))

		menu := app.NewMenu()
		menu.Add("打开主面板").OnClick(func(ctx *application.Context) {
			controller.ShowMainWindow()
		})
		menu.Add("隐藏到托盘").OnClick(func(ctx *application.Context) {
			controller.HideToTray()
		})

		groups := groupService.ListGroups()
		if len(groups) > 0 {
			menu.AddSeparator()
			for _, g := range groups {
				gCopy := g
				gPrefix := "◇"
				gAction := "启动整组"
				if gCopy.AllRunning {
					gPrefix = "◆"
					gAction = "停止整组"
				}
				menu.Add(fmt.Sprintf("%s [组] %s (%d/%d) · %s", gPrefix, gCopy.Name, gCopy.RunningCount, gCopy.TotalCount, gAction)).OnClick(func(ctx *application.Context) {
					go func() {
						if gCopy.AllRunning {
							_, _ = groupService.StopGroup(gCopy.ID)
						} else {
							_, _ = groupService.StartGroup(gCopy.ID)
						}
					}()
				})
			}
		}

		if len(instances) > 0 {
			menu.AddSeparator()
			for _, inst := range instances {
				instCopy := inst
				prefix := "○"
				actionText := "启动"
				if instCopy.Status == process.StatusRunning {
					prefix = "●"
					actionText = "停止"
				} else if instCopy.Status == process.StatusStarting {
					prefix = "◐"
					actionText = "启动中"
				} else if instCopy.Status == process.StatusStopping {
					prefix = "◑"
					actionText = "停止中"
				}

				label := fmt.Sprintf("%s %s (:%d) · %s", prefix, instCopy.Name, instCopy.Port, actionText)
				item := menu.Add(label)
				if instCopy.Status == process.StatusStarting || instCopy.Status == process.StatusStopping {
					item.SetEnabled(false)
				} else {
					item.OnClick(func(ctx *application.Context) {
						go func() {
							if instCopy.Status == process.StatusRunning {
								_, _ = instanceService.StopInstance(instCopy.ID)
							} else {
								_, _ = instanceService.StartInstance(instCopy.ID)
							}
						}()
					})
				}
			}
		}

		if runningCount > 0 {
			menu.AddSeparator()
			menu.Add(fmt.Sprintf("全部停止 (%d)", runningCount)).OnClick(func(ctx *application.Context) {
				go instanceService.StopAllInstances()
			})
		}

		menu.AddSeparator()
		menu.Add("停止服务并退出").OnClick(func(ctx *application.Context) {
			controller.Quit()
		})

		tray.SetMenu(menu)
	}

	logHub.SetEmitter(func(batch process.LogBatchPayload) {
		app.Event.Emit("instance:log", batch)
	})
	emitProgressFn = func(ev downloader.ProgressEvent) {
		app.Event.Emit("download:progress", ev)
	}
	procMgr.SetCallbacks(
		func(st process.RuntimeState) {
			app.Event.Emit("instance:status", st)
		},
		rebuildTrayMenu,
	)
	rebuildTrayFn = rebuildTrayMenu
	rebuildTrayMenu()

	controlSrv, ctrlErr := cli.StartControlServer(paths, cli.ControlDeps{
		Instances: instanceService,
		Groups:    groupService,
		Backups:   backupService,
	})
	if ctrlErr != nil {
		log.Printf("start local CLI control server failed: %v", ctrlErr)
	} else {
		defer controlSrv.Close()
	}

	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if controller.IsQuitting() {
			return
		}
		e.Cancel()

		switch settingsStore.Get().CloseBehavior {
		case "minimize_tray":
			controller.HideToTray()
			app.Event.Emit("app:minimized-to-tray", "程序已最小化到系统托盘，点击托盘图标可随时恢复。")
		case "stop_and_quit":
			controller.Quit()
		default: // "ask"
			app.Event.Emit("app:close-requested", instanceService.RunningCount())
		}
	})

	go func() {
		select {
		case <-schedCtx.Done():
			return
		case <-time.After(450 * time.Millisecond):
			service.AutoStartGroups(groupService)
		}
	}()

	return app.Run()
}
