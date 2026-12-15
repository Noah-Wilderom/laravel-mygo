package main

import (
	"net/http/httptest"
	"testing"

	"github.com/Noah-Wilderom/laravel-mygo/desktoptest"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func TestGreeting(t *testing.T) {
	opts := options()
	opts.Env = config.NewEnv(map[string]string{"APP_BASE_PATH": t.TempDir()})
	opts.Routes.API = func(route *routing.Router, _ *config.Config) {
		route.Get("/status", func(*web.Request) *web.Response { return web.Text("ok") })
	}
	app, err := laravel.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	for path, want := range map[string]int{"/desktop": 404, "/api/status": 200} {
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest("GET", "http://localhost"+path, nil))
		if rec.Code != want {
			t.Fatalf("%s: got %d, want %d", path, rec.Code, want)
		}
	}
	w := desktoptest.Open(t, app, "/").AssertSee("Hello, world!")
	w.Click("Greet").AssertSee("The name field is required.")
	w.Type("Name", "Ada").Click("Greet").AssertSee("Hello, Ada!").AssertMissing("The name field is required.")
	if w.Router.Draft().Peek() != "" || w.Router.Message() != "" {
		t.Fatal("successful POST did not reset the form")
	}
}
