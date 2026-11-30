package app_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackielii/structpages"

	"github.com/joeblew999/charter/app"
)

// A route with Props and no Page would be part of a page with an address of its own: the tree stops at its first
// mount, saying so, and what to write instead.
func TestAPartOfAPageHasNoAddress(t *testing.T) {
	defer func() {
		got := fmt.Sprint(recover())
		if !strings.Contains(got, "has Props and no Page") || !strings.Contains(got, "component of its page") {
			t.Errorf("mounting a tree with a fragment: %q, want the app to stop and say what to write instead", got)
		}
	}()
	structpages.Mount(http.NewServeMux(), fragmentTree{}, "/", "test", (&app.App{}).Options(false)...)
}

type fragmentTree struct {
	part fragment `route:"GET /part Part"`
}

type fragment struct{}

func (fragment) Props(r *http.Request) (string, error) { return "", nil }
