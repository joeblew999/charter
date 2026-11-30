package command

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/joeblew999/charter/internal/project"
	"github.com/joeblew999/charter/internal/tools"
)

// What lets the app's own iOS app sign in with passkeys under charter dev, in the simulator, with no Apple account:
// the simulator's own rules, as its log says them.
//
// A passkey is the web's (the sign-in screen's script), made in the app's web view by the phone, which allows it only
// for a domain the app names (webcredentials, in its entitlements) and that names the app back (Apple's file at
// https://<domain>/.well-known/apple-app-site-association, which the Worker answers from app.App's Native). The
// simulator takes an app's entitlements as Xcode builds them for it (iosStart), with no Apple team. A domain needs a
// period, which localhost has not, so with the iOS app beside the web charter dev's address is the app's name under
// .localhost (devHost), which is this machine to a browser and to the simulator. In developer mode the simulator
// asks that address itself, as the app is installed, over https on port 443, with a certificate it trusts: charter
// answers there (serveAssociation) with a certificate of its own, from an authority of its own that the simulator is
// told to trust (iosTrust). A phone of one's own, or the App Store, needs a paid Apple team; this does not.

// iosHere says charter dev starts the app's iOS app beside the web: on a developer's Mac with Xcode, for an app with
// one, and not in CI.
func iosHere(p *project.Project) bool {
	return os.Getenv("CI") == "" && iosCanBuild(p) == nil
}

// devHost is charter dev's host where the iOS app is beside the web: the app's name under .localhost.
func devHost(p *project.Project) string { return p.Worker.Name + ".localhost" }

// hostOf is an address's host name, "" where it has none.
func hostOf(address string) string {
	at, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return at.Hostname()
}

