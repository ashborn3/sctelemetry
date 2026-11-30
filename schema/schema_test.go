package schema

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// fakeSet builds a two-file schema shaped like the game's (types + api).
func fakeSet() *descriptorpb.FileDescriptorSet {
	s := proto.String
	typ := func(t descriptorpb.FieldDescriptorProto_Type) *descriptorpb.FieldDescriptorProto_Type { return &t }
	lbl := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()
	types := &descriptorpb.FileDescriptorProto{
		Name: s(FilePrefix + "types.proto"), Package: s(Package), Syntax: s("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: s("Gauge"),
			Field: []*descriptorpb.FieldDescriptorProto{
				{Name: s("current"), Number: proto.Int32(1), Label: lbl, Type: typ(descriptorpb.FieldDescriptorProto_TYPE_FLOAT), JsonName: s("current")},
				{Name: s("max"), Number: proto.Int32(2), Label: lbl, Type: typ(descriptorpb.FieldDescriptorProto_TYPE_FLOAT), JsonName: s("max")},
			},
		}},
	}
	api := &descriptorpb.FileDescriptorProto{
		Name: s(FilePrefix + "api.proto"), Package: s(Package), Syntax: s("proto3"),
		Dependency: []string{FilePrefix + "types.proto"},
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: s("TelemetryStreamRequest")},
			{Name: s("TelemetryStreamResponse"), Field: []*descriptorpb.FieldDescriptorProto{
				{Name: s("health"), Number: proto.Int32(1), Label: lbl, Type: typ(descriptorpb.FieldDescriptorProto_TYPE_MESSAGE), TypeName: s("." + Package + ".Gauge"), JsonName: s("health")},
			}},
		},
		Service: []*descriptorpb.ServiceDescriptorProto{{
			Name: s("GameTelemetryService"),
			Method: []*descriptorpb.MethodDescriptorProto{{
				Name: s("TelemetryStream"), InputType: s("." + StreamRequest), OutputType: s("." + StreamResponse),
				ServerStreaming: proto.Bool(true),
			}},
		}},
	}
	// api first on purpose: Extract must reorder by dependency.
	return &descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{api, types}}
}

// fakeExe embeds the files in random bytes, plus decoys.
func fakeExe(t *testing.T, set *descriptorpb.FileDescriptorSet) []byte {
	t.Helper()
	r := rand.New(rand.NewSource(1))
	junk := func(n int) []byte { b := make([]byte, n); r.Read(b); return b }
	var buf bytes.Buffer
	buf.Write(junk(4096))
	buf.WriteString(FilePrefix + "types.proto") // bare string, no descriptor
	buf.Write(junk(512))
	for _, f := range set.File {
		b, err := proto.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(b)
		buf.Write([]byte{0x00, 0xFF}) // terminator that is not a valid tag 1-14
		buf.Write(junk(1024))
	}
	// VS_FIXEDFILEINFO for 4.10.201.48085.
	vi := make([]byte, 16)
	binary.LittleEndian.PutUint32(vi[0:], 0xFEEF04BD)
	binary.LittleEndian.PutUint32(vi[4:], 0x00010000)
	binary.LittleEndian.PutUint32(vi[8:], 4<<16|10)
	binary.LittleEndian.PutUint32(vi[12:], 201<<16|48085)
	buf.Write(vi)
	buf.Write(junk(256))
	return buf.Bytes()
}

func TestExtractSynthetic(t *testing.T) {
	want := fakeSet()
	got, err := Extract(fakeExe(t, want))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.File) != 2 || got.File[0].GetName() != FilePrefix+"types.proto" {
		t.Fatalf("want types.proto first, got %v", got.File)
	}
	byName := map[string]*descriptorpb.FileDescriptorProto{}
	for _, f := range want.File {
		byName[f.GetName()] = f
	}
	for _, f := range got.File {
		if !proto.Equal(f, byName[f.GetName()]) {
			t.Errorf("%s differs after extraction", f.GetName())
		}
	}
	s, err := New(got)
	if err != nil {
		t.Fatal(err)
	}
	if !s.HasMethod("TelemetryStream") || s.HasMethod("TriggerGameAction") {
		t.Error("HasMethod wrong")
	}
}

func TestExtractNotFound(t *testing.T) {
	if _, err := Extract([]byte("nothing here " + FilePrefix)); err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestFileVersion(t *testing.T) {
	v, err := FileVersion(fakeExe(t, fakeSet()))
	if err != nil || v != "4.10.201.48085" {
		t.Fatalf("got %q, %v", v, err)
	}
	if _, err := FileVersion([]byte("no version")); err != ErrNoVersion {
		t.Fatalf("want ErrNoVersion, got %v", err)
	}
}

func TestWriteLoadDir(t *testing.T) {
	s, err := New(fakeSet())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := WriteDir(dir, s, Meta{Build: "1.2.3.4"}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{FileBinpb, FileJSON, FileCondensed, FileProto, FileMeta} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	s2, m, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s2.Hash != s.Hash || m.Build != "1.2.3.4" || m.SchemaHash != s.Hash {
		t.Fatalf("round trip mismatch: %+v", m)
	}
	// Tampered descriptors must fail the hash check.
	os.WriteFile(filepath.Join(dir, FileMeta), []byte(`{"build":"1.2.3.4","schema_hash":"00"}`), 0o644)
	if _, _, err := LoadDir(dir); err == nil {
		t.Fatal("want hash mismatch error")
	}
}

func TestSnapshots(t *testing.T) {
	metas, err := Snapshots()
	if err != nil {
		t.Fatal(err)
	}
	if len(metas) == 0 {
		t.Fatal("no bundled snapshots")
	}
	for _, m := range metas {
		s, got, err := LoadSnapshot(m.Build)
		if err != nil {
			t.Fatalf("%s: %v", m.Build, err)
		}
		if got.SchemaHash != s.Hash {
			t.Errorf("%s: hash mismatch", m.Build)
		}
		if _, err := s.Message(StreamResponse); err != nil {
			t.Errorf("%s: %v", m.Build, err)
		}
	}
	newest := metas[len(metas)-1]
	if _, m, exact, err := Select("0.0.0.0"); err != nil || exact || m.Build != newest.Build {
		t.Errorf("unknown build should fall back to newest %s, got %s exact=%v err=%v", newest.Build, m.Build, exact, err)
	}
	if _, m, exact, err := Select(metas[0].Build); err != nil || !exact || m.Build != metas[0].Build {
		t.Errorf("exact select failed: %v", err)
	}
}

func TestCompareBuilds(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"4.10.201.48085", "5.0.202.46035", -1},
		{"4.9.0.1", "4.10.0.0", -1},
		{"5.0.0", "5.0.0", 0},
		{"5.0.1", "5.0.0", 1},
	} {
		if got := CompareBuilds(c.a, c.b); got != c.want {
			t.Errorf("CompareBuilds(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// TestRealExe runs against a real game exe when SCTEL_EXE is set.
func TestRealExe(t *testing.T) {
	exe := os.Getenv("SCTEL_EXE")
	if exe == "" {
		t.Skip("set SCTEL_EXE=/path/to/StarCitizen.exe")
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	set, err := Extract(b)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(set)
	if err != nil {
		t.Fatal(err)
	}
	build, err := FileVersion(b)
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := LoadSnapshot(build)
	if err != nil {
		t.Skipf("no bundled snapshot for %s: %v", build, err)
	}
	if snap.Hash != s.Hash {
		t.Fatalf("build %s: extracted hash %s != snapshot %s", build, s.Hash, snap.Hash)
	}
}
