package wire

import (
	"fmt"
	"strings"
)

// readerHead is the part of the page's reader that no message changes:
// how a varint, text and an unknown field are read.
const readerHead = `// Drift: the socket's reader, one function for each message
// (docs/perf/README.md, "Protobuf on the socket"). web/core/proto.js
// reads the same bytes from the schema's table, a field name at a time,
// which browsers run 2 to 3 times slower: here every object is written
// with its field names in the code, so the engine knows its shape.
//
// It differs from proto.js in one way: a field that arrives as the wrong
// kind (text where a number belongs) is skipped, not refused.

import { MalformedError } from './proto.js';

// Short ASCII text is built a letter at a time: TextDecoder costs more
// to call than a name or a short line costs to read.
const SHORT_TEXT = 48;

const utf8 = new TextDecoder();

// createReader returns framesFrom(bytes): every frame in one WebSocket
// message, in order, each with its type word. finishers maps a message's
// name to a function that turns its fields into the object the app uses.
export function createReader(finishers = {}) {
  // The bytes being read and the place in them. Shared by every reader:
  // reading is one call at a time and never yields.
  let buf = null;
  let at = 0;

  // Numbers are plain JS numbers, read with multiplication: an id is
  // past 32 bits, and a shift would cut it short.
  function varint() {
    let byte = buf[at++];
    if (byte < 128) return byte;
    let value = byte & 127;
    let scale = 128;
    do {
      byte = buf[at++];
      value += (byte & 127) * scale;
      scale *= 128;
    } while (byte >= 128);
    return value;
  }

  // lengthEnd reads a length and returns where its bytes end, which must
  // be inside the message that holds them.
  function lengthEnd(limit) {
    const size = varint();
    const end = at + size;
    if (!(end <= limit)) throw new MalformedError('a length runs past the end');
    return end;
  }

  function text(end) {
    const start = at;
    at = end;
    if (end - start <= SHORT_TEXT) {
      let out = '';
      let k = start;
      for (; k < end && buf[k] < 128; k++) out += String.fromCharCode(buf[k]);
      if (k === end) return out;
    }
    return utf8.decode(buf.subarray(start, end));
  }

  function signed() {
    const n = varint();
    return n % 2 ? -(n + 1) / 2 : n / 2;
  }

  function skip(wireType) {
    if (wireType === 0) varint();
    else if (wireType === 2) at = lengthEnd(buf.length);
    else if (wireType === 1) at += 8;
    else if (wireType === 5) at += 4;
    else throw new MalformedError('unknown wire type');
  }

  function ended(name, end) {
    if (at !== end) throw new MalformedError(name + ' runs past its end');
  }
`

// ReaderJS is the page's reader (web/core/wire_reader.js): a function for
// each message, with the message's field names written out. The table in
// SchemaJS says the same thing, but a reader that looks names up in a
// table builds objects whose shape the browser cannot foresee, and that
// made the page read protobuf slower than the JSON it replaced.
func ReaderJS() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "// %s\n\n", generatedNote)
	sb.WriteString(readerHead)
	sent := sentMessages()
	for _, msg := range Messages {
		if sent[msg] {
			writeEnumWords(&sb, msg)
		}
	}
	for _, msg := range Messages {
		if sent[msg] {
			writeMessageReader(&sb, msg)
		}
	}
	writeBatchReader(&sb)
	sb.WriteString("}\n")
	return sb.String()
}

// sentMessages is every message the server sends: the frames and what
// they hold. The page never reads a command, so it gets no reader.
func sentMessages() map[*Msg]bool {
	sent := map[*Msg]bool{}
	var add func(msg *Msg)
	add = func(msg *Msg) {
		if sent[msg] {
			return
		}
		sent[msg] = true
		for _, f := range msg.Fields {
			if f.Kind == Message {
				add(f.Msg)
			}
		}
	}
	for _, f := range Frames {
		add(f.Msg)
	}
	return sent
}

func enumWords(msg *Msg, f Field) string { return "words" + msg.Name + "_" + f.Name }

func writeEnumWords(sb *strings.Builder, msg *Msg) {
	for _, f := range msg.Fields {
		if f.Kind == Enum {
			fmt.Fprintf(sb, "\n  const %s = ['%s'];\n", enumWords(msg, f), strings.Join(f.Words, "', '"))
		}
	}
}

