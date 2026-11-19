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
	var hwnd, statusLabel, addressLabel, detailLabel, port, restart, auto uintptr
	icon := call("LoadIconW", 0, 32512)
	trayOK, hidden := false, false
	data := notifyIcon{ID: 1, Flags: 1 | 2 | 4, Callback: 0x8001, Icon: icon, Version: 4}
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
	show := func() { hidden = false; call("ShowWindow", hwnd, 9); call("SetForegroundWindow", hwnd) }
	minimize := func() {
		if trayOK {
			hidden = true
			call("ShowWindow", hwnd, 0)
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
		if state.State != last.State {
			setText(statusLabel, state.State)
		}
		if state.Detail != last.Detail {
			setText(detailLabel, state.Detail)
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
			case 10:
				minimize()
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
			case 14:
				go openURL(c.Service.snapshot().URL)
			}
			return 0
		case 0x113:
			refresh()
			return 0
		case 0x201: // Native drag handling for the title area, without close/maximize decorations.
			if int32(lparam>>16&0xffff) < int32(scale(55)) {
				call("ReleaseCapture")
				call("SendMessageW", window, 0xa1, 2, 0)
			}
			return 0
		case 0x112:
			if wparam&0xfff0 == 0xf020 {
				minimize()
				return 0
			}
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
	wc := windowClass{Proc: proc, Instance: uintptr(instance), Name: name, Icon: icon, Cursor: call("LoadCursorW", 0, 32512), Background: 6}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if call("RegisterClassExW", uintptr(unsafe.Pointer(&wc))) == 0 {
		return fmt.Errorf("RegisterClassExW failed")
	}
	defer call("UnregisterClassW", uintptr(unsafe.Pointer(name)), uintptr(instance))
	width, height := scale(420), scale(370)
	x := (call("GetSystemMetrics", 0) - width) / 2
	y := (call("GetSystemMetrics", 1) - height) / 2
	hwnd = call("CreateWindowExW", 0x40000, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(utf16("科拓酒店停车台账助手"))), 0x80000000|0x800000|0x80000|0x20000, x, y, width, height, 0, 0, uintptr(instance), 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW failed")
	}
	gdi := windows.NewLazySystemDLL("gdi32.dll")
	font, _, _ := gdi.NewProc("GetStockObject").Call(17)
	create := func(class, label string, id uintptr, x, y, w, h int, style uintptr) uintptr {
		v := call("CreateWindowExW", 0, uintptr(unsafe.Pointer(utf16(class))), uintptr(unsafe.Pointer(utf16(label))), 0x50000000|style, scale(x), scale(y), scale(w), scale(h), hwnd, id, uintptr(instance), 0)
		call("SendMessageW", v, 0x30, font, 1)
		return v
	}
	create("STATIC", "科拓酒店停车台账助手", 0, 22, 19, 290, 26, 0)
	create("BUTTON", "—", 10, 365, 10, 34, 32, 0x10000)
	statusLabel = create("STATIC", "", 0, 24, 65, 366, 24, 0)
	addressLabel = create("STATIC", "", 14, 24, 96, 366, 22, 0x100)
	create("STATIC", "端口", 0, 24, 135, 45, 24, 0)
	port = create("EDIT", "", 15, 72, 131, 86, 26, 0x10000|0x800000|0x2000|0x80)
	call("SendMessageW", port, 0xc5, 5, 0)
	create("STATIC", "修改后点重启服务生效", 0, 170, 135, 220, 24, 0)
	detailLabel = create("STATIC", "", 0, 24, 167, 366, 36, 0)
	restart = create("BUTTON", "重启服务", 11, 24, 212, 176, 34, 0x10000)
	create("BUTTON", "退出", 12, 212, 212, 176, 34, 0x10000)
	auto = create("BUTTON", "开机自启", 13, 24, 260, 170, 26, 0x10000|3)
	create("STATIC", authorInfo, 0, 24, 298, 366, 22, 0)
	create("STATIC", versionInfo(), 0, 24, 321, 366, 22, 0)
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
