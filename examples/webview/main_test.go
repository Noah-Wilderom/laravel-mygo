//go:build webview

package main

import (
	"context"
	"testing"

	desktop "github.com/Noah-Wilderom/laravel-mygo"
	"github.com/Noah-Wilderom/laravel-mygo/desktoptest"
	"github.com/egoist/mygo"
	laravel "go.laravel.com"
	"go.laravel.com/event"
)

type notice struct {
	Text string `json:"text"`
}

var notices = mygo.NewEvent[notice]("notice")
var ctx context.Context

func TestMain(m *testing.M) {
	desktoptest.RunWebView(m, func() error {
		app, err := laravel.New(laravel.Options{
			Routes:    laravel.Routes{Bare: routes},
			Listeners: []laravel.Listener{desktop.Forward(notices)},
		})
		if err != nil {
			return err
		}
		defer app.Close()
		ctx = app.Context(context.Background())
		return desktop.RunWebView(app, "/", mygo.WindowOptions{})
	})
}

func TestForward(t *testing.T) {
	desktoptest.Eval(t, `window.notice = new Promise(resolve => window.mygo.on('notice', resolve)); return true;`)
	if err := event.Dispatch(ctx, notice{"Delivered"}); err != nil {
		t.Fatal(err)
	}
	if got := desktoptest.Eval(t, `return (await window.notice).text;`); got != "Delivered" {
		t.Fatalf("unexpected event: %v", got)
	}
}

func TestFetch(t *testing.T) {
	got := desktoptest.Eval(t, `
		const status = document.querySelector('#status');
		while (status.textContent === 'Loading…') await new Promise(requestAnimationFrame);
		return status.textContent;
	`)
	if got != "MyGo loaded Laravel "+laravel.Version+" in a webview." {
		t.Fatalf("unexpected status: %v", got)
	}
}