// iosEntitlements writes the entitlements the app is built with: the site it may use the passkeys of, the one at
// address, in developer mode where the address is this machine (the simulator then asks it, and not Apple).
func iosEntitlements(path, address string) error {
	domain := hostOf(address)
	if domain == "" {
		return fmt.Errorf("the iOS app's address %q has no host", address)
	}
	if domain == "localhost" || strings.HasSuffix(domain, ".localhost") {
		domain += "?mode=developer"
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>com.apple.developer.associated-domains</key>
	<array>
		<string>webcredentials:` + domain + `</string>
	</array>
</dict>
</plist>
`
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(plist), 0o644)
}

// associationPath is where Apple asks a domain which apps may use its passkeys.
const associationPath = "/.well-known/apple-app-site-association"

// serveAssociation answers Apple's file at https://host on port 443 for as long as charter dev runs, from charter
// dev's Worker (worker), with a certificate for host from charter's own authority. Only that address is answered.
// Kiri's router for *.kiri.local holds 443 by default: it is moved to 8443 with Kiri's own command, and that is said.
func serveAssociation(host, worker string) error {
	ca, caKey, _, err := devAuthority()
	if err != nil {
		return err
	}
	cert, err := devCertificate(host, ca, caKey)
	if err != nil {
		return err
	}
	target, err := url.Parse(worker)
	if err != nil {
		return err
	}
	ln, err := listen443()
	if err != nil {
		return err
	}
	server := &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		Handler:           associationHandler(target),
	}
	go server.ServeTLS(ln, "", "")
	return nil
}

// associationHandler answers Apple's file from the Worker at target, and nothing else.
func associationHandler(target *url.URL) http.Handler {
	proxy := httputil.NewSingleHostReverseProxy(target)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != associationPath {
			http.NotFound(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

// listen443 takes port 443. macOS lets a user's process have a port under 1024 on every interface and not on one,
// so it is every interface; only Apple's file is answered there. Where Kiri's router has it, Kiri is asked to move.
func listen443() (net.Listener, error) {
	ln, err := net.Listen("tcp", ":443")
	if err == nil {
		return ln, nil
	}
	kiri := tools.Kiri()
	if kiri == "" {
		return nil, fmt.Errorf("port 443 is taken (%v), and the simulator asks there", err)
	}
	out, _ := exec.Command(kiri, "domains").Output()
	if !kiriHasHTTPS443(string(out)) {
		return nil, fmt.Errorf("port 443 is taken, not by Kiri (%v), and the simulator asks there", err)
	}
	if b, err := exec.Command(kiri, "domains", "set", "--https", "8443").CombinedOutput(); err != nil {
		return nil, fmt.Errorf("Kiri did not move its router off port 443: %v: %s", err, b)
	}
	fmt.Println("charter dev: Kiri's router for https://*.kiri.local is on port 8443 now (kiri domains set --https 443 puts it back): the simulator asks the app's address on 443 which apps may use its passkeys")
	for start := time.Now(); ; time.Sleep(200 * time.Millisecond) {
		if ln, err := net.Listen("tcp", ":443"); err == nil {
			return ln, nil
		} else if time.Since(start) > 5*time.Second {
			return nil, fmt.Errorf("port 443 is still taken after Kiri moved: %v", err)
		}
	}
}

// kiriHasHTTPS443 says kiri domains has its HTTPS router on 443 ("HTTPS  443    on").
func kiriHasHTTPS443(domains string) bool {
	for _, line := range strings.Split(domains, "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == "HTTPS" && f[1] == "443" {
			return true
		}
	}
	return false
}

// devAuthority is charter's own certificate authority on this machine, made once and kept with the user's caches:
// the simulator is told to trust it, and it signs charter dev's certificates. Its file is what the simulator is
// given.
func devAuthority() (*x509.Certificate, *ecdsa.PrivateKey, string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, nil, "", err
	}
	dir := filepath.Join(cache, "charter", "dev-authority")
	certPath, keyPath := filepath.Join(dir, "authority.crt"), filepath.Join(dir, "authority.key")
	if c, k, err := readAuthority(certPath, keyPath); err == nil && time.Until(c.NotAfter) > 30*24*time.Hour {
		return c, k, certPath, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, "", err
	}
	template := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: "charter dev", Organization: []string{"charter dev, on this machine"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, "", err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, nil, "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, "", err
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return nil, nil, "", err
	}
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return nil, nil, "", err
	}
	c, err := x509.ParseCertificate(der)
	return c, key, certPath, err
}

func readAuthority(certPath, keyPath string) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, nil, err
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, nil, err
	}
	cb, _ := pem.Decode(certPEM)
	kb, _ := pem.Decode(keyPEM)
	if cb == nil || kb == nil {
		return nil, nil, errors.New("charter's authority is not PEM")
	}
	c, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return nil, nil, err
	}
	k, err := x509.ParseECPrivateKey(kb.Bytes)
	return c, k, err
}

// devCertificate is a certificate for host, from charter's authority, as iOS takes one for TLS: a name in it
// (subjectAltName), for a server, for less than 398 days.
func devCertificate(host string, ca *x509.Certificate, caKey *ecdsa.PrivateKey) (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	template := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: host},
		DNSNames:     []string{host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(0, 0, 90),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca, &key.PublicKey, caKey)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der, ca.Raw}, PrivateKey: key}, nil
}

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	return n
}

// iosTrust readies the simulator device for passkeys: it trusts charter's authority, so that it takes charter dev's
// certificate, and it has Face ID enrolled, without which it makes no passkey ("Simulator requires enrolled
// biometrics to use passkeys"): what the Simulator's Features, Face ID, Enrolled does. The face is the developer's to
// show when it asks (Features, Face ID, Matching Face).
func iosTrust(device string) error {
	_, _, path, err := devAuthority()
	if err != nil {
		return err
	}
	if b, err := exec.Command("xcrun", "simctl", "keychain", device, "add-root-cert", path).CombinedOutput(); err != nil {
		return fmt.Errorf("the simulator did not take charter's authority: %v: %s", err, b)
	}
	const enrolled = "com.apple.BiometricKit.enrollmentChanged"
	for _, args := range [][]string{{"-s", enrolled, "1"}, {"-p", enrolled}} {
		cmd := append([]string{"simctl", "spawn", device, "notifyutil"}, args...)
		if b, err := exec.Command("xcrun", cmd...).CombinedOutput(); err != nil {
			return fmt.Errorf("the simulator did not enroll Face ID: %v: %s", err, b)
		}
	}
	return nil
}
