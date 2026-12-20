package wire

import (
	"fmt"
	"reflect"
	"strings"
)

// Plan is how to write one Go struct type as one message: for each
// schema field, where its value is in the struct. Building it uses
// reflection once; writing with it reads the fields by index.
type Plan struct {
	msg *Msg
	ops []op
	// typeIndex is where the struct keeps the frame's type word ("chat",
	// "door_closed"), or nil for a message that is never a frame itself.
	typeIndex []int
}

type op struct {
	field   Field
	index   []int
	pointer bool  // a pointer: nil is absent, set is written even when empty
	raw     bool  // []byte holding the message already encoded
	sub     *Plan // for a Message that is a struct
}

// Bind matches the struct type of sample to msg by the names in the
// struct's json tags, embedded structs included. skip names json fields
// that are not sent (a value the reader works out for itself). It fails
// on a struct field the schema lacks and on a schema field the struct
// lacks, so the two cannot drift apart.
func Bind(msg *Msg, sample any, skip ...string) (*Plan, error) {
	return bind(msg, reflect.TypeOf(sample), skip)
}

func bind(msg *Msg, typ reflect.Type, skip []string) (*Plan, error) {
	if typ.Kind() != reflect.Struct {
		return nil, fmt.Errorf("wire: %s binds to %s, which is not a struct", msg.Name, typ)
	}
	plan := &Plan{msg: msg}
	found := map[string]bool{}
	for _, sf := range namedFields(typ, nil) {
		name := sf.name
		if name == "type" && sf.typ.Kind() == reflect.String {
			plan.typeIndex = sf.index
			continue
		}
		if contains(skip, name) {
			continue
		}
		field, ok := msg.FieldByName(name)
		if !ok {
			return nil, fmt.Errorf("wire: %s has no field %q (struct %s)", msg.Name, name, typ)
		}
		o, err := opFor(field, sf)
		if err != nil {
			return nil, fmt.Errorf("wire: %s.%s: %w", msg.Name, name, err)
		}
		plan.ops = append(plan.ops, o)
		found[name] = true
	}
	for _, f := range msg.Fields {
		if !found[f.Name] {
			return nil, fmt.Errorf("wire: struct %s has no field for %s.%s", typ, msg.Name, f.Name)
		}
	}
	return plan, nil
}

type namedField struct {
	name  string
	index []int
	typ   reflect.Type
}

// namedFields lists a struct's json fields, with embedded structs'
// fields in their place. An outer field hides an embedded one of the
// same name, as encoding/json has it.
func namedFields(typ reflect.Type, prefix []int) []namedField {
	var own, inner []namedField
	for k := range typ.NumField() {
		sf := typ.Field(k)
		index := append(append([]int(nil), prefix...), k)
		tag := sf.Tag.Get("json")
		if sf.Anonymous && tag == "" && sf.Type.Kind() == reflect.Struct {
			inner = append(inner, namedFields(sf.Type, index)...)
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if !sf.IsExported() || name == "" || name == "-" {
			continue
		}
		own = append(own, namedField{name: name, index: index, typ: sf.Type})
	}
	for _, f := range inner {
		if !hasName(own, f.name) {
			own = append(own, f)
		}
	}
	return own
}

func hasName(fields []namedField, name string) bool {
	for _, f := range fields {
		if f.name == name {
			return true
		}
	}
	return false
}

func contains(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

// opFor checks that a struct field can hold a schema field and says how
// to read it.
func opFor(field Field, sf namedField) (op, error) {
	o := op{field: field, index: sf.index}
	typ := sf.typ
	if field.Kind == Message && typ.Kind() == reflect.Slice && typ.Elem().Kind() == reflect.Uint8 && !field.Repeated {
		o.raw = true
		return o, nil
	}
	if field.Repeated {
		if typ.Kind() != reflect.Slice {
			return o, fmt.Errorf("a repeated field needs a slice, not %s", typ)
		}
		typ = typ.Elem()
	} else if typ.Kind() == reflect.Pointer {
		o.pointer = true
		typ = typ.Elem()
	}
	want := map[Kind][]reflect.Kind{
		Uint:    {reflect.Uint64, reflect.Uint32, reflect.Uint8, reflect.Uint, reflect.Int},
		Int:     {reflect.Int64, reflect.Int, reflect.Int32},
		Bool:    {reflect.Bool},
		String:  {reflect.String},
		Message: {reflect.Struct},
	}[field.Kind]
	if !slicesContain(want, typ.Kind()) {
		return o, fmt.Errorf("kind %d cannot be written from %s", field.Kind, typ)
	}
	if field.Kind == Message {
		sub, err := bind(field.Msg, typ, nil)
		if err != nil {
			return o, err
		}
		o.sub = sub
	}
	return o, nil
}

func slicesContain(kinds []reflect.Kind, k reflect.Kind) bool {
	for _, have := range kinds {
		if have == k {
			return true
		}
	}
	return false
}

// TypeOf is the frame type word the struct carries.
func (p *Plan) TypeOf(v reflect.Value) string {
	if p.typeIndex == nil {
		return ""
	}
	return v.FieldByIndex(p.typeIndex).String()
}

// Append writes v, a struct of the plan's type, as the message's fields.
// Empty values are left out, as protobuf has it; a set pointer is
// written even when what it points to is empty, so the reader knows it
// was there.
func (p *Plan) Append(buf []byte, v reflect.Value) []byte {
	for k := range p.ops {
		o := &p.ops[k]
		fv := v.FieldByIndex(o.index)
		switch {
		case o.raw:
			if fv.Len() > 0 {
				buf = AppendBytes(buf, o.field.Num, fv.Bytes())
			}
		case o.field.Repeated:
			buf = o.appendList(buf, fv)
		case o.pointer:
			if !fv.IsNil() {
				buf = o.appendOne(buf, fv.Elem(), true)
			}
		default:
			buf = o.appendOne(buf, fv, false)
		}
	}
	return buf
}

// appendOne writes one value; present forces an empty one out too.
func (o *op) appendOne(buf []byte, fv reflect.Value, present bool) []byte {
	num := o.field.Num
	switch o.field.Kind {
	case Uint:
		var n uint64
		if fv.CanUint() {
			n = fv.Uint()
		} else {
			n = uint64(fv.Int())
		}
		if n != 0 || present {
			buf = AppendUint(buf, num, n)
		}
	case Int:
		if n := fv.Int(); n != 0 || present {
			buf = AppendInt(buf, num, n)
		}
	case Bool:
		if fv.Bool() {
			buf = AppendBool(buf, num)
		}
	case String:
		if s := fv.String(); s != "" || present {
			buf = AppendString(buf, num, s)
		}
	case Message:
		// A struct that is not a pointer is written only when it has
		// something in it: the reader fills an Always message in, and
		// leaves any other out, which is what an empty one means.
		opened, start := Open(buf, num)
		opened = o.sub.Append(opened, fv)
		if len(opened) == start && !present {
			return buf
		}
		buf = Close(opened, start)
	}
	return buf
}

func (o *op) appendList(buf []byte, fv reflect.Value) []byte {
	n := fv.Len()
	if n == 0 {
		return buf
	}
	if o.field.Kind == Uint {
		// Packed: one field holding every number.
		opened, start := Open(buf, o.field.Num)
		for k := range n {
			opened = AppendVarint(opened, fv.Index(k).Uint())
		}
		return Close(opened, start)
	}
	for k := range n {
		// Every element is written, an empty one too: a list keeps its
		// length.
		buf = o.appendOne(buf, fv.Index(k), true)
	}
	return buf
}
