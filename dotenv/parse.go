package dotenv

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// ds:def id=keyclass-46et9zsb owner=@maintainers stability=stable

// keyClass is the set of characters a variable name may contain, in both
// grammars: Docker Compose's charset (compose-go dotenv/parser.go L128-L133),
// any Unicode letter or digit plus '_', '.', '-', '[' and ']'. It is a superset
// of Node dotenv's and godotenv's `[\w.-]`. Matching the widest mainstream
// implementation means a file any of those tools reads loses no keys here:
// dotted keys (`spring.datasource.url`), hyphenated keys (`MY-SERVICE-TOKEN`),
// digit-first keys (`2FA_SECRET`), bracketed keys (`SERVICES[0]`) and keys in
// any script (`Ключ`) are all real pairs, not unrecognised lines. Up to v0.1.10
// the default grammar took ASCII letters and digits only, so a line whose key
// held any other letter was dropped from every read.
//
// Deliberately NOT the interpolation-name charset: what `${VAR}` may reference
// is a separate, narrower grammar owned by expand.go. Widening one must not
// widen the other.
//
// A key containing anything OUTSIDE this class (`HAS KEY=v`, `K!=v`) is not an
// error here, unlike compose-go which refuses the whole file: the line becomes
// KindOther and survives verbatim. See KindOther for why an editor must prefer
// preservation over rejection.
const keyClass = `[\p{L}\p{N}_.\-\[\]]`

// ds:def id=pairre-v3u356bt owner=@maintainers stability=stable

// pairRe matches the head of a KEY=value (or Compose/Node-style KEY: value)
// line.
//
// The whole prefix — indentation, optional `export`, spacing, key, spacing, and the
// delimiter — is captured as one group so a value edit can put it back exactly
// as the author wrote it, colon and all. Reconstructing it from parts would
// normalise somebody's chosen spacing (or delimiter) into a diff they did not
// ask for.
//
// Both `=` and `:` are accepted because both are in the Compose env-file
// grammar and in Node dotenv's LINE regex; a file written for either tool must
// parse to the same set of keys here. No whitespace is required after the
// colon — Compose requires none, and following Node's stricter `: ` form
// instead would make this package and Compose disagree about the same bytes.
//
// Known consequence, shared with compose-go: a bare URL line
// (`http://example.com`) parses as key `http`, value `//example.com`. That
// looks surprising but is Compose's own reading, and the line still
// round-trips verbatim — do NOT special-case it. Pinned by
// TestColonDelimiter. The same line inside a comment is prose, not a disabled
// pair: see colonProse.
var pairRe = regexp.MustCompile(`^([ \t]*(?:export[ \t]+)?[ \t]*(` + keyClass + `+)[ \t]*[=:])(.*)$`)

// inheritedRe matches a name-only line: `HOME`, or `export HOME` — no
// delimiter, no value. In the Compose env-file grammar this declares the
// variable as INHERITED from the process environment rather than defined by
// the file.
//
// This package recognises the declaration (KindInherited) but never resolves
// it — reading os.Environ is exactly what this package promises not to do.
// See KindInherited for the contract.
var inheritedRe = regexp.MustCompile(`^[ \t]*(?:export[ \t]+)?(` + keyClass + `+)[ \t]*$`)

// ds:def id=inlinecommentre-5km4985g owner=@maintainers stability=stable

// inlineCommentRe finds where an unquoted value ends: at whitespace followed by
// a #. Requiring the whitespace is deliberate — a # inside a value such as
// PASSWORD=a#b is part of the password, not the start of a comment.
var inlineCommentRe = regexp.MustCompile(`[ \t]#`)

// composeSpace is compose-go's isSpace (dotenv/parser.go L290-L296): the
// blanks it skips around a key and before a value. Wider than " \t", and it
// deliberately leaves out the line break.
const composeSpace = `[\t\v\f\r \x{85}\x{A0}]`

// grammar is the line grammar one EscapeMode reads with. The default keeps the
// grammar this package has always had, so files already on disk read the
// same; EscapeCompose uses compose-go's, so a file Compose also reads means
// the same thing here. Both share the key charset, skip a leading byte order
// mark and accept indentation before `export`.
type grammar struct {
	// pair, inherited and inlineComment play the roles of pairRe,
	// inheritedRe and inlineCommentRe; key matches a whole key.
	pair, inherited, inlineComment, key *regexp.Regexp
	// blank is the cutset trimmed before a value.
	blank string
	// trimBare trims the end of an unquoted value.
	trimBare func(string) string
	// bom reports whether a leading UTF-8 byte order mark is skipped.
	bom bool
	// backtick reports whether a backtick opens a quoted value.
	backtick bool
	// keepCR reports whether a quoted value spanning lines keeps the carriage
	// return before each line break it contains.
	keepCR bool
}

