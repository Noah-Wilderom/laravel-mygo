package desktop

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	laravel "go.laravel.com"
)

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
