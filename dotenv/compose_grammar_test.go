package dotenv

import (
	"strings"
	"testing"
)

// cgGodotenv is compose-go's file loader, where the byte order mark is
// dropped before parsing.
const cgGodotenv = "https://github.com/compose-spec/compose-go/blob/v2.18.0/dotenv/godotenv.go"

// TestEscapeCompose_Grammar pins the line grammar EscapeCompose shares with
// compose-go v2.18.0, beyond quote decoding (compose_escapes_test.go covers
// that): where an inline comment starts, what a carriage return inside a
// quoted value means, that a backtick is plain text, the byte order mark, the
// key charset and the blanks around a key and a value. Each row names the
// compose-go line that decides it, and the file must render back unchanged.
func TestEscapeCompose_Grammar(t *testing.T) {
	tests := []struct {
		rule     string
		source   string
		input    string
		key      string
		get      string
		expanded string
	}{
		// --- inline comments: a space before '#', nothing else ---
		{rule: "a tab before # is part of the value", source: cgParser + "#L168",
			input: "K=a\t#b\n", key: "K", get: "a\t#b", expanded: "a\t#b"},
		{rule: "a space before # starts a comment", source: cgParser + "#L168",
			input: "K=a #b\n", key: "K", get: "a", expanded: "a"},
		{rule: "a tab then a space before # trims the tab", source: cgParser + "#L168-L169",
			input: "K=a\t #b\n", key: "K", get: "a", expanded: "a"},
		{rule: "the value is trimmed with unicode.IsSpace", source: cgParser + "#L169",
			input: "K=a\v \n", key: "K", get: "a", expanded: "a"},

		// --- carriage returns inside a quoted value are kept ---
		{rule: "a CR before a break inside double quotes is kept", source: cgParser + "#L177-L193",
			input: "K=\"a\r\nb\"\r\n", key: "K", get: "a\r\nb", expanded: "a\r\nb"},
		{rule: "a CR before a break inside single quotes is kept", source: cgParser + "#L177-L193",
			input: "K='a\r\nb\r\nc'\r\n", key: "K", get: "a\r\nb\r\nc", expanded: "a\r\nb\r\nc"},
		{rule: "a backslash before CR LF pairs with the CR", source: cgParser + "#L182-L191",
			input: "K=\"a\\\r\nb\"\n", key: "K", get: "a\\\r\nb", expanded: "a\\\r\nb"},
		{rule: "the CR after the closing quote ends the line", source: cgParser + "#L214",
			input: "K=\"a\nb\"\r\n", key: "K", get: "a\nb", expanded: "a\nb"},

		// --- backticks are not quotes ---
		{rule: "a backtick value is plain text", source: cgParser + "#L267-L279",
			input: "K=`a b`\n", key: "K", get: "`a b`", expanded: "`a b`"},
		{rule: "a backtick value is interpolated", source: cgParser + "#L162-L171",
			input: "A=z\nK=`$A`\n", key: "K", get: "`$A`", expanded: "`z`"},
		{rule: "a backtick value ends at space-hash", source: cgParser + "#L168",
			input: "K=`a #b`\n", key: "K", get: "`a", expanded: "`a"},
		{rule: "a backtick value does not span lines", source: cgParser + "#L164",
			input: "K=`a\nB=1`\n", key: "B", get: "1`", expanded: "1`"},

		// --- byte order mark, keys and blanks ---
		{rule: "a leading byte order mark is skipped", source: cgGodotenv + "#L56-L58",
			input: "\ufeffK=v\n", key: "K", get: "v", expanded: "v"},
		{rule: "a key may hold any Unicode letter or digit", source: cgParser + "#L128-L133",
			input: "Ключ_é9=v\n", key: "Ключ_é9", get: "v", expanded: "v"},
		{rule: "blanks around the key are isSpace", source: cgParser + "#L116-L118",
			input: " K\v=v\n", key: "K", get: "v", expanded: "v"},
		{rule: "blanks before the value are isSpace", source: cgParser + "#L155",
			input: "K=\v \"q\"\n", key: "K", get: "q", expanded: "q"},
		{rule: "leading blanks before export", source: cgParser + "#L82,L105-L109",
			input: "  export K=v\n", key: "K", get: "v", expanded: "v"},
	}

	for _, tt := range tests {
		t.Run(tt.rule, func(t *testing.T) {
			f := Parse(tt.input, WithEscapes(EscapeCompose))
			get, ok := f.Get(tt.key)
			if !ok {
				t.Fatalf("key %q not found in %q (%s)", tt.key, tt.input, tt.source)
			}
			if get != tt.get {
				t.Errorf("Get = %q, want %q (%s)", get, tt.get, tt.source)
			}
			exp, _, err := f.GetExpanded(tt.key)
			if err != nil {
				t.Fatalf("GetExpanded: %v", err)
			}
			if exp != tt.expanded {
				t.Errorf("GetExpanded = %q, want %q (%s)", exp, tt.expanded, tt.source)
			}
			if got := f.Render(); got != tt.input {
				t.Errorf("Render changed the file:\n got %q\nwant %q", got, tt.input)
			}
		})
	}
}

