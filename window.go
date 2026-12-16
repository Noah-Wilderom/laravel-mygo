package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/crypt"
)

// Launch boots the application's usual Laravel options for a native window.
// Startup actions run before MyGo creates the window. An error stops launch.
func Launch(options laravel.Options, startup ...func(*laravel.App) error) error {
	if mygo.App.IsPackaged() && options.Env == nil && options.Config == nil {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			return err
		}
		options.Env, err = installedEnv(dir)
		if err != nil {
			return err
		}
	}
	app, err := laravel.New(options)
	if err != nil {
		return err
	}
	defer app.Close()
	for _, start := range startup {
		if err := start(app); err != nil {
			return err
		}
	}
	if err := Updater.Init(updater.Options{}); err != nil {
		return err
	}
	return Run(app, "/", mygo.WindowOptions{Width: 900, Height: 680})
}

// Migrate applies pending Laravel migrations without an interactive prompt.
// Use it with Launch for a database owned by this installation.
func Migrate(app *laravel.App) error {
	c := console.New(nil, io.Discard, io.Discard)
	if err := app.Call(context.Background(), c, "migrate", "--force"); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}
	return nil
}

// Installed apps must not load a .env from an arbitrary working directory.
func installedEnv(dir string) (*config.Env, error) {
	env := config.ReadEnv(dir).With(map[string]string{"APP_BASE_PATH": dir})
	if env.String("APP_KEY", "") != "" || env.Err() != nil {
		return env, env.Err()
	}
	path := filepath.Join(dir, "app.key")
	key, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		key = []byte(crypt.GenerateKey(crypt.AES256CBC))
		_, err = f.Write(key)
		if closeErr := f.Close(); err != nil || closeErr != nil {
			return nil, errors.Join(err, closeErr)
		}
	} else if err != nil {
		return nil, err
	}
	if len(key) == 0 {
		return nil, fmt.Errorf("empty Laravel key file: %s", path)
	}
	return env.With(map[string]string{"APP_KEY": string(key)}), nil
}

// Run starts MyGo on the main thread with one native window and waits for
// outstanding requests before returning. The caller owns the Laravel app.
func Run(app *laravel.App, path string, window mygo.WindowOptions) error {
	router := New(app)
	defer router.Wait()
	window.Content = ui.View(func() { router.Mount(path) })
	return runWindow(app, window)
}

// RunWebView serves Laravel responses through MyGo's private frontend scheme.
// The application must serve its own HTML and assets, including any JS bundles.
func RunWebView(app *laravel.App, path string, window mygo.WindowOptions) error {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || window.Content != nil {
		return fmt.Errorf("webview requires a local path and no native content")
	}
	if err := mygo.Protocol.Handle("mygo", app); err != nil {
		return err
	}
	defer mygo.Protocol.Unhandle("mygo")
	window.URL = path
	return runWindow(app, window)
}

func runWindow(app *laravel.App, window mygo.WindowOptions) error {
	if window.Title == "" {
		window.Title = app.Config().App.Name
	}
	mygo.App.WhenReady(func() { mygo.NewWindow(window) })
	return mygo.App.Run()
}
