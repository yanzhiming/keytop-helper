//go:build darwin

package app

import (
	"fmt"
	"strconv"
	"structs"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type cocoaPoint struct {
	_    structs.HostLayout
	X, Y float64
}
type cocoaSize struct {
	_             structs.HostLayout
	Width, Height float64
}
type cocoaRect struct {
	_      structs.HostLayout
	Origin cocoaPoint
	Size   cocoaSize
}
type cocoaRange struct {
	_              structs.HostLayout
	Location, Length uint64
}

func rect(x, y, w, h float64) cocoaRect {
	return cocoaRect{Origin: cocoaPoint{X: x, Y: y}, Size: cocoaSize{Width: w, Height: h}}
}

func runControl(c Control) error {
	if _, e := purego.Dlopen("/System/Library/Frameworks/Cocoa.framework/Cocoa", purego.RTLD_GLOBAL|purego.RTLD_LAZY); e != nil {
		return e
	}
	sel := objc.RegisterName
	str := func(v string) objc.ID {
		return objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), v)
	}
	newObj := func(class string) objc.ID { return objc.ID(objc.GetClass(class)).Send(sel("new")) }
	srgb := func(r, g, b float64) objc.ID {
		return objc.ID(objc.GetClass("NSColor")).Send(sel("colorWithSRGBRed:green:blue:alpha:"), r, g, b, float64(1))
	}
	// statusColor mirrors the web palette: green running, amber transitioning,
	// red failed, grey stopped.
	statusColor := func(state string) objc.ID {
		switch state {
		case "服务运行中":
			return srgb(0.094, 0.627, 0.345)
		case "正在重启…", "正在退出…":
			return srgb(0.941, 0.627, 0.125)
		case "启动失败", "服务异常":
			return srgb(0.816, 0.188, 0.314)
		default:
			return srgb(0.5, 0.5, 0.5)
		}
	}
	// linkAttr renders the service URL blue, underlined and clickable; the
	// NSLink attribute gives NSTextField the pointing-hand cursor on hover.
	linkAttr := func(text string) objc.ID {
		a := objc.ID(objc.GetClass("NSMutableAttributedString")).Send(sel("alloc")).Send(sel("initWithString:"), str(text))
		r := cocoaRange{Location: 0, Length: uint64(len(text))}
		a.Send(sel("addAttribute:value:range:"), str("NSColor"), srgb(0.125, 0.502, 0.941), r)
		a.Send(sel("addAttribute:value:range:"), str("NSUnderlineStyle"), objc.ID(objc.GetClass("NSNumber")).Send(sel("numberWithInt:"), 1), r)
		a.Send(sel("addAttribute:value:range:"), str("NSLink"), str(text), r)
		return a
	}
	pool := newObj("NSAutoreleasePool")
	defer pool.Send(sel("drain"))
	app := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	app.Send(sel("setActivationPolicy:"), 0)
	var appIcon objc.ID
	if file, err := brandIconFile(c.Root); err == nil {
		appIcon = objc.ID(objc.GetClass("NSImage")).Send(sel("alloc")).Send(sel("initWithContentsOfFile:"), str(file))
		if appIcon != 0 {
			app.Send(sel("setApplicationIconImage:"), appIcon)
			defer appIcon.Send(sel("release"))
		}
	}
	trayAvailable := false
	// A stock NSWindow with Titled|Miniaturizable|Closable gives the native
	// red/yellow buttons; minimize keeps the standard Dock behavior.
	window := objc.ID(objc.GetClass("NSWindow")).Send(sel("alloc"))
	window = window.Send(sel("initWithContentRect:styleMask:backing:defer:"), rect(0, 0, 440, 490), uint64(1|2|4), uint64(2), false)
	if window == 0 {
		return fmt.Errorf("NSWindow initialization failed")
	}
	window.Send(sel("setReleasedWhenClosed:"), false)
	window.Send(sel("setTitle:"), str("科拓酒店停车台账助手"))
	window.Send(sel("center"))
	// Only the yellow minimize light stays visible; close and zoom are hidden
	// so the service keeps running. The in-window button and menu bar exit.
	window.Send(sel("standardWindowButton:"), uint64(0)).Send(sel("setHidden:"), true)
	window.Send(sel("standardWindowButton:"), uint64(1)).Send(sel("setHidden:"), true)
	content := window.Send(sel("contentView"))
	field := func(text string, x, y, w, h float64, editable bool) objc.ID {
		v := objc.ID(objc.GetClass("NSTextField")).Send(sel("alloc"))
		v = v.Send(sel("initWithFrame:"), rect(x, y, w, h))
		v.Send(sel("setStringValue:"), str(text))
		v.Send(sel("setEditable:"), editable)
		v.Send(sel("setSelectable:"), editable)
		v.Send(sel("setBezeled:"), editable)
		v.Send(sel("setDrawsBackground:"), editable)
		content.Send(sel("addSubview:"), v)
		return v
	}
	box := func(title string, x, y, w, h float64) {
		v := objc.ID(objc.GetClass("NSBox")).Send(sel("alloc"))
		v = v.Send(sel("initWithFrame:"), rect(x, y, w, h))
		v.Send(sel("setTitle:"), str(title))
		content.Send(sel("addSubview:"), v)
	}
	box("服务信息", 20, 290, 400, 178)
	status := field("", 36, 420, 368, 24, false)
	address := field("", 36, 390, 368, 24, false)
	address.Send(sel("setSelectable:"), true)
	field("服务端口", 36, 348, 120, 24, false)
	port := field(strconv.Itoa(c.Service.snapshot().Port), 298, 345, 104, 27, true)
	field("修改端口后，点击下方重启服务生效", 36, 309, 368, 20, false)
	box("软件更新", 20, 176, 400, 100)
	updateText := field(c.Updater.snapshot().Message, 36, 234, 368, 24, false)
	detail := field(controlDetail(c.Service.snapshot()), 24, 120, 392, 42, false)
	field(authorInfo, 142, 34, 274, 20, false).Send(sel("setAlignment:"), uint64(2))
	field(versionInfo(), 142, 10, 274, 20, false).Send(sel("setAlignment:"), uint64(2))

	detail.Send(sel("setLineBreakMode:"), uint64(0))
	detail.Send(sel("setUsesSingleLineMode:"), false)
	var auto, restart, exit, statusItem, autoUpdate, checkUpdate objc.ID
	restartPending, restartDone, lastDetailText := false, "", ""
	show := func() {
		window.Send(sel("deminiaturize:"), objc.ID(0))
		window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
		app.Send(sel("activateIgnoringOtherApps:"), true)
	}
	minimize := func() {
		if trayAvailable {
			window.Send(sel("orderOut:"), objc.ID(0))
		} else {
			window.Send(sel("miniaturize:"), objc.ID(0))
		}
	}
	errorText := func(e error) { detail.Send(sel("setStringValue:"), str(e.Error())) }
	delegateClass, e := objc.RegisterClass("ParkingLedgerControlDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("restartService:"), Fn: func(objc.ID, objc.SEL, objc.ID) {
			value := objc.Send[string](port.Send(sel("stringValue")), sel("UTF8String"))
			if e := c.restart(value); e != nil {
				errorText(e)
				return
			}
			restartDone, restartPending = "", true
			detail.Send(sel("setStringValue:"), str("正在重启服务…"))
			lastDetailText = "正在重启服务…"
			restart.Send(sel("setEnabled:"), false)
		}},
		{Cmd: sel("checkUpdate:"), Fn: func(objc.ID, objc.SEL, objc.ID) { c.Updater.action() }},
		{Cmd: sel("toggleAutoUpdate:"), Fn: func(objc.ID, objc.SEL, objc.ID) {
			if e := c.Updater.setAutomatic(autoUpdate.Send(sel("state")) == 1); e != nil {
				errorText(e)
			}
		}},
		{Cmd: sel("quitApplication:"), Fn: func(objc.ID, objc.SEL, objc.ID) { c.Exit() }},
		{Cmd: sel("toggleAutostart:"), Fn: func(objc.ID, objc.SEL, objc.ID) {
			enabled := auto.Send(sel("state")) == 1
			if e := c.autostart(enabled); e != nil {
				errorText(e)
			}
			enabled, _ = autostartEnabled()
			state := 0
			if enabled {
				state = 1
			}
			auto.Send(sel("setState:"), state)
		}},
		{Cmd: sel("showControl:"), Fn: func(objc.ID, objc.SEL, objc.ID) { show() }},
		{Cmd: sel("windowShouldMiniaturize:"), Fn: func(objc.ID, objc.SEL, objc.ID) bool {
			if trayAvailable {
				window.Send(sel("orderOut:"), objc.ID(0))
				return false
			}
			return true
		}},
		{Cmd: sel("applicationShouldTerminate:"), Fn: func(objc.ID, objc.SEL, objc.ID) uint64 { c.Exit(); return 0 }},
		{Cmd: sel("applicationShouldHandleReopen:hasVisibleWindows:"), Fn: func(objc.ID, objc.SEL, objc.ID, bool) bool { show(); return true }},
	})
	if e != nil {
		return e
	}
	delegate := objc.ID(delegateClass).Send(sel("new"))
	defer delegate.Send(sel("release"))
	window.Send(sel("setDelegate:"), delegate)
	app.Send(sel("setDelegate:"), delegate)
	button := func(title, action string, x, y, w, h float64, checkbox bool) objc.ID {
		v := objc.ID(objc.GetClass("NSButton")).Send(sel("alloc"))
		v = v.Send(sel("initWithFrame:"), rect(x, y, w, h))
		v.Send(sel("setTitle:"), str(title))
		if checkbox {
			v.Send(sel("setButtonType:"), uint64(3))
		} else {
			v.Send(sel("setBezelStyle:"), uint64(1))
		}
		v.Send(sel("setTarget:"), delegate)
		v.Send(sel("setAction:"), sel(action))
		content.Send(sel("addSubview:"), v)
		return v
	}
	autoUpdate = button("自动更新", "toggleAutoUpdate:", 34, 188, 160, 28, true)
	checkUpdate = button("检查更新", "checkUpdate:", 296, 186, 110, 32, false)
	restart = button("重启服务", "restartService:", 22, 68, 192, 36, false)
	exit = button("退出", "quitApplication:", 226, 68, 192, 36, false)
	auto = button("开机自启", "toggleAutostart:", 24, 17, 112, 28, true)
	if !c.NoTray {
		bar := objc.ID(objc.GetClass("NSStatusBar")).Send(sel("systemStatusBar"))
		statusItem = bar.Send(sel("statusItemWithLength:"), float64(-1))
		if statusItem != 0 {
			b := statusItem.Send(sel("button"))
			if b != 0 {
				if appIcon != 0 {
					image := appIcon.Send(sel("copy"))
					defer image.Send(sel("release"))
					image.Send(sel("setSize:"), cocoaSize{Width: 18, Height: 18})
					b.Send(sel("setImage:"), image)
				} else {
					b.Send(sel("setTitle:"), str("停"))
				}
				b.Send(sel("setToolTip:"), str("科拓酒店停车台账助手"))
				b.Send(sel("setTarget:"), delegate)
				b.Send(sel("setAction:"), sel("showControl:"))
				trayAvailable = true
			}
		}
		defer bar.Send(sel("removeStatusItem:"), statusItem)
	}
	// Cocoa expects a main menu even for a small utility; include the standard Quit command.
	menu := newObj("NSMenu")
	mainItem := newObj("NSMenuItem")
	menu.Send(sel("addItem:"), mainItem)
	sub := newObj("NSMenu")
	quit := objc.ID(objc.GetClass("NSMenuItem")).Send(sel("alloc"))
	quit = quit.Send(sel("initWithTitle:action:keyEquivalent:"), str("退出"), sel("quitApplication:"), str("q"))
	quit.Send(sel("setTarget:"), delegate)
	sub.Send(sel("addItem:"), quit)
	mainItem.Send(sel("setSubmenu:"), sub)
	app.Send(sel("setMainMenu:"), menu)
	last := ServiceState{}
	lastPort := c.Service.snapshot().Port
	refresh := func() {
		state := c.Service.snapshot()
		update := c.Updater.snapshot()
		updateText.Send(sel("setStringValue:"), str(update.Message))
		checkUpdate.Send(sel("setTitle:"), str(updateButton(update)))
		checkUpdate.Send(sel("setEnabled:"), !update.Busy)
		autoUpdate.Send(sel("setEnabled:"), update.CanInstall)
		autoCheck := 0
		if update.Auto {
			autoCheck = 1
		}
		autoUpdate.Send(sel("setState:"), autoCheck)
		if state.State != last.State {
			status.Send(sel("setStringValue:"), str(state.State))
			status.Send(sel("setTextColor:"), statusColor(state.State))
		}
		if restartPending && !state.Busy {
			restartPending = false
			if state.State == "服务运行中" {
				restartDone = time.Now().Format("15:04:05")
			}
		}
		detailText := controlDetail(state)
		if restartDone != "" && !state.Busy && state.Detail == "" {
			detailText = "服务已于 " + restartDone + " 重启完成"
		}
		if detailText != lastDetailText {
			detail.Send(sel("setStringValue:"), str(detailText))
			lastDetailText = detailText
		}
		if state.URL != last.URL {
			address.Send(sel("setAttributedStringValue:"), linkAttr(state.URL))
		}
		if state.Port != lastPort {
			port.Send(sel("setStringValue:"), str(strconv.Itoa(state.Port)))
			lastPort = state.Port
		}
		restart.Send(sel("setEnabled:"), !state.Busy)
		port.Send(sel("setEnabled:"), !state.Busy)
		exit.Send(sel("setEnabled:"), !c.Service.closing.Load())
		enabled, err := autostartEnabled()
		auto.Send(sel("setEnabled:"), err == nil)
		check := 0
		if enabled {
			check = 1
		}
		auto.Send(sel("setState:"), check)
		last = state
	}
	refresh()
	app.Send(sel("finishLaunching"))
	if c.Minimized {
		minimize()
	} else {
		show()
	}
	c.Service.logger.Print("native AppKit control window shown")
	for {
		select {
		case <-c.Done:
			window.Send(sel("orderOut:"), objc.ID(0))
			window.Send(sel("close"))
			return nil
		default:
		}
		inner := newObj("NSAutoreleasePool")
		limit := objc.ID(objc.GetClass("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), float64(0.2))
		event := app.Send(sel("nextEventMatchingMask:untilDate:inMode:dequeue:"), ^uint64(0), limit, str("kCFRunLoopDefaultMode"), true)
		if event != 0 {
			app.Send(sel("sendEvent:"), event)
		}
		app.Send(sel("updateWindows"))
		refresh()
		inner.Send(sel("drain"))
	}
}
