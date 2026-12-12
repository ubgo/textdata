package jsonc

import (
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/ubgo/textdata/path"
	"github.com/ubgo/textdata/pos"
)

// DecodeStrict decodes the document into v like Decode, after checking it
// against v's type: a key the target struct does not declare, and a value
// of the wrong kind (a string where a number goes, an object where a list
// goes), are errors at the key's or the value's file:line:col, all of them
// in document order (a pos.ErrorList). Nothing is decoded when one is found.
//
// Why it exists: Decode follows encoding/json, which skips a key it does
// not know, so a typo in a hand-written config file silently does nothing.
// schema.Validate with StrictKeys catches that too, but needs a schema and
// links the schema package (reflection over tags, regular expressions, big
// numbers); DecodeStrict needs only the Go type, for a program that wants
// strict config files and a small binary.
//
// The rules follow encoding/json's: a field's key is its json tag name, or
// its Go name when the tag gives none; a field tagged "-" has no key; an
// embedded struct without a tag name lends its fields to the outer one; a
// type that decodes itself (json.Unmarshaler, or encoding.TextUnmarshaler
// given a string) is not looked into; null fits every type; a map's values
// are checked against its element type, an interface takes anything. One
// difference: a key must match the field's name exactly, where
// encoding/json also accepts other letter cases, because a config file's
// keys are the names its documentation gives.
//
// Values the walk cannot rule out (a number too big for an int8, a
// fraction for an int) are reported by encoding/json, at the value's
// position when its path can be found.
func (d *Doc) DecodeStrict(v any) error {
	b, err := d.JSON()
	if err != nil {
		return err
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return d.Decode(v) // encoding/json's own InvalidUnmarshalError
	}
	if d.root != nil {
		var errs pos.ErrorList
		d.strictValue(d.root, rv.Type().Elem(), nil, false, &errs)
		if len(errs) > 0 {
			errs.Sort()
			return errs.Err()
		}
	}
	if err := json.Unmarshal(b, v); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) && te.Field != "" {
			if p, perr := d.Pos(te.Field); perr == nil {
				return pos.Errorf(d.opts.file, p, "%s: must be %s, got %s", te.Field, te.Type, te.Value)
			}
		}
		return fmt.Errorf("jsonc: decode: %w", err)
	}
	return nil
}

var (
	jsonUnmarshalerType = reflect.TypeFor[json.Unmarshaler]()
	textUnmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]()
)

// strictValue checks n against t and adds what does not fit to errs.
// quoted is a field tagged ",string": its number or bool arrives as a string.
func (d *Doc) strictValue(n *node, t reflect.Type, p path.Path, quoted bool, errs *pos.ErrorList) {
	if n.kind == KindNull {
		return
	}
	if decodesItself(t, jsonUnmarshalerType) {
		return
	}
	if n.kind == KindString && decodesItself(t, textUnmarshalerType) {
		return
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	want := ""
	switch t.Kind() {
	case reflect.Interface:
		return
	case reflect.Struct:
		if n.kind != KindObject {
			want = "object"
			break
		}
		fields := jsonFields(t)
		for _, it := range n.items {
			child := p.Append(path.Key(it.key))
			f, ok := fields[it.key]
			if !ok {
				errs.Add(pos.Errorf(d.opts.file, d.at(it.keyStart), "%s: unknown key %q", child, it.key))
				continue
			}
			d.strictValue(it.value, f.typ, child, f.quoted, errs)
		}
	case reflect.Map:
		if n.kind != KindObject {
			want = "object"
			break
		}
		for _, it := range n.items {
			d.strictValue(it.value, t.Elem(), p.Append(path.Key(it.key)), false, errs)
		}
	case reflect.Slice, reflect.Array:
		if t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8 && n.kind == KindString {
			return // []byte is base64 text
		}
		if n.kind != KindArray {
			want = "array"
			break
		}
		for i, it := range n.items {
			d.strictValue(it.value, t.Elem(), p.Append(path.Index(i)), false, errs)
		}
	case reflect.String:
		if n.kind != KindString {
			want = "string"
		}
	case reflect.Bool:
		if n.kind != KindBool && !(quoted && n.kind == KindString) {
			want = "boolean"
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		if n.kind != KindNumber && !(quoted && n.kind == KindString) {
			want = "number"
		}
	}
	if want != "" {
		errs.Add(pos.Errorf(d.opts.file, d.at(n.start), "%s: must be %s, got %s", shown(p), want, kindName(n.kind)))
	}
}

// kindName is k as JSON Schema names it, the words schema.Validate uses.
func kindName(k Kind) string {
	if k == KindBool {
		return "boolean"
	}
	return k.String()
}

// shown is a path as a message names it; the root has no path.
func shown(p path.Path) string {
	if len(p) == 0 {
		return "(root)"
	}
	return p.String()
}

// decodesItself reports whether t, or a pointer to it, implements iface.
func decodesItself(t, iface reflect.Type) bool {
	return t.Implements(iface) || (t.Kind() != reflect.Pointer && reflect.PointerTo(t).Implements(iface))
}

// jsonField is one key a struct type accepts.
type jsonField struct {
	typ    reflect.Type
	quoted bool
}

// jsonFields are the keys struct type t accepts, by encoding/json's rules:
// an outer field wins over an embedded one of the same name.
func jsonFields(t reflect.Type) map[string]jsonField {
	out := map[string]jsonField{}
	var embedded []reflect.Type
	for i := range t.NumField() {
		sf := t.Field(i)
		tag := sf.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		ft := sf.Type
		if sf.Anonymous && name == "" {
			et := ft
			if et.Kind() == reflect.Pointer {
				et = et.Elem()
			}
			if et.Kind() == reflect.Struct {
				embedded = append(embedded, et)
				continue
			}
		}
		if !sf.IsExported() {
			continue
		}
		if name == "" {
			name = sf.Name
		}
		out[name] = jsonField{typ: ft, quoted: hasOpt(opts, "string")}
	}
	for _, et := range embedded {
		for k, f := range jsonFields(et) {
			if _, taken := out[k]; !taken {
				out[k] = f
			}
		}
	}
	return out
}

// hasOpt reports whether the comma-separated tag options hold opt.
func hasOpt(opts, opt string) bool {
	for _, o := range strings.Split(opts, ",") {
		if o == opt {
			return true
		}
	}
	return false
}
