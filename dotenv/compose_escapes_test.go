package dotenv

import "testing"

// cgParser and cgTests are the compose-go sources every row below is taken
// from, pinned at the release the rows were checked against. EscapeCompose
// promises to read a .env exactly as Docker Compose does; each row names the
// compose-go line or test that decides its answer, so a reader can check the
// claim instead of trusting it.
const (
	cgParser   = "https://github.com/compose-spec/compose-go/blob/v2.18.0/dotenv/parser.go"
	cgTests    = "https://github.com/compose-spec/compose-go/blob/v2.18.0/dotenv/godotenv_test.go"
	cgTemplate = "https://github.com/compose-spec/compose-go/blob/v2.18.0/template/template.go"
)

// TestEscapeCompose_MatchesComposeGo walks every rule compose-go applies to a
// value and asserts EscapeCompose gives the same answer: get is the decoded
// value (Get), expanded the interpolated value Compose would hand a container
// (GetExpanded).
func TestEscapeCompose_MatchesComposeGo(t *testing.T) {
	tests := []struct {
		rule     string
		source   string // the compose-go line or test that decides it
		input    string
		key      string
		get      string
		expanded string
	}{
		// --- double quotes: escapes decoded, then interpolated ---
		{rule: "\\n is a newline", source: cgTests + "#L355",
			input: `K="bar\nbaz"` + "\n", key: "K", get: "bar\nbaz", expanded: "bar\nbaz"},
		{rule: "every XSI echo escape", source: cgTests + "#L361",
			input: `K="Z\aZ\bZ\fZ\nZ\rZ\tZ\vZ\\Z\0123Z"` + "\n", key: "K",
			get: "Z\aZ\bZ\fZ\nZ\rZ\tZ\vZ\\ZSZ", expanded: "Z\aZ\bZ\fZ\nZ\rZ\tZ\vZ\\ZSZ"},
		{rule: "\\\" is a quote and does not close", source: cgParser + "#L195-L200",
			input: `K="say \"hi\""` + "\n", key: "K", get: `say "hi"`, expanded: `say "hi"`},
		{rule: "\\\\ pairs before the next escape", source: cgTests + "#L398",
			input: `K="bar\\\n\ b\az"` + "\n", key: "K", get: "bar\\\n\\ b\az", expanded: "bar\\\n\\ b\az"},
		{rule: "\\\\ before the closing quote closes it", source: cgTests + "#L400",
			input: `K="bar\nbaz\\"` + "\n", key: "K", get: "bar\nbaz\\", expanded: "bar\nbaz\\"},
		{rule: "an unknown escape stays as written", source: cgParser + "#L19",
			input: `K="C:\Users\q"` + "\n", key: "K", get: `C:\Users\q`, expanded: `C:\Users\q`},
		{rule: "\\x \\u \\U are not decoded", source: cgTests + "#L410-L413",
			input: `K="\x07\u12e4\U00101234"` + "\n", key: "K",
			get: `\x07\u12e4\U00101234`, expanded: `\x07\u12e4\U00101234`},
		{rule: "\\c matches the pattern but is no escape", source: cgParser + "#L249-L252",
			input: `K="a\cb"` + "\n", key: "K", get: `a\cb`, expanded: `a\cb`},

		// --- octal: \0 plus up to three digits, the 0 dropped ---
		{rule: "\\0NNN is octal", source: cgTests + "#L408",
			input: `K="\0123"` + "\n", key: "K", get: "S", expanded: "S"},
		{rule: "\\0 alone becomes a lone backslash", source: cgParser + "#L236-L252",
			input: `K="a\0b"` + "\n", key: "K", get: `a\b`, expanded: `a\b`},
		{rule: "\\0 with too few digits keeps them, 0 dropped", source: cgParser + "#L236-L252",
			input: `K="\012"` + "\n", key: "K", get: `\12`, expanded: `\12`},
		{rule: "\\0 out of byte range keeps its text, 0 dropped", source: cgParser + "#L236-L252",
			input: `K="\0400"` + "\n", key: "K", get: `\400`, expanded: `\400`},
		{rule: "\\0 octal above 127 is the rune, UTF-8 encoded", source: cgParser + "#L249-L253",
			input: `K="\0351"` + "\n", key: "K", get: "\u00e9", expanded: "\u00e9"},
		{rule: "a decoded $ is a reference", source: cgParser + "#L207",
			input: "A=z\n" + `K="\0044A"` + "\n", key: "K", get: "$A", expanded: "z"},

		// --- \$ and $$ ---
		{rule: "\\$ is a literal dollar, never a reference", source: cgTests + "#L242-L245",
			input: "BAR=z\n" + `K="foo\$BAR"` + "\n", key: "K", get: "foo$$BAR", expanded: "foo$BAR"},
		{rule: "\\${...} is literal too", source: cgTests + "#L247-L250",
			input: "BAR=z\n" + `K="foo\${BAR}"` + "\n", key: "K", get: "foo$${BAR}", expanded: "foo${BAR}"},
		{rule: "\\$ beside a live reference", source: cgTests + "#L252-L255",
			input: "FOO=test\n" + `BAR="foo\${FOO} ${FOO}"` + "\n", key: "BAR",
			get: "foo$${FOO} ${FOO}", expanded: "foo${FOO} test"},
		{rule: "\\\\$ is a backslash then a reference", source: cgParser + "#L19",
			input: "A=z\n" + `K="\\$A"` + "\n", key: "K", get: `\$A`, expanded: `\z`},
		{rule: "$$ is a literal dollar", source: cgTemplate + "#L29-L46",
			input: "A=z\n" + `K="$$A"` + "\n", key: "K", get: "$$A", expanded: "$A"},
		{rule: "a literal dollar stays literal through a reference", source: cgParser + "#L207",
			input: `A="\$X"` + "\n" + `K="${A}"` + "\n", key: "K", get: "${A}", expanded: "$X"},

		// --- single quotes: nothing decoded, nothing interpolated, \' kept open ---
		{rule: "single quotes decode nothing", source: cgTests + "#L343",
			input: `K='\n'` + "\n", key: "K", get: `\n`, expanded: `\n`},
		{rule: "single quotes never interpolate", source: cgParser + "#L202-L214",
			input: "A=z\n" + `K='$A \$A'` + "\n", key: "K", get: `$A \$A`, expanded: `$A \$A`},
		{rule: "\\' is a quote and does not close", source: cgParser + "#L195-L200",
			input: `K='it\'s'` + "\n", key: "K", get: "it's", expanded: "it's"},
		{rule: "\\\\ in single quotes stays two bytes", source: cgParser + "#L182-L191",
			input: `K='a\\b'` + "\n", key: "K", get: `a\\b`, expanded: `a\\b`},
		{rule: "\\\\ before the closing single quote closes it", source: cgParser + "#L182-L191",
			input: `K='a\\'` + "\n", key: "K", get: `a\\`, expanded: `a\\`},

		// --- unquoted: no escapes, comment at space-hash, interpolated ---
		{rule: "unquoted decodes nothing", source: cgTests + "#L356",
			input: `K=a\tb` + "\n", key: "K", get: `a\tb`, expanded: `a\tb`},
		{rule: "unquoted \\$ is a backslash then a reference", source: cgParser + "#L162-L171",
			input: "A=z\n" + `K=\$A` + "\n", key: "K", get: `\$A`, expanded: `\z`},
		{rule: "unquoted inline comment and trailing space", source: cgTests + "#L377-L379",
			input: "K=bar # this is foo\n", key: "K", get: "bar", expanded: "bar"},
		{rule: "unquoted hash without a space is text", source: cgTests + "#L380",
			input: "K=123#not-a-comment\n", key: "K", get: "123#not-a-comment", expanded: "123#not-a-comment"},

		// --- multi-line, export, comments ---
		{rule: "a double-quoted value spans lines", source: cgParser + "#L177-L181",
			input: "K=\"line one\nline\\ttwo\"\n", key: "K", get: "line one\nline\ttwo", expanded: "line one\nline\ttwo"},
		{rule: "a single-quoted value spans lines", source: cgParser + "#L177-L181",
			input: "K='line one\nline\\ttwo'\n", key: "K", get: "line one\nline\\ttwo", expanded: "line one\nline\\ttwo"},
		{rule: "a backslash ending a line escapes nothing on the next", source: cgParser + "#L182-L191",
			input: "K=\"a\\\n\"\n", key: "K", get: "a\\\n", expanded: "a\\\n"},
		{rule: "export is dropped", source: cgParser + "#L104-L109",
			input: `export K="x\ty"` + "\n", key: "K", get: "x\ty", expanded: "x\ty"},
		{rule: "comment lines are skipped", source: cgParser + "#L81-L98",
			input: "# K=\"no\"\nK=\"yes\\n\" # trailing\n", key: "K", get: "yes\n", expanded: "yes\n"},
	}

	for _, tt := range tests {
		t.Run(tt.rule, func(t *testing.T) {
			f := Parse(tt.input, WithEscapes(EscapeCompose))
			get, ok := f.Get(tt.key)
			if !ok {
				t.Fatalf("key %q not found in %q", tt.key, tt.input)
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

// TestEscapeCompose_SetRoundTrips pins that a value written with Set under
// EscapeCompose reads back unchanged under EscapeCompose. The case that needs
// care is a value holding '$' and ending in a backslash: single-quoted it
// would end in `\'`, which Compose reads as an escaped quote, so it must take
// another delimiter.
func TestEscapeCompose_SetRoundTrips(t *testing.T) {
	values := []string{
		`p$ss\`,
		`a\nb`,
		"tab\there",
		`\$`,
		`\0123`,
		`it's $5`,
		"line one\nline two",
		`C:\new\tools`,
		`say "hi"`,
	}
	for _, v := range values {
		f := Parse("K=1\n", WithEscapes(EscapeCompose))
		f.Set("K", v)
		g := Parse(f.Render(), WithEscapes(EscapeCompose))
		if got, _ := g.Get("K"); got != v {
			t.Errorf("Set(%q) rendered %q, read back %q", v, f.Render(), got)
		}
	}
}

// TestEscapeExtended_Unchanged pins that the compose work left the default
// mode alone: the sequences only Compose decodes stay as written.
func TestEscapeExtended_Unchanged(t *testing.T) {
	const src = `K="\a\b\f\v\0123\$A"` + "\n" + `S='it\'s'` + "\n"
	f := Parse(src)
	if got, _ := f.Get("K"); got != `\a\b\f\v\0123\$A` {
		t.Errorf("Get(K) = %q, want every sequence kept", got)
	}
	// Single quotes stay fully literal: the value closes at the first quote.
	if got, _ := f.Get("S"); got != `it\` {
		t.Errorf("Get(S) = %q, want the value to close at the first quote", got)
	}
	f.Set("P", `p$ss\`)
	if got := f.Render(); got != src+`P='p$ss\'`+"\n" {
		t.Errorf("Set under EscapeExtended rendered %q, want single quotes as before", got)
	}
}
