package command

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/joeblew999/charter/internal/project"
	"github.com/joeblew999/charter/internal/tools"
)

// charter dev is https, as the app is deployed, for the browser and the phone apps alike: what a page does over
// https (a passkey, a cookie that is Secure, a phone's web view, which asks it of every address) is what it does
// there. The certificate is mkcert's (https://github.com/FiloSottile/mkcert), which charter's mise.toml pins: for
// this machine's names (localhost, and the app's name under it, charter dev's address with the iOS app beside the
// web: ios_passkeys.go), signed by mkcert's own authority, which mkcert -install has this machine's browsers trust
// (once: it may ask for the machine's password) and charter dev a simulator (iosTrust). Vite serves the pages with
// it, from the files charter dev names (CHARTER_DEV_CERT, CHARTER_DEV_KEY), and gsx keeps the https of the address
// it is given; the Worker behind Vite is told so (devWorker).

// Where the certificate and its key are, as vite.config.ts reads them.
const (
	devCertVar = "CHARTER_DEV_CERT"
	devKeyVar  = "CHARTER_DEV_KEY"
)

// mkcert is the mkcert that charter's mise.toml pins.
func mkcert() (string, error) {
	mise := tools.Mise()
	if mise == "" {
		return "", errors.New(tools.NoMise)
	}
	out, err := exec.Command(mise, "which", "mkcert").Output()
	if err != nil {
		return "", errors.New("mkcert is not installed for this folder: mise install (mise.toml pins it)")
	}
	return strings.TrimSpace(string(out)), nil
}

// devTLS has mkcert's authority trusted here and makes charter dev's certificate in the loop's folder, and says where
// the certificate and its key are.
func devTLS(p *project.Project) (cert, key string, err error) {
	bin, err := mkcert()
	if err != nil {
		return "", "", err
	}
	// Once per machine; after that it says the authority is there. On a Mac the first time asks for the password.
	// What talks to charter dev from this machine needs it, not only the browser: gsx posts its reloads to the front
	// door. In CI nobody is there to answer a question, so it is given a time to finish in.
	install := exec.Command(bin, "-install")
	install.Dir, install.Stdin, install.Stdout, install.Stderr = p.Root, os.Stdin, os.Stdout, os.Stderr
	if os.Getenv("CI") != "" {
		install.Stdin = nil
		if err := install.Start(); err != nil {
			return "", "", fmt.Errorf("mkcert -install: %w", err)
		}
		done := make(chan error, 1)
		go func() { done <- install.Wait() }()
		select {
		case err = <-done:
		case <-time.After(2 * time.Minute):
			install.Process.Kill()
			err = errors.New("it waited two minutes for an answer")
		}
	} else {
		err = install.Run()
	}
	if err != nil {
		return "", "", fmt.Errorf("mkcert -install, which has this machine trust charter dev's https: %w", err)
	}
	cert, key = filepath.Join(devDir(p), "tls.crt"), filepath.Join(devDir(p), "tls.key")
	// This machine by every name it is asked by: its own, the app's under localhost, and the ones a container calls
	// it by (Docker's, and Kiri's, which charter runs Fern's generators in, and a phone's emulator that is not a
	// Mac's), with mkcert's authority given to the container.
	names := []string{"localhost", devHost(p), "host.docker.internal", "host.kiri.internal", "127.0.0.1", "::1"}
	if b, err := exec.Command(bin, append([]string{"-cert-file", cert, "-key-file", key}, names...)...).CombinedOutput(); err != nil {
		return "", "", fmt.Errorf("mkcert: %v: %s", err, b)
	}
	return cert, key, nil
}

// mkcertAuthority is the file of mkcert's authority, which a simulator is told to trust.
func mkcertAuthority() (string, error) {
	bin, err := mkcert()
	if err != nil {
		return "", err
	}
	out, err := exec.Command(bin, "-CAROOT").Output()
	if err != nil {
		return "", fmt.Errorf("mkcert -CAROOT: %w", err)
	}
	path := filepath.Join(strings.TrimSpace(string(out)), "rootCA.pem")
	if !exists(path) {
		return "", fmt.Errorf("mkcert has no authority at %s: mkcert -install makes it", path)
	}
	return path, nil
}

// viteServesTLS says why the app's vite.config.ts would not serve charter dev's https, nil when it does: it reads the
// certificate from where charter dev says it is, as the example's does.
func viteServesTLS(p *project.Project) error {
	b, err := os.ReadFile(filepath.Join(p.Root, "vite.config.ts"))
	if err != nil {
		return nil // no front door: nothing to serve
	}
	if !strings.Contains(string(b), devCertVar) || !strings.Contains(string(b), devKeyVar) {
		return fmt.Errorf("vite.config.ts does not serve charter dev's https: its server takes the certificate charter dev names, as the example's does:\n\n"+
			"    https: env.%s ? { cert: readFileSync(env.%s), key: readFileSync(env.%s) } : undefined,", devCertVar, devCertVar, devKeyVar)
	}
	return nil
}
