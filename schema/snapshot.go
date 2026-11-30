package schema

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"
)

// Bundled snapshots live in snapshots/<build>/, one per game build, where
// <build> is the exe FileVersion. Each branch of the repo carries the
// snapshots for its channel (main = LIVE, ptu = PTU, ...); merging a channel
// branch into main brings its snapshot along.
//
//go:embed snapshots
var snapshotFS embed.FS

// File names inside a schema directory.
const (
	FileBinpb     = "descriptors.binpb"
	FileJSON      = "descriptors.json"
	FileCondensed = "schema.json"
	FileProto     = "schema.proto.txt"
	FileMeta      = "meta.json"
)

// Meta describes where a schema came from.
type Meta struct {
	Build      string `json:"build"`               // exe FileVersion, e.g. "4.10.201.48085"
	Branch     string `json:"branch,omitempty"`    // Game.log "Branch:", e.g. "sc-alpha-4.10.0"
	Channel    string `json:"channel,omitempty"`   // install dir at extraction, e.g. "LIVE"
	SchemaHash string `json:"schema_hash"`         // Schema.Hash
	Extracted  string `json:"extracted,omitempty"` // date, YYYY-MM-DD
}

// ErrNoSnapshot means no bundled snapshot matched.
var ErrNoSnapshot = errors.New("schema: no bundled snapshot")

// Snapshots lists the bundled snapshots, oldest build first.
func Snapshots() ([]Meta, error) {
	ents, err := fs.ReadDir(snapshotFS, "snapshots")
	if err != nil {
		return nil, err
	}
	var out []Meta
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		b, err := fs.ReadFile(snapshotFS, path.Join("snapshots", e.Name(), FileMeta))
		if err != nil {
			return nil, err
		}
		var m Meta
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("schema: snapshot %s meta: %w", e.Name(), err)
		}
		out = append(out, m)
	}
	sort.Slice(out, func(a, b int) bool { return CompareBuilds(out[a].Build, out[b].Build) < 0 })
	return out, nil
}

// LoadSnapshot loads the bundled snapshot for an exact build.
func LoadSnapshot(build string) (*Schema, Meta, error) {
	return load(snapshotFS, path.Join("snapshots", build))
}

// Select picks a bundled snapshot for a build: the exact match if present,
// otherwise the newest snapshot (exact=false; callers should warn and suggest
// extracting a fresh schema). An empty build selects the newest.
func Select(build string) (s *Schema, m Meta, exact bool, err error) {
	metas, err := Snapshots()
	if err != nil {
		return nil, Meta{}, false, err
	}
	if len(metas) == 0 {
		return nil, Meta{}, false, ErrNoSnapshot
	}
	for _, mm := range metas {
		if mm.Build == build {
			s, m, err = LoadSnapshot(build)
			return s, m, true, err
		}
	}
	s, m, err = LoadSnapshot(metas[len(metas)-1].Build)
	return s, m, false, err
}

// LoadDir loads a schema directory written by WriteDir (e.g. a user's own
// extraction). meta.json is optional.
func LoadDir(dir string) (*Schema, Meta, error) {
	return load(os.DirFS(dir), ".")
}

func load(fsys fs.FS, dir string) (*Schema, Meta, error) {
	b, err := fs.ReadFile(fsys, path.Join(dir, FileBinpb))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && strings.HasPrefix(dir, "snapshots/") {
			return nil, Meta{}, fmt.Errorf("%w for build %s", ErrNoSnapshot, path.Base(dir))
		}
		return nil, Meta{}, err
	}
	s, err := Parse(b)
	if err != nil {
		return nil, Meta{}, err
	}
	var m Meta
	if mb, err := fs.ReadFile(fsys, path.Join(dir, FileMeta)); err == nil {
		if err := json.Unmarshal(mb, &m); err != nil {
			return nil, Meta{}, fmt.Errorf("schema: %s: %w", FileMeta, err)
		}
		if m.SchemaHash != "" && m.SchemaHash != s.Hash {
			return nil, Meta{}, fmt.Errorf("schema: %s hash mismatch: meta %s, descriptors %s", dir, m.SchemaHash, s.Hash)
		}
	}
	m.SchemaHash = s.Hash
	return s, m, nil
}

// WriteDir writes the schema in every format: descriptors.binpb,
// descriptors.json (lossless protojson), schema.json (condensed),
// schema.proto.txt and meta.json.
func WriteDir(dir string, s *Schema, m Meta) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	m.SchemaHash = s.Hash
	bin, err := Marshal(s.Set)
	if err != nil {
		return err
	}
	full, err := protojson.MarshalOptions{Multiline: true, Indent: "  "}.Marshal(s.Set)
	if err != nil {
		return err
	}
	cond, err := json.MarshalIndent(s.Condense(), "", "  ")
	if err != nil {
		return err
	}
	meta, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	for name, data := range map[string][]byte{
		FileBinpb:     bin,
		FileJSON:      append(full, '\n'),
		FileCondensed: append(cond, '\n'),
		FileProto:     []byte(s.ProtoText()),
		FileMeta:      append(meta, '\n'),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// CompareBuilds compares dotted numeric versions ("4.10.201.48085");
// non-numeric parts compare as strings.
func CompareBuilds(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y string
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		xi, ex := strconv.Atoi(x)
		yi, ey := strconv.Atoi(y)
		switch {
		case ex == nil && ey == nil && xi != yi:
			if xi < yi {
				return -1
			}
			return 1
		case (ex != nil || ey != nil) && x != y:
			return strings.Compare(x, y)
		}
	}
	return 0
}
