package dotenv

import (
	"errors"
	"strings"
	"testing"
)

// TestEdgeCases_EveryMode is one table over the inputs a .env parser most
// often gets wrong, run in both modes. ext and cmp are the value Get returns
// under EscapeExtended and EscapeCompose; "-" means the key is not an active
// pair in that mode. Every input must also render back byte for byte.
func TestEdgeCases_EveryMode(t *testing.T) {
	const none = "-"
	long := strings.Repeat("x", 1<<20)
	tests := []struct {
		name, input, key, ext, cmp string
	}{
		// --- empty files, BOM, line endings ---
		{"empty file", "", "K", none, none},
		{"only blank lines", "\n\n  \n", "K", none, none},
		{"byte order mark", "\ufeffK=v\n", "K", none, "v"},
		{"CRLF", "K=v\r\nL=w\r\n", "L", "w", "w"},
		{"mixed endings", "K=v\r\nL=w\n", "K", "v", "v"},
		{"no final newline", "K=v", "K", "v", "v"},
		{"no final newline after a quote", `K="v"`, "K", "v", "v"},

		// --- export and spacing ---
		{"export", "export K=v\n", "K", "v", "v"},
		{"export with a tab", "export\tK=v\n", "K", "v", "v"},
		{"indented export", "  export K=v\n", "K", none, "v"},
		{"spaces around =", "K  =  v\n", "K", "v", "v"},
		{"colon delimiter", "K: v\n", "K", "v", "v"},

		// --- empty values and values of = ---
		{"empty value", "K=\n", "K", "", ""},
		{"empty double quotes", `K=""` + "\n", "K", "", ""},
		{"empty single quotes", "K=''\n", "K", "", ""},
		{"value of =", "K==\n", "K", "=", "="},
		{"value of ==", "K===\n", "K", "==", "=="},
		{"no key", "=v\n", "", none, none},

		// --- duplicates and invalid keys ---
		{"duplicate key, last wins", "K=1\nK=2\n", "K", "2", "2"},
		{"key with a space", "A B=v\n", "A B", none, none},
		{"key with !", "K!=v\n", "K!", none, none},
		{"Unicode key", "Ключ=v\n", "Ключ", none, "v"},

		// --- Unicode and long lines ---
		{"Unicode value", "K=héllo→ 日本\n", "K", "héllo→ 日本", "héllo→ 日本"},
		{"a 1 MiB line", "K=" + long + "\n", "K", long, long},

		// --- unterminated and nested quotes ---
		{"unterminated double quote", "K=\"open\nL=1\n", "K", "open\nL=1", "open\nL=1"},
		{"unterminated single quote", "K='open\n", "K", "open", "open"},
		{"single quotes in double", `K="it's"` + "\n", "K", "it's", "it's"},
		{"double quotes in single", `K='say "hi"'` + "\n", "K", `say "hi"`, `say "hi"`},
		{"escaped quote in double", `K="a\"b"` + "\n", "K", `a"b`, `a"b`},
		{"escaped quote in single", `K='a\'b'` + "\n", "K", `a\`, "a'b"},

		// --- # in values, inline comments ---
		{"# inside a bare value", "K=a#b\n", "K", "a#b", "a#b"},
		{"# inside double quotes", `K="a #b"` + "\n", "K", "a #b", "a #b"},
		{"# inside single quotes", "K='a #b'\n", "K", "a #b", "a #b"},
		{"inline comment after a space", "K=a # c\n", "K", "a", "a"},
		{"inline comment after a tab", "K=a\t# c\n", "K", "a", "a\t# c"},
		{"inline comment after a quote", `K="a"# c` + "\n", "K", "a", "a"},
		{"value starting with #", "K=#a\n", "K", "#a", "#a"},

		// --- multi-line values ---
		{"multi-line double", "K=\"a\nb\"\n", "K", "a\nb", "a\nb"},
		{"multi-line single", "K='a\nb'\n", "K", "a\nb", "a\nb"},
		{"multi-line backtick", "K=`a\nb`\n", "K", "a\nb", "`a"},
		{"multi-line CRLF", "K=\"a\r\nb\"\r\n", "K", "a\nb", "a\r\nb"},

		// --- escapes in every quote style ---
		{"\\n in double", `K="a\nb"` + "\n", "K", "a\nb", "a\nb"},
		{"\\t in double", `K="a\tb"` + "\n", "K", "a\tb", "a\tb"},
		{"\\a in double", `K="a\ab"` + "\n", "K", `a\ab`, "a\ab"},
		{"\\\\ in double", `K="a\\b"` + "\n", "K", `a\b`, `a\b`},
		{"\\$ in double", `K="a\$b"` + "\n", "K", `a\$b`, "a$$b"},
		{"\\n in single", `K='a\nb'` + "\n", "K", `a\nb`, `a\nb`},
		{"\\n in backticks", "K=`a\\nb`\n", "K", `a\nb`, "`a\\nb`"},
		{"\\n bare", `K=a\nb` + "\n", "K", `a\nb`, `a\nb`},
	}

	for _, tt := range tests {
		for _, m := range modes {
			want := tt.ext
			if m == EscapeCompose {
				want = tt.cmp
			}
			t.Run(tt.name+"/"+m.String(), func(t *testing.T) {
				f := Parse(tt.input, WithEscapes(m))
				got, ok := f.Get(tt.key)
				switch {
				case want == none && ok:
					t.Errorf("Get(%q) = %q, want no active pair", tt.key, got)
				case want != none && !ok:
					t.Errorf("Get(%q) found nothing, want %q", tt.key, want)
				case want != none && got != want:
					t.Errorf("Get(%q) = %q, want %q", tt.key, got, want)
				}
				if f.Render() != tt.input {
					t.Errorf("Render changed the input")
				}
			})
		}
	}
}

// TestExpansion_EveryMode pins variable expansion in both modes: references,
// defaults, unset names, self-reference, cycles and $$. The two modes share
// the expansion engine, so every row holds for both.
func TestExpansion_EveryMode(t *testing.T) {
	tests := []struct {
		name, input, key, want string
		required               bool // a *RequiredError is expected
	}{
		{"braced reference", "A=x\nK=${A}\n", "K", "x", false},
		{"bare reference", "A=x\nK=$A-y\n", "K", "x-y", false},
		{"forward reference", "K=${A}\nA=x\n", "K", "x", false},
		{"missing variable", "K=[${NOPE}]\n", "K", "[]", false},
		{"default when unset", "K=${NOPE:-d}\n", "K", "d", false},
		{"default when empty", "A=\nK=${A:-d}\n", "K", "d", false},
		{"dash default only when unset", "A=\nK=${A-d}\n", "K", "", false},
		{"alternate", "A=1\nK=${A:+alt}\n", "K", "alt", false},
		{"nested default", "K=${NOPE:-${ALSO:-deep}}\n", "K", "deep", false},
		{"required and missing", "K=${NOPE:?needed}\n", "K", "", true},
		{"self-reference", "K=${K}\n", "K", "", false},
		{"self-reference above", "K=1\nK=${K}2\n", "K", "12", false},
		{"two-key cycle", "A=${B}\nB=${A}\nK=[${A}]\n", "K", "[]", false},
		{"$$ is a literal dollar", "A=x\nK=$${A}\n", "K", "${A}", false},
		{"lone dollar", "K=a$\n", "K", "a$", false},
		{"unbalanced brace kept", "K=${A\n", "K", "${A", false},
		{"single quotes are literal", "A=x\nK='${A}'\n", "K", "${A}", false},
		{"double quotes expand", "A=x\nK=\"${A}\"\n", "K", "x", false},
		{"command substitution off", "K=$(echo hi)\n", "K", "$(echo hi)", false},
	}
	for _, tt := range tests {
		for _, m := range modes {
			t.Run(tt.name+"/"+m.String(), func(t *testing.T) {
				f := Parse(tt.input, WithEscapes(m))
				got, _, err := f.GetExpanded(tt.key)
				var re *RequiredError
				if tt.required != errors.As(err, &re) {
					t.Fatalf("GetExpanded err = %v, want RequiredError: %v", err, tt.required)
				}
				if !tt.required && got != tt.want {
					t.Errorf("GetExpanded(%q) = %q, want %q", tt.key, got, tt.want)
				}
			})
		}
	}
}
