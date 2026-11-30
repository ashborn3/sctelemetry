// Package discover finds Star Citizen installs (one per channel: LIVE, PTU,
// EPTU, HOTFIX, ...) without user input.
package discover

import (
	"bufio"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Install is one channel directory, e.g. ...\StarCitizen\LIVE.
type Install struct {
	Channel string // directory name, e.g. "LIVE"
	Dir     string
	Exe     string // Bin64/StarCitizen.exe
	GameLog string // Game.log, may not exist
}

// EnvGameDir overrides the search: a StarCitizen root (containing LIVE, PTU,
// ...) or a single channel directory.
const EnvGameDir = "SCTEL_GAME_DIR"

// DefaultRoots returns the directories searched for channel subdirectories.
func DefaultRoots() []string {
	var roots []string
	if d := os.Getenv(EnvGameDir); d != "" {
		roots = append(roots, d)
	}
	const rsi = `Roberts Space Industries/StarCitizen`
	if runtime.GOOS == "windows" {
		for _, env := range []string{"ProgramFiles", "ProgramW6432"} {
			if p := os.Getenv(env); p != "" {
				roots = append(roots, filepath.Join(p, rsi))
			}
		}
		roots = append(roots, filepath.Join(`C:\Program Files`, rsi))
	} else {
		// WSL: the Windows drive, plus the ~/sc convention.
		roots = append(roots, filepath.Join("/mnt/c/Program Files", rsi))
		if home, err := os.UserHomeDir(); err == nil {
			roots = append(roots, filepath.Join(home, "sc"))
		}
	}
	return roots
}

// Find returns the installs under roots (DefaultRoots if none), deduplicated
// by resolved path and sorted by channel.
func Find(roots ...string) []Install {
	if len(roots) == 0 {
		roots = DefaultRoots()
	}
	seen := map[string]bool{}
	var out []Install
	add := func(dir string) {
		exe := filepath.Join(dir, "Bin64", "StarCitizen.exe")
		if fi, err := os.Stat(exe); err != nil || fi.IsDir() {
			return
		}
		key := exe
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			key = r
		}
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, Install{
			Channel: filepath.Base(dir),
			Dir:     dir,
			Exe:     exe,
			GameLog: filepath.Join(dir, "Game.log"),
		})
	}
	for _, root := range roots {
		add(root) // root may itself be a channel dir
		ents, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range ents {
			// Follow symlinked channel dirs too.
			if fi, err := os.Stat(filepath.Join(root, e.Name())); err == nil && fi.IsDir() {
				add(filepath.Join(root, e.Name()))
			}
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Channel < out[b].Channel })
	return out
}

// LogInfo is build information from the header of Game.log.
type LogInfo struct {
	Branch      string // "sc-alpha-4.10.0"
	FileVersion string // "4.10.201.48085"
}

// ReadLogInfo reads Branch and FileVersion from a Game.log header. Fields not
// found are left empty. The log reflects the last launch, which may be an
// older build than the exe on disk; compare FileVersion before trusting Branch.
func ReadLogInfo(path string) (LogInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return LogInfo{}, err
	}
	defer f.Close()
	var li LogInfo
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for n := 0; sc.Scan() && n < 400; n++ {
		line := sc.Text()
		if i := strings.Index(line, "> "); i >= 0 {
			line = line[i+2:]
		}
		if v, ok := strings.CutPrefix(line, "Branch: "); ok && li.Branch == "" {
			li.Branch = strings.TrimSpace(v)
		}
		if v, ok := strings.CutPrefix(line, "FileVersion: "); ok && li.FileVersion == "" {
			li.FileVersion = strings.TrimSpace(v)
		}
		if li.Branch != "" && li.FileVersion != "" {
			break
		}
	}
	return li, sc.Err()
}
