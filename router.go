// Package desktop connects Laravel handlers to native MyGo views without a listener.
package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/cookie"
	"go.laravel.com/web"
)

type outlet struct{}
type Page func()

// IsNative identifies an in-process visit. HTTP headers cannot opt into it.
func IsNative(r *web.Request) bool { return r.Value(outlet{}) != nil }

// Render captures typed props on the request thread. Only the UI thread builds widgets.
func Render[T any](view func(T), props T) *web.Response {
	return web.NoContent().Then(func(r *web.Request, res *web.Response) error {
		if page, ok := r.Value(outlet{}).(*Page); ok {
			*page = func() { view(props) }
		} else {
			res.Status = http.StatusNotFound
		}
		return nil
	})
}

var windows sync.Map // *ui.Context -> *Router, removed when the root unmounts

// Current returns the navigation and form state of the calling MyGo view.
func Current() *Router {
	router, ok := windows.Load(ui.Current())
	if !ok {
		panic("desktop.Current called outside a mounted desktop window")
	}
	return router.(*Router)
}

// Router owns navigation and form state for one native window.
type Router struct {
	ctx     context.Context
	handler http.Handler
	cookies *cookiejar.Jar
	workers sync.WaitGroup
	page    *ui.Signal[*Page]
	busy    *ui.Signal[bool]
	message *ui.Signal[string]
	path    string
	drafts  map[string]*ui.Signal[string]
}

func New(app *laravel.App) *Router {
	return NewWithHandler(app.Context(context.Background()), app)
}

// NewWithHandler lets a Laravel test client serve window requests with its own fakes and identity.
func NewWithHandler(ctx context.Context, handler http.Handler) *Router {
	jar, _ := cookiejar.New(nil)
	return &Router{ctx: ctx, handler: handler, cookies: jar}
}
func (router *Router) Wait()           { router.workers.Wait() }
func (router *Router) Busy() bool      { return router.busy.Get() }
func (router *Router) Message() string { return router.message.Get() }

func (router *Router) Mount(path string) {
	window := ui.Current()
	windows.Store(window, router)
	ui.OnCleanup(func() { windows.Delete(window) })
	router.drafts = make(map[string]*ui.Signal[string])
	router.page = ui.NewSignal[*Page](nil)
	router.busy = ui.NewSignal(true)
	router.message = ui.NewSignal("")
	ui.Dynamic(func() {
		if page := router.page.Get(); page != nil {
			(*page)()
			return
		}
		if router.Busy() {
			ui.Text("Loading…")
			return
		}
		ui.Text(router.Message())
		ui.Button("Retry").OnClick(func() { router.Visit(path) })
	})
	router.request(http.MethodGet, path, nil)
}

func (router *Router) Visit(path string) { router.Submit(http.MethodGet, path, nil) }

// Draft preserves a page's text across visits and unrelated actions until its POST succeeds.
func (router *Router) Draft() *ui.Signal[string] {
	if router.drafts[router.path] == nil {
		router.drafts[router.path] = ui.NewSignal("")
	}
	return router.drafts[router.path]
}

// Submit serializes actions per window. A successful mutation reloads the current page.
func (router *Router) Submit(method, path string, input any) {
	if router.busy.Peek() {
		return
	}
	router.busy.Set(true)
	router.message.Set("")
	router.request(method, path, input)
}

func (router *Router) request(method, path string, input any) {
	window := ui.Current()
	current := router.path
	router.workers.Go(func() {
		page, path, err := router.dispatch(method, path, input)
		created := method == http.MethodPost && err == nil
		if err == nil && page == nil && method != http.MethodGet {
			page, path, err = router.dispatch(http.MethodGet, current, nil)
			if err != nil {
				err = fmt.Errorf("Saved, but refresh failed: %w", err)
			}
		}
		window.Post(func() {
			router.busy.Set(false)
			if draft := router.drafts[current]; created && draft != nil {
				draft.Set("")
			}
			if err != nil {
				router.message.Set(err.Error())
				return
			}
			router.path = path
			router.page.Set(&page)
		})
	})
}

// Dispatch runs the real middleware and validation stack in memory.
func Dispatch(app *laravel.App, method, path string, input any) (Page, error) {
	page, _, err := New(app).dispatch(method, path, input)
	return page, err
}

func (router *Router) dispatch(method, path string, input any) (Page, string, error) {
	base, err := url.Parse(config.From(router.ctx).App.URL)
	if err != nil {
		return nil, "", err
	}
	if !strings.HasPrefix(path, "/") {
		return nil, "", errors.New("expected a local path")
	}
	for range 10 {
		target, err := base.Parse(path)
		if err != nil || target.Scheme != base.Scheme || target.Host != base.Host || target.User != nil || strings.HasPrefix(path, "//") || strings.Contains(target.Path, `\`) {
			return nil, "", errors.New("refusing non-local navigation")
		}
		var page Page
		rec, err := router.send(method, target, input, &page)
		if err != nil {
			return nil, "", err
		}
		switch rec.Code {
		case 301, 302, 303, 307, 308:
			path = rec.Header().Get("Location")
			if path == "" {
				return nil, "", errors.New("missing redirect target")
			}
			base = target
			if rec.Code <= 303 {
				method, input = http.MethodGet, nil
			}
			continue
		case http.StatusNoContent:
			if method == http.MethodGet && page == nil {
				return nil, "", fmt.Errorf("no native page returned for %s", path)
			}
			return page, target.RequestURI(), nil
		case http.StatusUnprocessableEntity:
			var problem struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(rec.Body.Bytes(), &problem) == nil && problem.Message != "" {
				return nil, "", errors.New(problem.Message)
			}
		}
		return nil, "", fmt.Errorf("request failed (%d) for %s", rec.Code, target.Path)
	}
	return nil, "", errors.New("too many redirects")
}

func (router *Router) send(method string, target *url.URL, input any, page *Page) (*httptest.ResponseRecorder, error) {
	var body bytes.Buffer
	if input != nil {
		if err := json.NewEncoder(&body).Encode(input); err != nil {
			return nil, err
		}
	}
	ctx := context.WithValue(context.Background(), outlet{}, page)
	req, err := http.NewRequestWithContext(ctx, method, target.String(), &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	for _, c := range router.cookies.Cookies(req.URL) {
		req.AddCookie(c)
		if c.Name == "XSRF-TOKEN" {
			req.Header.Set("X-XSRF-TOKEN", cookie.Unescape(c.Value))
		}
	}
	rec := httptest.NewRecorder()
	router.handler.ServeHTTP(rec, req)
	router.cookies.SetCookies(req.URL, rec.Result().Cookies())
	return rec, nil
}
