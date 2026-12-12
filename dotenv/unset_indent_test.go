package dotenv

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestUnsetKeepsIndentAcrossReload pins that an indented setting commented out
// with Unset, saved, re-read and restored comes back with its indentation, in
// both modes, and that Unset writes the marker after the indentation. Each
// case also runs a Set after the Restore, which must keep the indentation too.
func TestUnsetKeepsIndentAcrossReload(t *testing.T) {
	tests := []struct {
		name, src   string
		key         string
		disabled    string // the rendered file after Unset
		restored    string // after a reload and Restore
		setValue    string
		afterSet    string // after a Set on the restored key
		keysAtStart []string
	}{
		{
			name: "spaces", src: "A=1\n    K=v\n", key: "K",
			disabled: "A=1\n    # K=v\n", restored: "A=1\n    K=v\n",
			setValue: "w", afterSet: "A=1\n    K=w\n", keysAtStart: []string{"A", "K"},
		},
		{
			name: "tabs", src: "A=1\n\t\tK=v\n", key: "K",
			disabled: "A=1\n\t\t# K=v\n", restored: "A=1\n\t\tK=v\n",
			setValue: "w", afterSet: "A=1\n\t\tK=w\n", keysAtStart: []string{"A", "K"},
		},
		{
			name: "mixed spaces and tabs", src: "A=1\n \t K=v # note\n", key: "K",
			disabled: "A=1\n \t # K=v # note\n", restored: "A=1\n \t K=v # note\n",
			setValue: "w", afterSet: "A=1\n \t K=w # note\n", keysAtStart: []string{"A", "K"},
		},
		{
			name: "indented export", src: "A=1\n  export K=v\n", key: "K",
			disabled: "A=1\n  # export K=v\n", restored: "A=1\n  export K=v\n",
			setValue: "w", afterSet: "A=1\n  export K=w\n", keysAtStart: []string{"A", "K"},
		},
		{
			name: "after a byte order mark", src: bomMark + "  K=v\nA=1\n", key: "K",
			disabled: bomMark + "  # K=v\nA=1\n", restored: bomMark + "  K=v\nA=1\n",
			setValue: "w", afterSet: bomMark + "  K=w\nA=1\n", keysAtStart: []string{"K", "A"},
		},
		{
			name: "indented export after a byte order mark", src: bomMark + "\texport K=v\n", key: "K",
			disabled: bomMark + "\t# export K=v\n", restored: bomMark + "\texport K=v\n",
			setValue: "w", afterSet: bomMark + "\texport K=w\n", keysAtStart: []string{"K"},
		},
		{
			name: "no indentation is unchanged", src: "K=v\n", key: "K",
			disabled: "# K=v\n", restored: "K=v\n",
			setValue: "w", afterSet: "K=w\n", keysAtStart: []string{"K"},
		},
	}
	for _, tt := range tests {
		for _, m := range modes {
			t.Run(tt.name+"/"+m.String(), func(t *testing.T) {
				f := Parse(tt.src, WithEscapes(m))
				if got := f.Keys(); !slices.Equal(got, tt.keysAtStart) {
					t.Fatalf("keys = %q, want %q", got, tt.keysAtStart)
				}
				if !f.Unset(tt.key, false) {
					t.Fatalf("Unset(%q) found nothing", tt.key)
				}
				if got := f.Render(); got != tt.disabled {
					t.Fatalf("after Unset rendered %q, want %q", got, tt.disabled)
				}

				// Reload: the commented line must read as a disabled pair.
				re := Parse(f.Render(), WithEscapes(m))
				if !re.Restore(tt.key) {
					t.Fatalf("Restore(%q) after a reload found nothing in %q", tt.key, f.Render())
				}
				if got := re.Render(); got != tt.restored {
					t.Fatalf("after reload and Restore rendered %q, want %q", got, tt.restored)
				}
				if got, _ := re.Get(tt.key); got != "v" {
					t.Errorf("Get(%q) after Restore = %q, want %q", tt.key, got, "v")
				}
				re.Set(tt.key, tt.setValue)
				if got := re.Render(); got != tt.afterSet {
					t.Errorf("after Set rendered %q, want %q", got, tt.afterSet)
				}

				// In one session, without a reload, Restore is exact too.
				f.Restore(tt.key)
				if got := f.Render(); got != tt.src {
					t.Errorf("in-session Restore rendered %q, want %q", got, tt.src)
				}
			})
		}
	}
}

// TestDisabledIndentedByHandRestores pins the reader side for lines already on
// disk: a setting a person commented out after its indentation ("  # K=v")
// restores with the indentation, and a Set after the Restore keeps it.
func TestDisabledIndentedByHandRestores(t *testing.T) {
	for _, m := range modes {
		t.Run(m.String(), func(t *testing.T) {
			f := Parse("  #K=v\n", WithEscapes(m))
			if !f.Restore("K") {
				t.Fatal("Restore found nothing")
			}
			f.Set("K", "w")
			if got, want := f.Render(), "  K=w\n"; got != want {
				t.Errorf("rendered %q, want %q", got, want)
			}
		})
	}
}

