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

	"github.com/joeblew999/charter/internal/project"
	"github.com/joeblew999/charter/internal/run"
	"github.com/joeblew999/charter/internal/tools"
)

// appIOS is charter run app:ios: the app's own iOS app (native/ios: Hotwire Native around the same pages), built by
// this Mac's Xcode and started in a simulator, on the running charter dev (or with --deployed on the deployed
// Worker). XcodeGen writes the Xcode project from native/ios/project.yml, xcodebuild builds it for the simulator into
// .charter/native/ios, and simctl starts an iPhone, installs the app and starts it with the address. Apple builds iOS
// on a Mac only: anywhere else this says so.
func appIOS(p *project.Project, args []string) {
	f := flag.NewFlagSet("charter run app:ios", flag.ExitOnError)
	deployed := f.Bool("deployed", false, "the deployed Worker, at charter.toml's url, in place of the running charter dev")
	check(f.Parse(args))
	dir := filepath.Join(p.Root, "native", "ios")
	if !exists(filepath.Join(dir, "project.yml")) {
		check(errors.New("the app has no iOS app: native/ios/project.yml"))
	}
	if runtime.GOOS != "darwin" {
		check(errors.New("Apple builds iOS apps on a Mac only, with Xcode: CI builds this one on macOS"))
	}
	if _, err := exec.Command("xcrun", "--find", "xcodebuild").Output(); err != nil {
		check(errors.New("Xcode is not installed: from the App Store, or mise x xcodes -- xcodes install --latest"))
	}

	// Where the app is: the running charter dev's address, or the deployed Worker's.
	address := p.URL
	if !*deployed {
		state, ok := devState(p)
		if !ok {
			check(errors.New("charter dev is not running in this app: start it, or charter run app:ios --deployed"))
		}
		address = state.URL
	}

	// The Xcode project, from project.yml.
	mise := tools.Mise()
	if mise == "" {
		check(errors.New(tools.NoMise))
	}
	out, err := exec.Command(mise, "which", "xcodegen").Output()
	if err != nil {
		check(errors.New("XcodeGen is not installed for this folder: mise install (mise.toml pins it)"))
	}
	check(run.Run(dir, nil, strings.TrimSpace(string(out)), "generate", "--spec", "project.yml", "--quiet"))
	projects, _ := filepath.Glob(filepath.Join(dir, "*.xcodeproj"))
	if len(projects) != 1 {
		check(fmt.Errorf("XcodeGen wrote %d Xcode projects in native/ios, want one", len(projects)))
	}

	// Built for the simulator, with the deployed address as the one it keeps (a launch gives it another).
	built := filepath.Join(p.Root, ".charter", "native", "ios")
	check(run.Run(dir, nil, "xcrun", "xcodebuild", "-quiet", "-project", filepath.Base(projects[0]), "-scheme", "App",
		"-configuration", "Debug", "-destination", "generic/platform=iOS Simulator", "-derivedDataPath", built,
		"CODE_SIGNING_ALLOWED=NO", "CHARTER_URL="+p.URL, "build"))
	apps, _ := filepath.Glob(filepath.Join(built, "Build", "Products", "Debug-iphonesimulator", "*.app"))
	if len(apps) != 1 {
		check(fmt.Errorf("the build left %d apps, want one", len(apps)))
	}
	id, err := exec.Command("plutil", "-extract", "CFBundleIdentifier", "raw", filepath.Join(apps[0], "Info.plist")).Output()
	check(err)
	bundle := strings.TrimSpace(string(id))

	// An iPhone, started if none is, and shown.
	device, name := simulator()
	if device == "" {
		check(errors.New("no iPhone simulator: Xcode's Settings, Components, adds the iOS platform"))
	}
	exec.Command("xcrun", "simctl", "boot", device).Run() // one already started says so, and is used
	check(run.Run(p.Root, nil, "xcrun", "simctl", "bootstatus", device, "-b"))
	showSimulator()
	check(run.Run(p.Root, nil, "xcrun", "simctl", "install", device, apps[0]))
	exec.Command("xcrun", "simctl", "terminate", device, bundle).Run() // the one running before, if any
	check(run.Run(p.Root, nil, "xcrun", "simctl", "launch", device, bundle, "-StartURL", address))
	fmt.Printf("✓ the iOS app is on %s, at %s\n", name, address)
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
