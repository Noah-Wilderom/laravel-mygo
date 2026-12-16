package desktop

import (
	"context"
	"errors"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
)

func TestLaunchMigratesBeforeOpeningWindow(t *testing.T) {
	options := laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "production", "APP_BASE_PATH": t.TempDir(), "DATABASE_URL": "sqlite:app.sqlite",
		}),
		Drivers: []db.Driver{sqlite.Driver},
	}
	var runs int
	options.Migrations = []db.Migration{{Name: "0001_create_orders", Run: func(context.Context) error {
		runs++
		return nil
	}}}
	stop := errors.New("stop before opening a window")
	beforeWindow := func(*laravel.App) error { return stop }
	for range 2 {
		if err := Launch(options, Migrate, beforeWindow); !errors.Is(err, stop) || runs != 1 {
			t.Fatalf("launch: %v, migration ran %d times", err, runs)
		}
	}
	failure := errors.New("migration failed")
	options.Migrations = append(options.Migrations, db.Migration{Name: "0002_update_orders", Run: func(context.Context) error { return failure }})
	if err := Launch(options, Migrate, beforeWindow); !errors.Is(err, failure) || runs != 1 {
		t.Fatalf("upgrade: %v, first migration ran %d times", err, runs)
	}
}

func TestInstalledKeySurvivesRelaunch(t *testing.T) {
	t.Setenv("APP_KEY", "")
	read := func(dir string) string {
		t.Helper()
		env, err := installedEnv(dir)
		if err != nil {
			t.Fatal(err)
		}
		key := env.String("APP_KEY", "")
		if _, err := crypt.New(key, crypt.AES256CBC); err != nil {
			t.Fatal(err)
		}
		return key
	}
	dir := t.TempDir()
	first := read(dir)
	if read(dir) != first || read(t.TempDir()) == first {
		t.Fatal("expected one stable key per installation")
	}
	override := crypt.GenerateKey(crypt.AES256CBC)
	t.Setenv("APP_KEY", override)
	if read(dir) != override {
		t.Fatal("ignored configured key")
	}
}