// TestRestoreKeepsIndentAfterMarker pins how Restore reads a commented-out
// line already on disk: it removes the comment marker, the '#' and the one
// space after it when there is one, and keeps every other blank as the line's
// indentation. Up to v0.1.11 Unset wrote the marker at column zero, so
// "    K=v" became "#     K=v"; a reload took all the blanks after '#' as the
// marker and the restored line lost its indentation. Leading blanks never
// change how a pair reads, so a hand-written "#   K=v" restoring as "  K=v"
// is harmless. Each case runs in both modes, then Set, SaveAs and a reload,
// and an Unset, reload and Restore cycle, which must give the same bytes.
func TestRestoreKeepsIndentAfterMarker(t *testing.T) {
	tests := []struct {
		name, src, restored string
		keys                []string // active keys after Restore
	}{
		// Lines v0.1.11 and earlier wrote for an indented setting.
		{name: "legacy spaces", src: "A=1\n#     K=v\n", restored: "A=1\n    K=v\n", keys: []string{"A", "K"}},
		{name: "legacy tabs", src: "# \t\tK=v\n", restored: "\t\tK=v\n", keys: []string{"K"}},
		{name: "legacy mixed", src: "#  \t K=v # note\n", restored: " \t K=v # note\n", keys: []string{"K"}},
		{name: "legacy export", src: "#   export K=v\n", restored: "  export K=v\n", keys: []string{"K"}},
		{name: "legacy CRLF", src: "A=1\r\n#   K=v\r\n", restored: "A=1\r\n  K=v\r\n", keys: []string{"A", "K"}},
		{name: "legacy after a byte order mark", src: bomMark + "#   K=v\nA=1\n", restored: bomMark + "  K=v\nA=1\n", keys: []string{"K", "A"}},
		{name: "legacy export after a byte order mark", src: bomMark + "#  \texport K=v\n", restored: bomMark + " \texport K=v\n", keys: []string{"K"}},
		// Lines written by hand.
		{name: "hand, no space", src: "#K=v\n", restored: "K=v\n", keys: []string{"K"}},
		{name: "hand, one space", src: "# K=v\n", restored: "K=v\n", keys: []string{"K"}},
		{name: "hand, several spaces", src: "#   K=v\n", restored: "  K=v\n", keys: []string{"K"}},
		{name: "hand, tab after the marker", src: "#\tK=v\n", restored: "\tK=v\n", keys: []string{"K"}},
		{name: "hand, blanks on both sides", src: "  #  K=v\n", restored: "   K=v\n", keys: []string{"K"}},
		// What Unset writes since v0.1.12 restores as before.
		{name: "v0.1.12 format", src: "    # K=v\n", restored: "    K=v\n", keys: []string{"K"}},
		{name: "v0.1.12 format after a byte order mark", src: bomMark + "\t# export K=v\n", restored: bomMark + "\texport K=v\n", keys: []string{"K"}},
	}
	for _, tt := range tests {
		for _, m := range modes {
			t.Run(tt.name+"/"+m.String(), func(t *testing.T) {
				f := Parse(tt.src, WithEscapes(m))
				if d := f.Disabled(); len(d) != 1 || d[0] != (Pair{Key: "K", Value: "v"}) {
					t.Fatalf("Disabled() = %q, want one K=v", d)
				}
				if !f.Restore("K") {
					t.Fatal("Restore found nothing")
				}
				if got := f.Render(); got != tt.restored {
					t.Fatalf("after Restore rendered %q, want %q", got, tt.restored)
				}
				if got, _ := f.Get("K"); got != "v" {
					t.Errorf("Get after Restore = %q, want %q", got, "v")
				}

				// The restored bytes read back as the same pairs.
				re := Parse(f.Render(), WithEscapes(m))
				if got := re.Keys(); !slices.Equal(got, tt.keys) {
					t.Errorf("keys after a reload = %q, want %q", got, tt.keys)
				}
				if got, _ := re.Get("K"); got != "v" {
					t.Errorf("Get after a reload = %q, want %q", got, "v")
				}

				// Set keeps the indentation, and Save writes what Render shows.
				f.Set("K", "w")
				afterSet := strings.Replace(tt.restored, "K=v", "K=w", 1)
				if got := f.Render(); got != afterSet {
					t.Errorf("after Set rendered %q, want %q", got, afterSet)
				}
				path := filepath.Join(t.TempDir(), ".env")
				if err := f.SaveAs(path); err != nil {
					t.Fatalf("SaveAs: %v", err)
				}
				saved, err := Open(path, WithEscapes(m))
				if err != nil {
					t.Fatalf("Open: %v", err)
				}
				if got := saved.Render(); got != afterSet {
					t.Errorf("saved file reads back as %q, want %q", got, afterSet)
				}
				if got, _ := saved.Get("K"); got != "w" {
					t.Errorf("Get after Save = %q, want %q", got, "w")
				}

				// Unset, reload, Restore returns the same bytes.
				saved.Unset("K", false)
				again := Parse(saved.Render(), WithEscapes(m))
				if !again.Restore("K") {
					t.Fatalf("Restore after Unset and a reload found nothing in %q", saved.Render())
				}
				if got := again.Render(); got != afterSet {
					t.Errorf("Unset, reload, Restore rendered %q, want %q", got, afterSet)
				}
			})
		}
	}
}