// writeMessageReader writes read<Name>(end): the object with the fields
// it always has, then a loop over the fields that arrived.
func writeMessageReader(sb *strings.Builder, msg *Msg) {
	fmt.Fprintf(sb, "\n  const finish%s = finishers.%s;\n", msg.Name, msg.Name)
	fmt.Fprintf(sb, "  function read%s(end) {\n    const out = {", msg.Name)
	first := true
	for _, f := range msg.Fields {
		if !f.Always {
			continue
		}
		if !first {
			sb.WriteString(",")
		}
		first = false
		fmt.Fprintf(sb, " %s: %s", f.Name, jsEmpty(f))
	}
	if !first {
		sb.WriteString(" ")
	}
	sb.WriteString("};\n    while (at < end) {\n      const tag = varint();\n      switch (tag) {\n")
	for _, f := range msg.Fields {
		writeFieldCases(sb, msg, f)
	}
	sb.WriteString("        default: skip(tag % 8);\n      }\n    }\n")
	fmt.Fprintf(sb, "    ended('%s', end);\n    return finish%s ? finish%s(out) : out;\n  }\n", msg.Name, msg.Name, msg.Name)
}

// jsEmpty is what an always field holds when nothing arrived for it.
func jsEmpty(f Field) string {
	switch {
	case f.Repeated:
		return "[]"
	case f.Kind == Uint || f.Kind == Int:
		return "0"
	case f.Kind == Bool:
		return "false"
	case f.Kind == Message:
		return "read" + f.Msg.Name + "(at)"
	}
	return "''"
}

const (
	wireVarint = 0
	wireBytes  = 2
)

// writeFieldCases writes the switch cases that read f. A list of numbers
// has two: packed into one field, as the server writes it, and one
// number to a field, which protobuf also allows.
func writeFieldCases(sb *strings.Builder, msg *Msg, f Field) {
	value, wireType := jsValue(msg, f)
	tag := f.Num<<3 | wireType
	if !f.Repeated {
		fmt.Fprintf(sb, "        case %d: out.%s = %s; break;\n", tag, f.Name, value)
		return
	}
	list := "out." + f.Name
	if !f.Always {
		list = fmt.Sprintf("(out.%s ?? (out.%s = []))", f.Name, f.Name)
	}
	fmt.Fprintf(sb, "        case %d: %s.push(%s); break;\n", tag, list, value)
	if wireType != wireVarint {
		return
	}
	fmt.Fprintf(sb, "        case %d: {\n          const list = %s;\n          const listEnd = lengthEnd(end);\n", f.Num<<3|wireBytes, list)
	fmt.Fprintf(sb, "          while (at < listEnd) list.push(%s);\n          ended('%s', listEnd);\n          break;\n        }\n", value, f.Name)
}

// jsValue is the expression that reads one value of f, and the wire type
// it arrives as.
func jsValue(msg *Msg, f Field) (expr string, wireType int) {
	switch f.Kind {
	case Uint:
		return "varint()", wireVarint
	case Int:
		return "signed()", wireVarint
	case Bool:
		return "varint() !== 0", wireVarint
	case Enum:
		return enumWords(msg, f) + "[varint() - 1] ?? ''", wireVarint
	case String:
		return "text(lengthEnd(end))", wireBytes
	case Message:
		return "read" + f.Msg.Name + "(lengthEnd(end))", wireBytes
	}
	panic(fmt.Sprintf("wire: %s.%s has no kind", msg.Name, f.Name))
}

// writeBatchReader writes framesFrom: a batch is a message whose field
// numbers are frame numbers.
func writeBatchReader(sb *strings.Builder) {
	sb.WriteString(`
  // A frame number this page does not know is skipped, so an old page
  // lives with a newer server.
  return function framesFrom(bytes) {
    buf = bytes;
    at = 0;
    const total = bytes.length;
    const frames = [];
    while (at < total) {
      const tag = varint();
      if (tag % 8 !== 2) { skip(tag % 8); continue; }
      const end = lengthEnd(total);
      let frame;
      let type;
      switch (tag) {
`)
	for _, f := range Frames {
		fmt.Fprintf(sb, "        case %d: frame = read%s(end); type = '%s'; break;\n", f.Num<<3|wireBytes, f.Msg.Name, f.Type)
	}
	sb.WriteString(`        default: at = end; continue;
      }
      if (frame.type === undefined) frame.type = type;
      frames.push(frame);
    }
    buf = null;
    return frames;
  };
`)
}
