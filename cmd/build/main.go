// Cross-platform release builder: go run ./cmd/build
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type target struct{ os, arch string }

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run() error {
	version := flag.String("version", "dev", "release version")
	targets := flag.String("targets", "windows/amd64,windows/arm64,linux/amd64,linux/arm64,darwin/amd64,darwin/arm64", "comma-separated GOOS/GOARCH")
	skipTests := flag.Bool("skip-tests", false, "skip host tests (only after separate verification)")
	flag.Parse()
	if strings.ContainsAny(*version, " '\"\n\r/\\") {
		return fmt.Errorf("invalid version")
	}
	if _, e := os.Stat("frontend/dist/index.html"); e != nil {
		return fmt.Errorf("先构建前端: npm run build: %w", e)
	}
	allowed := map[string]bool{"windows/amd64": true, "windows/arm64": true, "linux/amd64": true, "linux/arm64": true, "darwin/amd64": true, "darwin/arm64": true}
	var parsed []target
	for _, v := range strings.Split(*targets, ",") {
		if !allowed[v] {
			return fmt.Errorf("unsupported target %q", v)
		}
		p := strings.Split(v, "/")
		parsed = append(parsed, target{p[0], p[1]})
	}
	if !*skipTests {
		cmd := exec.Command("go", "test", "./...")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if e := cmd.Run(); e != nil {
			return e
		}
	}
	dist := "dist"
	if e := os.MkdirAll(dist, 0755); e != nil {
		return e
	}
	notices, e := licenses()
	if e != nil {
		return e
	}
	var sums strings.Builder
	for _, t := range parsed {
		name := "parking-ledger-" + t.os + "-" + t.arch
		dir := filepath.Join(dist, name)
		if e := os.MkdirAll(dir, 0755); e != nil {
			return e
		}
		binary := "parking-ledger"
		flags := "-s -w -X cnb.cool/yanzhiming/keytop-helper/internal/app.version=" + *version
		if t.os == "windows" {
			binary += ".exe"
			flags += " -H=windowsgui"
		}
		if t.os == "darwin" {
			_ = os.Remove(filepath.Join(dir, binary))
			binary = "科拓酒店停车台账助手.app/Contents/MacOS/parking-ledger"
		}
		if e = os.MkdirAll(filepath.Dir(filepath.Join(dir, binary)), 0755); e != nil {
			return e
		}
		cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", flags, "-o", filepath.Join(dir, binary), "./cmd/parking-ledger")
		cmd.Env = buildEnv(t)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		fmt.Printf("构建 %s/%s…\n", t.os, t.arch)
		if e = cmd.Run(); e != nil {
			return e
		}
		entries := map[string][]byte{"使用说明.md": []byte(usage), "THIRD-PARTY-NOTICES.txt": notices}
		names := []string{binary, "使用说明.md", "THIRD-PARTY-NOTICES.txt"}
		if t.os == "darwin" {
			info := "科拓酒店停车台账助手.app/Contents/Info.plist"
			entries[info] = []byte(strings.ReplaceAll(macInfo, "1.2.0", bundleVersion(*version)))
			names = append(names, info)
		}
		for file, b := range entries {
			if e = os.WriteFile(filepath.Join(dir, file), b, 0644); e != nil {
				return e
			}
		}
		archive := filepath.Join(dist, name+".zip")
		if e = zipFiles(archive, dir, names); e != nil {
			return e
		}
		data, e := os.ReadFile(archive)
		if e != nil {
			return e
		}
		digest := sha256.Sum256(data)
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(digest[:]), filepath.Base(archive))
		stat, e := os.Stat(filepath.Join(dir, binary))
		if e != nil {
			return e
		}
		fmt.Printf("  程序 %.2f MiB；ZIP %.2f MiB\n", float64(stat.Size())/1048576, float64(len(data))/1048576)
	}
	return os.WriteFile(filepath.Join(dist, "SHA256SUMS"), []byte(sums.String()), 0644)
}
func buildEnv(t target) []string {
	out := []string{}
	for _, v := range os.Environ() {
		if strings.HasPrefix(v, "GOOS=") || strings.HasPrefix(v, "GOARCH=") || strings.HasPrefix(v, "CGO_ENABLED=") {
			continue
		}
		out = append(out, v)
	}
	return append(out, "GOOS="+t.os, "GOARCH="+t.arch, "CGO_ENABLED=0")
}
func zipFiles(file, dir string, names []string) (err error) {
	f, e := os.Create(file)
	if e != nil {
		return e
	}
	defer f.Close()
	w := zip.NewWriter(f)
	defer func() {
		if ce := w.Close(); err == nil {
			err = ce
		}
	}()
	for _, name := range names {
		path := filepath.Join(dir, name)
		st, e := os.Stat(path)
		if e != nil {
			return e
		}
		h, e := zip.FileInfoHeader(st)
		if e != nil {
			return e
		}
		h.Name = name
		h.Method = zip.Deflate
		entry, e := w.CreateHeader(h)
		if e != nil {
			return e
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		if _, e = entry.Write(b); e != nil {
			return e
		}
	}
	return nil
}
func licenses() ([]byte, error) {
	// Tests/builds download only the packages they use. The full module graph
	// below also contains test/tool dependencies, whose source (and license)
	// may be absent from a fresh module cache.
	download := exec.Command("go", "mod", "download", "all")
	download.Stdout = os.Stdout
	download.Stderr = os.Stderr
	if e := download.Run(); e != nil {
		return nil, fmt.Errorf("download modules for license collection: %w", e)
	}
	cmd := exec.Command("go", "list", "-m", "-json", "all")
	data, e := cmd.Output()
	if e != nil {
		return nil, e
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	type module struct {
		Path, Version, Dir string
		Main               bool
	}
	mods := []module{}
	for {
		var m module
		e = dec.Decode(&m)
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		if !m.Main {
			mods = append(mods, m)
		}
	}
	sort.Slice(mods, func(i, j int) bool { return mods[i].Path < mods[j].Path })
	var out bytes.Buffer
	out.WriteString("Parking Ledger — Go / SQLite release\nGo runtime license: https://go.dev/LICENSE\nVue/Naive UI and frontend notices follow below.\n\n")
	goRoot, e := exec.Command("go", "env", "GOROOT").Output()
	if e != nil {
		return nil, e
	}
	b, e := os.ReadFile(filepath.Join(strings.TrimSpace(string(goRoot)), "LICENSE"))
	if e != nil {
		return nil, e
	}
	out.Write(b)
	for _, m := range mods {
		if m.Dir == "" {
			return nil, fmt.Errorf("module source unavailable for license collection: %s %s", m.Path, m.Version)
		}
		fmt.Fprintf(&out, "\n\n=== %s %s ===\n", m.Path, m.Version)
		found := false
		for _, name := range []string{"LICENSE", "LICENSE.txt", "LICENSE-MIT", "LICENSE-MIT.txt", "COPYING", "COPYRIGHT", "LICENSE-BSD", "LICENSE-APACHE", "LICENSE-3RD-PARTY.md"} {
			b, e := os.ReadFile(filepath.Join(m.Dir, name))
			if e == nil {
				out.Write(b)
				out.WriteByte('\n')
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("missing license for %s", m.Path)
		}
	}
	if b, e := os.ReadFile("frontend-notices.txt"); e == nil {
		out.WriteString("\n\n=== Embedded frontend ===\n")
		out.Write(b)
	} else {
		return nil, fmt.Errorf("frontend-notices.txt: %w", e)
	}
	return out.Bytes(), nil
}

func bundleVersion(version string) string {
	core := strings.Split(strings.TrimPrefix(version, "v"), "-")[0]
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return "0.0.0"
	}
	for _, part := range parts {
		if part == "" {
			return "0.0.0"
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return "0.0.0"
			}
		}
	}
	return core
}

const macInfo = `<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd"><plist version="1.0"><dict><key>CFBundleExecutable</key><string>parking-ledger</string><key>CFBundleIdentifier</key><string>cn.parking-ledger.desktop</string><key>CFBundleName</key><string>科拓酒店停车台账助手</string><key>CFBundleDisplayName</key><string>科拓酒店停车台账助手</string><key>CFBundlePackageType</key><string>APPL</string><key>CFBundleShortVersionString</key><string>1.2.0</string><key>CFBundleVersion</key><string>1.2.0</string><key>NSHighResolutionCapable</key><true/></dict></plist>`

const usage = `# 科拓酒店停车台账助手（Go 原生控制窗口版）

程序内含网页和 SQLite，部署无需安装 Node.js、Go 或数据库。Windows 用 Win32；Linux 动态调用系统 GTK 3；macOS 用系统 AppKit。前端仍由浏览器访问，无内置浏览器内核。

Windows：双击 parking-ledger.exe。Linux：运行 ./parking-ledger（glibc 桌面环境，需系统 GTK 3）。macOS：双击 科拓酒店停车台账助手.app。Windows/macOS 尚需真机验收，当前未做代码签名/公证。

控制窗口仅有顶部最小化、端口输入框、底部重启服务/退出以及开机自启复选框。首次默认端口 8721，以后显示已保存值；改端口后点重启服务。重启等待在途抵扣保存，窗口保持打开。端口被占用时提示，不杀其他程序。
Windows 最小化到托盘，点击图标恢复。Linux 优先使用系统 AppIndicator 或 XEmbed 托盘；缺少桥接库、托盘宿主或桌面不支持时最小化到任务栏。macOS 最小化到菜单栏状态图标；禁用托盘时最小化到 Dock。托盘宿主消失时，Linux/Windows 会恢复任务栏入口。

其他设置全部在网页“设置”：登记人、科拓账号/密码、停车场编号、抵扣券、接口地址/超时/库存提醒、飞书连接和字段对应、页面标题。
飞书台账在启动及每分钟更新，刷新按钮主动读取云端；按登记日期倒序，历史记录不设保留期限。分页仅控制每页显示数量，不裁剪存储或导出。

默认数据根目录：Windows %APPDATA%\ParkingLedger；Linux ~/.config/ParkingLedger（遵循 XDG_CONFIG_HOME）；macOS ~/Library/Application Support/ParkingLedger。
settings.json 保存网页设置及端口；config.json 为兼容基础配置；data/ledger.sqlite 为台账；data/backups 为备份；data/logs 为日志。更新时保留这些目录。交付包不包含账号或台账。

参数：
  --data-dir "路径"     指定配置和 data/ 的根目录
  --port 8721           覆盖本次初始端口；窗口重启时保存输入框端口
  --no-browser          不自动打开网页
  --no-ui               无窗口的服务器模式
  --no-tray             最小化到任务栏/Dock
  --start-minimized     初始最小化，登录自启动使用
  --autostart enable    配置当前用户登录启动后退出
  --autostart disable   取消当前用户登录启动后退出
  --version             查看版本（Windows GUI 程序可查 /api/status）

开机自启指“当前用户登录后启动”，不安装系统服务，不要求管理员权限。登录启动会最小化且不打开浏览器。移动程序路径后需重新启用。旧版 HaTingParkingLedger 计划任务及启动快捷方式需要先停用，新开关只管理 Go 版启动项。

迁移旧版：先停止 Node 服务及守护程序。网页备份或停服后复制 config.json、settings.json 和整个 data/，再用 --data-dir 指向该目录。已有 SQLite 打开前自动备份。不要两套后端同时操作同一目录，不要遗漏运行中的 SQLite WAL，不用旧 CSV 覆盖新库。
程序只监听 127.0.0.1。断电或强制结束后，未完成抵扣会转待核实，不自动重扣。
`
