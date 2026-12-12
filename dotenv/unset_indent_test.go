package dotenv

import (
	"slices"
	"testing"
)

// TestUnsetKeepsIndentAcrossReload pins that an indented setting commented out
// with Unset, saved, re-read and restored comes back with its indentation, in
// both modes. Up to v0.1.11 Unset put the marker at column zero ("#   KEY=v"),
// and a reload reads the blanks after a marker as part of the marker, so the
// restored line lost its indentation. Each case also runs a Set after the
// Restore, which must keep the indentation too.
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
