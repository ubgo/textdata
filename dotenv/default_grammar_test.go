package dotenv

import (
	"slices"
	"testing"
)

// bomMark is the UTF-8 byte order mark, spelled as bytes so the test source
// itself holds no mark.
const bomMark = "\xef\xbb\xbf"

// TestOnceDroppedLines pins the three kinds of line the default mode dropped
// up to v0.1.10 and reads since v0.1.11: a first line after a byte order
// mark, an indented `export KEY=value` line, and a key with a non-ASCII letter
// or digit. Each runs in both modes through reading, Set, Unset (comment out
// and delete), Restore and a reload after every edit.
func TestOnceDroppedLines(t *testing.T) {
	tests := []struct {
		name, src, key, get string
		set                 string // after Set(key, "new")
		unset               string // after Unset(key, false)
		del                 string // after Unset(key, true)
	}{
		{
			name: "byte order mark", src: bomMark + "K=v\nL=1\n", key: "K", get: "v",
			set:   bomMark + "K=new\nL=1\n",
			unset: bomMark + "# K=v\nL=1\n",
			del:   bomMark + "L=1\n",
		},
		{
			name: "byte order mark, CRLF", src: bomMark + "K=v\r\nL=1\r\n", key: "K", get: "v",
			set:   bomMark + "K=new\r\nL=1\r\n",
			unset: bomMark + "# K=v\r\nL=1\r\n",
			del:   bomMark + "L=1\r\n",
		},
		{
			name: "byte order mark before export", src: bomMark + "export K='v'\n", key: "K", get: "v",
			set:   bomMark + "export K=new\n",
			unset: bomMark + "# export K='v'\n",
			del:   "",
		},
		{
			name: "indented export", src: "  export K=v # note\nL=1\n", key: "K", get: "v",
			set:   "  export K=new # note\nL=1\n",
			unset: "  # export K=v # note\nL=1\n",
			del:   "L=1\n",
		},
		{
			name: "tab-indented export with a colon", src: "A=1\n\texport K: \"v w\"\n", key: "K", get: "v w",
			set:   "A=1\n\texport K: new\n",
			unset: "A=1\n\t# export K: \"v w\"\n",
			del:   "A=1\n",
		},
		{
			name: "Unicode key", src: "Ключ=v\n", key: "Ключ", get: "v",
			set:   "Ключ=new\n",
			unset: "# Ключ=v\n",
			del:   "",
		},
		{
			name: "Unicode letters, digits and punctuation", src: "A=1\n名前.é_٣-[0]=v\n", key: "名前.é_٣-[0]", get: "v",
			set:   "A=1\n名前.é_٣-[0]=new\n",
			unset: "A=1\n# 名前.é_٣-[0]=v\n",
			del:   "A=1\n",
		},
		{
			name: "all three on one line", src: bomMark + "  export Ключ = v\nL=1\n", key: "Ключ", get: "v",
			set:   bomMark + "  export Ключ = new\nL=1\n",
			unset: bomMark + "  # export Ключ = v\nL=1\n",
			del:   bomMark + "L=1\n",
		},
	}

	for _, tt := range tests {
		for _, m := range modes {
			t.Run(tt.name+"/"+m.String(), func(t *testing.T) {
				// Reading.
				f := Parse(tt.src, WithEscapes(m))
				if got, ok := f.Get(tt.key); !ok || got != tt.get {
					t.Fatalf("Get(%q) = %q, %v; want %q", tt.key, got, ok, tt.get)
				}
				if !slices.Contains(f.Keys(), tt.key) {
					t.Errorf("Keys() = %q, missing %q", f.Keys(), tt.key)
				}
				if got := f.Render(); got != tt.src {
					t.Errorf("Render changed the file to %q", got)
				}

				// Set, then a reload.
				s := Parse(tt.src, WithEscapes(m))
				s.Set(tt.key, "new")
				if got := s.Render(); got != tt.set {
					t.Errorf("Set rendered %q, want %q", got, tt.set)
				}
				if got, ok := Parse(s.Render(), WithEscapes(m)).Get(tt.key); !ok || got != "new" {
					t.Errorf("Get after Set and a reload = %q, %v", got, ok)
				}

				// Unset, Restore in memory, and Restore after a reload.
				u := Parse(tt.src, WithEscapes(m))
				if !u.Unset(tt.key, false) {
					t.Fatal("Unset did not find the key")
				}
				if got := u.Render(); got != tt.unset {
					t.Errorf("Unset rendered %q, want %q", got, tt.unset)
				}
				r := Parse(u.Render(), WithEscapes(m))
				if r.Has(tt.key) {
					t.Error("the key is still active after Unset and a reload")
				}
				if d := r.Disabled(); !slices.ContainsFunc(d, func(p Pair) bool { return p.Key == tt.key && p.Value == tt.get }) {
					t.Errorf("Disabled() after a reload = %v, want %q=%q", d, tt.key, tt.get)
				}
				if !u.Restore(tt.key) || u.Render() != tt.src {
					t.Errorf("Restore rendered %q, want %q", u.Render(), tt.src)
				}
				if !r.Restore(tt.key) {
					t.Fatal("Restore after a reload found nothing")
				}
				if got := r.Render(); got != tt.src {
					t.Errorf("Restore after a reload rendered %q, want %q", got, tt.src)
				}
				r.Set(tt.key, "again")
				if got, ok := Parse(r.Render(), WithEscapes(m)).Get(tt.key); !ok || got != "again" {
					t.Errorf("Restore, Set and a reload read %q, %v from %q", got, ok, r.Render())
				}

				// Delete.
				d := Parse(tt.src, WithEscapes(m))
				if !d.Unset(tt.key, true) {
					t.Fatal("Unset(del) did not find the key")
				}
				if got := d.Render(); got != tt.del {
					t.Errorf("Unset(del) rendered %q, want %q", got, tt.del)
				}
			})
		}
	}
}

