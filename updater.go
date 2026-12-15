package desktop

import (
	"errors"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

// Updater shares MyGo's signed release feed across native and webview windows.
// Use Init for MyGo's interactive installer or Check for your own update UI.
var Updater = &appUpdater{UpdaterModule: mygo.Updater}

type appUpdater struct {
	*mygo.UpdaterModule
	mu          sync.Mutex
	initialized bool
}

// Init enables the native update window. Call once before starting MyGo.
// Development and externally managed installations do not contact a feed.
func (u *appUpdater) Init(options updater.Options) (err error) {
	if options.Interval < 0 {
		return errors.New("update check interval cannot be negative")
	}
	if !u.Enabled() {
		return nil
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.initialized {
		return errors.New("updater already initialized")
	}
	// MyGo reports plugin registration errors by panicking with the error.
	defer func() {
		if failure := recover(); failure != nil {
			if e, ok := failure.(error); ok {
				err = e
				return
			}
			panic(failure)
		}
	}()
	mygo.Use(updater.New(options))
	u.initialized = true
	return nil
}

// CheckAndInstall opens the native flow. Users decide whether to install and restart.
func (u *appUpdater) CheckAndInstall() error {
	if !u.Enabled() {
		return mygo.ErrUpdatesDisabled
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.initialized {
		return errors.New("call desktop.Updater.Init before checking for updates")
	}
	updater.CheckForUpdates()
	return nil
}