// extendedGrammar is the default grammar. It reads every line it read in
// v0.1.4 the same way; v0.1.11 made it read three kinds of line it used to
// drop: a first line after a byte order mark, an indented `export KEY=value`
// line, and a key with a non-ASCII letter or digit.
var extendedGrammar = &grammar{
	pair:          pairRe,
	inherited:     inheritedRe,
	inlineComment: inlineCommentRe,
	key:           regexp.MustCompile(`^` + keyClass + `+$`),
	blank:         " \t",
	trimBare:      func(s string) string { return strings.TrimRight(s, " \t") },
	// A leading BOM is skipped as in Compose; it stays in Raw and in the
	// first pair's prefix, so it is written back.
	bom:      true,
	backtick: true,
}

// composeGrammar is compose-go v2.18.0's line grammar (dotenv/parser.go,
// godotenv.go). Each field cites the line that decides it.
var composeGrammar = &grammar{
	// Leading blanks: getStatementStart skips unicode.IsSpace (L82, L258-L265).
	// export: exportRegex `^export\s+` then isSpace (L20, L105-L109). Around the
	// key: the key loop skips isSpace (L116-L118) and the delimiter is = or :
	// (L121).
	pair: regexp.MustCompile(`^([\pZ\t\v\f\r\x{85}]*(?:export[\t\f\r ]+)?` + composeSpace + `*(` +
		keyClass + `+)` + composeSpace + `*[=:])(.*)$`),
	inherited: regexp.MustCompile(`^[\pZ\t\v\f\r\x{85}]*(?:export[\t\f\r ]+)?` + composeSpace + `*(` +
		keyClass + `+)` + composeSpace + `*$`),
	// An unquoted value ends at the first space followed by '#' (L168); a tab
	// before '#' is part of the value.
	inlineComment: regexp.MustCompile(` #`),
	key:           regexp.MustCompile(`^` + keyClass + `+$`),
	// The value starts after isSpace (L155).
	blank: "\t\v\f\r \u0085\u00a0",
	// An unquoted value is trimmed with unicode.IsSpace (L169).
	trimBare: func(s string) string { return strings.TrimRightFunc(s, unicode.IsSpace) },
	// godotenv.go L56-L58 drops a leading BOM before parsing.
	bom: true,
	// hasQuotePrefix knows only " and ' (L267-L279): a backtick is text.
	backtick: false,
	// The quoted scan copies every byte up to the closing quote, a carriage
	// return included (L177-L193).
	keepCR: true,
}

// grammarFor returns the grammar mode reads with.
func grammarFor(mode EscapeMode) *grammar {
	if mode == EscapeCompose {
		return composeGrammar
	}
	return extendedGrammar
}

// utf8BOM is the byte order mark some Windows editors put at the start of a
// file.
const utf8BOM = "\ufeff"

