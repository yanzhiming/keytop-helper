// Build the native Android shell with standard SDK tools; no Gradle or bundled browser.
package main

import (
	"archive/zip"
	"cnb.cool/yanzhiming/keytop-helper/internal/release"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	version := flag.String("version", "0.0.0", "APK version (three numeric components)")
	architectures := flag.String("arch", "arm64,amd64", "comma-separated arm64,amd64")
	sdk := flag.String("sdk", os.Getenv("ANDROID_HOME"), "Android SDK directory")
	keystore := flag.String("keystore", os.Getenv("KEYTOP_ANDROID_KEYSTORE"), "local release keystore")
	password := flag.String("password-file", os.Getenv("KEYTOP_ANDROID_PASSWORD_FILE"), "local keystore password file")
	unsigned := flag.Bool("unsigned", false, "compile for CI validation without signing (not installable)")
	merge := flag.Bool("merge-manifest", false, "merge signed APKs into dist/update.json and SHA256SUMS")
	flag.Parse()
	parts, pre, err := release.ParseVersion(*version)
	if err != nil || pre || strings.HasPrefix(*version, "v") || parts[0] > 2100 || parts[1] > 999 || parts[2] > 999 {
		return fmt.Errorf("Android version must be major.minor.patch (major <= 2100, minor/patch <= 999)")
	}
	if *sdk == "" {
		return fmt.Errorf("set ANDROID_HOME or -sdk")
	}
	if !*unsigned && (*keystore == "" || *password == "") {
		return fmt.Errorf("release signing requires -keystore and -password-file; use -unsigned only for CI validation")
	}
	if *unsigned && *merge {
		return fmt.Errorf("unsigned APKs cannot be published in update.json")
	}
	sdkAbs, err := filepath.Abs(*sdk)
	if err != nil {
		return err
	}
	platform := filepath.Join(sdkAbs, "platforms", "android-36", "android.jar")
	buildTools := filepath.Join(sdkAbs, "build-tools", "36.0.0")
	for _, file := range []string{platform, filepath.Join(buildTools, "aapt2"), filepath.Join(buildTools, "d8"), filepath.Join(buildTools, "apksigner"), "frontend/dist/index.html"} {
		if _, err = os.Stat(file); err != nil {
			return err
		}
	}
	zxingJar, err := zxingCore()
	if err != nil {
		return err
	}
	build, err := filepath.Abs("android/build")
	if err != nil {
		return err
	}
	if err = os.RemoveAll(build); err != nil {
		return err
	}
	for _, dir := range []string{"tools", "aar", "gen", "classes", "assets", "dex", "compiled"} {
		if err = os.MkdirAll(filepath.Join(build, dir), 0755); err != nil {
			return err
		}
	}
	env := os.Environ()
	env = append(env, "ANDROID_HOME="+sdkAbs, "PATH="+filepath.Join(build, "tools")+string(os.PathListSeparator)+os.Getenv("PATH"))
	command := func(name string, args ...string) error {
		c := exec.Command(name, args...)
		c.Env = env
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		return c.Run()
	}
	for _, tool := range []string{"gomobile", "gobind"} {
		if err = command("go", "build", "-o", filepath.Join(build, "tools", tool), "golang.org/x/mobile/cmd/"+tool); err != nil {
			return err
		}
	}
	var targets []string
	abis := map[string]string{"arm64": "arm64-v8a", "amd64": "x86_64"}
	seen := map[string]bool{}
	for _, arch := range strings.Split(*architectures, ",") {
		if abis[arch] == "" || seen[arch] {
			return fmt.Errorf("unsupported or duplicate Android architecture %q", arch)
		}
		seen[arch] = true
		targets = append(targets, "android/"+arch)
	}
	flags := "-s -w -X cnb.cool/yanzhiming/keytop-helper/internal/app.version=" + *version + " -extldflags=-Wl,-z,max-page-size=16384"
	aar := filepath.Join(build, "backend.aar")
	if err = command(filepath.Join(build, "tools", "gomobile"), "bind", "-target="+strings.Join(targets, ","), "-androidapi=26", "-javapkg=life.atour.kthelper.gobind", "-trimpath", "-ldflags="+flags, "-o", aar, "./mobile"); err != nil {
		return err
	}
	if err = extract(aar, filepath.Join(build, "aar")); err != nil {
		return err
	}
	manifest, err := os.ReadFile("android/app/src/main/AndroidManifest.xml")
	if err != nil {
		return err
	}
	xml := strings.NewReplacer("VERSION_NAME", *version, "VERSION_CODE", fmt.Sprint(parts[0]*1000000+parts[1]*1000+parts[2])).Replace(string(manifest))
	manifestPath := filepath.Join(build, "AndroidManifest.xml")
	if err = os.WriteFile(manifestPath, []byte(xml), 0644); err != nil {
		return err
	}
	generated := "package life.atour.kthelper; final class BuildInfo { static final String VERSION = \"" + *version + "\"; }\n"
	if err = os.WriteFile(filepath.Join(build, "gen", "BuildInfo.java"), []byte(generated), 0644); err != nil {
		return err
	}
	notices, err := release.Notices()
	if err != nil {
		return err
	}
	zxingLicense, err := os.ReadFile("licenses/zxing.txt")
	if err != nil {
		return err
	}
	notices = append(notices, []byte("\n\n=== ZXing Core "+zxingVersion+" (Apache-2.0) ===\nhttps://github.com/zxing/zxing\n")...)
	notices = append(notices, zxingLicense...)
	if err = os.WriteFile(filepath.Join(build, "assets", "THIRD-PARTY-NOTICES.txt"), notices, 0644); err != nil {
		return err
	}
	resourceZip := filepath.Join(build, "resources.zip")
	if err = command(filepath.Join(buildTools, "aapt2"), "compile", "--dir", "android/app/src/main/res", "-o", resourceZip); err != nil {
		return err
	}
	base := filepath.Join(build, "base.apk")
	if err = command(filepath.Join(buildTools, "aapt2"), "link", "-o", base, "-I", platform, "--manifest", manifestPath, "--java", filepath.Join(build, "gen"), "-A", filepath.Join(build, "assets"), resourceZip); err != nil {
		return err
	}
	sources := []string{}
	for _, dir := range []string{"android/app/src/main/java", filepath.Join(build, "gen")} {
		err = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && strings.HasSuffix(path, ".java") {
				sources = append(sources, path)
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	boot := platform + string(os.PathListSeparator) + filepath.Join(buildTools, "core-lambda-stubs.jar")
	args := append([]string{"-encoding", "UTF-8", "-source", "8", "-target", "8", "-bootclasspath", boot, "-classpath", filepath.Join(build, "aar", "classes.jar") + string(os.PathListSeparator) + zxingJar, "-d", filepath.Join(build, "classes")}, sources...)
	if err = command("javac", args...); err != nil {
		return err
	}
	if err = command("jar", "cf", filepath.Join(build, "shell.jar"), "-C", filepath.Join(build, "classes"), "."); err != nil {
		return err
	}
	dex := filepath.Join(build, "dex.jar")
	if err = command(filepath.Join(buildTools, "d8"), "--min-api", "26", "--lib", platform, "--output", dex, filepath.Join(build, "shell.jar"), filepath.Join(build, "aar", "classes.jar"), zxingJar); err != nil {
		return err
	}
	if err = os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	var assets []release.Asset
	for _, arch := range strings.Split(*architectures, ",") {
		name := release.FileName("android", arch, "apk")
		if *unsigned {
			name = strings.TrimSuffix(name, ".apk") + "-unsigned.apk"
		}
		apk := filepath.Join("dist", name)
		raw := filepath.Join(build, "raw-"+arch+".apk")
		aligned := filepath.Join(build, "aligned-"+arch+".apk")
		if err = assemble(raw, base, dex, filepath.Join(build, "aar", "jni", abis[arch], "libgojni.so"), abis[arch]); err != nil {
			return err
		}
		if err = command(filepath.Join(buildTools, "zipalign"), "-P", "16", "-f", "4", raw, aligned); err != nil {
			return err
		}
		if *unsigned {
			data, e := os.ReadFile(aligned)
			if e != nil {
				return e
			}
			err = os.WriteFile(apk, data, 0644)
		} else {
			err = command(filepath.Join(buildTools, "apksigner"), "sign", "--ks", *keystore, "--ks-key-alias", "keytop-helper", "--ks-pass", "file:"+*password, "--out", apk, aligned)
			if err == nil {
				err = command(filepath.Join(buildTools, "apksigner"), "verify", "--verbose", apk)
			}
		}
		if err != nil {
			return err
		}
		data, err := os.ReadFile(apk)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		assets = append(assets, release.Asset{OS: "android", Arch: arch, Kind: "apk", Name: name, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])})
		fmt.Printf("Android %s: %s (%.2f MiB)\n", arch, apk, float64(len(data))/(1<<20))
	}
	if *merge {
		return mergeManifest(*version, assets)
	}
	return nil
}
func extract(file, dir string) error {
	r, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, entry := range r.File {
		path := filepath.Join(dir, filepath.FromSlash(entry.Name))
		rel, e := filepath.Rel(dir, path)
		if e != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			return fmt.Errorf("unsafe archive path")
		}
		if entry.FileInfo().IsDir() {
			if e = os.MkdirAll(path, 0755); e != nil {
				return e
			}
			continue
		}
		if e = os.MkdirAll(filepath.Dir(path), 0755); e != nil {
			return e
		}
		in, e := entry.Open()
		if e != nil {
			return e
		}
		data, e := io.ReadAll(io.LimitReader(in, 128<<20))
		in.Close()
		if e != nil {
			return e
		}
		if e = os.WriteFile(path, data, 0644); e != nil {
			return e
		}
	}
	return nil
}
func assemble(output, base, dex, native, abi string) (err error) {
	f, err := os.Create(output)
	if err != nil {
		return err
	}
	defer f.Close()
	w := zip.NewWriter(f)
	defer func() {
		if e := w.Close(); err == nil {
			err = e
		}
	}()
	for _, archive := range []string{base, dex} {
		r, e := zip.OpenReader(archive)
		if e != nil {
			return e
		}
		for _, entry := range r.File {
			in, e := entry.Open()
			if e != nil {
				r.Close()
				return e
			}
			header := entry.FileHeader
			if entry.Name == "resources.arsc" {
				header.Method = zip.Store // Required for targetSdk >= 30.
			}
			out, e := w.CreateHeader(&header)
			if e == nil {
				_, e = io.Copy(out, in)
			}
			in.Close()
			if e != nil {
				r.Close()
				return e
			}
		}
		r.Close()
	}
	data, e := os.ReadFile(native)
	if e != nil {
		return e
	}
	out, e := w.Create("lib/" + abi + "/libgojni.so")
	if e != nil {
		return e
	}
	_, e = out.Write(data)
	return e
}
func mergeManifest(version string, assets []release.Asset) error {
	data, err := os.ReadFile("dist/update.json")
	if err != nil {
		return err
	}
	m, err := release.Parse(data)
	if err != nil {
		return err
	}
	if m.Version != version {
		return fmt.Errorf("desktop and Android versions must match")
	}
	keep := m.Files[:0]
	for _, asset := range m.Files {
		if asset.OS != "android" {
			keep = append(keep, asset)
		}
	}
	m.Files = append(keep, assets...)
	data, err = json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err = os.WriteFile("dist/update.json", data, 0644); err != nil {
		return err
	}
	var sums strings.Builder
	for _, asset := range m.Files {
		fmt.Fprintf(&sums, "%s  %s\n", asset.SHA256, asset.Name)
	}
	sum := sha256.Sum256(data)
	fmt.Fprintf(&sums, "%x  update.json\n", sum)
	return os.WriteFile("dist/SHA256SUMS", []byte(sums.String()), 0644)
}
