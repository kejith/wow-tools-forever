package main

// Finding the game folder without editing settings.json: the folder of a running WoW: Forever, the usual install
// places on every drive, and a folder picker. The folder of the game is the one with Wow.exe, WTF and Interface;
// for WoW: Forever it is called _forever_ and lies next to the other clients inside "World of Warcraft".

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	wails "github.com/wailsapp/wails/v2/pkg/runtime"
)

// isWowDir is true for a folder that looks like the game's: it has the WTF folder or the game executable.
func isWowDir(dir string) bool {
	if dir == "" {
		return false
	}
	return exists(filepath.Join(dir, "WTF")) || exists(filepath.Join(dir, "Wow.exe")) || exists(filepath.Join(dir, "WoW.exe"))
}

// resolveWowDir turns what the user picked into the folder of the game: the folder itself, or the _forever_
// folder inside the "World of Warcraft" folder, or the parent when a subfolder of the game was picked. "" if
// the folder is none of those.
func resolveWowDir(picked string) string {
	if picked == "" {
		return ""
	}
	picked = filepath.Clean(picked)
	if isWowDir(picked) {
		return picked
	}
	if sub := filepath.Join(picked, "_forever_"); isWowDir(sub) {
		return sub
	}
	// A subfolder (Interface, WTF/Account, ...) of the game: go up while the name says so.
	for d := picked; filepath.Dir(d) != d; d = filepath.Dir(d) {
		if strings.EqualFold(filepath.Base(d), "_forever_") && isWowDir(d) {
			return d
		}
	}
	return ""
}

// installRoots are the places a WoW install usually is, on the drives the system has.
func installRoots() []string {
	var roots []string
	drive := func(letter byte) string {
		if runtime.GOOS == "windows" {
			return string(letter) + `:\`
		}
		return "/mnt/" + strings.ToLower(string(letter)) + "/"
	}
	for l := byte('C'); l <= 'H'; l++ {
		d := drive(l)
		if !exists(d) {
			continue
		}
		for _, rel := range []string{
			"Program Files (x86)/World of Warcraft", "Program Files/World of Warcraft",
			"World of Warcraft", "Games/World of Warcraft", "Spiele/World of Warcraft", "Blizzard/World of Warcraft",
			"Battle.net/World of Warcraft", "Games/Battle.net/World of Warcraft",
		} {
			roots = append(roots, filepath.Join(d, filepath.FromSlash(rel)))
		}
	}
	return roots
}

// detectWowDirs lists the game folders found on this machine, the one of a running game first. Only WoW: Forever
// (_forever_) counts: the other clients have other data.
func detectWowDirs() []string {
	seen := map[string]bool{}
	var found []string
	add := func(dir string) {
		dir = resolveWowDir(dir)
		key := strings.ToLower(dir)
		if dir == "" || seen[key] || !strings.EqualFold(filepath.Base(dir), "_forever_") {
			return
		}
		seen[key] = true
		found = append(found, dir)
	}
	for _, dir := range wowExeDirs() {
		add(dir)
	}
	var rest []string
	rest = append(rest, defaultWow())
	for _, root := range installRoots() {
		rest = append(rest, filepath.Join(root, "_forever_"))
	}
	for _, dir := range rest {
		add(dir)
	}
	return found
}

// adoptWowDir: when the folder of the settings is no game folder, the one that was found takes its place (if
// there is exactly one, or a game is running there). Answers whether the setting changed.
func (a *App) adoptWowDir() bool {
	if isWowDir(a.wowDir()) || os.Getenv("WOW_FOREVER_DIR") != "" {
		return false
	}
	found := detectWowDirs()
	if len(found) == 0 {
		return false
	}
	a.mu.Lock()
	a.settings["wowDir"] = found[0]
	a.saveSettingsLocked()
	a.applyLanguageLocked()
	a.mu.Unlock()
	return true
}

// DetectWowDirs lists the game folders the app found, for the setup help on the Connection page.
func (a *App) DetectWowDirs() []string {
	found := detectWowDirs()
	if found == nil {
		return []string{}
	}
	return found
}

// ChooseWowDir opens the folder picker and answers {ok, dir} or {error}: "cancelled" for a closed dialog.
func (a *App) ChooseWowDir() map[string]any {
	if a.ctx == nil {
		return map[string]any{"error": "no window"}
	}
	start := a.wowDir()
	if !exists(start) {
		start = filepath.Dir(start)
	}
	picked, err := wails.OpenDirectoryDialog(a.ctx, wails.OpenDialogOptions{
		Title:            t("Choose the folder of WoW: Forever (the one named _forever_)"),
		DefaultDirectory: start,
	})
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	if picked == "" {
		return map[string]any{"error": "cancelled"}
	}
	dir := resolveWowDir(picked)
	if dir == "" {
		return map[string]any{"error": t("This is not the folder of the game: it has no WTF folder and no Wow.exe. Pick the folder named _forever_.")}
	}
	a.SetSettings(map[string]any{"wowDir": dir})
	return map[string]any{"ok": true, "dir": dir}
}
