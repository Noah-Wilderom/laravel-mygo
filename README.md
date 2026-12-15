# Laravel MyGo

[![Go checks](https://github.com/Noah-Wilderom/laravel-mygo/actions/workflows/ci.yml/badge.svg)](https://github.com/Noah-Wilderom/laravel-mygo/actions/workflows/ci.yml) [![Go reference](https://pkg.go.dev/badge/github.com/Noah-Wilderom/laravel-mygo.svg)](https://pkg.go.dev/github.com/Noah-Wilderom/laravel-mygo)

Build desktop apps with [Laravel Go](https://laravel.com/go/docs) routes and [MyGo](https://github.com/egoist/mygo) windows. Choose native Go widgets or serve HTML to the system webview. Both run in one process without opening a listening port.

| Window | Entry point | Handler returns | Example |
| --- | --- | --- | --- |
| Native, GPU preferred | `desktop.Run` | Typed Go props and a view | [Greeting form](examples/greeting/main.go) |
| System webview | `desktop.RunWebView` | HTML, assets and HTTP responses | [HTML and fetch](examples/webview/main.go) |

```go
return desktop.Render(r, pages.Inbox, InboxProps{Messages: messages})
```

This community package borrows the page-and-props convention from Inertia. Go checks the page signature at compile time. The props stay in memory, so a page can take an ordinary Go struct without a serialization layer.

**[Quick start](#quick-start) · [Pages](#add-a-page) · [Forms](#forms-and-validation) · [Laravel services](#laravel-services) · [Webview](#webview) · [Testing](#testing-without-a-display) · [Live data and self-updates](docs/updates.md) · [Distribution](#rendering-and-distribution)**

## Quick start

Use Go 1.27.5 or newer. The current module targets Laravel Go v0.3.0 and MyGo v1.0.0-beta.13. On Linux, install GTK 4.14+ and run in a graphical session. The native UI does not require WebKitGTK.

Try the [complete greeting app](examples/greeting/main.go) without creating a project:

```sh
go run github.com/Noah-Wilderom/laravel-mygo/examples/greeting@latest
```

Click **Greet** with an empty field to see a validation error. Enter `Ada` and press Return. Laravel accepts the form, the page reloads and the heading becomes `Hello, Ada!`. The example keeps its greeting in memory until you quit.

To start a new project:

```sh
mkdir hello && cd hello
go mod init example.com/hello
go get github.com/Noah-Wilderom/laravel-mygo@latest
```

Save this as `main.go`:

```go
package main

import (
    "log"

    desktop "github.com/Noah-Wilderom/laravel-mygo"
    "github.com/egoist/mygo"
    "github.com/egoist/mygo/ui"
    laravel "go.laravel.com"
    "go.laravel.com/config"
    "go.laravel.com/routing"
    "go.laravel.com/web"
)

func main() {
    app, err := laravel.New(laravel.Options{
        Packages: []laravel.Package{desktop.Routes(routes)},
    })
    if err != nil {
        log.Fatal(err)
    }
    defer app.Close()
    if err := desktop.Run(app, "/", mygo.WindowOptions{Title: "Hello", Width: 500, Height: 340}); err != nil {
        log.Print(err)
    }
}

func routes(route *routing.Router, cfg *config.Config) {
    route.Get("/", func(r *web.Request) *web.Response {
        return desktop.Render(r, home, cfg.App.Name)
    }).Name("desktop.home")
}

func home(router *desktop.Router, name string) {
    ui.Text("Welcome to " + name)
}
```

Run `go mod tidy` and `go run .`. In an existing Laravel application, add `desktop.Routes(routes.Desktop)` to `bootstrap.Options().Packages`. Keep your existing web and API routes. Pass the booted application to `desktop.Run` on the main thread instead of starting a server. The caller closes the application after `Run` returns.

## Add a page

Register another GET inside `routes`:

```go
route.Get("/about", func(r *web.Request) *web.Response {
    return desktop.Render(r, about, laravel.Version)
}).Name("desktop.about")
```

Replace `home` and add `about` in the same file:

```go
func home(router *desktop.Router, name string) {
    ui.Column().Children(func() {
        ui.Text("Welcome to " + name)
        ui.Button("About").OnClick(func() { router.Visit("/about") })
    })
}

func about(router *desktop.Router, version string) {
    ui.Column().Children(func() {
        ui.Text("Laravel Go " + version)
        ui.Button("Home").OnClick(func() { router.Visit("/") })
    })
}
```

The package mounts the group under `/desktop`. Use `/about` in both your route definition and `Visit`, even though Laravel's route list shows `/desktop/about`. An ordinary HTTP request to the group gets a 404. The group uses Laravel's bare routes with private middleware, so browser sessions and CSRF middleware are not installed. Add authorization to handlers that access protected data.

Handlers run on a worker goroutine. Finish database queries there and pass the results to `Render`. The page function runs later on the UI thread. Do not retain `*web.Request` in a widget or mutate shared props after returning them.

## Forms and validation

Use the same input type in your native form and your Laravel handler. These excerpts come from the [greeting example](examples/greeting/main.go).

```go
type Greeting struct {
    Name string `json:"name"`
}

func (f *Greeting) Rules() validation.Rules {
    return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(50)))
}
```

Bind the native field to a draft. Read the signal in the click handler and pass the value, rather than the signal, to Laravel:

```go
name := router.Draft()
submit := func() { router.Submit("POST", "/greet", Greeting{Name: name.Peek()}) }
ui.TextInput(name).Placeholder("Your name").OnSubmit(submit).Disabled(router.Busy)
ui.PrimaryButton("Greet").OnClick(submit).Disabled(router.Busy)
ui.Text(router.Message)
```

`Submit` encodes the input as JSON. Validate it with `r.Validate[Greeting]()` and return `web.Fail(err)` on failure. After writing the change, return `web.NoContent()` to reload the active GET. A page reload replaces the widget tree, so keep any other state you need outside the page.

| Operation | Behavior |
| --- | --- |
| `router.Visit(path)` | Dispatches a GET. Its handler must return `desktop.Render`. |
| `router.Submit(method, path, input)` | Sends a mutation. Pass `nil` for an empty body. A second submission while busy is ignored. |
| `router.Draft()` | One text signal per path, retained across visits and validation errors. A successful POST clears it. Use MyGo signals for additional fields. |
| `router.Message()` | Shows Laravel's 422 summary or a request error. The previous page stays visible. Redirects and arbitrary JSON responses are unsupported. |
| `router.Busy()` | Reactive flag for disabling buttons and inputs while work is pending. |

## Laravel services

`desktop.Routes` adds routes to the app you boot. Keep your existing `laravel.Options`, including drivers, migrations, services, listeners, middleware, commands and other packages. Handlers receive the real Laravel request, so use it as the context for models, queries, validation, policies, cache, storage, mail and notifications. Outside requests, derive a context with `app.Context(ctx)`. A context does not grant a worker the identity of a logged-in user.

For [sessions](https://laravel.com/go/docs/session) and [authentication](https://laravel.com/go/docs/authentication), configure a stable `APP_KEY` per installation and opt into the web middleware group:

```go
Packages: []laravel.Package{desktop.Routes(routes.Desktop).WithSession()},
```

Start on a GET. Each native router retains its own cookies in memory and sends the encrypted XSRF token on subsequent requests. Laravel validates the token, rotates cookies and controls the session store. Closing the router loses its cookies. `desktop.Dispatch` always starts a fresh session. Install your `auth.Session[User]` middleware and user provider as described in the Laravel guide. Use `web.NoContent()` after a native action rather than redirecting to a browser page. See the [session isolation test](session_test.go).

Use Laravel's own CLI for migrations, generators, scheduling and queue workers. Starting a window does not run these commands or expose an HTTP or WebSocket server. Configure external drivers separately. A remote webhook, OAuth callback or another process cannot connect to the in-memory desktop router. Keep credentials for privileged services on a server you control, never in a distributed binary.

### Live data and self-updates

Register `desktop.Live[OrderShipped]()` in `Packages`, then call `desktop.On(router, func(e OrderShipped) { status.Set(e.Number) })` inside the page. Laravel dispatches events after commit. Navigating away removes the listener. Use `desktop.Forward` for explicitly selected webview events. [See the design and examples](docs/updates.md) for transaction boundaries, JavaScript and cross-process work.

For signed **application** updates, call `desktop.Updater.Init(updater.Options{})` before starting either window. It stays disabled without a configured feed and public key. `desktop.Updater.CheckAndInstall()` opens MyGo's interactive check. [Set up signing and publish an update](docs/updates.md#signed-releases-come-from-mygo).

## Webview

Use this mode for an HTML frontend. It requires WebKitGTK 6 on Linux, WKWebView on macOS or WebView2 on Windows. Try the [webview example](examples/webview/main.go):

```sh
go run github.com/Noah-Wilderom/laravel-mygo/examples/webview@latest
```

The initial Laravel route serves HTML. A JavaScript `fetch('/version')` then reads JSON from another Laravel route and displays the framework version. Both requests go through MyGo's frontend protocol.

In your own app, register ordinary Laravel routes instead of `desktop.Routes`. Start the window with a local path:

```go
return desktop.RunWebView(app, "/", mygo.WindowOptions{
    Title: "My application", Width: 1100, Height: 760,
})
```

`RunWebView` owns the `mygo` protocol until the event loop exits. It replaces MyGo's default frontend file handler. Serve your built JS, CSS and images through Laravel, use relative URLs and leave MyGo's `devUrl` unset so the initial page reaches Laravel. Only load content you trust in the application origin.

For React, use the [Inertia React starter](https://github.com/Noah-Wilderom/laravel-go-mygo-inertia) or register [Laravel's Inertia middleware](https://laravel.com/go/docs/inertia) and return Inertia responses from your web routes. This package supplies the window and request transport. It does not bundle React, build assets or emulate browser cookies. Verify authentication, redirects, session cookies and CSRF handling on each target engine before shipping. The [frontend origin differs by platform](https://github.com/egoist/mygo/blob/v1.0.0-beta.13/docs/frontend.md#how-pages-load).

## Testing without a display

```sh
git clone https://github.com/Noah-Wilderom/laravel-mygo.git
cd laravel-mygo
go test -race ./...
```

Import `github.com/Noah-Wilderom/laravel-mygo/desktoptest`. [`TestGreeting`](examples/greeting/main_test.go) mounts a real Laravel application in MyGo's `ui.NewTester`, submits invalid and valid input and checks the rendered text:

```go
t.Cleanup(func() { app.Close() })
w := desktoptest.Open(t, app, "/").AssertSee("Hello, world!")
w.Click("Greet").AssertSee("The name field is required.")
w.Type("Name", "Ada").Click("Greet").AssertSee("Hello, Ada!")
```

Each action waits for router work and advances a frame. `w.Settle()` drains UI callbacks after a synchronous event. Wait for any external producer separately. `w.View` exposes MyGo's keyboard, pointer and layout helpers. `w.AssertOpened(url)` checks an external link without opening a browser. For a handler-only check, `desktop.Dispatch(app, "GET", "/", nil)` returns a page function or an error without opening a window.

If you manage windows yourself, create one `desktop.New(app)` router per window. Call `router.Mount("/")` inside `ui.View`. After the event loop exits, call `router.Wait()` before closing Laravel. `desktop.Run` handles this for a single window.

### Run a real webview test

Use a separate `//go:build webview` test file. Give `TestMain` the same `func() error` that starts your application. `Eval` waits for the first document load and lets you await a DOM change or an Inertia event. Tests share the window, so do not run them in parallel.

```go
func TestMain(m *testing.M) { desktoptest.RunWebView(m, run) }

func TestTitle(t *testing.T) {
    if got := desktoptest.Eval(t, `return document.title;`); got != "Inbox" {
        t.Fatalf("unexpected title: %v", got)
    }
}
```

Run `go test -tags webview -count=1 .` in a graphical session. On headless Ubuntu with WebKitGTK 6, Xvfb and xauth, run `xvfb-run -a go test -tags webview -count=1 ./examples/webview` in this checkout. The [example](examples/webview/main_test.go) checks a real Laravel fetch and delivery of a typed event to JavaScript.

## Rendering and distribution

MyGo selects Metal on macOS, Direct3D 11 on Windows and Vulkan on supported Linux systems. For CPU rendering, set `MYGO_GPU=0` before launch. On Linux `MYGO_GPU=1` also permits software Vulkan, so it does not prove hardware acceleration. See [MyGo rendering](https://github.com/egoist/mygo/blob/v1.0.0-beta.13/docs/ui/rendering.md).

For packaging, add `mygo.json` to your application, then run:

```sh
go get -tool github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13
go tool mygo build
```

See [MyGo distribution](https://github.com/egoist/mygo/blob/v1.0.0-beta.13/docs/distribution.md) for installers and signing.

### Releasing this Go module

Run `goreleaser check` and `goreleaser release --snapshot --clean` locally with GoReleaser v2. A maintainer can then push a semantic version tag such as `v0.1.0`. The [release workflow](.github/workflows/release.yml) reruns lint, tests and vulnerability checks before publishing release notes and a versioned `go get` command. Prerelease tags produce prereleases. The tag identifies the Go module source, so there are no app binaries or installer keys in this workflow. Each consuming app owns its signed distribution.
