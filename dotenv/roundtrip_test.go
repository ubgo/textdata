package dotenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestSet_CarriageReturnRoundTrips pins that a value holding a carriage return
// reads back unchanged after Set, in every mode and in LF and CRLF files.
// Before dotenv/v0.1.10 a CR right before a line break, or at the end of a
// bare value in an LF file, was written as raw bytes and read back as part of
// the line terminator, so it was lost.
func TestSet_CarriageReturnRoundTrips(t *testing.T) {
	values := []string{
		"a\r\nb", "a\r", "\r", "a\rb", "a\r\n", "\r\n\r\n",
		"$a\r\nb", "it's $a\r\nb", "$`'\r\n", "a\r # not a comment",
	}
	for _, m := range modes {
		for _, src := range []string{"K=x\n", "K=x\r\n", "A=1\nK='x' # c\n"} {
			for _, v := range values {
				f := Parse(src, WithEscapes(m))
				f.Set("K", v)
				g := Parse(f.Render(), WithEscapes(m))
				if got, _ := g.Get("K"); got != v {
					t.Errorf("%v %q: Set(%q) read back %q from %q", m, src, v, got, f.Render())
				}
				mem, _, _ := f.GetExpanded("K")
				disk, _, _ := g.GetExpanded("K")
				if mem != disk {
					t.Errorf("%v %q: Set(%q) GetExpanded %q in memory, %q after reload", m, src, v, mem, disk)
				}
			}
		}
	}
}

// TestSet_CarriageReturnWriter pins how the default mode now writes a CR: as
// the \r escape inside double quotes. Reading is unchanged, so a file written
// by an older version (a raw CR before a quoted line break) still reads as it
// always did.
func TestSet_CarriageReturnWriter(t *testing.T) {
	f := Parse("K=x\n")
	f.Set("K", "a\r\nb")
	if got, want := f.Render(), "K=\"a\\r\nb\"\n"; got != want {
		t.Errorf("rendered %q, want %q", got, want)
	}
	f.Set("K", "a\r")
	if got, want := f.Render(), "K=\"a\r\"\n"; got != want {
		t.Errorf("rendered %q, want %q", got, want)
	}

	old := Parse("K=\"a\r\nb\"\r\n")
	if got, _ := old.Get("K"); got != "a\nb" {
		t.Errorf("a raw CR before a quoted break now reads %q, want %q as before", got, "a\nb")
	}
}

// TestInvalidKey pins that an edit whose key the grammar would not read back
// is refused instead of writing a line that reads as another key or nothing.
func TestInvalidKey(t *testing.T) {
	for _, key := range []string{"", "A B", "K=V", "K\nX", "#K", "export K", "K!", "K:", "K#"} {
		f := Parse("A=1\n")
		if f.Set(key, "v") {
			t.Errorf("Set(%q) reported created", key)
		}
		if got := f.Render(); got != "A=1\n" {
			t.Errorf("Set(%q) changed the file to %q", key, got)
		}
		if err := f.SaveAs(filepath.Join(t.TempDir(), ".env")); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("SaveAs after Set(%q) = %v, want ErrInvalidKey", key, err)
		}

		g := Parse("A=1\n")
		g.Append(NewPair(key, "v"), NewPair("B", "2"))
		if got := g.Render(); got != "A=1\nB=2\n" {
			t.Errorf("Append(%q) rendered %q", key, got)
		}
		if _, err := g.SetAfter("A", key, "v"); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("SetAfter(%q) = %v, want ErrInvalidKey", key, err)
		}
		if err := g.InsertBefore("A", NewPair(key, "v")); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("InsertBefore(%q) = %v, want ErrInvalidKey", key, err)
		}
		if got := g.Render(); got != "A=1\nB=2\n" {
			t.Errorf("a refused insert changed the file to %q", got)
		}
	}

	// A Unicode key is read by both grammars, so both write it.
	for _, mode := range []EscapeMode{EscapeExtended, EscapeCompose} {
		c := Parse("", WithEscapes(mode))
		if !c.Set("Ké", "v") {
			t.Errorf("mode %v refused a Unicode key it reads", mode)
		}
		if err := c.SaveAs(filepath.Join(t.TempDir(), ".env")); err != nil {
			t.Errorf("mode %v SaveAs: %v", mode, err)
		}
	}
}

