package schema_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ubgo/textdata/jsonc"
	"github.com/ubgo/textdata/jsonc/schema"
)

// Source is written as a plain string or as an object; its own
// UnmarshalJSON reads both, so FromStruct cannot derive its shape.
type Source struct {
	From   string `json:"from"`
	Prefix string `json:"prefix"`
}

func (s *Source) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, &s.From)
	}
	type plain Source
	return json.Unmarshal(b, (*plain)(s))
}

func (Source) JSONSchema() *schema.Schema {
	return &schema.Schema{
		Description: "Where the files come from.",
		AnyOf: []*schema.Schema{
			{Types: []string{schema.TypeString}},
			{Types: []string{schema.TypeObject}, AdditionalProperties: schema.False(),
				Properties: map[string]*schema.Schema{"from": {Types: []string{schema.TypeString}}, "prefix": {Types: []string{schema.TypeString}}}},
		},
	}
}

// Mode supplies its schema through a pointer receiver.
type Mode string

func (*Mode) JSONSchema() *schema.Schema {
	return &schema.Schema{Types: []string{schema.TypeString}, Enum: []json.RawMessage{json.RawMessage(`"fast"`), json.RawMessage(`"safe"`)}}
}

type WithProviders struct {
	Sources []Source `json:"sources" doc:"The sources, in order."`
	Main    *Source  `json:"main"`
	Mode    Mode     `json:"mode" doc:"How to run."`
}

func TestFromStructProvider(t *testing.T) {
	s, err := schema.FromStruct(WithProviders{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.JSON()
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{
		`"description": "The sources, in order."`,
		`"description": "Where the files come from."`, // kept: the field has no doc
		`"description": "How to run."`,
		`"fast"`,
		`"type": "null"`, // *Source allows null
	} {
		if !strings.Contains(got, want) {
			t.Errorf("schema lacks %s:\n%s", want, got)
		}
	}
	if strings.Contains(got, `"$defs"`) {
		t.Errorf("a Provider type must not be walked into $defs:\n%s", got)
	}

	src := "{\n  \"sources\": [\"a\", {\"from\": \"b\", \"prfix\": \"x\"}],\n  \"mode\": \"slow\"\n}\n"
	doc, err := jsonc.Parse([]byte(src), jsonc.WithFileName("app.jsonc"))
	if err != nil {
		t.Fatal(err)
	}
	res := schema.Validate(doc, s, schema.StrictKeys())
	var lines []string
	for _, is := range res.Errors {
		lines = append(lines, is.Error())
	}
	msg := strings.Join(lines, "\n")
	for _, want := range []string{`app.jsonc:2:34: sources[1].prfix: unknown key "prfix"`, "app.jsonc:3:11: mode:"} {
		if !strings.Contains(msg, want) {
			t.Errorf("validation errors lack %q:\n%s", want, msg)
		}
	}
}

// Nil is a Provider that breaks its contract.
type Nil struct{}

func (Nil) JSONSchema() *schema.Schema { return nil }

func TestFromStructProviderNil(t *testing.T) {
	_, err := schema.FromStruct(struct {
		N Nil `json:"n"`
	}{})
	if err == nil || !strings.Contains(err.Error(), "JSONSchema returned nil") {
		t.Fatalf("err = %v, want a nil-schema error", err)
	}
}
