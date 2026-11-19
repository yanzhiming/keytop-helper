//go:build linux && !android

package app

import "github.com/ebitengine/purego"

// Optional system AppIndicator bridge for modern Wayland/X11 notification areas.
// Without a working host, the window must remain reachable in the taskbar.
func appIndicatorTray(g gtkAPI, iconFile string, restore, exit func()) (available func() bool, close func()) {
	var handle uintptr
	for _, name := range []string{"libayatana-appindicator3.so.1", "libappindicator3.so.1"} {
		h, e := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if e == nil {
			handle = h
			break
		}
	}
	if handle == 0 {
		return nil, nil
	}
	var create func(string, string, int32) uintptr
	var status func(uintptr, int32)
	var setMenu func(uintptr, uintptr)
	purego.RegisterLibFunc(&create, handle, "app_indicator_new")
	purego.RegisterLibFunc(&status, handle, "app_indicator_set_status")
	purego.RegisterLibFunc(&setMenu, handle, "app_indicator_set_menu")
	var menuNew func() uintptr
	var itemNew func(string) uintptr
	var appendItem func(uintptr, uintptr)
	purego.RegisterLibFunc(&menuNew, handle, "gtk_menu_new")
	purego.RegisterLibFunc(&itemNew, handle, "gtk_menu_item_new_with_label")
	purego.RegisterLibFunc(&appendItem, handle, "gtk_menu_shell_append")
	var busGet func(int32, uintptr, uintptr) uintptr
	var variantNew func(string, string) uintptr
	var call func(uintptr, string, string, string, string, uintptr, uintptr, int32, int32, uintptr, uintptr) uintptr
	var child func(uintptr, uintptr) uintptr
	var boolean func(uintptr) int32
	var variantUnref func(uintptr)
	purego.RegisterLibFunc(&busGet, handle, "g_bus_get_sync")
	purego.RegisterLibFunc(&variantNew, handle, "g_variant_new")
	purego.RegisterLibFunc(&call, handle, "g_dbus_connection_call_sync")
	purego.RegisterLibFunc(&child, handle, "g_variant_get_child_value")
	purego.RegisterLibFunc(&boolean, handle, "g_variant_get_boolean")
	purego.RegisterLibFunc(&variantUnref, handle, "g_variant_unref")
	bus := busGet(2, 0, 0)
	if bus == 0 {
		return nil, nil
	}
	available = func() bool {
		params := variantNew("(s)", "org.kde.StatusNotifierWatcher")
		result := call(bus, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "NameHasOwner", params, 0, 0, 100, 0, 0)
		if result == 0 {
			return false
		}
		defer variantUnref(result)
		value := child(result, 0)
		defer variantUnref(value)
		return boolean(value) != 0
	}
	if !available() {
		g.Unref(bus)
		return nil, nil
	}
	indicator := create("parking-ledger", iconFile, 0)
	if indicator == 0 {
		g.Unref(bus)
		return nil, nil
	}
	menu := menuNew()
	show := itemNew("显示控制窗口")
	quit := itemNew("退出")
	appendItem(menu, show)
	appendItem(menu, quit)
	g.Connect(show, "activate", purego.NewCallback(func(uintptr, uintptr) { restore() }), 0, 0, 0)
	g.Connect(quit, "activate", purego.NewCallback(func(uintptr, uintptr) { exit() }), 0, 0, 0)
	g.WidgetShowAll(menu)
	setMenu(indicator, menu)
	status(indicator, 1)
	close = func() { status(indicator, 0); g.Unref(indicator); g.Unref(bus) }
	return available, close
}
