package jsonc

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/ubgo/textdata/pos"
)

// widgetsConfig is shaped like a site's settings file: nested objects, a
// list of objects, a map of objects, an embedded struct, a field that
// decodes itself, a ",string" number and a field with no key.
type widgetsConfig struct {
	common
	Name   string            `json:"name"`
	Count  int               `json:"count"`
	Ratio  float64           `json:"ratio,omitempty"`
	On     *bool             `json:"on"`
	Port   int               `json:"port,string"`
	Tags   []string          `json:"tags"`
	Parts  []part            `json:"parts"`
	Owners map[string]person `json:"owners"`
	Extra  any               `json:"extra"`
	Raw    json.RawMessage   `json:"raw"`
	Level  level             `json:"level"`
	Blob   []byte            `json:"blob"`
	Secret string            `json:"-"`
	Plain  string
}

type common struct {
	Version int `json:"version"`
}

type part struct {
	ID    string `json:"id"`
	Price int    `json:"price"`
}

type person struct {
	Email string `json:"email"`
}

// level decodes itself from a word.
type level int

func (l *level) UnmarshalText(b []byte) error {
	switch string(b) {
	case "low":
		*l = 1
	case "high":
		*l = 2
	default:
		return errors.New("unknown level " + string(b))
	}
	return nil
}

