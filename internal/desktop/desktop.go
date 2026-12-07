package desktop

import (
	"context"
	_ "embed"
	"io/fs"
	"log"
	"os"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"projecthub/internal/app"
)

//go:embed tray.png
var trayPNG []byte

// App owns the desktop window, tray and shared HTTP runtime.
type App struct {
	runtime  atomic.Pointer[app.Runtime]
	window   atomic.Pointer[mygo.Window]
	tray     *mygo.Tray
	quitting atomic.Bool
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
		d.fatal("ProjectHub 无法启动：端口可能已被占用，可能已有一个 ProjectHub 在运行。", err)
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
	parent := d.window.Load()
	if parent == nil {
		parent = mygo.NewWindow(mygo.WindowOptions{
			Title:  "ProjectHub",
			Width:  420,
			Height: 200,
			Hidden: true,
			URL:    "about:blank",
		})
	}
	_, _ = mygo.Dialog.Message(mygo.MessageOptions{
		Parent:  parent,
		Type:    mygo.MessageError,
		Title:   "ProjectHub",
		Message: message,
		Detail:  detail,
	})
}
