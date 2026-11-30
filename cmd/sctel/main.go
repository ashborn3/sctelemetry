// Command sctel is the CLI for sctelemetry.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ashborn3/sctelemetry/discover"
	"github.com/ashborn3/sctelemetry/schema"
)

const usage = `usage:
  sctel schema dump [-exe StarCitizen.exe] [-out DIR] [-snapshot]
      Extract the schema from the game exe. With no -exe, every install found
      is dumped to schema-out/<channel>/. -snapshot writes to
      schema/snapshots/<build>/ instead (maintainers: commit the result).
  sctel schema decode [-out DIR] FILE.binpb
      Write JSON, condensed JSON and .proto text for an existing descriptor set.
  sctel schema list
      List the bundled schema snapshots.
`

func main() {
	if len(os.Args) < 3 || os.Args[1] != "schema" {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[2] {
	case "dump":
		err = dump(os.Args[3:])
	case "decode":
		err = decode(os.Args[3:])
	case "list":
		err = list()
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "sctel:", err)
		os.Exit(1)
	}
}

func dump(args []string) error {
	fs := flag.NewFlagSet("dump", flag.ExitOnError)
	exe := fs.String("exe", "", "path to StarCitizen.exe (default: discover installs)")
	out := fs.String("out", "", "output directory (default: schema-out/<channel>)")
	snap := fs.Bool("snapshot", false, "write to schema/snapshots/<build>/")
	snapDir := fs.String("snapshot-dir", filepath.Join("schema", "snapshots"), "snapshot root for -snapshot")
	fs.Parse(args)

	var installs []discover.Install
	if *exe != "" {
		dir := filepath.Dir(filepath.Dir(*exe))
		installs = []discover.Install{{Channel: filepath.Base(dir), Dir: dir, Exe: *exe, GameLog: filepath.Join(dir, "Game.log")}}
	} else {
		installs = discover.Find()
		if len(installs) == 0 {
			return fmt.Errorf("no installs found; pass -exe or set %s", discover.EnvGameDir)
		}
	}
	if *out != "" && len(installs) > 1 {
		return fmt.Errorf("-out needs a single install; pass -exe")
	}
	for _, in := range installs {
		s, m, err := extract(in)
		if err != nil {
			return fmt.Errorf("%s: %w", in.Exe, err)
		}
		dir := *out
		switch {
		case *snap:
			dir = filepath.Join(*snapDir, m.Build)
		case dir == "":
			dir = filepath.Join("schema-out", strings.ToLower(in.Channel))
		}
		if err := schema.WriteDir(dir, s, m); err != nil {
			return err
		}
		fmt.Printf("%-7s build %s %s  hash %s  -> %s\n", in.Channel, m.Build, m.Branch, s.Hash[:12], dir)
	}
	return nil
}

func extract(in discover.Install) (*schema.Schema, schema.Meta, error) {
	b, err := os.ReadFile(in.Exe)
	if err != nil {
		return nil, schema.Meta{}, err
	}
	set, err := schema.Extract(b)
	if err != nil {
		return nil, schema.Meta{}, err
	}
	s, err := schema.New(set)
	if err != nil {
		return nil, schema.Meta{}, err
	}
	m := schema.Meta{Channel: in.Channel, Extracted: time.Now().UTC().Format("2006-01-02")}
	if m.Build, err = schema.FileVersion(b); err != nil {
		return nil, schema.Meta{}, err
	}
	// Game.log describes the last launch; only trust its branch for this build.
	if li, err := discover.ReadLogInfo(in.GameLog); err == nil && li.FileVersion == m.Build {
		m.Branch = li.Branch
	}
	return s, m, nil
}

func decode(args []string) error {
	fs := flag.NewFlagSet("decode", flag.ExitOnError)
	out := fs.String("out", "", "output directory (default: next to FILE)")
	fs.Parse(args)
	if fs.NArg() != 1 {
		return fmt.Errorf("decode takes one .binpb file")
	}
	b, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	s, err := schema.Parse(b)
	if err != nil {
		return err
	}
	dir := *out
	if dir == "" {
		dir = filepath.Dir(fs.Arg(0))
	}
	// Keep any existing meta.json alongside.
	m := schema.Meta{}
	if _, old, err := schema.LoadDir(dir); err == nil {
		m = old
	}
	if err := schema.WriteDir(dir, s, m); err != nil {
		return err
	}
	fmt.Printf("hash %s -> %s\n", s.Hash[:12], dir)
	return nil
}

func list() error {
	metas, err := schema.Snapshots()
	if err != nil {
		return err
	}
	for _, m := range metas {
		fmt.Printf("%-16s %-18s %-6s %s  extracted %s\n", m.Build, m.Branch, m.Channel, m.SchemaHash[:12], m.Extracted)
	}
	return nil
}
