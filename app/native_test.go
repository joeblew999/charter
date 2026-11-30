package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// Each file names the app it is for, as Apple and Google read it, and is answered only when that app is said.
func TestNativeFiles(t *testing.T) {
	n := &Native{
		IOS:     "ABCDE12345.com.example.notes",
		Android: Android{Package: "com.example.notes", Fingerprints: []string{"14:6D:E9"}},
	}
	ask := func(n *Native, path string) (bool, *httptest.ResponseRecorder) {
		w := httptest.NewRecorder()
		return n.serve(w, httptest.NewRequest(http.MethodGet, path, nil)), w
	}

	ok, w := ask(n, "/.well-known/apple-app-site-association")
	var apple struct {
		WebCredentials struct{ Apps []string } `json:"webcredentials"`
	}
	if !ok || w.Header().Get("Content-Type") != "application/json" || json.Unmarshal(w.Body.Bytes(), &apple) != nil {
		t.Fatalf("Apple's file: answered %v, %q: %s", ok, w.Header().Get("Content-Type"), w.Body)
	}
	if !reflect.DeepEqual(apple.WebCredentials.Apps, []string{n.IOS}) {
		t.Errorf("Apple's file names %v, want %s", apple.WebCredentials.Apps, n.IOS)
	}

	ok, w = ask(n, "/.well-known/assetlinks.json")
	var google []struct {
		Relation []string
		Target   struct {
			Namespace    string
			Package      string   `json:"package_name"`
			Fingerprints []string `json:"sha256_cert_fingerprints"`
		}
	}
	if !ok || json.Unmarshal(w.Body.Bytes(), &google) != nil || len(google) != 1 {
		t.Fatalf("Google's file: answered %v: %s", ok, w.Body)
	}
	got := google[0]
	if !reflect.DeepEqual(got.Relation, []string{"delegate_permission/common.get_login_creds"}) || got.Target.Namespace != "android_app" ||
		got.Target.Package != n.Android.Package || !reflect.DeepEqual(got.Target.Fingerprints, n.Android.Fingerprints) {
		t.Errorf("Google's file is %+v", got)
	}

	if ok, _ := ask(&Native{IOS: n.IOS}, "/.well-known/assetlinks.json"); ok {
		t.Error("Google's file was answered with no Android app said")
	}
	if ok, _ := ask(n, "/.well-known/other"); ok {
		t.Error("another address was answered")
	}
}

// A seed runs for charter on this machine, asked by its name: localhost, or the app's name under it, which charter
// dev's address is with the iOS app beside the web (wrangler gives the Worker the front door's host). An address of
// the network around it, or a page's GET, is refused.
func TestASeedRunsForThisMachineByName(t *testing.T) {
	for host, want := range map[string]int{
		"localhost:8787":                 http.StatusOK,
		"charter-example.localhost:5173": http.StatusOK,
		"192.168.1.20:5173":              http.StatusForbidden,
		"localhost.example.com":          http.StatusForbidden,
	} {
		r := httptest.NewRequest(http.MethodPost, SeedPath, nil)
		r.Host = host
		w := httptest.NewRecorder()
		seeded(w, r)
		if w.Code != want {
			t.Errorf("a seed asked at %s answered %d, want %d", host, w.Code, want)
		}
	}
	w := httptest.NewRecorder()
	seeded(w, httptest.NewRequest(http.MethodGet, "http://localhost"+SeedPath, nil))
	if w.Code != http.StatusForbidden {
		t.Errorf("a GET ran the seed: %d", w.Code)
	}
}
