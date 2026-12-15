package desktop_test

import (
	"context"
	"errors"
	"testing"

	desktop "github.com/Noah-Wilderom/laravel-mygo"
	"github.com/Noah-Wilderom/laravel-mygo/desktoptest"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/event"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func TestLivePage(t *testing.T) {
	type changed struct{ Text string }
	var calls int
	routes := desktop.Routes(func(route *routing.Router, _ *config.Config) {
		route.Get("/", func(r *web.Request) *web.Response {
			return desktop.Render(r, func(router *desktop.Router, initial string) {
				text := ui.NewSignal(initial)
				desktop.On(router, func(e changed) { calls++; text.Set(e.Text) })
				ui.Column().Children(func() {
					ui.Text(text)
					ui.Button("Leave").OnClick(func() { router.Visit("/away") })
				})
			}, "Waiting")
		})
		route.Get("/away", func(r *web.Request) *web.Response {
			return desktop.Render(r, func(_ *desktop.Router, s string) { ui.Text(s) }, "Away")
		})
	})
	app, err := laravel.New(laravel.Options{
		Env:      config.NewEnv(map[string]string{"APP_BASE_PATH": t.TempDir(), "DATABASE_URL": "sqlite::memory:"}),
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{routes, desktop.Live[changed]()},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	w := desktoptest.Open(t, app, "/").AssertSee("Waiting")
	ctx := app.Context(context.Background())
	rollback := errors.New("cancel")
	err = db.Transaction(ctx, func(tx context.Context) error {
		if err := event.Dispatch(tx, changed{"Cancelled"}); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	w.AssertSee("Waiting")
	err = db.Transaction(ctx, func(tx context.Context) error { return event.Dispatch(tx, changed{"Ready"}) })
	if err != nil {
		t.Fatal(err)
	}
	w.AssertSee("Ready").Click("Leave").AssertSee("Away")
	if err := event.Dispatch(ctx, changed{"Late"}); err != nil {
		t.Fatal(err)
	}
	w.Settle()
	if calls != 1 {
		t.Fatalf("got %d callbacks, want only the committed event while mounted", calls)
	}
}

func TestUnconfiguredUpdater(t *testing.T) {
	if desktop.Updater.Init(updater.Options{Interval: -1}) == nil {
		t.Fatal("accepted invalid interval")
	}
	if err := desktop.Updater.Init(updater.Options{}); err != nil {
		t.Fatal(err)
	}
	if err := desktop.Updater.CheckAndInstall(); !errors.Is(err, mygo.ErrUpdatesDisabled) {
		t.Fatalf("unexpected installer result: %v", err)
	}
}
