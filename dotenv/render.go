package dotenv

import "strings"

// renderPair builds the physical lines for a pair and reports the quote style
// it chose, so the caller can record it on the entry.
//
// Recording the style is what keeps an edit honest: GetExpanded decides
// whether to interpolate from the entry's quote style, so an entry whose bytes
// say one style while the entry remembers another reads differently in memory
// and after a reload. See renderStyles for how the style is chosen.
//
// mode is the file's escape mode, because the two modes read quoted values
// differently. Every candidate rendering is read back with the same grammar
// before it is used, and the first that gives back the same value, quote style
// and inline comment wins, so what Set writes is what the next Parse reads.
func renderPair(prefix, value, inlineComment, eol string, mode EscapeMode) ([]string, quoteStyle) {
	styles := renderStyles(value)
	for _, q := range styles {
		lines := renderLines(prefix, value, inlineComment, eol, mode, q)
		if readsBack(lines, value, inlineComment, mode, q) {
			return lines, q
		}
	}
	// Double quotes encode every value; a pair whose key the grammar does not
	// accept still gets a deterministic rendering.
	return renderLines(prefix, value, inlineComment, eol, mode, quoteDouble), quoteDouble
}

// renderLines writes value in quote style q.
//
// A line break inside the value is a physical line break in the file. The
// default grammar drops the "\r" before each such break when it reads, so
// those lines take the file's terminator as before. EscapeCompose keeps that
// "\r" as value content, as Compose does, so there the break is a bare "\n"
// and only the last line takes the file's terminator; otherwise a CRLF file
// would add a "\r" to every line of the value.
func renderLines(prefix, value, inlineComment, eol string, mode EscapeMode, q quoteStyle) []string {
	open, close := q.delimiters()
	inner := eol
	if grammarFor(mode).keepCR {
		inner = ""
	}

	parts := strings.Split(value, "\n")
	last := len(parts) - 1
	lines := make([]string, len(parts))
	for i, p := range parts {
		switch {
		case q == quoteDouble:
			p = escapeDouble(p)
			// A "\r" right before a line break would be read as part of the
			// terminator; written as the \r escape it reads back in both modes.
			if i < last && strings.HasSuffix(p, "\r") {
				p = p[:len(p)-1] + `\r`
			}
		case q == quoteSingle && mode == EscapeCompose:
			// Compose reads \' inside single quotes as a quote that does not
			// close the value. readsBack refuses the few values (a backslash
			// right before a quote) this cannot carry.
			p = strings.ReplaceAll(p, "'", `\'`)
		}
		line := p
		if i == 0 {
			line = prefix + open + line
		}
		if i == last {
			line += close + inlineComment + eol
		} else {
			line += inner
		}
		lines[i] = line
	}
	return lines
}

// readsBack reports whether lines, parsed alone with mode's grammar, give one
// pair with exactly value, quote style q and inlineComment.
func readsBack(lines []string, value, inlineComment string, mode EscapeMode, q quoteStyle) bool {
	f := Parse(strings.Join(lines, "\n")+"\n", WithEscapes(mode))
	if len(f.entries) != 1 {
		return false
	}
	e := f.entries[0]
	return e.Kind == KindPair && e.Value == value && e.quote == q && e.inlineComment == inlineComment
}

// renderStyles lists the quote styles to try for value, most preferred first.
//
//   - A value containing '$' is stored literally: single-quoted, else
//     backtick-quoted (the default mode only; Compose has no backtick
//     quotes). Written bare or double-quoted, "a$b" would be read back as "a"
//     plus a reference to b, so a password could never be stored with Set.
//     Under EscapeCompose a single quote inside the value is written as \'.
//     Only a value no literal delimiter can carry is double-quoted, and its
//     '$' stays a reference.
//   - A value with a newline or a quoting trigger is double-quoted.
//   - Anything else is bare, unless bare would absorb the inline comment that
//     follows it (`K="v"# note`, or an empty value before any comment), or
//     the grammar would trim or split it; then it is double-quoted.
//
// renderPair keeps the first style that reads back unchanged.
func renderStyles(value string) []quoteStyle {
	if strings.ContainsRune(value, '$') {
		return []quoteStyle{quoteSingle, quoteBacktick, quoteDouble}
	}
	if strings.ContainsRune(value, '\n') || needsQuoting(value) {
		return []quoteStyle{quoteDouble}
	}
	return []quoteStyle{quoteNone, quoteDouble}
}

// delimiters returns the opening and closing text for a value written in this
// style.
func (q quoteStyle) delimiters() (open, close string) {
	switch q {
	case quoteDouble:
		return `"`, `"`
	case quoteSingle:
		return "'", "'"
	case quoteBacktick:
		return "`", "`"
	default:
		return "", ""
	}
}

// ds:def id=quotingtriggers-xsur5zum owner=@maintainers stability=stable

// quotingTriggers are the characters whose presence makes a bare rendering parse
// back as something else: whitespace and `#` end the value early, the three
// quote characters would be read as delimiters, and a backslash would be read as
// an escape. '$' is not listed because double quotes do not help it — it needs
// a literal delimiter, which renderStyle checks first.
//
// The backtick belongs here for the same reason the other two quotes do — it is
// a value delimiter. Omitting it silently corrupted any value containing one,
// which is exactly the class of bug the round-trip property test exists to catch.
const quotingTriggers = " \t#\"'`\\"

// needsQuoting reports whether rendering value bare would parse back differently.
func needsQuoting(value string) bool {
	return strings.ContainsAny(value, quotingTriggers)
}

// escapeDouble escapes the only two characters the double-quote syntax
// interprets. Order matters: backslashes first, or the backslash added for a
// quote would itself be escaped.
func escapeDouble(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}