// TestOnceDroppedInherited pins the name-only form of the same lines: a bare
// name after a byte order mark or with a Unicode letter is an inherited
// declaration, as it is in Compose, not an unrecognised line.
func TestOnceDroppedInherited(t *testing.T) {
	tests := []struct{ src, key string }{
		{bomMark + "HOME\n", "HOME"},
		{"  export HOME\n", "HOME"},
		{"Ключ\n", "Ключ"},
	}
	for _, tt := range tests {
		for _, m := range modes {
			f := Parse(tt.src, WithEscapes(m))
			if got := f.Inherited(); !slices.Equal(got, []string{tt.key}) {
				t.Errorf("%v: %q: Inherited() = %q, want [%q]", m, tt.src, got, tt.key)
			}
			if f.Render() != tt.src {
				t.Errorf("%v: %q: Render changed the file to %q", m, tt.src, f.Render())
			}
		}
	}
}

// TestBOMStaysFirst pins that an edit which changes the first line of a file
// with a byte order mark keeps the mark at the start of the file, in both
// modes. Left on the old first line, the mark would sit at the start of a
// later line, which then reads as nothing; a deleted first line would take
// it out of the file; and a disabled first pair restored after a reload
// would lose it on its next Set.
func TestBOMStaysFirst(t *testing.T) {
	tests := []struct {
		name, src string
		edit      func(f *File)
		want      string
		keys      []string // active keys after a reload
	}{
		{
			name: "SetBefore the first key", src: bomMark + "K=v\n",
			edit: func(f *File) { _, _ = f.SetBefore("K", "A", "1") },
			want: bomMark + "A=1\nK=v\n", keys: []string{"A", "K"},
		},
		{
			name: "InsertBefore the first key, then Set it", src: bomMark + "K=v\nL=1\n",
			edit: func(f *File) {
				_ = f.InsertBefore("K", NewComment("top"), NewPair("A", "1"))
				f.Set("A", "2")
			},
			want: bomMark + "# top\nA=2\nK=v\nL=1\n", keys: []string{"A", "K", "L"},
		},
		{
			name: "delete the first key, then Set the next", src: bomMark + "K=v\nL=1\n",
			edit: func(f *File) { f.Unset("K", true); f.Set("L", "2") },
			want: bomMark + "L=2\n", keys: []string{"L"},
		},
		{
			name: "Restore a disabled first pair, then Set it", src: bomMark + "# K=v\nL=1\n",
			edit: func(f *File) { f.Restore("K"); f.Set("K", "w") },
			want: bomMark + "K=w\nL=1\n", keys: []string{"K", "L"},
		},
		{
			name: "InsertAfter leaves the mark alone", src: bomMark + "K=v\n",
			edit: func(f *File) { _ = f.InsertAfter("K", NewPair("A", "1")) },
			want: bomMark + "K=v\nA=1\n", keys: []string{"K", "A"},
		},
	}
	for _, tt := range tests {
		for _, m := range modes {
			t.Run(tt.name+"/"+m.String(), func(t *testing.T) {
				f := Parse(tt.src, WithEscapes(m))
				tt.edit(f)
				if got := f.Render(); got != tt.want {
					t.Fatalf("rendered %q, want %q", got, tt.want)
				}
				if got := Parse(f.Render(), WithEscapes(m)).Keys(); !slices.Equal(got, tt.keys) {
					t.Errorf("keys after a reload = %q, want %q", got, tt.keys)
				}
			})
		}
	}
}
