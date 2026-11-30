package discover

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFind(t *testing.T) {
	root := t.TempDir()
	for _, ch := range []string{"LIVE", "PTU"} {
		bin := filepath.Join(root, ch, "Bin64")
		os.MkdirAll(bin, 0o755)
		os.WriteFile(filepath.Join(bin, "StarCitizen.exe"), []byte("x"), 0o644)
	}
	os.MkdirAll(filepath.Join(root, "USER"), 0o755) // not an install
	// A symlink to LIVE must not produce a duplicate.
	other := t.TempDir()
	os.Symlink(filepath.Join(root, "LIVE"), filepath.Join(other, "LIVE"))

	got := Find(root, other)
	if len(got) != 2 || got[0].Channel != "LIVE" || got[1].Channel != "PTU" {
		t.Fatalf("got %+v", got)
	}
	// A channel dir passed directly as a root.
	if got := Find(filepath.Join(root, "PTU")); len(got) != 1 || got[0].Channel != "PTU" {
		t.Fatalf("direct channel dir: %+v", got)
	}
}

func TestReadLogInfo(t *testing.T) {
	p := filepath.Join(t.TempDir(), "Game.log")
	os.WriteFile(p, []byte(`<2026-11-30T14:46:16.112Z> Log started
<2026-11-30T14:46:16.112Z> FileVersion: 4.10.201.48085
<2026-11-30T14:46:16.112Z> ProductVersion: 4.10.201.48085
<2026-11-30T14:46:17.503Z> Branch: sc-alpha-4.10.0
`), 0o644)
	li, err := ReadLogInfo(p)
	if err != nil || li.Branch != "sc-alpha-4.10.0" || li.FileVersion != "4.10.201.48085" {
		t.Fatalf("got %+v, %v", li, err)
	}
}
