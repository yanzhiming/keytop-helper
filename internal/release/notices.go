package release

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func Notices() ([]byte, error) {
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
