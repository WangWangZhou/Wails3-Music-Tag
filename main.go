package main

import (
	"embed"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/history"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/library"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/match"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/provider"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/settings"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/core/task"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/model"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/platform"
	"github.com/WangWangZhou/Wails3-Music-Tag/backend/service"
)

// 前端构建产物由 Go 的 embed 打进二进制。该指令无法引用上级目录，
// 因此 main.go 必须留在项目根目录，其余 Go 代码统一放在 backend 下。
//
//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// 注册强类型事件，绑定生成器会据此为前端生成带类型的监听接口。
	application.RegisterEvent[model.AppInfo]("app:ready")
	application.RegisterEvent[model.TaskProgress]("task:progress")
	application.RegisterEvent[model.TaskDone]("task:done")
	application.RegisterEvent[model.LibraryStats]("library:changed")
	application.RegisterEvent[model.Settings]("settings:changed")
	application.RegisterEvent[model.DroppedFiles]("files:dropped")
}

func main() {
	paths, err := platform.ResolvePaths()
	if err != nil {
		panic("无法解析应用目录: " + err.Error())
	}
	if err := paths.Ensure(); err != nil {
		panic("无法创建应用目录: " + err.Error())
	}

	logger, closeLog, err := platform.NewLogger(filepath.Join(paths.Log, "melotag.log"))
	if err != nil {
		// 日志文件不可写时不阻断启动，退回标准输出便于定位问题。
		logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	} else {
		defer func() { _ = closeLog() }()
	}

	logger.Info("应用启动", "version", model.Version, "data", paths.Data)

	// app 在 application.New 之后才有值。任务的进度回调必须能在
	// app 创建前注册，所以用闭包捕获这个变量，而不是先建 app 再建服务
	// （服务的构造顺序被 application.Options 决定，无法反过来）。
	var app *application.App
	// histStore 在设置加载之后才能配置，而 emit 要在服务构造前就交给任务管理器，
	// 所以先声明占位、用闭包捕获，避免"先有鸡还是先有蛋"。
	var histStore *history.Store
	emit := func(name string, payload any) {
		// 历史容量上限可以随时改，改完必须立即作用于下一次保存，
		// 否则用户把上限从 100GB 调到 2GB 后仍会继续超限写。
		if name == "settings:changed" && histStore != nil {
			if next, ok := payload.(model.Settings); ok {
				histStore.Configure(next.History)
			}
		}
		if app != nil {
			app.Event.Emit(name, payload)
		}
	}

	tasks := task.NewManager(emit)
	store := library.NewStore(filepath.Join(paths.Data, "probe-cache.json"), logger)

	// 设置文件损坏时不阻断启动：settings.Open 会留档后回退默认值，
	// 用户至少能进到界面里改回来。
	settingsMgr, err := settings.Open(filepath.Join(paths.Data, "settings.jsonc"), logger)
	if err != nil {
		logger.Error("打开设置失败，使用默认值", "error", err)
		settingsMgr, _ = settings.Open(filepath.Join(paths.Data, "settings.jsonc"), nil)
	}

	// 历史库打不开不算致命：没有还原点也能正常编辑，
	// 因此在失败时退回一个空壳 Store，全部方法都是空操作。
	histDB, histErr := history.Open(filepath.Join(paths.Data, "history"), logger)
	if histErr != nil {
		logger.Error("打开历史库失败，历史功能不可用", "error", histErr)
	}
	histStore = history.New(histDB)
	histStore.Configure(settingsMgr.Get().History)
	store.SetRecorder(histStore)

	appService := service.NewAppService(paths, logger)
	libraryService := service.NewLibraryService(store, tasks, logger)
	tagService := service.NewTagService(store, tasks, logger)
	renameService := service.NewRenameService(store, tasks, logger)
	mediaService := service.NewMediaService(store, logger)
	settingsService := service.NewSettingsService(settingsMgr, emit, logger)
	systemService := service.NewSystemService(func() *application.App { return app })

	// 在线源在启动时就按设置配置好一次：否则第一次搜索会用到构造函数里的
	// 默认超时与并发，用户改过的值要等到下次改设置才生效。
	matchService := service.NewMatchService(store, match.New(provider.DefaultRegistry()), settingsMgr, tasks, logger)
	historyService := service.NewHistoryService(store, histStore, settingsMgr, logger)

	app = application.New(application.Options{
		Name:        platform.ProductName,
		Description: "跨平台音乐标签编辑器",
		Services: []application.Service{
			application.NewService(appService),
			application.NewService(libraryService),
			application.NewService(tagService),
			application.NewService(renameService),
			application.NewService(mediaService),
			application.NewService(settingsService),
			application.NewService(matchService),
			application.NewService(historyService),
			application.NewService(systemService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          platform.ProductName,
		EnableFileDrop: true,
		Width:          1360,
		Height:         820,
		MinWidth:       1024,
		MinHeight:      640,
		// 浅色背景，避免 WebView 首帧前出现深色闪烁。
		BackgroundColour: application.NewRGB(246, 247, 249),
		URL:              "/",
	})

	// 只有标记了 data-file-drop-target 的区域才接收文件：
	// 整个窗口都接收会让"拖到编辑框里"也触发导入，用户无法预期。
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		paths := event.Context().DroppedFiles()
		if len(paths) == 0 {
			return
		}
		details := event.Context().DropTargetDetails()
		target := ""
		if details != nil {
			target = details.ElementID
		}
		app.Event.Emit("files:dropped", model.DroppedFiles{Paths: paths, DropTarget: target})
	})

	// 窗口就绪后再广播，保证前端订阅时不会漏掉事件。
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		info, err := appService.GetAppInfo()
		if err != nil {
			logger.Error("读取应用信息失败", "error", err)
			return
		}
		// RegisterEvent[model.AppInfo] 注册的是值类型，发指针会被 Wails 拒绝。
		app.Event.Emit("app:ready", *info)
		logger.Info("窗口就绪", "version", info.Version, "platform", info.Platform)
	})

	runErr := app.Run()

	// 退出前取消所有任务并落盘缓存，避免后台 goroutine 与半写的缓存文件。
	tasks.CancelAll()
	if err := store.Close(); err != nil {
		logger.Warn("属性缓存落盘失败", "error", err)
	}
	if err := histStore.Close(); err != nil {
		logger.Warn("历史库关闭失败", "error", err)
	}

	if runErr != nil {
		logger.Error("应用异常退出", "error", runErr)
		_ = closeLog()
		os.Exit(1)
	}

	logger.Info("应用关闭")
}
