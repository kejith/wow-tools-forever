package main

// Lists in the game: the WoWToolsForever addon shows the app's results in the game (a window with the lists, Auctionator
// shopping lists, tooltip lines and vendor hints; the bridge command ingame). The bridge computes them for
// every character and writes AppData.lua into the installed addon, which the client loads on the next
// /reload. That happens at the start, whenever the game has saved (the watcher) and after an addon install,
// unless settings.sendToGame is false; the file is only rewritten when its content changed. One run at a time.

import (
	"encoding/json"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type gameRun struct {
	done   chan struct{}
	result any
}

type gameSync struct {
	mu           sync.Mutex
	last         *gameRun // latest completed or active run
	running      bool
	pending      *gameRun // at most one coalesced queued run
	pendingWrite bool
}

func (a *App) sendsToGame() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings["sendToGame"] != false
}

// syncGameData schedules a run of the bridge command ingame (with --write when write is true) and returns it.
// Multiple triggers while a run is already in progress coalesce into a single follow-up run (OR-ing write).
func (a *App) syncGameData(write bool) *gameRun {
	a.game.mu.Lock()
	if a.game.running {
		if a.game.pending == nil {
			a.game.pending = &gameRun{done: make(chan struct{})}
			a.game.pendingWrite = write
		} else if write {
			a.game.pendingWrite = true
		}
		run := a.game.pending
		a.game.last = run
		a.game.mu.Unlock()
		return run
	}
	run := &gameRun{done: make(chan struct{})}
	a.game.running = true
	a.game.last = run
	a.game.mu.Unlock()

	go a.drainGameData(run, write)
	return run
}

func (a *App) drainGameData(run *gameRun, write bool) {
	for {
		answer := a.runBridge("ingame", map[string]any{"write": write})
		result := map[string]any{}
		switch v := answer.(type) {
		case json.RawMessage:
			if err := json.Unmarshal(v, &result); err != nil {
				result = errorAnswer(err.Error())
			}
		case map[string]any:
			result = v
		}
		result["automatic"] = a.sendsToGame()
		run.result = result
		close(run.done)
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "game-data", result)
		}

		a.game.mu.Lock()
		if a.game.pending == nil {
			a.game.running = false
			a.game.mu.Unlock()
			return
		}
		run = a.game.pending
		write = a.game.pendingWrite
		a.game.pending = nil
		a.game.pendingWrite = false
		a.game.mu.Unlock()
	}
}

// gameData is the last sync, or the one that is running; the first call starts one.
func (a *App) gameData() any {
	a.game.mu.Lock()
	run := a.game.last
	a.game.mu.Unlock()
	if run == nil {
		run = a.syncGameData(a.sendsToGame())
	}
	<-run.done
	return run.result
}
