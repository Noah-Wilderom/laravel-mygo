package main

import (
	"net/http/httptest"
	"testing"

	desktop "github.com/Noah-Wilderom/laravel-mygo"
	"github.com/egoist/mygo/ui"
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
	defer app.Close()
	for path, want := range map[string]int{"/desktop": 404, "/api/status": 200} {
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest("GET", "http://localhost"+path, nil))
		if rec.Code != want {
			t.Fatalf("%s: got %d, want %d", path, rec.Code, want)
		}
	}
	router := desktop.New(app)
	view := ui.NewTester(func() { router.Mount("/") }, 420, 280)
	defer view.Close()
	defer router.Wait()
	check := func(want string) {
		t.Helper()
		router.Wait()
		view.Frame()
		if !view.HasText(want) {
			t.Fatalf("want %q in %q", want, view.Texts())
		}
	}
	check("Hello, world!")
	if err := view.Click("Greet"); err != nil {
		t.Fatal(err)
	}
	check("The name field is required.")
	if err := view.Click("Name"); err != nil {
		t.Fatal(err)
	}
	view.Type("Ada")
	if err := view.Click("Greet"); err != nil {
		t.Fatal(err)
	}
	check("Hello, Ada!")
	if router.Draft().Peek() != "" || router.Message() != "" {
		t.Fatal("successful POST did not reset the form")
	}
}
