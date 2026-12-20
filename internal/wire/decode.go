package wire

import (
	"errors"
	"fmt"
)

// ErrMalformed is bytes that are not a message: a number cut short, or a
// length that runs past the end.
var ErrMalformed = errors.New("wire: malformed message")

// maxDepth bounds how deep messages may nest. The schema's deepest is
// four (Hello, DoorView, Revealed); bytes from outside could claim more.
const maxDepth = 8

// Varint reads one varint from the start of buf and says how many bytes
// it took; 0 bytes means buf was cut short or the number ran past 64 bits.
func Varint(buf []byte) (v uint64, size int) {
	for shift := uint(0); shift < 64; shift += 7 {
		if size >= len(buf) {
			return 0, 0
		}
		c := buf[size]
		size++
		v |= uint64(c&0x7f) << shift
		if c < 0x80 {
			return v, size
		}
	}
	return 0, 0
}

// Zigzag turns a zigzag varint back into its signed number.
func Zigzag(v uint64) int64 { return int64(v>>1) ^ -int64(v&1) }

// Each calls visit for every field at the top of buf: its number, its
// varint value (for a varint field) or its bytes (for a length-delimited
// one). Fixed-width fields, which Drift never writes, are skipped. A
// batch of frames is read with it: each field is one frame.
func Each(buf []byte, visit func(num int, value uint64, body []byte) error) error {
	for len(buf) > 0 {
		tag, n := Varint(buf)
		if n == 0 {
			return ErrMalformed
		}
		buf = buf[n:]
		num := int(tag >> 3)
		var value uint64
		var body []byte
		switch tag & 7 {
		case typeVarint:
			if value, n = Varint(buf); n == 0 {
				return ErrMalformed
			}
			buf = buf[n:]
		case typeBytes:
			size, n := Varint(buf)
			if n == 0 || size > uint64(len(buf)-n) {
				return ErrMalformed
			}
			body, buf = buf[n:n+int(size)], buf[n+int(size):]
			if body == nil {
				body = []byte{}
			}
		case 1: // fixed 64
			if len(buf) < 8 {
				return ErrMalformed
			}
			buf = buf[8:]
			continue
		case 5: // fixed 32
			if len(buf) < 4 {
				return ErrMalformed
			}
			buf = buf[4:]
			continue
		default:
			return ErrMalformed
		}
		if err := visit(num, value, body); err != nil {
			return err
		}
	}
	return nil
}

// Decode reads a message into the object the page would build from it:
// field names for keys, uint64, int64, bool and string values, nested
// objects, and lists. Always fields that were not sent get their empty
// value. Unknown fields are skipped, so an older reader lives with a
// newer writer. It is for readers off the hot path (tests, the
// simulator); the server reads commands by hand.
func Decode(msg *Msg, buf []byte) (map[string]any, error) {
	return decode(msg, buf, 0)
}

