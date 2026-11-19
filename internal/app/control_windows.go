//go:build windows

package app

import (
	"fmt"
	"golang.org/x/sys/windows"
	"strconv"
	"unsafe"
)

func runControl(c Control) error {
	call := func(name string, args ...uintptr) uintptr { v, _, _ := user32.NewProc(name).Call(args...); return v }
	if p := user32.NewProc("SetProcessDpiAwarenessContext"); p.Find() == nil {
		_, _, _ = p.Call(^uintptr(3))
	}
	dpi := uintptr(96)
	if p := user32.NewProc("GetDpiForSystem"); p.Find() == nil {
		dpi, _, _ = p.Call()
	}
	scale := func(v int) uintptr { return uintptr(v) * dpi / 96 }
	var instance windows.Handle
	if e := windows.GetModuleHandleEx(0, nil, &instance); e != nil {
		return e
	}
	var hwnd, statusLabel, addressLabel, detailLabel, port, restart, auto, autoUpdate, checkUpdate, updateText uintptr
	icon := call("LoadIconW", uintptr(instance), 1)
	if icon == 0 {
		icon = call("LoadIconW", 0, 32512)
	}
	// Tray and title-bar small icons need the small-metric size; the plain icon
	// handle is a 32px image that Windows would blur when scaling down.
	smallMetrics := func() (uintptr, uintptr) {
		if p := user32.NewProc("GetSystemMetricsForDpi"); p.Find() == nil {
			cx, _, _ := p.Call(49, dpi)
			cy, _, _ := p.Call(50, dpi)
			if cx != 0 && cy != 0 {
				return cx, cy
			}
		}
		return call("GetSystemMetrics", 49), call("GetSystemMetrics", 50)
	}
	smallIcon := icon
	if cx, cy := smallMetrics(); cx != 0 && cy != 0 {
		if h := call("LoadImageW", uintptr(instance), 1, 1, cx, cy, 0x8000); h != 0 {
			smallIcon = h
		}
	}
	trayOK, hidden, hinted := false, false, false
	// A stable GUID lets Windows keep the user's "show on taskbar corner"
	// choice across reinstalls and version upgrades.
	data := notifyIcon{ID: 1, Flags: 1 | 2 | 4 | 0x20, Callback: 0x8001, Icon: smallIcon, Version: 4}
	data.GUID = windows.GUID{Data1: 0x7a6c9b41, Data2: 0x52d8, Data3: 0x4f0e, Data4: [8]byte{0x9b, 0x3a, 0xc1, 0x8d, 0x5e, 0x42, 0xf0, 0xb6}}
	data.Size = uint32(unsafe.Sizeof(data))
	copy(data.Tip[:], windows.StringToUTF16("科拓酒店停车台账助手"))
	shellNotify := shell32.NewProc("Shell_NotifyIconW")
	addTray := func() bool {
		if c.NoTray {
			return false
		}
		data.Window = hwnd
		v, _, _ := shellNotify.Call(0, uintptr(unsafe.Pointer(&data)))
		if v != 0 {
			_, _, _ = shellNotify.Call(4, uintptr(unsafe.Pointer(&data)))
		}
		return v != 0
	}
	trayHint := func() {
		if hinted {
			return
		}
		hinted = true
		balloon := data
		balloon.Flags |= 0x10
		balloon.InfoFlags = 1
		copy(balloon.InfoTitle[:], windows.StringToUTF16("科拓酒店停车台账助手"))
		copy(balloon.Info[:], windows.StringToUTF16("已最小化到系统托盘；若未直接看到图标，请展开任务栏角落的隐藏区域。"))
		_, _, _ = shellNotify.Call(1, uintptr(unsafe.Pointer(&balloon)))
	}
	show := func() { hidden = false; call("ShowWindow", hwnd, 9); call("SetForegroundWindow", hwnd) }
	minimize := func() {
		if trayOK {
			hidden = true
			call("ShowWindow", hwnd, 0)
			trayHint()
		} else {
			call("ShowWindow", hwnd, 6)
		}
	}
	text := func(h uintptr) string {
		var b [64]uint16
		call("GetWindowTextW", h, uintptr(unsafe.Pointer(&b[0])), 64)
		return windows.UTF16ToString(b[:])
	}
	setText := func(h uintptr, v string) { call("SetWindowTextW", h, uintptr(unsafe.Pointer(utf16(v)))) }
	setAuto := func() {
		enabled, e := autostartEnabled()
		if e != nil {
			call("EnableWindow", auto, 0)
			return
		}
		checked := uintptr(0)
		if enabled {
			checked = 1
		}
		call("SendMessageW", auto, 0xf1, checked, 0)
	}
	last := ServiceState{}
	lastPort := 0
	refresh := func() {
		state := c.Service.snapshot()
		update := c.Updater.snapshot()
		setText(updateText, update.Message)
		setText(checkUpdate, updateButton(update))
		enableUpdate := uintptr(1)
		if update.Busy {
			enableUpdate = 0
		}
		call("EnableWindow", checkUpdate, enableUpdate)
		enableAuto := uintptr(0)
		if update.CanInstall {
			enableAuto = 1
		}
		call("EnableWindow", autoUpdate, enableAuto)
		updateChecked := uintptr(0)
		if update.Auto {
			updateChecked = 1
		}
		call("SendMessageW", autoUpdate, 0xf1, updateChecked, 0)
		if state.State != last.State {
			setText(statusLabel, state.State)
		}
		if state.Detail != last.Detail {
			setText(detailLabel, controlDetail(state))
		}
		if state.URL != last.URL {
			setText(addressLabel, state.URL)
		}
		if state.Port != lastPort {
			setText(port, strconv.Itoa(state.Port))
			lastPort = state.Port
		}
		enabled := uintptr(1)
		if state.Busy {
			enabled = 0
		}
		call("EnableWindow", restart, enabled)
		call("EnableWindow", port, enabled)
		last = state
		setAuto()
	}
	menu := func() {
		h := call("CreatePopupMenu")
		defer call("DestroyMenu", h)
		for _, item := range []struct {
			id    uintptr
			label string
		}{{1, "显示控制窗口"}, {2, "打开登记网页"}, {3, "重启服务"}, {4, "退出"}} {
			call("AppendMenuW", h, 0, item.id, uintptr(unsafe.Pointer(utf16(item.label))))
		}
		var p point
		call("GetCursorPos", uintptr(unsafe.Pointer(&p)))
		call("SetForegroundWindow", hwnd)
		selected := call("TrackPopupMenu", h, 0x102, uintptr(p.X), uintptr(p.Y), 0, hwnd, 0)
		call("PostMessageW", hwnd, 0, 0, 0)
		switch selected {
		case 1:
			show()
		case 2:
			go openURL(c.Service.snapshot().URL)
		case 3:
			if e := c.restart(text(port)); e != nil {
				setText(detailLabel, e.Error())
				show()
			}
		case 4:
			c.Exit()
		}
	}
	taskbarCreated := uint32(call("RegisterWindowMessageW", uintptr(unsafe.Pointer(utf16("TaskbarCreated")))))
	proc := windows.NewCallback(func(window uintptr, message uint32, wparam, lparam uintptr) uintptr {
		switch message {
		case 0x111:
			switch wparam & 0xffff {
			case 11:
				if e := c.restart(text(port)); e != nil {
					setText(detailLabel, e.Error())
				}
			case 12:
				c.Exit()
			case 13:
				checked := call("SendMessageW", auto, 0xf0, 0, 0) != 0
				if e := c.autostart(checked); e != nil {
					setText(detailLabel, "设置自启动失败："+e.Error())
				}
				setAuto()
			case 16:
				if e := c.Updater.setAutomatic(call("SendMessageW", autoUpdate, 0xf0, 0, 0) != 0); e != nil {
					setText(detailLabel, e.Error())
				}
				refresh()
			case 17:
				c.Updater.action()
			case 14:
				go openURL(c.Service.snapshot().URL)
			}
			return 0
		case 0x113:
			refresh()
			return 0
		case 0x112:
			if wparam&0xfff0 == 0xf060 {
				c.Exit()
				return 0
			}
		case 0x10:
			c.Exit()
			return 0
		case 0x11:
			c.Exit()
			return 1
		case 0x16:
			if wparam != 0 {
				c.Exit()
			}
			return 0
		case 0x8001:
			event := uint32(lparam & 0xffff)
			if event == 0x205 || event == 0x7b {
				menu()
			} else if event == 0x203 || event == 0x400 || event == 0x401 {
				show()
			}
			return 0
		case 0x8002:
			call("DestroyWindow", window)
			return 0
		case 0x2:
			call("KillTimer", window, 1)
			_, _, _ = shellNotify.Call(2, uintptr(unsafe.Pointer(&data)))
			call("PostQuitMessage", 0)
			return 0
		}
		if message == taskbarCreated {
			trayOK = addTray()
			if hidden && !trayOK {
				hidden = false
				call("ShowWindow", window, 6)
			}
			return 0
		}
		return call("DefWindowProcW", window, uintptr(message), wparam, lparam)
	})
	name := utf16("ParkingLedgerControlWindow")
	wc := windowClass{Proc: proc, Instance: uintptr(instance), Name: name, Icon: icon, SmallIcon: smallIcon, Cursor: call("LoadCursorW", 0, 32512), Background: 6}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if call("RegisterClassExW", uintptr(unsafe.Pointer(&wc))) == 0 {
		return fmt.Errorf("RegisterClassExW failed")
	}
	defer call("UnregisterClassW", uintptr(unsafe.Pointer(name)), uintptr(instance))
	// Standard caption showing all three buttons: WS_SYSMENU must stay or the
	// whole button cluster disappears. Maximize renders greyed because the
	// style omits WS_MAXIMIZEBOX; deleting SC_CLOSE below greys out the X.
	// Sizing via AdjustWindowRectEx keeps the client area exact.
	const windowStyle = 0xca0000 // WS_OVERLAPPED|WS_CAPTION|WS_SYSMENU|WS_MINIMIZEBOX
	var client struct{ Left, Top, Right, Bottom int32 }
	client.Right, client.Bottom = int32(scale(440)), int32(scale(470))
	_, _, _ = user32.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&client)), windowStyle, 0, 0x40000)
	width, height := uintptr(client.Right-client.Left), uintptr(client.Bottom-client.Top)
	x := (call("GetSystemMetrics", 0) - width) / 2
	y := (call("GetSystemMetrics", 1) - height) / 2
	hwnd = call("CreateWindowExW", 0x40000, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(utf16("科拓酒店停车台账助手"))), windowStyle, x, y, width, height, 0, 0, uintptr(instance), 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW failed")
	}
	// Removing SC_CLOSE keeps the native X visible but greyed out; the app
	// exits through the in-window button or the tray menu.
	if menu := call("GetSystemMenu", hwnd, 0); menu != 0 {
		call("DeleteMenu", menu, 0xf060, 0)
	}
	gdi := windows.NewLazySystemDLL("gdi32.dll")
	// The stock GUI font renders Chinese as an old bitmap face; prefer the
	// modern UI font with a graceful fallback to the stock object.
	font, _, _ := gdi.NewProc("CreateFontW").Call(uintptr(-int(dpi)*9/72), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf16("Microsoft YaHei UI"))))
	if font == 0 {
		font, _, _ = gdi.NewProc("GetStockObject").Call(17)
	}
	create := func(class, label string, id uintptr, x, y, w, h int, style uintptr) uintptr {
		v := call("CreateWindowExW", 0, uintptr(unsafe.Pointer(utf16(class))), uintptr(unsafe.Pointer(utf16(label))), 0x50000000|style, scale(x), scale(y), scale(w), scale(h), hwnd, id, uintptr(instance), 0)
		call("SendMessageW", v, 0x30, font, 1)
		return v
	}
	create("BUTTON", "服务信息", 0, 20, 12, 396, 166, 7)
	statusLabel = create("STATIC", "", 0, 36, 36, 364, 24, 0)
	addressLabel = create("STATIC", "", 14, 36, 68, 364, 22, 0x100)
	create("STATIC", "服务端口", 0, 36, 109, 100, 24, 0)
	port = create("EDIT", "", 15, 296, 103, 104, 28, 0x10000|0x800000|0x2000|0x80)
	call("SendMessageW", port, 0xc5, 5, 0)
	create("STATIC", "修改端口后，点击下方重启服务生效", 0, 36, 145, 364, 22, 0)
	create("BUTTON", "软件更新", 0, 20, 190, 396, 102, 7)
	updateText = create("STATIC", "", 0, 36, 213, 364, 24, 0)
	autoUpdate = create("BUTTON", "自动更新", 16, 36, 251, 142, 26, 0x10000|3)
	checkUpdate = create("BUTTON", "检查更新", 17, 296, 247, 104, 30, 0x10000)
	detailLabel = create("STATIC", controlDetail(c.Service.snapshot()), 0, 24, 304, 388, 34, 0)
	restart = create("BUTTON", "重启服务", 11, 24, 352, 188, 36, 0x10000)
	create("BUTTON", "退出", 12, 224, 352, 188, 36, 0x10000)
	auto = create("BUTTON", "开机自启", 13, 24, 411, 112, 26, 0x10000|3)
	create("STATIC", authorInfo, 0, 142, 403, 270, 20, 2)
	create("STATIC", versionInfo(), 0, 142, 427, 270, 20, 2)

	refresh()
	trayOK = addTray()
	call("SetTimer", hwnd, 1, 250, 0)
	if c.Minimized {
		minimize()
	} else {
		call("ShowWindow", hwnd, 5)
		call("UpdateWindow", hwnd)
	}
	go func() { <-c.Done; call("PostMessageW", hwnd, 0x8002, 0, 0) }()
	c.Service.logger.Print("native Win32 control window shown")
	var msg winMessage
	for {
		v, _, e := user32.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(v) == -1 {
			return fmt.Errorf("GetMessageW: %v", e)
		}
		if v == 0 {
			break
		}
		if call("IsDialogMessageW", hwnd, uintptr(unsafe.Pointer(&msg))) != 0 {
			continue
		}
		call("TranslateMessage", uintptr(unsafe.Pointer(&msg)))
		call("DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
	}
	return nil
}