// parse ingests whole-file content. Separate from Load so parsing is testable
// without a filesystem, and so Parse can reuse it.
func (f *File) parse(content string) {
	// crlf records the DOMINANT style, used only for lines this package writes
	// later. Existing lines keep their own terminator verbatim: a file with
	// mixed endings must round-trip as mixed, not be silently normalised to one
	// style — that would be a whole-file diff nobody asked for.
	f.crlf = strings.Contains(content, "\r\n")
	f.trailingNewline = strings.HasSuffix(content, "\n") || content == ""

	lines := strings.Split(content, "\n")
	if f.trailingNewline && len(lines) > 0 {
		// Split leaves an empty tail element after a final terminator; keeping
		// it would invent a blank line that was never in the file.
		lines = lines[:len(lines)-1]
	}

	// observe fires EntryObserver for one finished entry. Hoisted so every
	// append site reports, rather than three of them remembering to.
	//
	// Each observer gets its own copy of the entry, never the parsed one: an
	// observer handed the live *Entry could rewrite Raw or Value and so change
	// what Render and Save produce, or keep the pointer and do it later. The
	// copy is only made when observers are installed, so a parse without them
	// pays nothing.
	observe := func(e *Entry) {
		for _, o := range f.opts.entryObs {
			o.ObserveEntry(e.clone())
		}
	}

	g := grammarFor(f.opts.escapes)

	for i := 0; i < len(lines); i++ {
		// raw keeps any trailing \r so Render reproduces the exact bytes;
		// everything downstream parses the trimmed form.
		raw := lines[i]
		line := strings.TrimSuffix(raw, "\r")
		cr := len(line) < len(raw)
		// bom is a byte order mark the grammar skips. It stays in Raw, and in
		// a pair's prefix, so the file renders and edits back with it.
		bom := ""
		if i == 0 && g.bom && strings.HasPrefix(line, utf8BOM) {
			bom, line = utf8BOM, line[len(utf8BOM):]
		}
		trimmed := strings.TrimSpace(line)

		switch {
		case trimmed == "":
			e := &Entry{Kind: KindBlank, Raw: []string{raw}, attached: true}
			f.entries = append(f.entries, e)
			observe(e)

		case strings.HasPrefix(trimmed, "#"):
			e := f.parseComment(line, raw, bom, g)
			f.entries = append(f.entries, e)
			observe(e)

		default:
			m := g.pair.FindStringSubmatch(line)
			if m == nil {
				// Not a pair. A bare name is a Compose "inherited" declaration
				// (see KindInherited); anything else is unrecognised and kept
				// verbatim.
				if im := g.inherited.FindStringSubmatch(line); im != nil {
					inh := &Entry{Kind: KindInherited, Key: im[1], Raw: []string{raw}, attached: true}
					f.entries = append(f.entries, inh)
					observe(inh)
					continue
				}
				other := &Entry{Kind: KindOther, Raw: []string{raw}, attached: true}
				f.entries = append(f.entries, other)
				observe(other)
				continue
			}
			e := &Entry{Kind: KindPair, Key: m[2], prefix: bom + m[1], Raw: []string{raw}, attached: true}
			// A quoted value may run past this physical line; whatever it
			// consumes joins this entry's Raw so the block edits as one unit.
			// The lookahead is passed UNTRIMMED and each line is trimmed only
			// if a multi-line value actually consumes it. Pre-trimming copied
			// the whole remaining file for every pair, which made parsing
			// quadratic: a 5 MB file took 23 seconds.
			consumed := parseValue(m[3], cr, lines[i+1:], e, f.opts)
			for range consumed {
				i++
				e.Raw = append(e.Raw, lines[i])
			}
			f.entries = append(f.entries, e)
			observe(e)
		}
	}
}

// parseComment classifies a comment line, recognising a commented-out setting as
// a KindDisabledPair rather than prose.
//
// Without this, "# DB_USER=admin" would mean something different depending on
// who commented it: Unset records the key, a human editor does not. Same text,
// same intent, so they must parse the same way.
//
// bom is the byte order mark the grammar skipped on this line, if any. A
// disabled pair keeps it in its prefix, as an active pair does, so after
// Restore a Set rewrites the line with the mark still first.
func (f *File) parseComment(line, raw, bom string, g *grammar) *Entry {
	marker := strings.Index(line, "#")

	// The comment marker is the '#' and at most one space after it: exactly
	// what Unset writes. Restore removes that and nothing else. Every other
	// blank, before the '#' or after the marker, is indentation the line
	// keeps, so "    # KEY=v" (what Unset writes since v0.1.12) and
	// "#     KEY=v" (what v0.1.11 and earlier wrote for "    KEY=v") both
	// restore with four spaces. Leading blanks never change how a pair line
	// reads, in either grammar, so keeping them is harmless.
	prefix := "#"
	if strings.HasPrefix(line[marker+1:], " ") {
		prefix = "# "
	}
	body := line[marker+len(prefix):]

	m := g.pair.FindStringSubmatch(body)
	if m == nil || !valueEndsOnThisLine(m[3], f.opts.escapes) || colonProse(m[1], m[3]) {
		return &Entry{Kind: KindComment, Raw: []string{raw}, attached: true}
	}

	// The indentation before the marker and the blanks after it belong to the
	// setting's prefix (m[1] starts with the latter): after Restore the line
	// keeps them, and a Set must write them back.
	e := &Entry{
		Kind:          KindDisabledPair,
		Key:           m[2],
		prefix:        bom + line[:marker] + m[1],
		commentPrefix: prefix,
		Raw:           []string{raw},
		attached:      true,
	}
	parseValue(m[3], false, nil, e, f.opts)
	return e
}

// ds:def id=colonprose-cthvdumn owner=@maintainers stability=stable

