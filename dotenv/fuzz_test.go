package dotenv

import (
	"strings"
	"testing"
)

// modes is every EscapeMode; a property that holds for one must hold for both.
var modes = []EscapeMode{EscapeExtended, EscapeCompose}

// FuzzParseRender asserts the package's central invariant against arbitrary
// input: parsing and re-rendering an untouched file returns it byte for byte.
//
// Example-based tests only cover the shapes someone thought of. Any input at all
// is valid here, since an unrecognised line is meant to survive verbatim rather
// than be normalised.
func FuzzParseRender(f *testing.F) {
	for _, s := range []string{
		"", "\n", "A=1\n", "A=1", "# c\n\nA=1\n",
		"A=\"multi\nline\"\n", "A='lit'\n", "A=`tick`\n",
		"A=1\r\nB=2\r\n", "export A=1 # note\n", "not a pair\n",
		"A=${B}\n", "A=$$\n", "A=\"unterminated\n", "=bad\n",
		"A=a=b\n", "   \n\t\n", "A=héllo\n", "A=\\\n",
		"\ufeffA=1\n", "A=\"x\r\ny\"\r\n", "Ключ=v\n", "A=a\t#b\n",
		"  export A=1\n", "\ufeff\texport Ключ: v\n",
	} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, in string) {
		for _, m := range modes {
			if got := Parse(in, WithEscapes(m)).Render(); got != in {
				t.Errorf("%v: round trip changed the input:\n got: %q\nwant: %q", m, got, in)
			}
		}
	})
}

// FuzzParseIsIdempotent asserts re-parsing rendered output yields the same
// result, so a file cannot drift by being processed repeatedly.
func FuzzParseIsIdempotent(f *testing.F) {
	for _, s := range []string{"A=1\n", "A=\"x\ny\"\n", "# c\nA=1\n", "A=`t`\n"} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, in string) {
		for _, m := range modes {
			once := Parse(in, WithEscapes(m)).Render()
			if twice := Parse(once, WithEscapes(m)).Render(); once != twice {
				t.Errorf("%v: parsing is not idempotent:\n once: %q\ntwice: %q", m, once, twice)
			}
		}
	})
}

