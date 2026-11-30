package command

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/joeblew999/charter/internal/project"
	"github.com/joeblew999/charter/internal/run"
	"github.com/joeblew999/charter/internal/tools"
	intlconfig "github.com/joeblew999/charter/intl/config"
)

// appIOS is charter run app:ios: the app's own iOS app (native/ios: Hotwire Native around the same pages), built by
// this Mac's Xcode and started in a simulator, on the running charter dev (or with --deployed on the deployed
// Worker). charter dev does this itself on a Mac (iosBeside); the task is for the deployed Worker, and for CI.
func appIOS(p *project.Project, args []string) {
	f := flag.NewFlagSet("charter run app:ios", flag.ExitOnError)
	deployed := f.Bool("deployed", false, "the deployed Worker, at charter.toml's url, in place of the running charter dev")
	check(f.Parse(args))
	check(iosCanBuild(p))
	// Where the app is: the running charter dev's address, or the deployed Worker's.
	address := p.URL
	if !*deployed {
		state, ok := devState(p)
		if !ok {
			check(errors.New("charter dev is not running in this app: start it, or charter run app:ios --deployed"))
		}
		address = state.URL
	}
	name, err := iosStart(p, address)
	check(err)
	fmt.Printf("✓ the iOS app is on %s, at %s\n", name, address)
}

// iosCanBuild says why this machine cannot build the app's iOS app, nil when it can: Apple builds iOS on a Mac only,
// with Xcode.
func iosCanBuild(p *project.Project) error {
	if !exists(filepath.Join(p.Root, "native", "ios", "project.yml")) {
		return errors.New("the app has no iOS app: native/ios/project.yml")
	}
	if runtime.GOOS != "darwin" {
		return errors.New("Apple builds iOS apps on a Mac only, with Xcode: CI builds this one on macOS")
	}
	if _, err := exec.Command("xcrun", "--find", "xcodebuild").Output(); err != nil {
		return errors.New("Xcode is not installed: from the App Store, or mise x xcodes -- xcodes install --latest")
	}
	return nil
}

// iosStart builds the app's iOS app and starts it on an iPhone simulator, at address, and says which iPhone. XcodeGen
// writes the Xcode project from native/ios/project.yml, xcodebuild builds it for the simulator into
// .charter/native/ios (with the deployed address as the one it keeps when no other is given), and simctl starts an
// iPhone, shows it, installs the app and starts it with the address. It is built as Xcode builds an app for the
// simulator, signed to run here with no Apple account, and with the entitlements that let it use the passkeys of the
// site at address (ios_passkeys.go); where that is this machine, the simulator trusts charter's own authority.
func iosStart(p *project.Project, address string) (iphone string, err error) {
	dir := filepath.Join(p.Root, "native", "ios")
	mise := tools.Mise()
	if mise == "" {
		return "", errors.New(tools.NoMise)
	}
	out, err := exec.Command(mise, "which", "xcodegen").Output()
	if err != nil {
		return "", errors.New("XcodeGen is not installed for this folder: mise install (mise.toml pins it)")
	}
	if err := run.Run(dir, nil, strings.TrimSpace(string(out)), "generate", "--spec", "project.yml", "--quiet"); err != nil {
		return "", err
	}
	if err := iosLanguages(p, dir); err != nil {
		return "", err
	}
	projects, _ := filepath.Glob(filepath.Join(dir, "*.xcodeproj"))
	if len(projects) != 1 {
		return "", fmt.Errorf("XcodeGen wrote %d Xcode projects in native/ios, want one", len(projects))
	}
	built := filepath.Join(p.Root, ".charter", "native", "ios")
	entitlements := filepath.Join(built, "App.entitlements")
	if err := iosEntitlements(entitlements, address); err != nil {
		return "", err
	}
	if err := run.Run(dir, nil, "xcrun", "xcodebuild", "-quiet", "-project", filepath.Base(projects[0]), "-scheme", "App",
		"-configuration", "Debug", "-destination", "generic/platform=iOS Simulator", "-derivedDataPath", built,
		"CODE_SIGN_IDENTITY=-", "CODE_SIGN_STYLE=Manual", "CODE_SIGN_ENTITLEMENTS="+entitlements,
		"CHARTER_URL="+p.URL, "build"); err != nil {
		return "", err
	}
	apps, _ := filepath.Glob(filepath.Join(built, "Build", "Products", "Debug-iphonesimulator", "*.app"))
	if len(apps) != 1 {
		return "", fmt.Errorf("the build left %d apps, want one", len(apps))
	}
	id, err := exec.Command("plutil", "-extract", "CFBundleIdentifier", "raw", filepath.Join(apps[0], "Info.plist")).Output()
	if err != nil {
		return "", err
	}
	bundle := strings.TrimSpace(string(id))
	device, name := simulator()
	if device == "" {
		return "", errors.New("no iPhone simulator: Xcode's Settings, Components, adds the iOS platform")
	}
	exec.Command("xcrun", "simctl", "boot", device).Run() // one already started says so, and is used
	if err := run.Run(p.Root, nil, "xcrun", "simctl", "bootstatus", device, "-b"); err != nil {
		return "", err
	}
	showSimulator()
	if strings.HasSuffix(hostOf(address), ".localhost") {
		if err := iosTrust(device); err != nil {
			return "", err
		}
	}
	if err := run.Run(p.Root, nil, "xcrun", "simctl", "install", device, apps[0]); err != nil {
		return "", err
	}
	exec.Command("xcrun", "simctl", "terminate", device, bundle).Run() // the one running before, if any
	if err := run.Run(p.Root, nil, "xcrun", "simctl", "launch", device, bundle, "-StartURL", address); err != nil {
		return "", err
	}
	return name, nil
}

