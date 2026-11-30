package command

import (
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The app is built to use the passkeys of the site it is started on: charter dev's, in developer mode (the simulator
// asks this machine), and a deployed one's as Apple has it.
func TestTheIOSAppNamesTheSiteItIsOn(t *testing.T) {
	for address, want := range map[string]string{
		"http://charter-example.localhost:5173":       "webcredentials:charter-example.localhost?mode=developer",
		"https://charter-example.ubuntusoftware.net": "webcredentials:charter-example.ubuntusoftware.net<",
	} {
		path := filepath.Join(t.TempDir(), "App.entitlements")
		if err := iosEntitlements(path, address); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(path)
		if !strings.Contains(string(b), want) {
			t.Errorf("for %s the entitlements are\n%s\nwant %s", address, b, strings.TrimSuffix(want, "<"))
		}
	}
	if err := iosEntitlements(filepath.Join(t.TempDir(), "x"), "nowhere"); err == nil {
		t.Error("an address with no host gave entitlements")
	}
}

// Kiri's router is moved only when it is what has 443.
func TestKiriHasPort443(t *testing.T) {
	if !kiriHasHTTPS443("HTTP   80     on\nHTTPS  443    on\n") {
		t.Error("Kiri's router on 443 was not seen")
	}
	if kiriHasHTTPS443("HTTP   80     on\nHTTPS  8443   on\n") {
		t.Error("Kiri's router on 8443 was taken for 443")
	}
}

// What iOS takes for a server's certificate: from charter's authority, which is made once and kept, for the host,
// for a server, for less than 398 days.
func TestTheSimulatorTakesCharterDevsCertificate(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	ca, key, path, err := devAuthority()
	if err != nil {
		t.Fatal(err)
	}
	again, _, _, err := devAuthority()
	if err != nil || !again.Equal(ca) {
		t.Fatalf("the authority was made again (%v): the simulator trusts the first", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the authority's file, which the simulator is given: %v", err)
	}
	host := "charter-example.localhost"
	cert, err := devCertificate(host, ca, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	if _, err := leaf.Verify(x509.VerifyOptions{DNSName: host, Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}); err != nil {
		t.Errorf("the certificate does not verify for %s from charter's authority: %v", host, err)
	}
	if leaf.NotAfter.Sub(leaf.NotBefore) >= 398*24*time.Hour {
		t.Errorf("the certificate is for %v: iOS takes less than 398 days", leaf.NotAfter.Sub(leaf.NotBefore))
	}
}

// Port 443 answers Apple's file, from the Worker, and nothing else.
func TestOnlyApplesFileIsAnswered(t *testing.T) {
	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"webcredentials":{"apps":["`+r.URL.Path+`"]}}`)
	}))
	defer worker.Close()
	target, _ := url.Parse(worker.URL)
	h := associationHandler(target)
	for path, want := range map[string]int{associationPath: http.StatusOK, "/": http.StatusNotFound, "/sign-in": http.StatusNotFound} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://charter-example.localhost"+path, nil))
		if rec.Code != want {
			t.Errorf("GET %s answered %d, want %d", path, rec.Code, want)
		}
		if want == http.StatusOK && !strings.Contains(rec.Body.String(), associationPath) {
			t.Errorf("GET %s answered %q, not the Worker's", path, rec.Body.String())
		}
	}
}
