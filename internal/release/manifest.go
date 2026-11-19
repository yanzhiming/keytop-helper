package release

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const Repository = "https://cnb.cool/yanzhiming/keytop-helper"
const MaxInstallerSize = 128 << 20

type Asset struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}
type Manifest struct {
	Schema  int     `json:"schema"`
	Version string  `json:"version"`
	Files   []Asset `json:"files"`
}

var versionPattern = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$`)

func ParseVersion(version string) ([3]int, bool, error) {
	var parts [3]int
	match := versionPattern.FindStringSubmatch(version)
	if match == nil {
		return parts, false, fmt.Errorf("版本号格式无效")
	}
	for i := range parts {
		v, e := strconv.Atoi(match[i+1])
		if e != nil {
			return parts, false, e
		}
		parts[i] = v
	}
	return parts, match[4] != "", nil
}
func Newer(latest, current string) bool {
	remote, pre, e := ParseVersion(latest)
	if e != nil || pre {
		return false
	}
	local, localPre, e := ParseVersion(current)
	if e != nil {
		return current == "dev"
	}
	for i := range remote {
		if remote[i] != local[i] {
			return remote[i] > local[i]
		}
	}
	return localPre
}
func FileName(os, arch, kind string) string {
	if kind == "apk" && os == "android" && (arch == "arm64" || arch == "amd64") {
		return "keytop-helper-android-" + arch + ".apk"
	}
	if kind == "installer" && os == "windows" {
		return "parking-ledger-windows-" + arch + "-setup.exe"
	}
	if kind == "portable" {
		return "parking-ledger-" + os + "-" + arch + ".zip"
	}
	return ""
}
func Parse(data []byte) (Manifest, error) {
	var m Manifest
	if len(data) > 64<<10 {
		return m, fmt.Errorf("更新信息过大")
	}
	if e := json.Unmarshal(data, &m); e != nil {
		return m, fmt.Errorf("更新信息格式错误")
	}
	_, pre, e := ParseVersion(m.Version)
	if e != nil || pre || m.Schema != 1 || len(m.Files) == 0 || len(m.Files) > 16 {
		return m, fmt.Errorf("更新版本信息无效")
	}
	m.Version = strings.TrimPrefix(m.Version, "v")
	seen := map[string]bool{}
	for _, asset := range m.Files {
		_, err := hex.DecodeString(asset.SHA256)
		if !strings.Contains("|windows|linux|darwin|android|", "|"+asset.OS+"|") || !strings.Contains("|amd64|arm64|", "|"+asset.Arch+"|") || asset.Name == "" || asset.Name != FileName(asset.OS, asset.Arch, asset.Kind) || asset.Size <= 0 || asset.Size > MaxInstallerSize || len(asset.SHA256) != 64 || err != nil || seen[asset.Name] {
			return m, fmt.Errorf("安装包信息无效")
		}
		seen[asset.Name] = true
	}
	return m, nil
}
func (m Manifest) Select(os, arch string) (Asset, bool) {
	kind := "portable"
	if os == "windows" {
		kind = "installer"
	}
	if os == "android" {
		kind = "apk"
	}
	for _, asset := range m.Files {
		if asset.OS == os && asset.Arch == arch && asset.Kind == kind {
			return asset, true
		}
	}
	return Asset{}, false
}
func (m Manifest) AssetURL(base string, asset Asset) string {
	return strings.TrimRight(base, "/") + "/-/releases/download/v" + m.Version + "/" + asset.Name
}