// colonProse reports whether a commented `KEY: value` line is prose rather than
// a disabled setting. head is pairRe's prefix group (ending in the delimiter)
// and rhs is everything after the delimiter.
//
// Only the `:` form is judged, and only inside a comment. An active line keeps
// Compose's reading whatever it says, and the `=` form is left alone: a colon
// is ordinary punctuation in prose ("# Note: rotate monthly") and in URLs
// ("# http://example.com"), where `=` rarely is, so treating every commented
// colon line as a setting made Restore able to activate a sentence.
//
// The rule: a commented colon assignment is a disabled pair only when its
// value is one token — quoted, or unquoted with no space or tab before an
// inline comment — and does not begin with `//`, the tail of a URL scheme.
// That keeps Unset round-tripping through a reload for every colon pair whose
// value is quoted or a single word, which is what Unset produces for nearly
// every real setting. The trade-off, pinned by TestCommentColon_TradeOff: an
// unquoted colon value WITH a space ("KEY: two words") cannot be told apart
// from prose, so after Unset, Save and a reload it is a plain comment. A
// single-word heading ("# Owner: alice") still reads as a disabled pair, for
// the same reason in reverse.
func colonProse(head, rhs string) bool {
	if !strings.HasSuffix(head, ":") {
		return false
	}
	if strings.HasPrefix(rhs, "//") {
		return true
	}
	v := strings.TrimLeft(rhs, " \t")
	if v == "" || strings.ContainsAny(v[:1], "\"'`") {
		// Empty, or quoted: valueEndsOnThisLine has already required the quote
		// to close, so the value is one token however many spaces it holds.
		return false
	}
	if loc := inlineCommentRe.FindStringIndex(v); loc != nil {
		v = v[:loc[0]]
	}
	return strings.ContainsAny(strings.TrimRight(v, " \t"), " \t")
}

// valueEndsOnThisLine reports whether a quoted value closes on the line it opens.
//
// A commented-out multi-line block cannot be reassembled — each of its lines is
// a separate comment entry — so only a self-contained assignment is treated as a
// disabled pair. Otherwise "# KEY=\"one" would become a pair whose value is an
// unterminated quote. mode decides it as parseValue does: under EscapeCompose
// `\'` does not close a single-quoted value and a backtick is plain text.
func valueEndsOnThisLine(rhs string, mode EscapeMode) bool {
	g := grammarFor(mode)
	v := strings.TrimLeft(rhs, g.blank)
	switch {
	case strings.HasPrefix(v, `"`):
		_, _, closed := scanDoubleQuoted(v[1:], EscapeCompose)
		return closed
	case strings.HasPrefix(v, "'") && mode == EscapeCompose:
		_, _, closed := scanComposeQuoted(v[1:], '\'')
		return closed
	case strings.HasPrefix(v, "'"):
		return strings.IndexByte(v[1:], '\'') >= 0
	case strings.HasPrefix(v, "`") && g.backtick:
		return strings.IndexByte(v[1:], '`') >= 0
	default:
		return true
	}
}

// trimEOL strips a CRLF terminator from one lookahead line, so a multi-line
// value's decoded content never carries a stray \r.
func trimEOL(line string) string {
	return strings.TrimSuffix(line, "\r")
}

// parseValue decodes the right-hand side of a pair into e.Value and
// e.inlineComment.
//
// rest holds the FOLLOWING physical lines; the return value is how many of them
// a multi-line quoted value consumed. cr reports that rhs's own line ended in
// "\r\n", which a grammar with keepCR puts back when the value runs past it.
func parseValue(rhs string, cr bool, rest []string, e *Entry, opts options) int {
	g := grammarFor(opts.escapes)
	s := strings.TrimLeft(rhs, g.blank)
	ml := multiLine{rest: rest, cr: cr, keepCR: g.keepCR}

	switch {
	case strings.HasPrefix(s, `"`):
		e.quote = quoteDouble
		return parseDoubleQuoted(s[1:], ml, e, opts)
	case strings.HasPrefix(s, `'`):
		e.quote = quoteSingle
		if opts.escapes == EscapeCompose {
			return parseComposeSingleQuoted(s[1:], ml, e)
		}
		return parseLiteralQuoted(s[1:], ml, e, '\'')
	case strings.HasPrefix(s, "`") && g.backtick:
		e.quote = quoteBacktick
		return parseLiteralQuoted(s[1:], ml, e, '`')
	default:
		e.quote = quoteNone
		return parseBare(s, e, g)
	}
}

