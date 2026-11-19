//go:build linux && !android

package app

import (
	"fmt"
	"html"
	"os"
	"reflect"
	"strconv"
	"time"

	"github.com/ebitengine/purego"
)

// Bind the desktop's GTK 3 rather than shipping a widget renderer or web engine.
// All GTK calls and callbacks stay on the main OS thread.
type gtkAPI struct {
	InitCheck          func(uintptr, uintptr) int32                                    `c:"gtk_init_check"`
	WindowNew          func(int32) uintptr                                             `c:"gtk_window_new"`
	WindowSetTitle     func(uintptr, string)                                           `c:"gtk_window_set_title"`
	WindowSetIconFile  func(uintptr, string, uintptr) int32                            `c:"gtk_window_set_icon_from_file"`
	SetProgramName     func(string)                                                    `c:"g_set_prgname"`
	WindowSetSize      func(uintptr, int32, int32)                                     `c:"gtk_window_set_default_size"`
	WindowSetResizable func(uintptr, int32)                                            `c:"gtk_window_set_resizable"`
	WindowSetPosition  func(uintptr, int32)                                            `c:"gtk_window_set_position"`
	WindowSetDeletable func(uintptr, int32)                                            `c:"gtk_window_set_deletable"`
	WindowSetTitlebar  func(uintptr, uintptr)                                          `c:"gtk_window_set_titlebar"`
	WindowIconify      func(uintptr)                                                   `c:"gtk_window_iconify"`
	WindowPresent      func(uintptr)                                                   `c:"gtk_window_present"`
	WindowDeiconify    func(uintptr)                                                   `c:"gtk_window_deiconify"`
	HeaderNew          func() uintptr                                                  `c:"gtk_header_bar_new"`
	HeaderSetTitle     func(uintptr, string)                                           `c:"gtk_header_bar_set_title"`
	HeaderPackEnd      func(uintptr, uintptr)                                          `c:"gtk_header_bar_pack_end"`
	FrameNew           func(string) uintptr                                            `c:"gtk_frame_new"`
	SeparatorNew       func(int32) uintptr                                             `c:"gtk_separator_new"`
	StyleContext       func(uintptr) uintptr                                           `c:"gtk_widget_get_style_context"`
	StyleClass         func(uintptr, string)                                           `c:"gtk_style_context_add_class"`
	LabelMaxWidth      func(uintptr, int32)                                            `c:"gtk_label_set_max_width_chars"`
	WidgetSize         func(uintptr, int32, int32)                                     `c:"gtk_widget_set_size_request"`
	ButtonLabel        func(uintptr, string)                                           `c:"gtk_button_set_label"`
	BoxNew             func(int32, int32) uintptr                                      `c:"gtk_box_new"`
	BoxPackStart       func(uintptr, uintptr, int32, int32, uint32)                    `c:"gtk_box_pack_start"`
	BoxPackEnd         func(uintptr, uintptr, int32, int32, uint32)                    `c:"gtk_box_pack_end"`
	ContainerAdd       func(uintptr, uintptr)                                          `c:"gtk_container_add"`
	ContainerBorder    func(uintptr, uint32)                                           `c:"gtk_container_set_border_width"`
	LabelNew           func(string) uintptr                                            `c:"gtk_label_new"`
	LabelText          func(uintptr, string)                                           `c:"gtk_label_set_text"`
	LabelMarkup        func(uintptr, string)                                           `c:"gtk_label_set_markup"`
	LabelWrap          func(uintptr, int32)                                            `c:"gtk_label_set_line_wrap"`
	ButtonNew          func(string) uintptr                                            `c:"gtk_button_new_with_label"`
	CheckNew           func(string) uintptr                                            `c:"gtk_check_button_new_with_label"`
	CheckGet           func(uintptr) int32                                             `c:"gtk_toggle_button_get_active"`
	CheckSet           func(uintptr, int32)                                            `c:"gtk_toggle_button_set_active"`
	EntryNew           func() uintptr                                                  `c:"gtk_entry_new"`
	EntryGet           func(uintptr) string                                            `c:"gtk_entry_get_text"`
	EntrySet           func(uintptr, string)                                           `c:"gtk_entry_set_text"`
	EntryMax           func(uintptr, int32)                                            `c:"gtk_entry_set_max_length"`
	EntryWidth         func(uintptr, int32)                                            `c:"gtk_entry_set_width_chars"`
	EntryPurpose       func(uintptr, int32)                                            `c:"gtk_entry_set_input_purpose"`
	WidgetShowAll      func(uintptr)                                                   `c:"gtk_widget_show_all"`
	WidgetHide         func(uintptr)                                                   `c:"gtk_widget_hide"`
	WidgetDestroy      func(uintptr)                                                   `c:"gtk_widget_destroy"`
	WidgetSensitive    func(uintptr, int32)                                            `c:"gtk_widget_set_sensitive"`
	WidgetHAlign       func(uintptr, int32)                                            `c:"gtk_widget_set_halign"`
	WidgetTooltip      func(uintptr, string)                                           `c:"gtk_widget_set_tooltip_text"`
	StatusNew          func(string) uintptr                                            `c:"gtk_status_icon_new_from_file"`
	StatusEmbedded     func(uintptr) int32                                             `c:"gtk_status_icon_is_embedded"`
	StatusVisible      func(uintptr, int32)                                            `c:"gtk_status_icon_set_visible"`
	StatusTooltip      func(uintptr, string)                                           `c:"gtk_status_icon_set_tooltip_text"`
	SettingsDefault    func() uintptr                                                  `c:"gtk_settings_get_default"`
	ObjectSet          func(uintptr, string, string, uintptr)                          `c:"g_object_set"`
	Connect            func(uintptr, string, uintptr, uintptr, uintptr, uint32) uint64 `c:"g_signal_connect_data"`
	Timeout            func(uint32, uintptr, uintptr) uint32                           `c:"g_timeout_add"`
	SourceRemove       func(uint32) int32                                              `c:"g_source_remove"`
	Unref              func(uintptr)                                                   `c:"g_object_unref"`
	Main               func()                                                          `c:"gtk_main"`
	MainQuit           func()                                                          `c:"gtk_main_quit"`
}

