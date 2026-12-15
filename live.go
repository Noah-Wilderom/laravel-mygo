package desktop

import (
	"context"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	laravel "go.laravel.com"
)

type live[T any] struct{}

// Live registers a page-local subscription source for a Laravel event type.
// Install it once per type in laravel.Options.Packages.
func Live[T any]() laravel.Package { return live[T]{} }

type stream[T any] struct {
	mu        sync.Mutex
	listeners map[*subscription[T]]struct{}
}

type subscription[T any] struct {
	window *ui.Context
	apply  func(T)
}

func (live[T]) Register(app *laravel.Registrar) error {
	s := &stream[T]{listeners: make(map[*subscription[T]]struct{})}
	app.Services(s)
	app.Listeners(laravel.Listen(func(_ context.Context, value T) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		for sub := range s.listeners {
			sub.window.Post(func() {
				// Cleanup may have run since this callback was posted.
				if sub.apply != nil {
					sub.apply(value)
				}
			})
		}
		return nil
	}))
	return nil
}

// On delivers committed Laravel events on the UI thread until the current
// MyGo component is disposed. Register Live[T]() before subscribing.
func On[T any](router *Router, apply func(T)) {
	s := laravel.ServicesOf[*stream[T]](router.app.Context(context.Background()))
	sub := &subscription[T]{window: ui.Current(), apply: apply}
	s.mu.Lock()
	s.listeners[sub] = struct{}{}
	s.mu.Unlock()
	ui.OnCleanup(func() {
		s.mu.Lock()
		delete(s.listeners, sub)
		s.mu.Unlock()
		sub.apply = nil
	})
}

// Forward broadcasts one explicitly selected event type to all trusted
// webview windows after commit. Use only payloads safe for every such window.
func Forward[T any](target *mygo.Event[T]) laravel.Listener {
	return laravel.Listen(func(_ context.Context, value T) error { return target.Broadcast(value) })
}
