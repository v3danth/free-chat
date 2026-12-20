package wire

import (
	"fmt"
	"strings"
)

const generatedNote = "Generated from internal/wire/schema.go by `go generate ./internal/wire`. Do not edit."

// ProtoFile is the schema as a proto3 file, for any protobuf tool.
func ProtoFile() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "// %s\n//\n", generatedNote)
	sb.WriteString("// Drift's WebSocket format. A message from the server is a Batch; a\n")
	sb.WriteString("// message from the page is a Command.\n\n")
	sb.WriteString("syntax = \"proto3\";\n\npackage drift;\n\n")
	sb.WriteString("// Batch is one WebSocket message from the server: frames, in the order\n")
	sb.WriteString("// they were written. A reader must take the fields in wire order, not\n")
	sb.WriteString("// grouped by type.\nmessage Batch {\n")
	for _, f := range Frames {
		fmt.Fprintf(&sb, "  repeated %s %s = %d;\n", f.Msg.Name, f.Type, f.Num)
	}
	sb.WriteString("}\n\nenum CommandType {\n  COMMAND_TYPE_UNKNOWN = 0;\n")
	for k, word := range CommandTypes {
		fmt.Fprintf(&sb, "  %s = %d;\n", strings.ToUpper(word), k+1)
	}
	sb.WriteString("}\n")
	for _, msg := range Messages {
		fmt.Fprintf(&sb, "\nmessage %s {\n", msg.Name)
		for _, f := range msg.Fields {
			fmt.Fprintf(&sb, "  %s%s %s = %d;\n", protoLabel(f), protoType(f), f.Name, f.Num)
		}
		sb.WriteString("}\n")
	}
	return sb.String()
}

func protoLabel(f Field) string {
	if f.Repeated {
		return "repeated "
	}
	return ""
}

func protoType(f Field) string {
	switch f.Kind {
	case Uint:
		return "uint64"
	case Int:
		return "sint64"
	case Bool:
		return "bool"
	case String:
		return "string"
	case Message:
		return f.Msg.Name
	case Enum:
		return "CommandType"
	}
	return "bytes"
}

// Bits of a field's flags in the page's table.
const (
	jsAlways   = 1
	jsRepeated = 2
)

// SchemaJS is the schema as the page's table (web/core/wire_schema.js):
// for each message a list of [number, name, kind, flags, extra], where
// kind is one letter (u, i, b, s, m, e), flags is 1 for always plus 2
// for repeated, and extra is a message's name or an enum's words.
func SchemaJS() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "// %s\n\n", generatedNote)
	sb.WriteString("// Drift: the socket's schema. web/core/proto.js reads and writes with it.\n\n")
	sb.WriteString("export const MESSAGES = {\n")
	for _, msg := range Messages {
		fmt.Fprintf(&sb, "  %s: [", msg.Name)
		for k, f := range msg.Fields {
			if k > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(jsField(f))
		}
		sb.WriteString("],\n")
	}
	sb.WriteString("};\n\n// FRAMES is each frame's [number, type, message].\nexport const FRAMES = [\n")
	for _, f := range Frames {
		fmt.Fprintf(&sb, "  [%d, '%s', '%s'],\n", f.Num, f.Type, f.Msg.Name)
	}
	sb.WriteString("];\n")
	return sb.String()
}

func jsField(f Field) string {
	flags := 0
	if f.Always {
		flags |= jsAlways
	}
	if f.Repeated {
		flags |= jsRepeated
	}
	kind := map[Kind]string{Uint: "u", Int: "i", Bool: "b", String: "s", Message: "m", Enum: "e"}[f.Kind]
	switch f.Kind {
	case Message:
		return fmt.Sprintf("[%d, '%s', '%s', %d, '%s']", f.Num, f.Name, kind, flags, f.Msg.Name)
	case Enum:
		return fmt.Sprintf("[%d, '%s', '%s', %d, ['%s']]", f.Num, f.Name, kind, flags, strings.Join(f.Words, "', '"))
	}
	return fmt.Sprintf("[%d, '%s', '%s', %d]", f.Num, f.Name, kind, flags)
}