func loadGTK() (g gtkAPI, err error) {
	handle, e := purego.Dlopen("libgtk-3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if e != nil {
		return g, fmt.Errorf("需要系统 GTK 3（libgtk-3.so.0）：%w", e)
	}
	// Deliberately keep the library loaded until process exit; callback addresses remain valid.
	value := reflect.ValueOf(&g).Elem()
	typ := value.Type()
	for i := 0; i < value.NumField(); i++ {
		symbol := typ.Field(i).Tag.Get("c")
		address, e := purego.Dlsym(handle, symbol)
		if e != nil {
			return g, fmt.Errorf("GTK 符号 %s：%w", symbol, e)
		}
		purego.RegisterFunc(value.Field(i).Addr().Interface(), address)
	}
	return g, nil
}
func runControl(c Control) error {
	g, e := loadGTK()
	if e != nil {
		return e
	}
	g.SetProgramName("life.atour.kthelper")
	if g.InitCheck(0, 0) == 0 {
		return fmt.Errorf("没有可用的图形桌面；可使用 --no-ui 运行后台服务")
	}
	// Title bar shows only the minimize button: GNOME's default layout is
	// close-only, and deletable(false) removes the close button entirely while
	// also telling the WM that closing is not allowed. The in-window 退出
	// button and the tray menu quit the app. Desktops with WM-side decorations
	// (KDE, XFCE, …) keep their native buttons and honor the no-close hint.
	if settings := g.SettingsDefault(); settings != 0 {
		g.ObjectSet(settings, "gtk-decoration-layout", ":minimize", 0)
	}
	window := g.WindowNew(0)
	g.WindowSetDeletable(window, 0)
	iconFile, iconErr := brandIconFile(c.Root)
	if iconErr == nil {
		g.WindowSetIconFile(window, iconFile, 0)
		installLinuxDesktopIcon(c.Exe, c.Root, iconFile)
	}
	g.WindowSetTitle(window, "科拓酒店停车台账助手")
	g.WindowSetSize(window, 440, 500)
	g.WindowSetResizable(window, 0)
	g.WindowSetPosition(window, 1)
	// No custom header bar: the window uses the desktop's own title bar with
	// its native minimize and close buttons (WM decorations or GTK fallback).
	content := g.BoxNew(1, 14)
	g.ContainerBorder(content, 20)
	g.ContainerAdd(window, content)
	dim := func(widget uintptr) { g.StyleClass(g.StyleContext(widget), "dim-label") }
	frame := g.FrameNew("服务信息")
	g.BoxPackStart(content, frame, 0, 0, 0)
	info := g.BoxNew(1, 8)
	g.ContainerBorder(info, 14)
	g.ContainerAdd(frame, info)
	status := g.LabelNew("")
	g.WidgetHAlign(status, 1)
	g.BoxPackStart(info, status, 0, 0, 0)
	address := g.LabelNew("")
	g.WidgetHAlign(address, 1)
	g.BoxPackStart(info, address, 0, 0, 0)
	g.BoxPackStart(info, g.SeparatorNew(0), 0, 0, 2)
	row := g.BoxNew(0, 12)
	g.BoxPackStart(info, row, 0, 0, 0)
	g.BoxPackStart(row, g.LabelNew("服务端口"), 0, 0, 0)
	port := g.EntryNew()
	g.EntryMax(port, 5)
	g.EntryWidth(port, 8)
	g.EntryPurpose(port, 2)
	g.EntrySet(port, strconv.Itoa(c.Service.snapshot().Port))
	g.BoxPackEnd(row, port, 0, 0, 0)
	hint := g.LabelNew("修改端口后，点击下方“重启服务”生效")
	g.WidgetHAlign(hint, 1)
	dim(hint)
	g.LabelMarkup(hint, "<small>修改端口后，点击下方“重启服务”生效</small>")
	g.BoxPackStart(info, hint, 0, 0, 0)
	updateFrame := g.FrameNew("软件更新")
	g.BoxPackStart(content, updateFrame, 0, 0, 0)
	updateBox := g.BoxNew(1, 8)
	g.ContainerBorder(updateBox, 12)
	g.ContainerAdd(updateFrame, updateBox)
	updateText := g.LabelNew(c.Updater.snapshot().Message)
	g.LabelWrap(updateText, 1)
	g.LabelMaxWidth(updateText, 38)
	g.WidgetHAlign(updateText, 1)
	g.BoxPackStart(updateBox, updateText, 0, 0, 0)
	updateRow := g.BoxNew(0, 12)
	g.BoxPackStart(updateBox, updateRow, 0, 0, 0)
	autoUpdate := g.CheckNew("自动更新")
	g.WidgetTooltip(autoUpdate, "勾选后自动检查并安装 Windows 正式版；默认关闭")
	checkUpdate := g.ButtonNew("检查更新")
	g.BoxPackStart(updateRow, autoUpdate, 0, 0, 0)
	g.BoxPackEnd(updateRow, checkUpdate, 0, 0, 0)
	detail := g.LabelNew(controlDetail(c.Service.snapshot()))
	g.LabelWrap(detail, 1)
	g.LabelMaxWidth(detail, 40)
	g.WidgetHAlign(detail, 1)
	g.WidgetSize(detail, -1, 34)
	dim(detail)
	g.BoxPackStart(content, detail, 1, 1, 0)
	buttons := g.BoxNew(0, 12)
	restart := g.ButtonNew("重启服务")
	exit := g.ButtonNew("退出")
	g.WidgetSize(restart, -1, 36)
	g.WidgetSize(exit, -1, 36)
	g.BoxPackStart(buttons, restart, 1, 1, 0)
	g.BoxPackStart(buttons, exit, 1, 1, 0)
	g.BoxPackStart(content, buttons, 0, 0, 0)
	footer := g.BoxNew(0, 12)
	g.BoxPackEnd(content, footer, 0, 0, 0)
	auto := g.CheckNew("开机自启")
	g.WidgetTooltip(auto, "当前用户登录后自动启动")
	g.BoxPackStart(footer, auto, 0, 0, 0)
	credits := g.BoxNew(1, 4)
	g.BoxPackEnd(footer, credits, 0, 0, 0)
	author := g.LabelNew("")
	g.LabelMarkup(author, "<small>"+html.EscapeString(authorInfo)+"</small>")
	g.WidgetHAlign(author, 2)
	dim(author)
	g.BoxPackStart(credits, author, 0, 0, 0)
	versionLabel := g.LabelNew("")
	g.LabelMarkup(versionLabel, "<small>"+html.EscapeString(versionInfo())+"</small>")
	g.WidgetHAlign(versionLabel, 2)
	dim(versionLabel)
	g.BoxPackStart(credits, versionLabel, 0, 0, 0)

	var tray uintptr
	hidden := false
	restore := func() { hidden = false; g.WidgetShowAll(window); g.WindowDeiconify(window); g.WindowPresent(window) }
	var trayAvailable func() bool
	var trayClose func()
	if !c.NoTray {
		trayAvailable, trayClose = appIndicatorTray(g, iconFile, restore, c.Exit)
		if trayAvailable == nil && os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("XDG_SESSION_TYPE") != "wayland" {
			tray = g.StatusNew(iconFile)
			g.StatusTooltip(tray, "科拓酒店停车台账助手 · 点击打开控制窗口")
			g.StatusVisible(tray, 1)
			trayAvailable = func() bool { return g.StatusEmbedded(tray) != 0 }
		}
	}
	minimizeWindow := func() {
		if trayAvailable != nil && trayAvailable() {
			hidden = true
			g.WidgetHide(window)
		} else {
			g.WindowIconify(window)
		}
	}
	connect := func(widget uintptr, event string, fn any) { g.Connect(widget, event, purego.NewCallback(fn), 0, 0, 0) }
	connect(window, "delete-event", func(uintptr, uintptr, uintptr) int32 { return 1 })
	restartPending, restartDone, lastDetail := false, "", ""
	connect(restart, "clicked", func(uintptr, uintptr) {
		if e := c.restart(g.EntryGet(port)); e != nil {
			g.LabelText(detail, e.Error())
			lastDetail = e.Error()
			return
		}
		restartDone, restartPending = "", true
		g.LabelText(detail, "正在重启服务…")
		lastDetail = "正在重启服务…"
		g.WidgetSensitive(restart, 0)
	})
	connect(exit, "clicked", func(uintptr, uintptr) { c.Exit() })
	connect(checkUpdate, "clicked", func(uintptr, uintptr) { c.Updater.action() })
	syncingUpdateCheck := false
	connect(autoUpdate, "toggled", func(uintptr, uintptr) {
		if !syncingUpdateCheck {
			if e := c.Updater.setAutomatic(g.CheckGet(autoUpdate) != 0); e != nil {
				g.LabelText(detail, e.Error())
			}
		}
	})
	if tray != 0 {
		connect(tray, "activate", func(uintptr, uintptr) { restore() })
		connect(tray, "popup-menu", func(uintptr, uint32, uint32, uintptr) { restore() })
	}
	updating := false
	connect(auto, "toggled", func(uintptr, uintptr) {
		if updating {
			return
		}
		if e := c.autostart(g.CheckGet(auto) != 0); e != nil {
			g.LabelText(detail, "自启动设置失败："+e.Error())
			updating = true
			enabled, _ := autostartEnabled()
			g.CheckSet(auto, boolInt(enabled))
			updating = false
		}
	})
	lastState, lastURL := "", ""
	lastBusy := false
	lastPort := c.Service.snapshot().Port
	refresh := func() {
		state := c.Service.snapshot()
		update := c.Updater.snapshot()
		g.LabelText(updateText, update.Message)
		g.ButtonLabel(checkUpdate, updateButton(update))
		g.WidgetSensitive(checkUpdate, boolInt(!update.Busy))
		g.WidgetSensitive(autoUpdate, boolInt(update.CanInstall))
		syncingUpdateCheck = true
		g.CheckSet(autoUpdate, boolInt(update.Auto))
		syncingUpdateCheck = false
		if state.State != lastState {
			g.LabelMarkup(status, statusMarkup(state.State))
			lastState = state.State
		}
		if state.URL != lastURL {
			g.LabelMarkup(address, `<a href="`+html.EscapeString(state.URL)+`">`+html.EscapeString(state.URL)+`</a>`)
			lastURL = state.URL
		}
		if restartPending && !state.Busy {
			restartPending = false
			if state.State == "服务运行中" {
				restartDone = time.Now().Format("15:04:05")
			}
		}
		message := controlDetail(state)
		if restartDone != "" && !state.Busy && state.Detail == "" {
			message = "服务已于 " + restartDone + " 重启完成"
		}
		if message != lastDetail {
			g.LabelText(detail, message)
			g.WidgetTooltip(detail, message)
			lastDetail = message
		}
		if state.Busy != lastBusy {
			g.WidgetSensitive(restart, boolInt(!state.Busy))
			g.WidgetSensitive(port, boolInt(!state.Busy))
			g.WidgetSensitive(exit, boolInt(!c.Service.closing.Load()))
			lastBusy = state.Busy
		}
		if state.Port != lastPort {
			g.EntrySet(port, strconv.Itoa(state.Port))
			lastPort = state.Port
		}
		enabled, err := autostartEnabled()
		if err != nil {
			g.WidgetSensitive(auto, 0)
		} else if (g.CheckGet(auto) != 0) != enabled {
			updating = true
			g.CheckSet(auto, boolInt(enabled))
			updating = false
		}
	}
	refresh()
	g.WidgetShowAll(window)
	g.WindowPresent(window)
	ticks := 0
	timer := g.Timeout(200, purego.NewCallback(func(uintptr) int32 {
		select {
		case <-c.Done:
			g.MainQuit()
			return 1
		default:
		}
		refresh()
		ticks++
		if c.Minimized && ticks == 3 {
			minimizeWindow()
		}
		if hidden && ticks%5 == 0 && (trayAvailable == nil || !trayAvailable()) {
			hidden = false
			g.WidgetShowAll(window)
			g.WindowIconify(window)
		}
		return 1
	}), 0)
	c.Service.logger.Print("native GTK control window shown")
	g.Main()
	g.SourceRemove(timer)
	if trayClose != nil {
		trayClose()
	}
	if tray != 0 {
		g.StatusVisible(tray, 0)
		g.Unref(tray)
	}
	g.WidgetDestroy(window)
	return nil
}
func boolInt(v bool) int32 {
	if v {
		return 1
	}
	return 0
}

// statusMarkup colors the service state to match the web palette: green
// running, amber transitioning, red failed, grey stopped.
func statusMarkup(state string) string {
	color := "#808080"
	switch state {
	case "服务运行中":
		color = "#18a058"
	case "正在重启…", "正在退出…":
		color = "#f0a020"
	case "启动失败", "服务异常":
		color = "#d03050"
	}
	return `<span foreground="` + color + `"><b>` + html.EscapeString(state) + `</b></span>`
}
