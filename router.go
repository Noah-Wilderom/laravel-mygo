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
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/cookie"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

const prefix = "/desktop"

// Routes is a Laravel package. Only its own routes require an in-process visit.
type Routes func(*routing.Router, *config.Config)

func (routes Routes) Register(app *laravel.Registrar) error {
	app.Bare(routes.mount)
	return nil
}

func (routes Routes) mount(root *routing.Router, cfg *config.Config) {
	routes(root.Prefix(prefix).Middleware(web.MiddlewareFunc(localOnly)), cfg)
}

// WithSession uses Laravel's web middleware, including session and CSRF protection.
func (routes Routes) WithSession() laravel.Package { return sessionRoutes{routes} }

type sessionRoutes struct{ Routes }

func (routes sessionRoutes) Register(app *laravel.Registrar) error {
	app.Web(routes.mount)
	return nil
}

type outlet struct{}
type Page func(*Router)

func localOnly(r *web.Request, next web.Next) *web.Response {
	if r.Value(outlet{}) == nil {
		return web.Abort(404)
	}
	return next(r)
}

// Render captures typed props on the request thread. Only the UI thread builds widgets.
func Render[T any](r *web.Request, view func(*Router, T), props T) *web.Response {
	page, ok := r.Value(outlet{}).(*Page)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	*page = func(router *Router) { view(router, props) }
	return web.NoContent()
}

// Router owns navigation and form state for one native window.
type Router struct {
	app     *laravel.App
	cookies *cookiejar.Jar
	workers sync.WaitGroup
	page    *ui.Signal[*Page]
	busy    *ui.Signal[bool]
	message *ui.Signal[string]
	path    string
	drafts  map[string]*ui.Signal[string]
}

func New(app *laravel.App) *Router {
	jar, _ := cookiejar.New(nil)
	return &Router{app: app, cookies: jar}
}
func (router *Router) Wait()           { router.workers.Wait() }
func (router *Router) Busy() bool      { return router.busy.Get() }
func (router *Router) Message() string { return router.message.Get() }

func (router *Router) Mount(path string) {
	router.drafts = make(map[string]*ui.Signal[string])
	router.page = ui.NewSignal[*Page](nil)
	router.busy = ui.NewSignal(true)
	router.message = ui.NewSignal("")
	ui.Dynamic(func() {
		if page := router.page.Get(); page != nil {
			(*page)(router)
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
		page, err := router.dispatch(method, path, input)
		created := method == http.MethodPost && err == nil
		if err == nil && page == nil && method != http.MethodGet {
			path = current
			page, err = router.dispatch(http.MethodGet, path, nil)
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
	return New(app).dispatch(method, path, input)
}

func (router *Router) dispatch(method, path string, input any) (Page, error) {
	if !strings.HasPrefix(path, "/") {
		return nil, errors.New("desktop paths must start with /")
	}
	var page Page
	var body bytes.Buffer
	if input != nil {
		if err := json.NewEncoder(&body).Encode(input); err != nil {
			return nil, err
		}
	}
	ctx := context.WithValue(context.Background(), outlet{}, &page)
	base := strings.TrimRight(router.app.Config().App.URL, "/")
	req, err := http.NewRequestWithContext(ctx, method, base+prefix+path, &body)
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
	router.app.ServeHTTP(rec, req)
	router.cookies.SetCookies(req.URL, rec.Result().Cookies())
	if rec.Code == http.StatusUnprocessableEntity {
		var problem struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(rec.Body.Bytes(), &problem) == nil && problem.Message != "" {
			return nil, errors.New(problem.Message)
		}
	}
	if rec.Code != http.StatusNoContent {
		return nil, fmt.Errorf("Request failed (%d). Please try again.", rec.Code)
	}
	if method == http.MethodGet && page == nil {
		return nil, fmt.Errorf("No page returned for %s", path)
	}
	return page, nil
}
