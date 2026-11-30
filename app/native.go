package app

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"

	"github.com/joeblew999/charter/intl"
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
//
// It is also what the apps ask of the Worker as they start, in the reader's language (/__charter/native/ios.json,
// /de/__charter/native/ios.json): Hotwire Native's path configuration, whose settings are the app's tabs and its
// languages, and whose rules say how an address is shown (a page that must be a page load, FullLoad, as a modal).
// So the tabs, their names and how the app moves are the Worker's to say, and a deploy changes them.
type Native struct {
	// IOS is the iOS app as Apple names it: its team ID and its bundle ID, "ABCDE12345.com.example.notes".
	IOS string
	// Android is the Android app.
	Android Android
	// Tabs are the app's tabs, in order.
	Tabs []Tab
}

// Tab is one of the app's tabs: the page it opens (from the tree), its name (a message of the app's catalogs, in the
// reader's language) and its icon (an SF Symbol's name, which iOS draws).
type Tab struct {
	Page   any
	Name   intl.Msg
	Symbol string
}

// NativeConfigPath is where an app asks for its path configuration, after the language's prefix.
const NativeConfigPath = "/__charter/native/ios.json"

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

// nativeConfig answers the apps' path configuration, in the language its address has; ok is false for any other request.
func (a *App) nativeConfig(w http.ResponseWriter, r *http.Request) (ok bool) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	var lang *intl.Locale
	for _, l := range intl.Shipped() {
		if r.URL.Path == intl.Prefix(l)+NativeConfigPath {
			lang = l
		}
	}
	if lang == nil || a.tree == nil {
		return false
	}
	ctx := intl.WithRequest(r.Context(), intl.Request{Locale: lang})
	tabs := []map[string]string{}
	for _, t := range a.Native.Tabs {
		path, err := a.tree.URLFor(t.Page)
		if err != nil {
			http.Error(w, "app: a tab's page: "+err.Error(), http.StatusInternalServerError)
			return true
		}
		// The tab says the app's language (?locale=), as the language list does: its first load keeps it and is
		// redirected to the clean address, so what the Worker remembers of the last language viewed, which the bare
		// "/" follows, is the phone's and not one the web view kept from before.
		at := intl.Prefix(lang) + path + "?" + url.Values{intl.LocaleCookie: {lang.ID()}}.Encode()
		tabs = append(tabs, map[string]string{"title": intl.Translate(ctx, t.Name), "url": at, "symbol": t.Symbol})
	}
	languages := []map[string]string{}
	for _, l := range intl.Shipped() {
		languages = append(languages, map[string]string{"id": l.ID(), "url": intl.Prefix(l) + "/"})
	}
	// A page is one screen whatever its query says (Hotwire Native's query_string_presentation): a tab's address
	// with its language, and the page it lands on, are the same screen, so arriving at it again (from the sign-in
	// sheet) takes its place rather than stacking a second one on it.
	rules := []map[string]any{{"patterns": []string{".*"}, "properties": map[string]any{"context": "default", "pull_to_refresh_enabled": true, "query_string_presentation": "replace"}}}
	for _, path := range a.fullLoads {
		// A page that must be a page load opens on its own, as a modal: a document of its own, loaded.
		rules = append(rules, map[string]any{"patterns": []string{regexp.QuoteMeta(path) + "$"}, "properties": map[string]any{"context": "modal", "pull_to_refresh_enabled": false}})
	}
	for _, path := range a.sheets {
		// A sheet (signing in) slides up over the screen it was opened from, and where it leads afterwards (in place
		// of itself) closes it and goes there in that screen's place: nothing stale is left under it.
		rules = append(rules, map[string]any{"patterns": []string{regexp.QuoteMeta(path) + "$"}, "properties": map[string]any{"context": "modal", "pull_to_refresh_enabled": false}})
	}
	// The session's cookie, by its name: the apps watch it, and show every tab again when it changes.
	settings := map[string]any{"tabs": tabs, "languages": languages, "session_cookie": SessionCookie}
	b, err := json.Marshal(map[string]any{"settings": settings, "rules": rules})
	if err != nil {
		http.Error(w, "app: "+err.Error(), http.StatusInternalServerError)
		return true
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
	return true
}