func strictDecode(t *testing.T, src string, v any) error {
	t.Helper()
	d, err := Parse([]byte(src), WithFileName("acme.jsonc"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return d.DecodeStrict(v)
}

// A document that fits the type decodes exactly as Decode does.
func TestDecodeStrictValid(t *testing.T) {
	src := `{
  // every rule at once
  "version": 2,
  "name": "widgets",
  "count": 3,
  "on": null,
  "port": "8080",
  "tags": ["a", "b",],
  "parts": [{"id": "w-1", "price": 5}],
  "owners": {"alice": {"email": "alice@example.com"}},
  "extra": {"anything": [1, "x"]},
  "raw": {"kept": true},
  "level": "high",
  "blob": "aGk=",
  "Plain": "by Go name",
}`
	var got, want widgetsConfig
	if err := strictDecode(t, src, &got); err != nil {
		t.Fatalf("DecodeStrict: %v", err)
	}
	d, _ := Parse([]byte(src))
	if err := d.Decode(&want); err != nil {
		t.Fatal(err)
	}
	gb, _ := json.Marshal(got)
	wb, _ := json.Marshal(want)
	if string(gb) != string(wb) || got.Version != 2 || got.Port != 8080 || got.Level != 2 {
		t.Errorf("DecodeStrict = %s, Decode = %s", gb, wb)
	}
}

// Every unknown key is an error at the key, in document order, wherever it
// sits: the top, inside an object in a list, inside a map value. Nothing is
// decoded.
func TestDecodeStrictUnknownKeys(t *testing.T) {
	src := `{
  "name": "widgets",
  "nmae": "typo",
  "parts": [{"id": "w-1", "prise": 5}],
  "owners": {"bob": {"emial": "bob@example.com"}},
  "secret": "has no key",
  "plain": "case differs",
}`
	var got widgetsConfig
	err := strictDecode(t, src, &got)
	var list pos.ErrorList
	if !errors.As(err, &list) {
		t.Fatalf("err = %v, want a pos.ErrorList", err)
	}
	want := []string{
		`acme.jsonc:3:3: nmae: unknown key "nmae"`,
		`acme.jsonc:4:27: parts[0].prise: unknown key "prise"`,
		`acme.jsonc:5:22: owners.bob.emial: unknown key "emial"`,
		`acme.jsonc:6:3: secret: unknown key "secret"`,
		`acme.jsonc:7:3: plain: unknown key "plain"`,
	}
	if len(list) != len(want) {
		t.Fatalf("got %d errors, want %d: %v", len(list), len(want), list)
	}
	for i, e := range list {
		if e.Error() != want[i] {
			t.Errorf("error %d = %q, want %q", i, e.Error(), want[i])
		}
	}
	if got.Name != "" {
		t.Errorf("decoded %q despite errors", got.Name)
	}
}

// A value of the wrong kind is an error at the value, named the way
// schema.Validate names kinds.
func TestDecodeStrictWrongKind(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{`{"count": "3"}`, `acme.jsonc:1:11: count: must be number, got string`},
		{`{"name": 3}`, `acme.jsonc:1:10: name: must be string, got number`},
		{`{"on": "yes"}`, `acme.jsonc:1:8: on: must be boolean, got string`},
		{`{"tags": "a"}`, `acme.jsonc:1:10: tags: must be array, got string`},
		{`{"parts": [{"price": true}]}`, `acme.jsonc:1:22: parts[0].price: must be number, got boolean`},
		{`{"owners": []}`, `acme.jsonc:1:12: owners: must be object, got array`},
		{`{"parts": ["w-1"]}`, `acme.jsonc:1:12: parts[0]: must be object, got string`},
		{`{"port": 8080}`, ``}, // ",string" also takes the plain number
		{`[1]`, `acme.jsonc:1:1: (root): must be object, got array`},
	} {
		var got widgetsConfig
		err := strictDecode(t, c.src, &got)
		if c.want == "" {
			// encoding/json refuses a plain number for ",string"; the walk
			// lets it through and the decoder's error is kept.
			if err == nil {
				t.Errorf("%s: no error", c.src)
			}
			continue
		}
		if err == nil || err.Error() != c.want {
			t.Errorf("%s: err = %v, want %q", c.src, err, c.want)
		}
	}
}

// A value the walk cannot rule out is left to encoding/json, and named at
// its position when its path can be found.
func TestDecodeStrictDecoderErrors(t *testing.T) {
	var small struct {
		N int8 `json:"n"`
	}
	err := strictDecode(t, `{
  "n": 300
}`, &small)
	if err == nil || !strings.HasPrefix(err.Error(), "acme.jsonc:2:8: n: must be int8, got number") {
		t.Errorf("overflow: err = %v", err)
	}
	var lv widgetsConfig
	if err := strictDecode(t, `{"level": "medium"}`, &lv); err == nil || !strings.Contains(err.Error(), "unknown level medium") {
		t.Errorf("text unmarshaler: err = %v", err)
	}
}

// Decoding into something that is not a pointer is encoding/json's error;
// an empty document decodes to nothing, as with Decode.
func TestDecodeStrictTargets(t *testing.T) {
	d, _ := Parse([]byte(`{"name": "x"}`))
	var c widgetsConfig
	var inv *json.InvalidUnmarshalError
	if err := d.DecodeStrict(c); !errors.As(err, &inv) {
		t.Errorf("non-pointer: err = %v", err)
	}
	var m map[string]int
	if err := strictDecode(t, `{"a": 1, "b": "2"}`, &m); err == nil || err.Error() != `acme.jsonc:1:15: b: must be number, got string` {
		t.Errorf("map: err = %v", err)
	}
	var anyv any
	if err := strictDecode(t, `{"a": [1, {"b": null}]}`, &anyv); err != nil {
		t.Errorf("any: err = %v", err)
	}
}

// An outer field wins over an embedded one with the same key, as in
// encoding/json; a pointer to an embedded struct lends its fields too.
func TestDecodeStrictEmbedded(t *testing.T) {
	type Inner struct {
		Name string `json:"name"`
		Deep int    `json:"deep"`
	}
	type outer struct {
		*Inner
		Name int `json:"name"`
	}
	var o outer
	if err := strictDecode(t, `{"name": 3, "deep": 1}`, &o); err != nil {
		t.Fatalf("err = %v", err)
	}
	if err := strictDecode(t, `{"name": "x"}`, &o); err == nil || !strings.Contains(err.Error(), "name: must be number, got string") {
		t.Errorf("outer wins: err = %v", err)
	}
}
