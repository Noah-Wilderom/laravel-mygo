package desktop_test

import (
	"strings"
	"testing"

	desktop "github.com/Noah-Wilderom/laravel-mygo"
	"github.com/Noah-Wilderom/laravel-mygo/desktoptest"
	"github.com/egoist/mygo/ui"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func TestWindowSessions(t *testing.T) {
	routes := desktop.Routes(func(route *routing.Router, _ *config.Config) {
		route.Get("/", func(r *web.Request) *web.Response {
			return desktop.Render(r, func(router *desktop.Router, saved bool) {
				if saved {
					ui.Text("Saved")
					return
				}
				ui.Button("Save").OnClick(func() { router.Submit("POST", "/save", nil) })
			}, r.Session().Has("saved"))
		})
		route.Post("/save", func(r *web.Request) *web.Response {
			r.Session().Put("saved", true)
			return web.NoContent()
		})
	})
	app, err := laravel.New(laravel.Options{
		Env:      config.NewEnv(map[string]string{"APP_BASE_PATH": t.TempDir(), "APP_KEY": strings.Repeat("x", 32)}),
		Packages: []laravel.Package{routes.WithSession()},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	if _, err := desktop.Dispatch(app, "POST", "/save", nil); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("expected CSRF rejection, got %v", err)
	}
	w := desktoptest.Open(t, app, "/").Click("Save")
	if msg := w.Router.Message(); msg != "" {
		t.Fatal(msg)
	}
	w.AssertSee("Saved")
	desktoptest.Open(t, app, "/").AssertMissing("Saved").Click("Save").AssertSee("Saved")
}