// iosBeside is charter dev's iOS app, on a developer's Mac, for an app with one: started once charter dev's Worker
// answers, at charter dev's address, so the web and the app are there together and a save shows in both (the app's
// pages reload as the browser's do); and built and started again when a file of native/ios changes. Signing in with
// a passkey works in it (ios_passkeys.go): Apple's file is answered at the address on 443 first. Elsewhere, or in CI,
// nothing. A failure is said, and the web goes on.
func iosBeside(p *project.Project) {
	if !iosHere(p) {
		return
	}
	var address, worker string
	for start := time.Now(); address == ""; time.Sleep(time.Second) {
		if state, ok := devState(p); ok {
			address, worker = state.URL, state.Worker
		} else if time.Since(start) > 5*time.Minute {
			return
		}
	}
	if host := hostOf(address); strings.HasSuffix(host, ".localhost") {
		if err := serveAssociation(p, host, worker); err != nil {
			fmt.Printf("charter dev: signing in with a passkey in the iOS app will not work: %v\n", err)
		}
	}
	start := func() {
		if name, err := iosStart(p, address); err != nil {
			fmt.Printf("charter dev: the iOS app did not start (fix it and save again): %v\n", err)
		} else {
			fmt.Printf("charter dev: the iOS app is on %s, at %s\n", name, address)
		}
	}
	start()
	dir := filepath.Join(p.Root, "native", "ios")
	stamp := func() string {
		var b strings.Builder
		filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			// What XcodeGen writes is not the app's: a change to it is no change.
			if strings.HasSuffix(path, ".xcodeproj") || filepath.Base(path) == "Info.plist" {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if info, err := d.Info(); err == nil && !d.IsDir() {
				fmt.Fprintf(&b, "%s %d %d\n", path, info.Size(), info.ModTime().UnixNano())
			}
			return nil
		})
		return b.String()
	}
	last := stamp()
	for range time.Tick(500 * time.Millisecond) {
		if now := stamp(); now != last {
			last = now
			start()
		}
	}
}

// simulator is the iPhone to start the app on: one already started, else the newest iOS's first iPhone.
func simulator() (udid, name string) {
	out, err := exec.Command("xcrun", "simctl", "list", "devices", "available", "--json").Output()
	if err != nil {
		return "", ""
	}
	var list struct {
		Devices map[string][]struct{ UDID, Name, State string }
	}
	if json.Unmarshal(out, &list) != nil {
		return "", ""
	}
	newest := ""
	for system, devices := range list.Devices {
		if !strings.Contains(system, "iOS") {
			continue
		}
		for _, d := range devices {
			if !strings.HasPrefix(d.Name, "iPhone") {
				continue
			}
			if d.State == "Booted" {
				return d.UDID, d.Name
			}
			if system > newest {
				newest, udid, name = system, d.UDID, d.Name
			}
		}
	}
	return udid, name
}

// showSimulator opens the window that shows a simulator: DeviceHub from Xcode 27, Simulator before it.
func showSimulator() {
	out, err := exec.Command("xcode-select", "-p").Output()
	if err != nil {
		return
	}
	developer := strings.TrimSpace(string(out))
	for _, app := range []string{
		filepath.Join(filepath.Dir(developer), "Applications", "DeviceHub.app"),
		filepath.Join(developer, "Applications", "Simulator.app"),
	} {
		if _, err := os.Stat(app); err == nil {
			exec.Command("open", "-g", app).Run()
			return
		}
	}
}

// iosLanguages writes the app's languages, its catalogs' (the first is the source), into the iOS app's Info.plist,
// which XcodeGen has just written from project.yml: in the app the language is the phone's, as light or dark is.
// iOS then offers the app's own Language in its Settings (where a phone has more than one language), resolves the
// app's language from it and the phone's, and draws the app's bars in it, right to left where it is; the app opens
// the Worker in that language (SceneDelegate). Nothing else says the languages.
func iosLanguages(p *project.Project, dir string) error {
	c, err := intlconfig.Find(p.Root)
	if err != nil || len(c.Locales) == 0 {
		return nil // an app in one language: iOS has nothing to offer
	}
	languages, err := json.Marshal(c.Locales)
	if err != nil {
		return err
	}
	plist := filepath.Join(dir, "App", "Info.plist")
	for _, set := range [][]string{
		{"-replace", "CFBundleLocalizations", "-json", string(languages), plist},
		{"-replace", "CFBundleDevelopmentRegion", "-string", c.Locales[0], plist},
	} {
		if b, err := exec.Command("plutil", set...).CombinedOutput(); err != nil {
			return fmt.Errorf("the iOS app's languages: plutil %s: %v: %s", strings.Join(set, " "), err, b)
		}
	}
	return nil
}
