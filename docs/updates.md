# Live data and application updates

Keep application data and executable updates separate. An event can change the current view. Only MyGo's signed release mechanism may replace the installed app. Development reload (`go tool mygo dev`) is a third, development-only workflow.

## Live data comes from Laravel

**Decision:** use [Laravel events](https://laravel.com/go/docs/events) as the source of truth instead of introducing a second event loop, polling the database, or running a WebSocket server inside the app. A page can update a signal without losing input focus or reloading its entire widget tree.

1. Register `desktop.Live[OrderShipped]()` alongside `desktop.Routes` in `laravel.Options.Packages`. Registration creates one typed channel per application, not a process-wide event log.
2. Call `event.Dispatch(ctx, OrderShipped{...})` from a handler, job or service. `laravel.Listen` waits for a successful transaction commit. Pass the transaction context if the change belongs to a transaction.
3. Call `desktop.On(router, func(e OrderShipped) { ... })` inside the native page. Each mounted subscriber gets the event on its own UI thread. Leaving the page removes its subscription and invalidates pending callbacks. Treat event payloads as immutable.
4. To reach JavaScript, explicitly register `desktop.Forward` with a typed MyGo event in `Options.Listeners`. Forward only data safe for **every trusted window**. Nothing forwards database models, internal events or credentials automatically.

```go
type OrderShipped struct { Number string `json:"number"` }

// Native page
status := ui.NewSignal("Waiting for shipment")
desktop.On(router, func(e OrderShipped) { status.Set("Shipped: " + e.Number) })
ui.Text(status)

// In a webview application, declare the event once at package scope.
var shipped = mygo.NewEvent[OrderShipped]("order-shipped")
// In laravel.Options:
// Listeners: []laravel.Listener{desktop.Forward(shipped)},
```

In the webview, register a listener when mounting the component and dispose it when unmounting:

```js
const off = window.mygo.on('order-shipped', ({ number }) => {
    document.querySelector('#status').textContent = `Shipped: ${number}`;
});
// On unmount:
off();
```

Events are in-process, transient notifications. Read initial state in the GET handler. For another device or a queue worker in another process, use [Laravel broadcasting](https://laravel.com/go/docs/broadcasting) and an authenticated subscriber. Local dispatch alone cannot cross process boundaries.

## Signed releases come from MyGo

The [Wails v3 updater](https://github.com/wailsapp/wails/tree/master/v3/pkg/updater) separates setup, checking, download and relaunch. Here the trust settings belong to the build, while the app chooses the check interval and when to show the window. Use the same API in native and webview apps. No update feed, key or release is shared between starter installations.

1. Run `go tool mygo keygen` once per app. Back up the private key outside the repository. Do not print the key in logs.
2. Give your application a permanent identifier, set its version and add `updates` to `mygo.json`. Replace both placeholders:

```json
{
  "identifier": "com.example.orders",
  "version": "1.0.0",
  "updates": {
    "publicKey": "CONTENTS_OF_MYGO_UPDATE_PUB",
    "github": "owner/public-releases"
  }
}
```

For an HTTPS directory, replace `github` with `"url": "https://downloads.example.com/orders"`. The release feed cannot replace the public key compiled into the app.

3. Before `desktop.Run` or `desktop.RunWebView`, call `desktop.Updater.Init(updater.Options{Interval: 24 * time.Hour})` with `github.com/egoist/mygo/plugins/updater`. Use `DisableAutomaticChecks: true` for manual checks only. For a user action, call `desktop.Updater.CheckAndInstall()` from a button or use `updater.MenuItem()` after initialization. The native window handles release notes, progress, skipping, consent and relaunch. No second installer runs alongside it.
4. For each release, bump `version` and build with `MYGO_UPDATER_PRIVATE_KEY` supplied by your secret store. `go tool mygo build -upload` creates a GitHub draft. Review the signed archives and platform manifests before publishing. Test an upgrade from a previous signed build on each platform. Keep signing keys out of pull-request workflows.

For a custom UI, use `desktop.Updater.Check(ctx)` on a worker instead of starting the automatic plugin. A nil update and nil error means current. Show the version and release notes and obtain consent before calling `update.Install(ctx, progress)`. Only relaunch after a successful install. MyGo handles signature checks, staging and rollback. A failed or cancelled check must never trigger installation. Avoid concurrent checks from two UIs.

`desktop.Updater.Enabled()` is false in development, without a configured feed and key, or when the installation cannot be replaced. Use the OS package manager or store on managed installations. See [MyGo's release guide](https://github.com/egoist/mygo/blob/v1.0.0-beta.13/docs/updates.md) for signing, delta releases and rollback.
