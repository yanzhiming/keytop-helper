package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"cnb.cool/yanzhiming/keytop-helper/internal/release"
)

type UpdateState struct {
	Auto, Busy, Available, CanInstall bool
	Message, Current, Latest          string
}
type Updater struct {
	service              *Service
	exe, base            string
	targetOS, targetArch string
	client               *http.Client
	mu                   sync.Mutex
	state                UpdateState
	manifest             release.Manifest
	asset                release.Asset
	wake                 chan bool
	cancel               context.CancelFunc
	done                 chan struct{}
	install              func(string, string, string) error
	exit                 func()
}

func newUpdater(service *Service, exe, current string, exit func()) *Updater {
	config, err := loadConfig(service.root)
	ready := updaterCanInstall(exe)
	message := "点击检查新版本"
	if !ready {
		message = "可手动检查并下载新版"
	}
	auto := err == nil && config.Updates.Automatic && ready
	cache := filepath.Join(service.root, "cache", "updates")
	if files, e := filepath.Glob(filepath.Join(cache, "keytop-update-*.exe")); e == nil {
		for _, file := range files {
			if info, e := os.Stat(file); e == nil && time.Since(info.ModTime()) > 7*24*time.Hour {
				_ = os.Remove(file)
			}
		}
	}
	u := &Updater{targetOS: runtime.GOOS, targetArch: runtime.GOARCH, service: service, exe: exe, base: release.Repository, client: &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 8 || req.URL.Scheme != "https" {
			return fmt.Errorf("不安全的更新下载跳转")
		}
		return nil
	}}, state: UpdateState{Current: current, Auto: auto, CanInstall: ready, Message: message}, wake: make(chan bool, 1), done: make(chan struct{}), install: launchUpdateInstaller, exit: exit}
	return u
}
func (u *Updater) snapshot() UpdateState { u.mu.Lock(); defer u.mu.Unlock(); return u.state }
func (u *Updater) message(text string)   { u.mu.Lock(); u.state.Message = text; u.mu.Unlock() }
func (u *Updater) start() {
	ctx, cancel := context.WithCancel(context.Background())
	u.cancel = cancel
	go func() {
		defer close(u.done)
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		first := time.NewTimer(30 * time.Second)
		defer first.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case install := <-u.wake:
				u.run(ctx, false, install)
			case <-first.C:
				if u.snapshot().Auto {
					u.run(ctx, true, false)
				}
			case <-ticker.C:
				if u.snapshot().Auto {
					u.run(ctx, true, false)
				}
			}
		}
	}()
}
func (u *Updater) close() {
	if u.cancel != nil {
		u.cancel()
		<-u.done
	}
}
func (u *Updater) action() {
	state := u.snapshot()
	if state.Busy {
		return
	}
	select {
	case u.wake <- state.Available:
	default:
	}
}
func (u *Updater) setAutomatic(enabled bool) error {
	if enabled && !u.snapshot().CanInstall {
		return fmt.Errorf("自动安装更新仅适用于 Windows 安装版")
	}
	if e := u.service.setAutomaticUpdates(enabled); e != nil {
		return e
	}
	u.mu.Lock()
	u.state.Auto = enabled
	u.mu.Unlock()
	if enabled {
		select {
		case u.wake <- false:
		default:
		}
	}
	return nil
}
func (u *Updater) request(ctx context.Context, target string, limit int64) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", target, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "KeytopHelper/"+u.snapshot().Current)
	req.Header.Set("Cache-Control", "no-cache")
	response, e := u.client.Do(req)
	if e != nil {
		return nil, fmt.Errorf("暂时无法连接更新仓库，请稍后重试")
	}
	defer response.Body.Close()
	if response.StatusCode == 404 {
		return nil, fmt.Errorf("仓库尚未发布可用的安装版更新")
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("更新仓库暂不可用（HTTP %d）", response.StatusCode)
	}
	data, e := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if e != nil {
		return nil, fmt.Errorf("更新信息下载未完成")
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("更新文件超出大小限制")
	}
	return data, nil
}
func (u *Updater) run(ctx context.Context, automatic, install bool) {
	u.mu.Lock()
	if u.state.Busy || automatic && !u.state.Auto {
		u.mu.Unlock()
		return
	}
	u.state.Busy = true
	u.mu.Unlock()
	defer func() { u.mu.Lock(); u.state.Busy = false; u.mu.Unlock() }()
	fail := func(err error) { u.message(err.Error()); u.service.logger.Printf("update: %v", err) }
	if !install {
		u.message("正在检查最新正式版…")
		data, e := u.request(ctx, u.base+"/-/releases/latest/download/update.json?t="+fmt.Sprint(time.Now().Unix()), 64<<10)
		if e != nil {
			fail(e)
			return
		}
		manifest, e := release.Parse(data)
		if e != nil {
			fail(e)
			return
		}
		asset, ok := manifest.Select(u.targetOS, u.targetArch)
		if !ok {
			fail(fmt.Errorf("最新版本暂无此平台安装包"))
			return
		}
		u.mu.Lock()
		u.manifest = manifest
		u.asset = asset
		u.state.Latest = manifest.Version
		u.state.Available = release.Newer(manifest.Version, u.state.Current)
		available := u.state.Available
		u.mu.Unlock()
		if !available {
			u.message("已是最新版本")
			return
		}
		u.message("发现新版本 " + manifest.Version)
		// Enabling the checkbox is consent to install future stable releases.
		if !u.snapshot().Auto {
			return
		}
	}
	u.mu.Lock()
	manifest, asset := u.manifest, u.asset
	u.mu.Unlock()
	if !release.Newer(manifest.Version, u.snapshot().Current) {
		return
	}
	if !u.snapshot().CanInstall {
		if e := openURL(manifest.AssetURL(u.base, asset)); e != nil {
			fail(e)
		}
		return
	}
	if ctx.Err() != nil {
		return
	}
	autoInstall := automatic || !install && u.snapshot().Auto
	u.message("正在下载并校验安装包…")
	file, e := u.download(ctx, manifest, asset)
	if e != nil {
		fail(e)
		return
	}
	defer func() {
		if file != "" {
			os.Remove(file)
		}
	}()
	if ctx.Err() != nil || u.service.closing.Load() {
		return
	}
	if autoInstall && !u.snapshot().Auto {
		u.message("已关闭自动更新，安装包未执行")
		return
	}
	u.message("校验完成，正在退出并安装更新…")
	if e = u.install(file, filepath.Dir(u.exe), u.service.root); e != nil {
		fail(e)
		return
	}
	// The installer must retain its staged executable while the parent exits.
	file = ""
	// Let the "installing" message stay on screen briefly so the user sees the
	// app is restarting into the installer rather than silently vanishing.
	time.Sleep(1200 * time.Millisecond)
	u.exit()
}
func (u *Updater) download(ctx context.Context, m release.Manifest, asset release.Asset) (string, error) {
	dir := filepath.Join(u.service.root, "cache", "updates")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return "", fmt.Errorf("无法创建更新缓存")
	}
	file, e := os.CreateTemp(dir, "keytop-update-*.exe")
	if e != nil {
		return "", e
	}
	name := file.Name()
	ok := false
	defer func() {
		file.Close()
		if !ok {
			os.Remove(name)
		}
	}()
	req, e := http.NewRequestWithContext(ctx, "GET", m.AssetURL(u.base, asset), nil)
	if e != nil {
		return "", e
	}
	response, e := u.client.Do(req)
	if e != nil {
		return "", fmt.Errorf("安装包下载失败")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return "", fmt.Errorf("安装包不可下载（HTTP %d）", response.StatusCode)
	}
	sum := sha256.New()
	count, e := io.Copy(io.MultiWriter(file, sum), io.LimitReader(response.Body, release.MaxInstallerSize+1))
	if e != nil || count != asset.Size || count > release.MaxInstallerSize {
		return "", fmt.Errorf("安装包下载不完整，未执行更新")
	}
	if !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), asset.SHA256) {
		return "", fmt.Errorf("安装包校验失败，未执行更新")
	}
	var signature [2]byte
	if _, e = file.ReadAt(signature[:], 0); e != nil || string(signature[:]) != "MZ" {
		return "", fmt.Errorf("安装包格式错误")
	}
	if e = file.Sync(); e != nil {
		return "", e
	}
	if e = file.Close(); e != nil {
		return "", e
	}
	ok = true
	return name, nil
}