// multiLine is what a quoted value needs to run past its first line: the
// following physical lines, whether the first line ended in "\r\n", and
// whether the grammar keeps that carriage return as value content.
type multiLine struct {
	rest   []string
	cr     bool
	keepCR bool
}

// line returns physical line n of the value (0 is the opening line, whose
// text is passed separately) with its terminator's "\r" removed, and the "\r"
// to append to it when the value continues past it. The default grammar drops
// that "\r", as it always has; EscapeCompose keeps it, as Compose does.
func (m multiLine) line(n int) (text, eol string) {
	text = trimEOL(m.rest[n])
	if m.keepCR && len(text) < len(m.rest[n]) {
		eol = "\r"
	}
	return text, eol
}

// firstEOL is line's eol for the opening line.
func (m multiLine) firstEOL() string {
	if m.keepCR && m.cr {
		return "\r"
	}
	return ""
}

// parseDoubleQuoted handles a value opening with a double quote, spanning lines
// until the quote closes.
func parseDoubleQuoted(s string, ml multiLine, e *Entry, opts options) int {
	value, remainder, closed := scanDoubleQuoted(s, opts.escapes)
	if closed {
		e.Value = value
		e.inlineComment = remainder
		return 0
	}

	parts := []string{value + ml.firstEOL()}
	for n := range ml.rest {
		line, eol := ml.line(n)
		v, rem, ok := scanDoubleQuoted(line, opts.escapes)
		if ok {
			parts = append(parts, v)
			e.Value = strings.Join(parts, "\n")
			e.inlineComment = rem
			return n + 1
		}
		parts = append(parts, v+eol)
	}

	// Unterminated at EOF. Everything consumed becomes the value; preservation
	// still holds because Raw is verbatim, so rendering an untouched file is
	// unaffected by the malformed quote.
	e.Value = strings.Join(parts, "\n")
	return len(ml.rest)
}

// parseLiteralQuoted handles a fully literal value delimited by quote — single
// quotes or backticks. No escape processing at all, so the closing delimiter is
// simply the next occurrence of it, and the value may span lines.
func parseLiteralQuoted(s string, ml multiLine, e *Entry, quote byte) int {
	if idx := strings.IndexByte(s, quote); idx >= 0 {
		e.Value = s[:idx]
		e.inlineComment = s[idx+1:]
		return 0
	}

	parts := []string{s + ml.firstEOL()}
	for n := range ml.rest {
		line, eol := ml.line(n)
		if idx := strings.IndexByte(line, quote); idx >= 0 {
			parts = append(parts, line[:idx])
			e.Value = strings.Join(parts, "\n")
			e.inlineComment = line[idx+1:]
			return n + 1
		}
		parts = append(parts, line+eol)
	}

	e.Value = strings.Join(parts, "\n")
	return len(ml.rest)
}

// parseBare handles an unquoted value, which ends at an inline comment or at
// end of line, with trailing whitespace trimmed.
func parseBare(s string, e *Entry, g *grammar) int {
	if loc := g.inlineComment.FindStringIndex(s); loc != nil {
		e.Value = g.trimBare(s[:loc[0]])
		e.inlineComment = s[loc[0]:]
		return 0
	}
	e.Value = g.trimBare(s)
	return 0
}

// scanDoubleQuoted scans s — the content AFTER an opening double quote — for the
// closing unescaped quote.
//
// Returns the decoded value, whatever followed the closing quote, and whether
// the quote closed within s. Which backslash sequences are decoded depends on
// mode; see EscapeMode. Under EscapeExtended an unrecognised sequence is kept
// literally, backslash included; EscapeCompose follows compose-go exactly (see
// scanComposeDoubleQuoted).
//
// Both modes agree on where the value ends: a backslash always pairs with the
// character after it, so `\\"` closes the value and `\"` does not.
func scanDoubleQuoted(s string, mode EscapeMode) (value, remainder string, closed bool) {
	if mode == EscapeCompose {
		return scanComposeDoubleQuoted(s)
	}

	var b strings.Builder

	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			if decoded, ok := decodeEscape(s[i+1], mode); ok {
				b.WriteString(decoded)
				i++
				continue
			}
		}
		if c == '"' {
			return b.String(), s[i+1:], true
		}
		b.WriteByte(c)
	}
	return b.String(), "", false
}