// TestUpdate_InvalidKey pins that Update reports a refused key and leaves the
// file alone.
func TestUpdate_InvalidKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Update(context.Background(), path, func(f *File) error {
		f.Set("BAD KEY", "v")
		return nil
	})
	if !errors.Is(err, ErrInvalidKey) {
		t.Errorf("Update = %v, want ErrInvalidKey", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "A=1\n" {
		t.Errorf("file is now %q", b)
	}
}

// TestNewComment_LineBreaks pins that comment text with a line break cannot
// become an active setting.
func TestNewComment_LineBreaks(t *testing.T) {
	f := Parse("")
	f.Append(NewComment("first\nB=1", "x\r\nC=2"))
	if got, want := f.Render(), "# first\n# B=1\n# x\n# C=2\n"; got != want {
		t.Errorf("rendered %q, want %q", got, want)
	}
	if g := Parse(f.Render()); g.Has("B") || g.Has("C") {
		t.Errorf("comment text became a setting: %v", g.Map())
	}
}

// TestAppend_EntryLiteral pins that a pair built as an Entry literal, with no
// NewPair, is written with its key.
func TestAppend_EntryLiteral(t *testing.T) {
	f := Parse("")
	f.Append(&Entry{Kind: KindPair, Key: "K", Value: "v w"})
	if got, want := f.Render(), "K=\"v w\"\n"; got != want {
		t.Errorf("rendered %q, want %q", got, want)
	}
}

// TestSave_InvalidKey pins that Save, like SaveAs, refuses a file an edit with
// an invalid key was made on, and writes nothing.
func TestSave_InvalidKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	f, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	f.Set("A B", "v")
	if err := f.Save(); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("Save = %v, want ErrInvalidKey", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("Save wrote the file: %v", err)
	}
}

// TestRenderPair_Fallback pins the rendering used when no quote style reads
// back, which only a prefix the grammar refuses can cause: double quotes.
func TestRenderPair_Fallback(t *testing.T) {
	lines, q := renderPair("A B=", "v", "", "", EscapeExtended)
	if q != quoteDouble || len(lines) != 1 || lines[0] != `A B="v"` {
		t.Errorf("renderPair = %q, %v", lines, q)
	}
}

// TestValueEndsOnThisLine_Compose pins the commented-pair check under
// EscapeCompose: \' does not close a single-quoted value and a backtick is
// plain text.
func TestValueEndsOnThisLine_Compose(t *testing.T) {
	tests := map[string]bool{
		`'it\'s'`: true,
		`'open\'`: false,
		"`open":   true,
		`"open`:   false,
		"\v'x'":   true,
	}
	for rhs, want := range tests {
		if got := valueEndsOnThisLine(rhs, EscapeCompose); got != want {
			t.Errorf("valueEndsOnThisLine(%q, compose) = %v, want %v", rhs, got, want)
		}
	}
}

// TestSet_TextAfterAQuoteStaysOutOfTheValue pins that Set does not write a
// bare value in front of text that bare would absorb: text after a closing
// quote that is not a comment.
func TestSet_TextAfterAQuoteStaysOutOfTheValue(t *testing.T) {
	for _, m := range modes {
		f := Parse("K=\"1\" note\n", WithEscapes(m))
		f.Set("K", "w")
		if got, want := f.Render(), "K=\"w\" note\n"; got != want {
			t.Errorf("%v: rendered %q, want %q", m, got, want)
		}
	}
}
