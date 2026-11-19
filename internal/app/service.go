package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// Service owns the backend independently of its native control window.
// All lifecycle operations are serialized; the UI only reads snapshots.
type Service struct {
	root          string
	logger        *log.Logger
	opMu          sync.Mutex
	stateMu       sync.RWMutex
	app           *App
	server        *http.Server
	serverDone    chan error
	port          int
	state, detail string
	busy          atomic.Bool
	closing       atomic.Bool
	mobileToken   string
}
type ServiceState struct {
	Port               int
	State, Detail, URL string
	Busy               bool
}

func newService(root string, logger *log.Logger) *Service {
	return &Service{root: root, logger: logger, port: 8721, state: "已停止"}
}
func (s *Service) snapshot() ServiceState {
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()
	return ServiceState{Port: s.port, State: s.state, Detail: s.detail, URL: fmt.Sprintf("http://127.0.0.1:%d/", s.port), Busy: s.busy.Load()}
}
func (s *Service) setState(state, detail string) {
	s.stateMu.Lock()
	s.state = state
	s.detail = detail
	s.stateMu.Unlock()
}
func (s *Service) Start(override int) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	return s.startLocked(override)
}
func (s *Service) startLocked(override int) error {
	if s.closing.Load() {
		return fmt.Errorf("应用正在退出")
	}
	c, e := loadConfig(s.root)
	if e != nil {
		s.setState("启动失败", e.Error())
		return e
	}
	if override != 0 {
		c.Port = override
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("端口必须在 1–65535 之间")
	}
	s.stateMu.Lock()
	s.port = c.Port
	s.stateMu.Unlock()
	listenPort := c.Port
	if s.mobileToken != "" {
		listenPort = 0 // Android instances use an ephemeral loopback port.
	}
	listener, e := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", listenPort))
	if e != nil {
		s.setState("启动失败", fmt.Sprintf("端口 %d 无法使用：%v", c.Port, e))
		return e
	}
	st, e := openStore(filepath.Join(s.root, "data"), c)
	if e != nil {
		listener.Close()
		s.setState("启动失败", e.Error())
		return e
	}
	app := newApp(s.root, c, st, s.logger)
	server := newHTTPServer(listener.Addr().String(), app)
	if s.mobileToken != "" {
		server.Handler = mobileSession(s.mobileToken, server.Handler)
		s.stateMu.Lock()
		s.port = listener.Addr().(*net.TCPAddr).Port
		s.stateMu.Unlock()
	}
	done := make(chan error, 1)
	s.app = app
	s.server = server
	s.serverDone = done
	go func() {
		e := server.Serve(listener)
		if errors.Is(e, http.ErrServerClosed) {
			e = nil
		}
		if e != nil {
			s.setState("服务异常", e.Error())
		}
		done <- e
	}()
	app.startWorker()
	s.setState("服务运行中", "")
	s.logger.Printf("%s listening on %s", app, listener.Addr())
	return nil
}
func (s *Service) stopLocked() {
	if s.app == nil {
		return
	}
	s.app.stopping.Store(true)
	s.app.paused.Store(true)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if e := s.server.Shutdown(ctx); e != nil {
		s.logger.Printf("waiting for issued redemptions after shutdown timeout: %v", e)
		_ = s.server.Shutdown(context.Background())
	}
	s.app.stopWorker()
	<-s.serverDone
	if e := s.app.store.close(); e != nil {
		s.logger.Printf("storage shutdown: %v", e)
	}
	s.app = nil
	s.server = nil
	s.serverDone = nil
}
func (s *Service) Restart(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("端口必须在 1–65535 之间")
	}
	if !s.busy.CompareAndSwap(false, true) {
		return fmt.Errorf("服务操作正在进行")
	}
	defer s.busy.Store(false)
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.closing.Load() {
		return fmt.Errorf("应用正在退出")
	}
	if port != s.snapshot().Port && s.server != nil {
		probe, e := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if e != nil {
			s.setState("服务运行中", fmt.Sprintf("端口 %d 已被占用，请更换端口", port))
			return e
		}
		probe.Close()
	}
	s.setState("正在重启…", "等待已发出的抵扣请求保存完成")
	s.stopLocked()
	if s.closing.Load() {
		return nil
	}
	c, e := loadConfig(s.root)
	if e == nil {
		c.Port = port
		e = saveConfigSettings(s.root, c)
	}
	if e != nil {
		s.setState("启动失败", e.Error())
		return e
	}
	return s.startLocked(0)
}
func (s *Service) Close() {
	s.closing.Store(true)
	s.opMu.Lock()
	defer s.opMu.Unlock()
	s.busy.Store(true)
	s.setState("正在退出…", "等待抵扣完成并保存")
	s.stopLocked()
	s.setState("已停止", "")
}

type Control struct {
	Service           *Service
	Updater           *Updater
	Exe, Root         string
	Done              <-chan struct{}
	Exit              func()
	NoTray, Minimized bool
}

func (c Control) restart(text string) error {
	port, e := strconv.Atoi(text)
	if e != nil || port < 1 || port > 65535 {
		return fmt.Errorf("请输入 1–65535 的端口号")
	}
	go func() {
		if e := c.Service.Restart(port); e != nil {
			c.Service.logger.Printf("restart: %v", e)
		}
	}()
	return nil
}
func (c Control) autostart(enabled bool) error { return setAutostart(enabled, c.Exe, c.Root) }

func (s *Service) setAutomaticUpdates(enabled bool) error {
	if s.closing.Load() {
		return fmt.Errorf("应用正在退出")
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.app != nil {
		s.app.cfgMu.Lock()
		defer s.app.cfgMu.Unlock()
		next := s.app.cfg
		next.Updates.Automatic = enabled
		if e := saveConfigSettings(s.root, next); e != nil {
			return e
		}
		s.app.cfg = next
		return nil
	}
	config, e := loadConfig(s.root)
	if e != nil {
		return e
	}
	config.Updates.Automatic = enabled
	return saveConfigSettings(s.root, config)
}
func controlDetail(state ServiceState) string {
	if state.Detail != "" {
		return state.Detail
	}
	return "其他业务设置请在网页中完成。"
}
func updateButton(state UpdateState) string {
	if state.Busy {
		return "请稍候"
	}
	if state.Available {
		if state.CanInstall {
			return "立即更新"
		}
		return "下载新版"
	}
	return "检查更新"
}