func decode(msg *Msg, buf []byte, depth int) (map[string]any, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("%w: nested too deep", ErrMalformed)
	}
	out := make(map[string]any, len(msg.Fields))
	err := Each(buf, func(num int, value uint64, body []byte) error {
		field, ok := msg.FieldByNum(num)
		if !ok {
			return nil
		}
		if field.Repeated && field.Kind == Uint && body != nil {
			list, _ := out[field.Name].([]any)
			if list == nil {
				list = []any{}
			}
			for len(body) > 0 {
				v, n := Varint(body)
				if n == 0 {
					return ErrMalformed
				}
				list, body = append(list, v), body[n:]
			}
			out[field.Name] = list
			return nil
		}
		v, err := valueOf(field, value, body, depth)
		if err != nil {
			return err
		}
		if field.Repeated {
			list, _ := out[field.Name].([]any)
			out[field.Name] = append(list, v)
			return nil
		}
		out[field.Name] = v
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, field := range msg.Fields {
		if _, sent := out[field.Name]; sent || !field.Always {
			continue
		}
		empty, err := emptyValue(field, depth)
		if err != nil {
			return nil, err
		}
		out[field.Name] = empty
	}
	return out, nil
}

func valueOf(field Field, value uint64, body []byte, depth int) (any, error) {
	isBytes := body != nil
	if isBytes != (field.Kind == String || field.Kind == Message) {
		return nil, fmt.Errorf("%w: field %s has the wrong wire type", ErrMalformed, field.Name)
	}
	switch field.Kind {
	case Uint:
		return value, nil
	case Int:
		return Zigzag(value), nil
	case Bool:
		return value != 0, nil
	case Enum:
		if value == 0 || value > uint64(len(field.Words)) {
			return "", nil
		}
		return field.Words[value-1], nil
	case String:
		return string(body), nil
	case Message:
		return decode(field.Msg, body, depth+1)
	}
	return nil, fmt.Errorf("%w: field %s has no kind", ErrMalformed, field.Name)
}

func emptyValue(field Field, depth int) (any, error) {
	if field.Repeated {
		return []any{}, nil
	}
	switch field.Kind {
	case Uint:
		return uint64(0), nil
	case Int:
		return int64(0), nil
	case Bool:
		return false, nil
	case Message:
		return decode(field.Msg, nil, depth+1)
	}
	return "", nil
}

// DecodeFrame reads one frame of a batch into its object, with the type
// word the handlers go by. ok is false for a frame number this schema
// does not know, which a reader skips.
func DecodeFrame(num int, body []byte) (frame map[string]any, ok bool, err error) {
	ft, ok := FrameByNum(num)
	if !ok {
		return nil, false, nil
	}
	frame, err = Decode(ft.Msg, body)
	if err != nil {
		return nil, true, fmt.Errorf("%s frame: %w", ft.Type, err)
	}
	frame["type"] = ft.Type
	return frame, true, nil
}

// Encode writes an object as a message, the other way round from Decode:
// the keys are field names, and numbers may be any Go number type
// (encoding/json hands tests float64). Keys the schema lacks are an
// error, so a test cannot send a field that goes nowhere. It is for
// clients off the hot path; the server writes its frames from structs
// (Plan) or by hand.
func Encode(msg *Msg, obj map[string]any) ([]byte, error) {
	return encodeInto(nil, msg, obj)
}

func encodeInto(buf []byte, msg *Msg, obj map[string]any) ([]byte, error) {
	for name := range obj {
		if _, ok := msg.FieldByName(name); !ok {
			return nil, fmt.Errorf("wire: %s has no field %q", msg.Name, name)
		}
	}
	for _, field := range msg.Fields {
		v, ok := obj[field.Name]
		if !ok || v == nil {
			continue
		}
		var err error
		if list, isList := v.([]any); field.Repeated && isList {
			for _, item := range list {
				if buf, err = encodeValue(buf, field, item, true); err != nil {
					return nil, err
				}
			}
			continue
		}
		if buf, err = encodeValue(buf, field, v, false); err != nil {
			return nil, err
		}
	}
	return buf, nil
}

func encodeValue(buf []byte, field Field, v any, present bool) ([]byte, error) {
	bad := fmt.Errorf("wire: field %s cannot hold %T", field.Name, v)
	switch field.Kind {
	case Uint, Int:
		n, ok := asInt(v)
		if !ok {
			return nil, bad
		}
		if n == 0 && !present {
			return buf, nil
		}
		if field.Kind == Uint {
			return AppendUint(buf, field.Num, uint64(n)), nil
		}
		return AppendInt(buf, field.Num, n), nil
	case Bool:
		on, ok := v.(bool)
		if !ok {
			return nil, bad
		}
		if on {
			buf = AppendBool(buf, field.Num)
		}
		return buf, nil
	case Enum:
		word, ok := v.(string)
		if !ok {
			return nil, bad
		}
		for k, w := range field.Words {
			if w == word {
				return AppendUint(buf, field.Num, uint64(k+1)), nil
			}
		}
		// A word the schema does not know goes out as 0, which no reader
		// accepts: the server answers "unknown message type", as it did
		// for an unknown word in JSON.
		return AppendUint(buf, field.Num, 0), nil
	case String:
		text, ok := v.(string)
		if !ok {
			return nil, bad
		}
		if text == "" && !present {
			return buf, nil
		}
		return AppendString(buf, field.Num, text), nil
	case Message:
		obj, ok := v.(map[string]any)
		if !ok {
			return nil, bad
		}
		opened, start := Open(buf, field.Num)
		opened, err := encodeInto(opened, field.Msg, obj)
		if err != nil {
			return nil, err
		}
		return Close(opened, start), nil
	}
	return nil, bad
}

func asInt(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case uint64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	case uint:
		return int64(n), true
	}
	return 0, false
}
