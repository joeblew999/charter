package app

import (
	"encoding/json"
	"net/http"
)

// Native is the app's own apps for phones, which show its pages in a native shell (Hotwire Native): what the
// Worker says of them so that a passkey made on the site signs in from them too, and one made in them on the site.
// A passkey belongs to the site's domain; a phone lets an app use one only when the domain names that app, in a
// file at an address Apple and Google ask for:
//
//	/.well-known/apple-app-site-association   which iOS apps may use the domain's passkeys (webcredentials)
//	/.well-known/assetlinks.json              which Android apps may (delegate_permission/common.get_login_creds)
//
// Each is answered only when the app it names is said.
type Native struct {
	// IOS is the iOS app as Apple names it: its team ID and its bundle ID, "ABCDE12345.com.example.notes".
	IOS string
	// Android is the Android app.
	Android Android
}

// Android is an Android app as Google names it: its package name, and the SHA-256 fingerprint of each certificate
// it is signed with, as keytool prints them ("14:6D:E9:…").
type Android struct {
	Package      string
	Fingerprints []string
}

// serve answers the two files, and says whether the request was for one of them.
func (n *Native) serve(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	var body any
	switch {
	case r.URL.Path == "/.well-known/apple-app-site-association" && n.IOS != "":
		body = n.apple()
	case r.URL.Path == "/.well-known/assetlinks.json" && n.Android.Package != "":
		body = n.google()
	default:
		return false
	}
	b, err := json.Marshal(body)
	if err != nil {
		http.Error(w, "app: "+err.Error(), http.StatusInternalServerError)
		return true
	}
	// Apple asks with no redirect and reads JSON whatever the file is called.
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
	return true
}

// apple is the iOS app's file: the app that may use the domain's passkeys.
func (n *Native) apple() any {
	return map[string]any{"webcredentials": map[string]any{"apps": []string{n.IOS}}}
}

// google is the Android app's file: the app, by its package and certificates, that may use the domain's passkeys.
func (n *Native) google() any {
	return []any{map[string]any{
		"relation": []string{"delegate_permission/common.get_login_creds"},
		"target": map[string]any{
			"namespace":                "android_app",
			"package_name":             n.Android.Package,
			"sha256_cert_fingerprints": n.Android.Fingerprints,
		},
	}}
}
