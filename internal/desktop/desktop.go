package desktop

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"projecthub/internal/app"
	"projecthub/internal/config"
)

//go:embed tray.png
var trayPNG []byte

// App owns the desktop window, tray and shared HTTP runtime.
type App struct {
	runtime  atomic.Pointer[app.Runtime]
	window   atomic.Pointer[mygo.Window]
	tray     *mygo.Tray
	quitting atomic.Bool

	setupMu     sync.Mutex
	setupWindow *mygo.Window
}

// Run starts the desktop shell. The second instance returns without starting
// a second runtime and asks the first instance to show its window.
func Run(web fs.FS, version string) error {
	if !mygo.App.RequestSingleInstanceLock() {
		log.Printf("projecthub: another instance is already running")
		return nil
	}
	log.Printf("projecthub: desktop starting")

	desktop := &App{}
	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		desktop.showWindow()
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		desktop.quitting.Store(true)
	})
	mygo.App.OnQuitCanceled(func() {
		desktop.quitting.Store(false)
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		desktop.destroyTray()
		desktop.shutdown()
	})
	mygo.App.WhenReady(func() {
		desktop.start(web, version)
	})

	err := mygo.App.Run()
	log.Printf("projecthub: app loop stopped: %v", err)
	desktop.shutdown()
	return err
}

func (d *App) start(web fs.FS, version string) {
	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		d.fatal("ProjectHub 无法确定数据目录", err)
		return
	}

	runtime, err := app.Start(app.StartOptions{
		DataDirOverride: dataDir,
		Web:             web,
		Version:         version,
	})
	if err != nil {
		if errors.Is(err, app.ErrListen) {
			d.handleListenFailure(dataDir, err)
			return
		}
		d.fatal("ProjectHub 无法启动", err)
		return
	}
	d.runtime.Store(runtime)

	windowURL := runtime.URL()
	// `mygo dev` sets MYGO_DEV_URL before launching the app; v0.11.1
	// frontend.go uses it to point pages at devUrl. `go run`/`go build`
	// do not set it, so those builds keep using the Go HTTP server.
	if devURL := os.Getenv("MYGO_DEV_URL"); devURL != "" {
		windowURL = devURL
	}

	window := mygo.NewWindow(mygo.WindowOptions{
		Title:           "ProjectHub",
		Width:           1280,
		Height:          800,
		UseContentSize:  true,
		MinWidth:        1024,
		MinHeight:       720,
		BackgroundColor: "#F6F7FB",
		StateKey:        "main",
		Hidden:          mygo.App.WasOpenedAtLogin(),
		URL:             windowURL,
	})
	d.window.Store(window)

	window.OnClose(func(event *mygo.CloseEvent) {
		if d.quitting.Load() {
			return
		}
		event.PreventDefault()
		window.Hide()
	})
	window.Page().SetWindowOpenHandler(func(request mygo.WindowOpenRequest) *mygo.WindowOptions {
		if request.URL != "" {
			go func() { _ = mygo.Shell.OpenExternal(request.URL) }()
		}
		return nil
	})

	if err := d.createTray(runtime); err != nil {
		runtime.Logger.Error("create tray", "error", err)
		d.fatal("ProjectHub 托盘创建失败", err)
	}
}

func (d *App) createTray(runtime *app.Runtime) error {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: "打开主界面",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				d.showWindow()
			},
		},
		{
			Label: "在浏览器中打开",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				url := runtime.URL()
				go func() { _ = mygo.Shell.OpenExternal(url) }()
			},
		},
		lanMenuItem(runtime),
		{
			Label: "修改端口…",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				d.openPortSetup(runtime.Config.DataDir, runtime.Config.Host, runtime.Config.Port, true)
			},
		},
		mygo.Separator(),
		{
			Label:   "开机启动",
			Type:    mygo.MenuItemCheckbox,
			Checked: mygo.App.OpenAtLogin(),
			Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				if err := mygo.App.SetOpenAtLogin(item.Checked); err != nil {
					item.SetChecked(!item.Checked)
					d.showError("ProjectHub 无法修改开机启动", err.Error())
				}
			},
		},
		mygo.Separator(),
		{
			Label: "退出",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				d.quitting.Store(true)
				mygo.App.Quit()
			},
		},
	})

	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "main",
		Icon:    trayPNG,
		ToolTip: "ProjectHub",
		Menu:    menu,
	})
	if err != nil {
		return err
	}
	d.tray = tray
	return nil
}

