//go:build !android

package app

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
)

func init() { runtime.LockOSThread() }

func Main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		showError(e.Error())
		os.Exit(1)
	}
}
func run() error {
	userDir, e := os.UserConfigDir()
	if e != nil {
		return e
	}
	rootFlag := flag.String("data-dir", filepath.Join(userDir, "ParkingLedger"), "配置、设置及 data/ 的根目录")
	port := flag.Int("port", 0, "监听端口（默认读取 config.json，8721）")
	noBrowser := flag.Bool("no-browser", false, "不自动打开浏览器")
	noTray := flag.Bool("no-tray", false, "不显示托盘，最小化到任务栏")
	noUI := flag.Bool("no-ui", false, "不显示原生控制窗口（服务器/无桌面模式）")
	minimized := flag.Bool("start-minimized", false, "启动后最小化，供登录自启动使用")
	autostart := flag.String("autostart", "", "enable / disable / status，修改后退出")
	printVersion := flag.Bool("version", false, "打印版本后退出")
	flag.Parse()
	if *printVersion {
		fmt.Printf("ParkingLedger %s %s/%s\n", version, runtime.GOOS, runtime.GOARCH)
		return nil
	}
	root, e := filepath.Abs(*rootFlag)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return e
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	if *autostart != "" {
		switch *autostart {
		case "enable":
			e = setAutostart(true, exe, root)
		case "disable":
			e = setAutostart(false, exe, root)
		case "status":
			var enabled bool
			enabled, e = autostartEnabled()
			if e == nil {
				fmt.Println(enabled)
			}
		default:
			e = fmt.Errorf("autostart 必须是 enable、disable 或 status")
		}
		return e
	}
	release, e := lockRoot(root)
	if e != nil {
		if showExistingControl(root) {
			return nil
		}
		return fmt.Errorf("该数据目录已有实例运行，或无法锁定：%w", e)
	}
	defer release()
	if e = os.MkdirAll(filepath.Join(root, "data", "logs"), 0700); e != nil {
		return e
	}
	logFile, e := os.OpenFile(filepath.Join(root, "data", "logs", time.Now().Format("20060102")+".go.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer logFile.Close()
	logger := log.New(logFile, "", log.LstdFlags)
	service := newService(root, logger)
	startErr := service.Start(*port)
	if startErr != nil && *noUI {
		return startErr
	}
	state := service.snapshot()
	fmt.Println("科拓酒店停车台账助手：" + state.URL + "\n数据目录：" + root)
	stop := make(chan struct{})
	done := make(chan struct{})
	var once sync.Once
	requestStop := func() { once.Do(func() { close(stop) }) }
	go func() { <-stop; service.Close(); close(done) }()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	go func() {
		select {
		case <-signals:
			requestStop()
		case <-stop:
		}
	}()
	if !*noBrowser && startErr == nil {
		if e = openURL(service.snapshot().URL); e != nil {
			logger.Printf("open browser: %v", e)
		}
	}
	updater := newUpdater(service, exe, version, requestStop)
	updater.start()
	defer updater.close()
	if !*noUI {
		control := Control{Updater: updater, Service: service, Exe: exe, Root: root, Done: done, Exit: requestStop, NoTray: *noTray, Minimized: *minimized}
		if e = runControl(control); e != nil {
			logger.Printf("native UI unavailable: %v", e)
			fmt.Fprintln(os.Stderr, "原生窗口不可用，服务继续运行：", e)
			if runtime.GOOS == "windows" {
				showError(e.Error())
				requestStop()
			}
		}
	}
	<-done
	logger.Print("graceful shutdown complete")
	return nil
}