// FuzzSetRoundTrip is the editor's guarantee: whatever value Set writes, the
// parser reads back identically, for ANY value — both the raw value and its
// expanded meaning.
//
// This is the property that caught the backtick-quoting bug — the renderer had
// not learned about a delimiter the parser had.
func FuzzSetRoundTrip(f *testing.F) {
	for _, s := range []string{
		"", "simple", "with space", "multi\nline", `"quoted"`, "'single'",
		"`backtick`", `back\slash`, "#hash", "$VAR", "a=b", "héllo", "\t",
		"a\r\nb", "a\r", "\r", "$\r\n'`", "it's $5", `p$ss\`, "\va\v", "a\t#b",
	} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, value string) {
		// Each mode, each line ending, and each source style the edited entry
		// may start from: bare, a literal quote with a spaced comment, a double
		// quote with a tight one, a quote followed by text that is no comment,
		// and a leading byte order mark.
		for _, m := range modes {
			for _, src := range []string{
				"K=placeholder\n", "A=x\nK='p' # c\n", "A=x\nK=\"p\"#c\n", "A=x\r\nK=p\r\n",
				"K=\"p\" junk\n", "\ufeffK=p\n", "  export K=p # c\n",
			} {
				setRoundTrip(t, m, src, value)
			}
		}
	})
}

// setRoundTrip is FuzzSetRoundTrip's check for one mode and source.
func setRoundTrip(t *testing.T, m EscapeMode, src, value string) {
	t.Helper()
	file := Parse(src, WithEscapes(m))
	file.Set("K", value)
	rendered := file.Render()

	reread := Parse(rendered, WithEscapes(m))
	back, ok := reread.Get("K")
	if !ok {
		t.Fatalf("%v: Set(%q) produced output with no K:\n%q", m, value, rendered)
	}
	if back != value {
		t.Errorf("%v: Set(%q) → Get = %q\nrendered: %q", m, value, back, rendered)
	}

	// The meaning must survive too: what GetExpanded reports in this
	// session is what it reports after the file is read again.
	mem, _, memErr := file.GetExpanded("K")
	disk, _, diskErr := reread.GetExpanded("K")
	if mem != disk || (memErr == nil) != (diskErr == nil) {
		t.Errorf("%v: Set(%q): GetExpanded in memory = %q (%v), re-read = %q (%v)\nrendered: %q", m, value, mem, memErr, disk, diskErr, rendered)
	}
	// The file around the edit is untouched, and a second Set of the
	// same value is a no-op.
	if got, _ := file.Get("K"); got != value {
		t.Errorf("%v: Get after Set(%q) = %q", m, value, got)
	}
	if again := Parse(rendered, WithEscapes(m)); again.Set("K", value) || again.Render() != rendered {
		t.Errorf("%v: Set(%q) on the re-read file changed it:\n%q\n%q", m, value, rendered, again.Render())
	}
}

// FuzzSetIsIdempotent asserts a repeated edit produces no churn, which is what
// makes running a tool twice safe in version control.
func FuzzSetIsIdempotent(f *testing.F) {
	for _, s := range []string{"", "x", "with space", "multi\nline"} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, value string) {
		for _, m := range modes {
			file := Parse("K=start\n# keep me\n", WithEscapes(m))
			file.Set("K", value)
			once := file.Render()
			file.Set("K", value)

			if twice := file.Render(); twice != once {
				t.Errorf("%v: Set(%q) twice differs:\n once: %q\ntwice: %q", m, value, once, twice)
			}
			if !strings.Contains(once, "# keep me") {
				t.Errorf("%v: Set(%q) destroyed the comment:\n%q", m, value, once)
			}
		}
	})
}

// FuzzExpandTerminates asserts expansion always halts and never panics, whatever
// tangle of references the input contains.
func FuzzExpandTerminates(f *testing.F) {
	for _, s := range []string{
		"A=${B}\nB=${A}\n", "A=${A}\n", "A=${B:-${C:-${A}}}\n",
		"A=$$\n", "A=${\n", "A=$(\n", "A=${:-}\n", "A=$\n",
		"A=${B:?}\n", "A=${B:+${C}}\n", "A=$$$$$\n",
	} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, in string) {
		for _, m := range modes {
			file := Parse(in, WithEscapes(m))
			// A panic or a hang is the failure; the values are unchecked
			// because arbitrary input has no expected output.
			for _, k := range file.Keys() {
				_, _, _ = file.GetExpanded(k)
			}
			_, _ = file.ExpandedMap()
		}
	})
}

// FuzzAppendRoundTrip extends the editor's guarantee to literal placement:
// whatever Append writes, the parser reads back identically.
func FuzzAppendRoundTrip(f *testing.F) {
	for _, s := range []string{"", "x", "with space", "multi\nline", "#hash", "`tick`"} {
		f.Add("A=1\n", s)
	}
	f.Add("", "v")
	f.Add("A=1\r\n", "v")

	f.Fuzz(func(t *testing.T, src, value string) {
		for _, m := range modes {
			appendRoundTrip(t, m, src, value)
		}
	})
}

// appendRoundTrip is FuzzAppendRoundTrip's check for one mode.
func appendRoundTrip(t *testing.T, m EscapeMode, src, value string) {
	t.Helper()
	// A source ending inside an unterminated quote swallows whatever is
	// appended, because the open quote keeps consuming lines. The file was
	// already malformed; nothing appended to it can be found again. Probe for
	// that rather than guessing from the text — see
	// TestAppend_UnterminatedQuoteSwallowsWhatFollows.
	probe := Parse(src, WithEscapes(m))
	probe.Append(NewPair("VOLT_PROBE", "1"))
	if !Parse(probe.Render(), WithEscapes(m)).Has("VOLT_PROBE") {
		return
	}

	file := Parse(src, WithEscapes(m))
	file.Append(NewComment("note"), NewPair("APPENDED", value), NewBlank())
	rendered := file.Render()

	back, ok := Parse(rendered, WithEscapes(m)).Get("APPENDED")
	if !ok {
		t.Fatalf("%v: Append produced output with no APPENDED:\n%q", m, rendered)
	}
	if back != value {
		t.Errorf("%v: Append(%q) → Get = %q\nrendered: %q", m, value, back, rendered)
	}
	// Everything that was already there must survive untouched.
	if !strings.HasPrefix(rendered, Parse(src, WithEscapes(m)).Render()) {
		t.Errorf("%v: Append disturbed the existing content:\n%q", m, rendered)
	}
}

// FuzzDisableEnableIsReversible asserts Unset followed by Restore returns the
// file to its exact original bytes — the property that makes commenting a key
// out a safe, undoable operation rather than a lossy one.
func FuzzDisableEnableIsReversible(f *testing.F) {
	for _, s := range []string{
		"A=1\n", "  A  =  1  \n", "export A=1 # note\n", "A=\"one\ntwo\"\n",
		"A=1\r\n", "A=\n", "A='lit'\n", "A=`tick`\n", "#A=1\n", "   #  A=1\n", "\ufeffA=1\n",
		"  export A=1\n", "\ufeff\texport A: v\n", "\t A=1\n", " \t export A=1 # c\n",
		"#     A=1\n", "    A=1\r\n", "\ufeff  A=1\n",
	} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, src string) {
		for _, m := range modes {
			disableEnable(t, m, src)
		}
	})
}

// disableEnable is FuzzDisableEnableIsReversible's check for one mode.
func disableEnable(t *testing.T, m EscapeMode, src string) {
	t.Helper()
	file := Parse(src, WithEscapes(m))
	if !file.Has("A") {
		return // nothing to disable
	}
	// Restore targets the LAST disabled entry for the key, so a disabled
	// entry sitting after the one Unset just created is what comes back. The
	// round trip is exact only when there is no such entry — see
	// TestRestore_TargetsTheLastDisabledEntry.
	for _, d := range file.Disabled() {
		if d.Key == "A" {
			return
		}
	}
	before := file.Render()
	singleLine := len(file.entries[file.indexOfActive("A")].Raw) == 1

	// A line commented out by v0.1.11 or earlier has the marker at column
	// zero, after any byte order mark. Restoring it after a reload gives back
	// the original bytes too, indentation included.
	if singleLine {
		legacy := file.Clone()
		e := legacy.entries[legacy.indexOfActive("A")]
		rest, hadBOM := strings.CutPrefix(e.Raw[0], utf8BOM)
		e.Raw[0] = commentMarker + rest
		if hadBOM {
			e.Raw[0] = utf8BOM + e.Raw[0]
		}
		if re := Parse(legacy.Render(), WithEscapes(m)); re.Restore("A") {
			if after := re.Render(); after != before {
				t.Errorf("%v: legacy disable → reload → enable was lossy:\n before: %q\n  after: %q", m, before, after)
			}
		}
	}

	if !file.Unset("A", false) {
		t.Fatalf("%v: Unset reported not found for an active key", m)
	}
	// Across a reload the round trip is exact too, indentation included,
	// whenever the commented line still reads as a disabled pair. A
	// multi-line value cannot come back after a reload (see Restore).
	if re := Parse(file.Render(), WithEscapes(m)); singleLine && re.Restore("A") {
		if after := re.Render(); after != before {
			t.Errorf("%v: disable → reload → enable was lossy:\n before: %q\n  after: %q", m, before, after)
		}
	}
	if !file.Restore("A") {
		t.Fatalf("%v: Restore could not reverse Unset:\n%q", m, file.Render())
	}
	if after := file.Render(); after != before {
		t.Errorf("%v: disable → enable was lossy:\n before: %q\n  after: %q", m, before, after)
	}
}

// FuzzPluginsNeverAffectBytes is the firewall as a property: for ANY input, a
// file parsed with every value-changing hook installed must render to the same
// bytes as one parsed with none.
//
// The example-based version covers one crafted file. This covers the ones nobody
// thought of, which is where a future hook would breach the rule unnoticed.
func FuzzPluginsNeverAffectBytes(f *testing.F) {
	for _, s := range []string{
		"A=1\n", "A=${B}\n", "A=\"$(cmd)\"\n", "# A=disabled\n",
		"A='literal'\n", "A=`tick`\n", "A=\"multi\nline\"\n", "", "\n",
		"A=1\r\nB=${A}\r\n", "not a pair\n", "A=$$\n",
	} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, src string) {
		plain := Parse(src)
		hooked := Parse(src,
			WithLookup(func(string) (string, bool) { return "SUPPLIED", true }),
			WithValueTransform(func(_, v string) (string, error) { return "MANGLED-" + v, nil }),
			WithCommandRunner(func(string) (string, error) { return "RAN", nil }),
		)

		if plain.Render() != hooked.Render() {
			t.Errorf("plugins changed the bytes:\n plain: %q\nhooked: %q", plain.Render(), hooked.Render())
		}

		// Reading is allowed to differ, and must terminate rather than hang.
		for _, k := range hooked.Keys() {
			_, _, _ = hooked.GetExpanded(k)
		}

		// An edit with hooks installed must also match one without.
		plain.Set("PROBE", "v")
		hooked.Set("PROBE", "v")
		if plain.Render() != hooked.Render() {
			t.Errorf("plugins changed the bytes after an edit:\n plain: %q\nhooked: %q", plain.Render(), hooked.Render())
		}
	})
}
