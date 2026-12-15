package desktoptest

import (
	"context"
	"log"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

var loaded = make(chan struct{})
var firstPage *mygo.Page

// RunWebView runs a test binary against the first webview created by start.
// Call from TestMain. The app owns the main thread and the tests share a window.
func RunWebView(m *testing.M, start func() error) {
	result := make(chan int, 1)
	var once sync.Once
	mygo.App.OnWindowCreated(func(w *mygo.Window) {
		if page := w.Page(); page != nil {
			once.Do(func() {
				firstPage = page
				page.OnDidFinishLoad(sync.OnceFunc(func() { close(loaded) }))
			})
		}
	})
	mygo.App.WhenReady(func() {
		go func() {
			result <- m.Run()
			mygo.App.Quit()
		}()
	})
	if err := start(); err != nil {
		log.Fatal(err)
	}
	select {
	case code := <-result:
		os.Exit(code)
	default:
		log.Fatal("MyGo exited before tests finished")
	}
}

// Eval executes an async JavaScript function body after the initial document loads.
// Return a JSON-compatible value. Await app-specific readiness in the script.
func Eval(t testing.TB, script string) any {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	select {
	case <-ctx.Done():
		t.Fatalf("waiting for first webview load: %v", ctx.Err())
	case <-loaded:
	}
	value, err := firstPage.EvalContext(ctx, script)
	if err != nil {
		t.Fatal(err)
	}
	return value
}
