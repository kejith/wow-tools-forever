package main

// Addons that are installed follow the releases without a click: at the start and every few hours the app installs
// a newer release of an addon it already put into the game, while the game is closed (a running game keeps the old
// files until /reload anyway, and an update under its feet only confuses). A first install stays the user's decision, a
// local checkout (a developer's) is never touched, and settings.autoUpdateAddons = false switches the whole thing off.

import (
	"time"

	wails "github.com/wailsapp/wails/v2/pkg/runtime"
)

const addonUpdateEvery = 3 * time.Hour

func (a *App) autoUpdateAddons() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings["autoUpdateAddons"] != false
}

// updateAddonsOnce installs the newer releases of the installed addons; it answers the keys it updated.
func (a *App) updateAddonsOnce() []string {
	if !a.autoUpdateAddons() || a.capture || !isWowDir(a.wowDir()) {
		return nil
	}
	if run := wowRunning(); run["running"] {
		return nil
	}
	var done []string
	for key := range addons {
		opts := a.addonOpts(false)
		info, err := addonInfo(a.wowDir(), key, opts)
		if err != nil || !info.Installed || info.UpToDate || info.Ahead || info.Source == nil || info.Source.Kind != "release" {
			continue
		}
		if _, err := installAddon(a.wowDir(), key, opts); err == nil {
			done = append(done, key)
		}
	}
	if len(done) > 0 {
		a.syncGameData(a.sendsToGame())
		if a.ctx != nil {
			wails.EventsEmit(a.ctx, "addons-updated", done)
		}
	}
	return done
}

func (a *App) startAddonUpdates() {
	go func() {
		time.Sleep(20 * time.Second) // after the start's own work
		for {
			a.updateAddonsOnce()
			var done <-chan struct{}
			if a.ctx != nil {
				done = a.ctx.Done()
			}
			select {
			case <-done:
				return
			case <-time.After(addonUpdateEvery):
			}
		}
	}()
}
