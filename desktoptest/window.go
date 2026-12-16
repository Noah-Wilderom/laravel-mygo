// Package desktoptest drives native pages through the Laravel kernel and
// MyGo's headless widget tree. No display server or arbitrary sleep is needed.
package desktoptest

import (
	"net/http"
	"testing"

	desktop "github.com/Noah-Wilderom/laravel-mygo"
	"github.com/egoist/mygo/ui"
	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
)

// Window exposes the underlying tester for keyboard, pointer and layout assertions.
type Window struct {
	View   *ui.Tester
	Router *desktop.Router
	t      testing.TB
}

// Open mounts a native page. The test retains ownership of app.
func Open(t testing.TB, app *laravel.App, path string) *Window {
	t.Helper()
	return mount(t, desktop.New(app), path)
}

// Visit uses the same test client as a Laravel feature test, including ActingAs and fakes.
func Visit(t testing.TB, client *laraveltest.Client, path string) *Window {
	t.Helper()
	client = client.WithoutRedirects()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res := client.Do(r)
		for key, values := range res.Header {
			w.Header()[key] = values
		}
		w.WriteHeader(res.Status)
		_, _ = w.Write([]byte(res.Body))
	})
	return mount(t, desktop.NewWithHandler(client.Context(), handler), path)
}

func mount(t testing.TB, router *desktop.Router, path string) *Window {
	t.Helper()
	w := &Window{t: t, Router: router}
	w.View = ui.NewTester(func() { w.Router.Mount(path) }, 800, 600)
	t.Cleanup(func() { w.Router.Wait(); w.View.Close() })
	return w.Settle()
}

// Settle finishes router work and processes callbacks queued by Laravel events.
func (w *Window) Settle() *Window {
	w.t.Helper()
	for {
		w.Router.Wait()
		w.View.Frame()
		if !w.Router.Busy() {
			return w
		}
	}
}

func (w *Window) Click(label string) *Window {
	w.t.Helper()
	if err := w.View.Click(label); err != nil {
		w.t.Fatal(err)
	}
	return w.Settle()
}

func (w *Window) Type(label, text string) *Window {
	w.t.Helper()
	w.Click(label)
	w.View.Type(text)
	return w.Settle()
}

func (w *Window) AssertSee(text string) *Window {
	w.t.Helper()
	w.Settle()
	if !w.View.HasText(text) {
		w.t.Fatalf("expected %q in %q", text, w.View.Texts())
	}
	return w
}

func (w *Window) AssertMissing(text string) *Window {
	w.t.Helper()
	w.Settle()
	if w.View.HasText(text) {
		w.t.Fatalf("unexpected %q in %q", text, w.View.Texts())
	}
	return w
}

func (w *Window) AssertOpened(url string) *Window {
	w.t.Helper()
	urls := w.View.OpenedURLs()
	if len(urls) == 0 || urls[len(urls)-1] != url {
		w.t.Fatalf("expected last URL %q, opened %v", url, urls)
	}
	return w
}
