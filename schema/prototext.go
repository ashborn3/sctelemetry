package schema

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// ProtoText renders the schema as approximate .proto source for reading.
// Types are fully qualified. The game embeds no comments, so there are none.
func (s *Schema) ProtoText() string {
	var b strings.Builder
	for _, fdp := range s.Set.File {
		fd, err := s.Files.FindFileByPath(fdp.GetName())
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, "// ===== %s\n", fd.Path())
		fmt.Fprintf(&b, "syntax = %q;\npackage %s;\n", fd.Syntax().String(), fd.Package())
		for i := 0; i < fd.Imports().Len(); i++ {
			fmt.Fprintf(&b, "import %q;\n", fd.Imports().Get(i).Path())
		}
		b.WriteString("\n")
		writeEnums(&b, fd.Enums(), "")
		writeMessages(&b, fd.Messages(), "")
		for i := 0; i < fd.Services().Len(); i++ {
			sd := fd.Services().Get(i)
			fmt.Fprintf(&b, "service %s {\n", sd.Name())
			for j := 0; j < sd.Methods().Len(); j++ {
				md := sd.Methods().Get(j)
				fmt.Fprintf(&b, "  rpc %s(%s%s) returns (%s%s);\n", md.Name(),
					streamKw(md.IsStreamingClient()), md.Input().FullName(),
					streamKw(md.IsStreamingServer()), md.Output().FullName())
			}
			b.WriteString("}\n\n")
		}
	}
	return b.String()
}

func streamKw(on bool) string {
	if on {
		return "stream "
	}
	return ""
}

func writeEnums(b *strings.Builder, eds protoreflect.EnumDescriptors, ind string) {
	for i := 0; i < eds.Len(); i++ {
		ed := eds.Get(i)
		fmt.Fprintf(b, "%senum %s {\n", ind, ed.Name())
		for j := 0; j < ed.Values().Len(); j++ {
			v := ed.Values().Get(j)
			fmt.Fprintf(b, "%s  %s = %d;\n", ind, v.Name(), v.Number())
		}
		fmt.Fprintf(b, "%s}\n\n", ind)
	}
}

func writeMessages(b *strings.Builder, mds protoreflect.MessageDescriptors, ind string) {
	for i := 0; i < mds.Len(); i++ {
		md := mds.Get(i)
		if md.IsMapEntry() {
			continue
		}
		fmt.Fprintf(b, "%smessage %s {\n", ind, md.Name())
		inner := ind + "  "
		writeEnums(b, md.Enums(), inner)
		writeMessages(b, md.Messages(), inner)
		// Plain fields and synthetic-oneof (proto3 optional) fields in order;
		// real oneofs grouped at their first field.
		seen := map[protoreflect.Name]bool{}
		for j := 0; j < md.Fields().Len(); j++ {
			fd := md.Fields().Get(j)
			od := fd.ContainingOneof()
			if od == nil || od.IsSynthetic() {
				fmt.Fprintf(b, "%s%s;\n", inner, fieldDecl(fd))
				continue
			}
			if seen[od.Name()] {
				continue
			}
			seen[od.Name()] = true
			fmt.Fprintf(b, "%soneof %s {\n", inner, od.Name())
			for k := 0; k < od.Fields().Len(); k++ {
				fmt.Fprintf(b, "%s  %s;\n", inner, fieldDecl(od.Fields().Get(k)))
			}
			fmt.Fprintf(b, "%s}\n", inner)
		}
		fmt.Fprintf(b, "%s}\n\n", ind)
	}
}

func fieldDecl(fd protoreflect.FieldDescriptor) string {
	label := ""
	switch {
	case fd.IsMap():
	case fd.IsList():
		label = "repeated "
	case fd.HasOptionalKeyword():
		label = "optional "
	}
	return fmt.Sprintf("%s%s %s = %d", label, typeName(fd), fd.Name(), fd.Number())
}