// TestEscapeExtended_GrammarUnchanged pins that the default mode reads the
// same inputs as it always has, so files already on disk keep their meaning.
// found=false means the line is not a pair in the default grammar. The lines
// it dropped up to v0.1.10 and reads since v0.1.11 (a byte order mark, an
// indented export, a Unicode key) are in TestOnceDroppedLines.
func TestEscapeExtended_GrammarUnchanged(t *testing.T) {
	tests := []struct {
		input string
		key   string
		get   string
		found bool
	}{
		{"K=a\t#b\n", "K", "a", true},
		{"K=a\v\n", "K", "a\v", true},
		{"K=\"a\r\nb\"\r\n", "K", "a\nb", true},
		{"K='a\r\nb'\r\n", "K", "a\nb", true},
		{"K=`a b`\n", "K", "a b", true},
		{"\u00a0K=v\n", "K", "", false},
	}
	for _, tt := range tests {
		f := Parse(tt.input)
		got, ok := f.Get(tt.key)
		if ok != tt.found || got != tt.get {
			t.Errorf("%q: Get(%q) = %q, %v; want %q, %v", tt.input, tt.key, got, ok, tt.get, tt.found)
		}
		if f.Render() != tt.input {
			t.Errorf("%q: Render changed the file to %q", tt.input, f.Render())
		}
	}
}

// TestEscapeCompose_SetWritesWhatComposeReads pins the writer side of the
// grammar: under EscapeCompose, Set never writes a backtick quote (Compose
// would keep the backticks as text), keeps a literal '$' in single quotes with
// \' for a quote, double-quotes a bare value a tab-hash would split, and keeps
// a CRLF file's value breaks as bare line feeds so no CR is added.
func TestEscapeCompose_SetWritesWhatComposeReads(t *testing.T) {
	tests := []struct {
		src, value, want string
	}{
		{"K=1\n", "it's $5", `K='it\'s $5'` + "\n"},
		{"K=1\n", `p$ss\`, "K=\"p$ss\\\\\"\n"},
		{"K=1\n", "$`", "K='$`'\n"},
		{"K=1\n", "a\t#b", "K=\"a\t#b\"\n"},
		{"K=1\r\n", "a\nb", "K=\"a\nb\"\r\n"},
		{"K=1\r\n", "$a\r\nb", "K='$a\r\nb'\r\n"},
		{"K=\"1\"\tjunk\n", "v", "K=\"v\"\tjunk\n"},
		{"\ufeffK=1\n", "2", "\ufeffK=2\n"},
	}
	for _, tt := range tests {
		f := Parse(tt.src, WithEscapes(EscapeCompose))
		f.Set("K", tt.value)
		got := f.Render()
		if got != tt.want {
			t.Errorf("Set(%q) on %q rendered %q, want %q", tt.value, tt.src, got, tt.want)
		}
		if strings.Contains(got, "`") && !strings.Contains(tt.value, "`") {
			t.Errorf("Set(%q) wrote a backtick quote: %q", tt.value, got)
		}
		back, _ := Parse(got, WithEscapes(EscapeCompose)).Get("K")
		if back != tt.value {
			t.Errorf("Set(%q) read back %q from %q", tt.value, back, got)
		}
	}
}

// TestEscapeCompose_UnsetKeepsTheBOMFirst pins that commenting out the first
// pair of a file with a byte order mark puts the marker after the mark, so the
// line is still a disabled pair after a reload, and Restore brings it back.
func TestEscapeCompose_UnsetKeepsTheBOMFirst(t *testing.T) {
	const src = "\ufeffK=v\n"
	f := Parse(src, WithEscapes(EscapeCompose))
	f.Unset("K", false)
	if got := f.Render(); got != "\ufeff# K=v\n" {
		t.Fatalf("Unset rendered %q", got)
	}
	g := Parse(f.Render(), WithEscapes(EscapeCompose))
	if d := g.Disabled(); len(d) != 1 || d[0].Key != "K" {
		t.Fatalf("reloaded disabled pairs = %v", d)
	}
	if !g.Restore("K") || g.Render() != src {
		t.Errorf("Restore after reload rendered %q, want %q", g.Render(), src)
	}
}
