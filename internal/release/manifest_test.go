package release

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestVersionSelection(t *testing.T) {
	for _, test := range []struct {
		latest, current string
		newer           bool
	}{{"1.2.1", "1.2.0", true}, {"1.2.1", "1.2.1", false}, {"1.2.1", "1.3.0", false}, {"1.2.1", "1.2.1-dev", true}, {"v2.0.0", "1.99.9", true}, {"1.2.2-beta", "1.2.0", false}, {"bad", "1.0.0", false}, {"1.2.1", "dev", true}} {
		if got := Newer(test.latest, test.current); got != test.newer {
			t.Fatalf("%+v: %v", test, got)
		}
	}
}
func TestManifestRejectsUnsafeAssetsAndPrerelease(t *testing.T) {
	valid := Manifest{Schema: 1, Version: "1.2.1", Files: []Asset{{OS: "windows", Arch: "amd64", Kind: "installer", Name: FileName("windows", "amd64", "installer"), Size: 10, SHA256: strings.Repeat("a", 64)}}}
	data, _ := json.Marshal(valid)
	parsed, e := Parse(data)
	if e != nil {
		t.Fatal(e)
	}
	asset, ok := parsed.Select("windows", "amd64")
	if !ok || parsed.AssetURL(Repository, asset) != Repository+"/-/releases/download/v1.2.1/parking-ledger-windows-amd64-setup.exe" {
		t.Fatal(parsed, asset)
	}
	for _, name := range []string{"../evil.exe", "https://untrusted.example/a.exe", "parking-ledger-windows-arm64-setup.exe", ""} {
		bad := valid
		bad.Files = append([]Asset(nil), valid.Files...)
		bad.Files[0].Name = name
		b, _ := json.Marshal(bad)
		if _, e = Parse(b); e == nil {
			t.Fatal("unsafe asset accepted", name)
		}
	}
	valid.Version = "1.2.1-rc1"
	data, _ = json.Marshal(valid)
	if _, e = Parse(data); e == nil {
		t.Fatal("prerelease accepted")
	}
}