func lanMenuItem(runtime *app.Runtime) *mygo.MenuItem {
	urls := LANURLs(runtime.Config.Port, localIPs())
	copyURL := func(url string) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			mygo.Clipboard.WriteText(url)
		}
	}
	switch len(urls) {
	case 0:
		return &mygo.MenuItem{Label: "复制局域网地址（未找到）", Disabled: true}
	case 1:
		return &mygo.MenuItem{Label: "复制局域网地址", Click: copyURL(urls[0])}
	default:
		items := make([]*mygo.MenuItem, 0, len(urls))
		for _, url := range urls {
			items = append(items, &mygo.MenuItem{Label: url, Click: copyURL(url)})
		}
		return &mygo.MenuItem{Label: "复制局域网地址", Submenu: items}
	}
}

func (d *App) showWindow() {
	window := d.window.Load()
	if window == nil {
		return
	}
	window.Restore()
	window.Show()
	window.Focus()
}

func (d *App) destroyTray() {
	if d.tray != nil {
		d.tray.Destroy()
		d.tray = nil
	}
}

func (d *App) shutdown() {
	runtime := d.runtime.Load()
	if runtime == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := runtime.Shutdown(ctx); err != nil {
		log.Printf("projecthub: shutdown: %v", err)
	}
}

func (d *App) fatal(message string, err error) {
	d.showError(message, err.Error())
	mygo.App.Quit()
}

func (d *App) showError(message, detail string) {
	_, _ = mygo.Dialog.Message(mygo.MessageOptions{
		Parent:  d.messageParent(),
		Type:    mygo.MessageError,
		Title:   "ProjectHub",
		Message: message,
		Detail:  detail,
	})
}

// handleListenFailure runs when the HTTP listener could not start. Instead of
// a dead-end error it offers the port change window.
func (d *App) handleListenFailure(dataDir string, startErr error) {
	cfg, err := config.Load(os.Getenv, dataDir)
	if err != nil {
		d.fatal("ProjectHub 无法启动", startErr)
		return
	}
	log.Printf("projecthub: listen failed on port %d: %v", cfg.Port, startErr)

	result, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:        d.messageParent(),
		Type:          mygo.MessageError,
		Title:         "ProjectHub",
		Message:       fmt.Sprintf("ProjectHub 无法启动：端口 %d 已被占用", cfg.Port),
		Detail:        "可能已有一个 ProjectHub 在运行，也可能被其他程序占用。你可以换一个端口继续使用。",
		Buttons:       []string{"修改端口…", "退出"},
		DefaultButton: 0,
		CancelButton:  1,
	})
	if err != nil || result.Button != 0 {
		d.quitting.Store(true)
		mygo.App.Quit()
		return
	}
	d.openPortSetup(dataDir, cfg.Host, cfg.Port, false)
}

// openPortSetup shows the port change window. running tells whether the
// service is already up (tray entry) or failed to start (listen error).
func (d *App) openPortSetup(dataDir, host string, port int, running bool) {
	d.setupMu.Lock()
	if existing := d.setupWindow; existing != nil {
		d.setupMu.Unlock()
		existing.Show()
		existing.Focus()
		return
	}
	d.setupMu.Unlock()

	var window atomic.Pointer[mygo.Window]
	var saved atomic.Bool
	setup := &portSetup{
		dataDir:        dataDir,
		host:           host,
		currentPort:    port,
		currentRunning: running,
		envPortSet:     strings.TrimSpace(os.Getenv("PORT")) != "",
	}
	setup.onSaved = func(int) {
		saved.Store(true)
		d.quitting.Store(true)
		mygo.App.Relaunch()
	}
	setup.onCancel = func() {
		if w := window.Load(); w != nil {
			w.Close()
		}
	}
	url, stop, err := setup.serve()
	if err != nil {
		d.showError("ProjectHub 无法打开端口设置", err.Error())
		if !running {
			d.quitting.Store(true)
			mygo.App.Quit()
		}
		return
	}

	setupWin := mygo.NewWindow(mygo.WindowOptions{
		Title:           "ProjectHub - 修改端口",
		Width:           520,
		Height:          560,
		UseContentSize:  true,
		BackgroundColor: "#F6F7FB",
		URL:             url,
	})
	window.Store(setupWin)
	setupWin.Show()
	setupWin.Focus()
	d.setupMu.Lock()
	d.setupWindow = setupWin
	d.setupMu.Unlock()

	setupWin.OnClose(func(*mygo.CloseEvent) {
		stop()
		d.setupMu.Lock()
		d.setupWindow = nil
		d.setupMu.Unlock()
		if !running && !saved.Load() {
			d.quitting.Store(true)
			mygo.App.Quit()
		}
	})
}

func (d *App) messageParent() *mygo.Window {
	if parent := d.window.Load(); parent != nil {
		return parent
	}
	return mygo.NewWindow(mygo.WindowOptions{
		Title:  "ProjectHub",
		Width:  420,
		Height: 200,
		Hidden: true,
		URL:    "about:blank",
	})
}
