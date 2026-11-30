package schema

import (
	"sort"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// Condensed is a human-oriented view of a schema: messages, fields, enums and
// services by full name. It is our own format (schema.json) and cannot be
// converted back to descriptors; use protojson of Set for a lossless form.
type Condensed struct {
	Files []CondensedFile `json:"files"`
}

type CondensedFile struct {
	Name     string             `json:"name"`
	Package  string             `json:"package"`
	Messages []CondensedMessage `json:"messages,omitempty"`
	Enums    []CondensedEnum    `json:"enums,omitempty"`
	Services []CondensedService `json:"services,omitempty"`
}

type CondensedMessage struct {
	Name   string           `json:"name"`
	Fields []CondensedField `json:"fields"`
}

type CondensedField struct {
	Name     string `json:"name"`
	Number   int32  `json:"number"`
	Type     string `json:"type"` // scalar kind, or full name of the message/enum
	Repeated bool   `json:"repeated,omitempty"`
	Map      bool   `json:"map,omitempty"`
	Optional bool   `json:"optional,omitempty"` // proto3 `optional` (has-presence)
	Oneof    string `json:"oneof,omitempty"`    // real oneofs only
}

type CondensedEnum struct {
	Name   string           `json:"name"`
	Values map[string]int32 `json:"values"`
}

type CondensedService struct {
	Name    string            `json:"name"`
	Methods []CondensedMethod `json:"methods"`
}

type CondensedMethod struct {
	Name            string `json:"name"`
	Input           string `json:"input"`
	Output          string `json:"output"`
	ClientStreaming bool   `json:"client_streaming,omitempty"`
	ServerStreaming bool   `json:"server_streaming,omitempty"`
}

// Condense builds the condensed view.
func (s *Schema) Condense() Condensed {
	var out Condensed
	s.Files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		f := CondensedFile{Name: fd.Path(), Package: string(fd.Package())}
		condenseEnums(&f, fd.Enums())
		condenseMessages(&f, fd.Messages())
		for i := 0; i < fd.Services().Len(); i++ {
			sd := fd.Services().Get(i)
			cs := CondensedService{Name: string(sd.FullName())}
			for j := 0; j < sd.Methods().Len(); j++ {
				md := sd.Methods().Get(j)
				cs.Methods = append(cs.Methods, CondensedMethod{
					Name:            string(md.Name()),
					Input:           string(md.Input().FullName()),
					Output:          string(md.Output().FullName()),
					ClientStreaming: md.IsStreamingClient(),
					ServerStreaming: md.IsStreamingServer(),
				})
			}
			f.Services = append(f.Services, cs)
		}
		out.Files = append(out.Files, f)
		return true
	})
	sort.Slice(out.Files, func(a, b int) bool { return out.Files[a].Name < out.Files[b].Name })
	return out
}

func condenseEnums(f *CondensedFile, eds protoreflect.EnumDescriptors) {
	for i := 0; i < eds.Len(); i++ {
		ed := eds.Get(i)
		e := CondensedEnum{Name: string(ed.FullName()), Values: map[string]int32{}}
		for j := 0; j < ed.Values().Len(); j++ {
			v := ed.Values().Get(j)
			e.Values[string(v.Name())] = int32(v.Number())
		}
		f.Enums = append(f.Enums, e)
	}
}

func condenseMessages(f *CondensedFile, mds protoreflect.MessageDescriptors) {
	for i := 0; i < mds.Len(); i++ {
		md := mds.Get(i)
		if md.IsMapEntry() {
			continue
		}
		m := CondensedMessage{Name: string(md.FullName()), Fields: []CondensedField{}}
		for j := 0; j < md.Fields().Len(); j++ {
			fd := md.Fields().Get(j)
			cf := CondensedField{
				Name:     string(fd.Name()),
				Number:   int32(fd.Number()),
				Type:     typeName(fd),
				Repeated: fd.IsList(),
				Map:      fd.IsMap(),
				Optional: fd.HasOptionalKeyword(),
			}
			if od := fd.ContainingOneof(); od != nil && !od.IsSynthetic() {
				cf.Oneof = string(od.Name())
			}
			m.Fields = append(m.Fields, cf)
		}
		f.Messages = append(f.Messages, m)
		condenseEnums(f, md.Enums())
		condenseMessages(f, md.Messages())
	}
}

func typeName(fd protoreflect.FieldDescriptor) string {
	if fd.IsMap() {
		return "map<" + typeName(fd.MapKey()) + ", " + typeName(fd.MapValue()) + ">"
	}
	switch fd.Kind() {
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return string(fd.Message().FullName())
	case protoreflect.EnumKind:
		return string(fd.Enum().FullName())
	}
	return fd.Kind().String()
}
