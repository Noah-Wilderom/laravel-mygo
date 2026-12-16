# Laravel MyGo

[![Go checks](https://github.com/Noah-Wilderom/laravel-mygo/actions/workflows/ci.yml/badge.svg)](https://github.com/Noah-Wilderom/laravel-mygo/actions/workflows/ci.yml) [![Go reference](https://pkg.go.dev/badge/github.com/Noah-Wilderom/laravel-mygo.svg)](https://pkg.go.dev/github.com/Noah-Wilderom/laravel-mygo)

Add a [MyGo](https://github.com/egoist/mygo) window to an existing [Laravel Go](https://laravel.com/go/docs) application. Laravel still owns the route, middleware, validation, session and database. The window sends requests to the application in memory, without starting a server.

| Presentation | Return from your handler | Example |
| --- | --- | --- |
| Native Go widgets | `desktop.Render(pages.Inbox, messages)` | [Greeting form](examples/greeting/main.go) |
| System webview | Ordinary HTML or Laravel Inertia responses | [HTML and fetch](examples/webview/main.go) |

Native pages are Go functions. Go checks the props at compile time. No Inertia client, JavaScript runtime, page registry or JSON conversion sits between a handler and its native view.

## Install in the Laravel Go starter

Use Go 1.27.5 or newer. This version targets Laravel Go v0.3.0 and MyGo v1.0.0-beta.13. Linux needs GTK 4.14+ and a graphical session. Run these commands at the root of your Laravel Go project:

```sh
go get github.com/Noah-Wilderom/laravel-mygo@latest
go get -tool github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13
```

Import `desktop "github.com/Noah-Wilderom/laravel-mygo"` in `bootstrap/app.go`. Add this to `laravel.Options`, or append `desktop.Commands{}` to your existing packages:

```go
Packages: []laravel.Package{desktop.Commands{}},
```

Run `go run . mygo:install`. It creates `mygo.json`, `cmd/mygo/main.go` and `resources/ui/pages/welcome.go`, skipping existing files. The generated entry calls `desktop.Launch(bootstrap.Options())`. Laravel's own `main.go` stays in charge of its CLI and web server.

Use the existing `GET /` in `routes/web.go`. Here's the complete `handlers/welcome/welcome.go` for the stock `app` module:

```go
package welcome

import (
    desktop "github.com/Noah-Wilderom/laravel-mygo"
    laravel "go.laravel.com"
    "go.laravel.com/inertia"
    "go.laravel.com/web"

    "app/resources/ui/pages"
)

func Show(r *web.Request) *web.Response {
    if desktop.IsNative(r) {
        return desktop.Render(pages.Welcome, "Welcome to Laravel Go " + laravel.Version)
    }
    return inertia.Render("Welcome", inertia.Props{"laravelVersion": laravel.Version})
}
```

For a native-only page, return `desktop.Render` directly. An ordinary HTTP request to that response gets 404. **This is a presentation choice, not access control.** Authorize actions in Laravel, especially mutations that the web server can also receive.

Run `go mod tidy`, then `go run . mygo:dev`. The Laravel CLI equivalents are `laravel mygo:install`, `laravel mygo:dev` and `laravel mygo:build`. Complete normal Laravel setup first: generate `APP_KEY` and migrate if your session driver uses a database. Use `go run ./cmd/mygo` for a single development launch without watching files.

For a local database owned by the installation, use `desktop.Launch(bootstrap.Options(), desktop.Migrate)` in `cmd/mygo/main.go`. Laravel runs `migrate --force` before the first window opens on every launch. It skips applied migrations and returns an error if a migration fails. For a shared server database, leave this off and migrate during deployment.

## Add a page

Register `route.Get("/about", about.Show)` in `routes/web.go`. Return `desktop.Render(pages.About, laravel.Version)` from `about.Show`. In `resources/ui/pages/about.go`:

```go
package pages

import (
    desktop "github.com/Noah-Wilderom/laravel-mygo"
    "github.com/egoist/mygo/ui"
)

func About(version string) {
    ui.Column().Children(func() {
        ui.Text("Laravel Go " + version)
        ui.Button("Home").OnClick(func() { desktop.Current().Visit("/") })
    })
}
```

The handler runs on a worker. Finish queries there and pass data to `Render`. The view runs on the UI thread. Don't retain the request in widgets or mutate props after returning them. `desktop.Current()` is scoped to the mounted MyGo window; call it inside a view or its event handlers.

## Forms and validation

Use the same Go input type on both sides. In the [working example](examples/greeting/main.go), the handler calls `r.Validate[Greeting]()` and returns `web.Fail(err)` for invalid input. The page binds Laravel's validation message to a label:

```go
router := desktop.Current()
name := router.Draft()
submit := func() { router.Submit("POST", "/greet", Greeting{Name: name.Peek()}) }
ui.TextInput(name).Placeholder("Your name").OnSubmit(submit).Disabled(router.Busy)
ui.PrimaryButton("Greet").OnClick(submit).Disabled(router.Busy)
ui.Text(router.Message)
```

`Submit` sends JSON and ignores duplicate actions while busy. A 422 keeps the mounted page and displays the validation summary through `Message`. Return `web.NoContent()` to reload the current page, `web.Redirect("/orders")` to navigate, or `desktop.Render` for a new page. Redirects must stay on the application origin. A successful POST clears the single draft signal for that path. Use MyGo signals for additional fields.

For sessions, use Laravel's web routes. Start with a GET. Each window keeps its own cookie jar and sends Laravel's XSRF token on subsequent requests. Closing a window discards its cookies. See the [session and redirect tests](session_test.go). Use Laravel's normal CLI to run migrations, queue workers and scheduled commands. A native window does not start these processes.

## Test with the Laravel client

Import `github.com/Noah-Wilderom/laravel-mygo/desktoptest` alongside your application's `tests` package. `Visit` uses the existing Laravel test client, including its database transaction, fakes and `ActingAs` context:

```go
func TestWelcome(t *testing.T) {
    client := tests.New(t)
    desktoptest.Visit(t, client, "/").AssertSee("Welcome to Laravel Go " + laravel.Version)
}
```

For a booted `*laravel.App`, use `desktoptest.Open(t, app, "/")`. Both helpers drive real MyGo widgets without a display. [TestGreeting](examples/greeting/main_test.go) exercises the full form:

```go
w := desktoptest.Open(t, app, "/").AssertSee("Hello, world!")
w.Click("Greet").AssertSee("The name field is required.")
w.Type("Name", "Ada").Click("Greet").AssertSee("Hello, Ada!")
```

Actions wait for requests and advance the UI frame. `w.Settle()` drains posted callbacks, `w.AssertOpened(url)` checks external links and `w.View` exposes MyGo's tester. These checks don't test OS graphics or packaging.

## Webview

Use `desktop.RunWebView(app, "/", mygo.WindowOptions{Width: 1100, Height: 760})` on the main thread with a booted Laravel app. Close the app after the event loop returns. The private `mygo` protocol serves Laravel HTML, JS and CSS. Use relative URLs and leave MyGo's `devUrl` unset. Only load content you trust. Verify cookies and authentication on each [platform origin](https://github.com/egoist/mygo/blob/v1.0.0-beta.13/docs/frontend.md#how-pages-load).

This mode uses WebKitGTK 6 on Linux, WKWebView on macOS or WebView2 on Windows. See the [React starter](https://github.com/Noah-Wilderom/laravel-go-mygo-inertia). To test a real webview, put `func TestMain(m *testing.M) { desktoptest.RunWebView(m, run) }` in a `//go:build webview` test file, where `run` starts the window and returns an error. Use `desktoptest.Eval(t, "return document.title;")` for DOM assertions. Run `go test -tags webview -count=1 ./examples/webview` in this repository. The [test](examples/webview/main_test.go) verifies both a Laravel fetch and a typed event.

## Live data and signed updates

Add `desktop.Live[OrderShipped]()` to `Packages`, then subscribe with `desktop.On(func(e OrderShipped) { status.Set(e.Number) })` in a mounted view. Laravel delivers committed events in this process. `desktop.Forward` opts selected events into webview delivery. [Live data and signed releases](docs/updates.md) covers cleanup, cross-process boundaries and signing.

## Build and distribute

Set a permanent identifier and version in `mygo.json`. Run `go run . mygo:build` to package the current platform into `dist/`. MyGo prefers Metal on macOS, Direct3D 11 on Windows and Vulkan on supported Linux systems. `MYGO_GPU=0` selects CPU rendering. On Linux `MYGO_GPU=1` also allows software Vulkan. See [rendering](https://github.com/egoist/mygo/blob/v1.0.0-beta.13/docs/ui/rendering.md) and [distribution](https://github.com/egoist/mygo/blob/v1.0.0-beta.13/docs/distribution.md).

By default `Launch` reads packaged configuration from MyGo's user-data directory and the process environment. Without `APP_KEY`, it creates a private `app.key` there for later launches. Preserve it when updating. Explicit Laravel `Options.Env` or `Options.Config` take precedence. Never bundle production secrets. `Launch` initializes the signed updater automatically. For custom windows, initialize the updater yourself and call `desktop.Run` or `desktop.RunWebView`.

### Release this Go module

Run `go test -race ./...`, `goreleaser check` and `goreleaser release --snapshot --clean` with GoReleaser v2. A semantic version tag triggers the [release workflow](.github/workflows/release.yml), which runs checks before publishing module release notes. Each consuming app owns its installers and signing keys.