// scanComposeQuoted is compose-go's quoted-value scanner (dotenv/parser.go,
// extractVarValue) applied to one physical line: s is the content after the
// opening quote. A backslash pairs with the next byte. `\` followed by the
// quote itself yields the quote and does not close the value; any other pair
// is kept as both bytes, for the caller to decode or not. The first unpaired
// quote closes the value.
//
// A backslash that ends the line pairs with the line break in compose-go,
// which leaves both bytes in place and escapes nothing on the next line;
// keeping it here and starting the next line unescaped is the same result.
func scanComposeQuoted(s string, quote byte) (raw, remainder string, closed bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			if s[i+1] != quote {
				b.WriteByte('\\')
			}
			b.WriteByte(s[i+1])
			i++
			continue
		}
		if c == quote {
			return b.String(), s[i+1:], true
		}
		b.WriteByte(c)
	}
	return b.String(), "", false
}

// scanComposeDoubleQuoted reads a double-quoted value the way compose-go does:
// the quoted scan above, then decodeComposeEscapes on the result.
func scanComposeDoubleQuoted(s string) (value, remainder string, closed bool) {
	raw, remainder, closed := scanComposeQuoted(s, '"')
	return decodeComposeEscapes(raw), remainder, closed
}

// composeEscapeRe is compose-go's escapeSeqRegex, byte for byte: the sequences
// it decodes inside double quotes. Anything else after a backslash (`\x41`,
// `\u00e9`, `\q`) is not matched and stays as written.
var composeEscapeRe = regexp.MustCompile(`(\\(?:[abcfnrtv$"\\]|0\d{0,3}))`)

// decodeComposeEscapes is compose-go's expandEscapes (dotenv/parser.go), kept
// identical so a double-quoted value reads here exactly as Docker Compose
// reads it, quirks included:
//
//   - \a \b \f \n \r \t \v and \\ become the control character or a
//     backslash, through strconv.UnquoteChar as compose-go does;
//   - \$ becomes `$$`, the interpolation escape, so GetExpanded yields one
//     literal `$` and never reads it as a reference — the same as writing $$;
//   - \0 plus up to three digits is an octal escape with the 0 dropped:
//     \0123 is "S". A sequence UnquoteChar refuses (\01, \0400, \08) keeps
//     its text with the 0 dropped, and a bare \0 becomes a lone backslash;
//   - \c matches the pattern but is no escape, so it stays `\c`.
func decodeComposeEscapes(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	return composeEscapeRe.ReplaceAllStringFunc(s, func(match string) string {
		if match == `\$` {
			return "$$"
		}
		if strings.HasPrefix(match, `\0`) {
			match = strings.Replace(match, `\0`, `\`, 1)
		}
		v, _, _, err := strconv.UnquoteChar(match, '"')
		if err != nil {
			return match
		}
		return string(v)
	})
}

// parseComposeSingleQuoted handles a single-quoted value under EscapeCompose.
// compose-go does no decoding inside single quotes and never interpolates,
// with one exception: `\'` is a quote that does not close the value. Every
// other backslash is kept, so `'a\nb'` is the four bytes a, \, n, b.
func parseComposeSingleQuoted(s string, ml multiLine, e *Entry) int {
	value, remainder, closed := scanComposeQuoted(s, '\'')
	if closed {
		e.Value = value
		e.inlineComment = remainder
		return 0
	}

	parts := []string{value + ml.firstEOL()}
	for n := range ml.rest {
		line, eol := ml.line(n)
		v, rem, ok := scanComposeQuoted(line, '\'')
		if ok {
			parts = append(parts, v)
			e.Value = strings.Join(parts, "\n")
			e.inlineComment = rem
			return n + 1
		}
		parts = append(parts, v+eol)
	}

	e.Value = strings.Join(parts, "\n")
	return len(ml.rest)
}

// ds:def id=decodeescape-w7neknhj owner=@maintainers stability=stable

// decodeEscape maps the character following a backslash to its replacement,
// reporting whether the sequence is recognised in this mode.
func decodeEscape(c byte, mode EscapeMode) (string, bool) {
	switch c {
	case '"':
		return `"`, true
	case '\\':
		return `\`, true
	}
	if mode != EscapeExtended {
		// EscapeCompose never reaches here: scanDoubleQuoted hands it to
		// scanComposeDoubleQuoted. Any other value decodes nothing more.
		return "", false
	}
	switch c {
	case 'n':
		return "\n", true
	case 'r':
		return "\r", true
	case 't':
		return "\t", true
	}
	return "", false
}
