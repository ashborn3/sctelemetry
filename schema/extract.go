// Package schema extracts, loads and describes the game's telemetry protobuf
// schema (package sc.game.telemetry.v1).
//
// The schema is compiled into StarCitizen.exe as serialized
// FileDescriptorProtos. The game does not serve gRPC reflection, so the exe is
// the only source. Bundled snapshots (see Snapshots) let users skip extraction.
package schema

import (
	"bytes"
	"errors"
	"fmt"
	"sort"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// FilePrefix is the path prefix of the game's telemetry .proto files.
const FilePrefix = "sc/game/telemetry/v1/"

// ErrNotFound means no telemetry descriptors were found in the input.
var ErrNotFound = errors.New("schema: no " + FilePrefix + "*.proto descriptors found")

// Extract finds the embedded telemetry FileDescriptorProtos in an exe image.
//
// Method: find 0x0A <len> "sc/game/telemetry/v1/<file>.proto" (field 1, name),
// walk top-level wire fields while the field number is 1-14, unmarshal that
// span as a FileDescriptorProto, and keep the largest match per file name.
// Files are returned in dependency order and validated with protodesc.
func Extract(exe []byte) (*descriptorpb.FileDescriptorSet, error) {
	prefix := []byte(FilePrefix)
	best := map[string]*descriptorpb.FileDescriptorProto{}
	bestLen := map[string]int{}
	for off := 0; ; {
		i := bytes.Index(exe[off:], prefix)
		if i < 0 {
			break
		}
		p := off + i
		off = p + 1
		if p < 2 || exe[p-2] != 0x0A {
			continue
		}
		nameLen := int(exe[p-1])
		b := exe[p-2:]
		n := 0
		for n < len(b) {
			num, typ, l := protowire.ConsumeTag(b[n:])
			if l < 0 || num < 1 || num > 14 {
				break
			}
			m := protowire.ConsumeFieldValue(num, typ, b[n+l:])
			if m < 0 {
				break
			}
			n += l + m
		}
		fd := &descriptorpb.FileDescriptorProto{}
		if proto.Unmarshal(b[:n], fd) != nil || len(fd.GetName()) != nameLen {
			continue
		}
		if n > bestLen[fd.GetName()] {
			best[fd.GetName()], bestLen[fd.GetName()] = fd, n
		}
	}
	if len(best) == 0 {
		return nil, ErrNotFound
	}
	set, err := orderByDeps(best)
	if err != nil {
		return nil, err
	}
	if _, err := New(set); err != nil {
		return nil, err
	}
	return set, nil
}

// orderByDeps returns the files topologically sorted (dependencies first),
// ties broken by name, so output is deterministic.
func orderByDeps(files map[string]*descriptorpb.FileDescriptorProto) (*descriptorpb.FileDescriptorSet, error) {
	names := make([]string, 0, len(files))
	for k := range files {
		names = append(names, k)
	}
	sort.Strings(names)
	set := &descriptorpb.FileDescriptorSet{}
	done := map[string]bool{}
	visiting := map[string]bool{}
	var visit func(string) error
	visit = func(n string) error {
		if done[n] {
			return nil
		}
		if visiting[n] {
			return fmt.Errorf("schema: import cycle at %s", n)
		}
		visiting[n] = true
		for _, d := range files[n].GetDependency() {
			if _, ok := files[d]; ok {
				if err := visit(d); err != nil {
					return err
				}
			}
		}
		visiting[n] = false
		done[n] = true
		set.File = append(set.File, files[n])
		return nil
	}
	for _, n := range names {
		if err := visit(n); err != nil {
			return nil, err
		}
	}
	return set, nil
}
