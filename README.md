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

**[Quick start](#quick-start) · [Add a page](#add-a-page) · [Forms](#forms-and-validation) · [Webview](#webview) · [Testing](#testing-without-a-display) · [Rendering](#rendering-and-distribution)**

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

For React, register [Laravel's Inertia middleware](https://laravel.com/go/docs/inertia) and return Inertia responses from your web routes. This package supplies the window and request transport. It does not bundle React, build assets or emulate browser cookies. Verify authentication, redirects, session cookies and CSRF handling on each target engine before shipping. The [frontend origin differs by platform](https://github.com/egoist/mygo/blob/v1.0.0-beta.13/docs/frontend.md#how-pages-load).

## Testing without a display

```sh
git clone https://github.com/Noah-Wilderom/laravel-mygo.git
cd laravel-mygo
go test -race ./...
```

[`TestGreeting`](examples/greeting/main_test.go) mounts a real Laravel application in MyGo's `ui.NewTester`, submits invalid and valid input and checks the rendered text. For a handler-only check, `desktop.Dispatch(app, "GET", "/", nil)` returns a page function or an error without opening a window.

If you manage windows yourself, create one `desktop.New(app)` router per window. Call `router.Mount("/")` inside `ui.View`. After the event loop exits, call `router.Wait()` before closing Laravel. `desktop.Run` handles this for a single window.

## Rendering and distribution

MyGo selects Metal on macOS, Direct3D 11 on Windows and Vulkan on supported Linux systems. For CPU rendering, set `MYGO_GPU=0` before launch. On Linux `MYGO_GPU=1` also permits software Vulkan, so it does not prove hardware acceleration. See [MyGo rendering](https://github.com/egoist/mygo/blob/v1.0.0-beta.13/docs/ui/rendering.md).

For packaging, add `mygo.json` to your application, then run:

```sh
go get -tool github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13
go tool mygo build
```

See [MyGo distribution](https://github.com/egoist/mygo/blob/v1.0.0-beta.13/docs/distribution.md) for installers and signing.
