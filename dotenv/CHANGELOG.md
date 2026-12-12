# Changelog

All notable changes to `github.com/ubgo/textdata/dotenv` are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are this module's own git tags (`dotenv/vX.Y.Z`).

## [Unreleased]

## [0.1.13] - 2026-12-13

### Fixed

- `Restore` on a line commented out by v0.1.11 or earlier now keeps its indentation, in both modes. Those versions put the marker at column zero, so `    KEY=v` was saved as `#     KEY=v`, and a reload took every blank after the `#` as part of the marker: the line came back as `KEY=v`. The marker is now the `#` and at most one space after it; every other blank stays as the line's indentation, so that line comes back as `    KEY=v`. This covers spaces, tabs, mixed indentation, an indented `export` line, CRLF files and a first line after a byte order mark, and a `Set` after the `Restore` keeps the indentation too.
- Behaviour change for hand-written comments with several blanks after the `#`: `#   KEY=v` now restores as `  KEY=v` (two spaces) instead of `KEY=v`. Leading blanks do not change how a pair reads in either mode, so the key and value are the same; only the restored line's bytes differ. `#KEY=v` and `# KEY=v` restore as before, and so does what v0.1.12 `Unset` writes (`    # KEY=v` restores as `    KEY=v`). Reading is unchanged: every line on disk reads as the same pair, comment or disabled pair as before.

### Documentation

- The Pitfall about lines commented out by older versions is gone from the editing guide; the README, the editing guide, `Restore`'s doc and the choosing guide say what `Restore` removes. `TestRestoreKeepsIndentAfterMarker` pins each case in both modes through `Restore`, a reload, `Set`, `SaveAs` and an `Unset`, reload and `Restore` cycle, and `FuzzDisableEnableIsReversible` also checks a line commented out the old way.
- A full audit of the module README, the dotenv guides, the package doc and the exported doc comments against the code. Fixed: the `CommandRunner` row of the hook table said a runner error expands to `""` (it returns an `*expand.CommandError`, since 0.1.4); `GetExpanded`'s list of errors left out a failing `$(command)`; `WithStrictExpand` and the package doc's syntax list now say backticks are literal in the default mode only; the package doc lists backtick values and disabled pairs; the README's API table lists `WithStrictExpand`, `WithCommandContext`, `Update`, `ErrInvalidKey` and `ErrUnsupportedPlugin`; the saving guide says a refused edit stops every save; several links named the wrong guide step; the README named an old tag and an old feature count.

## [0.1.12] - 2026-12-13

### Fixed

- `Unset(key, false)` on an indented setting, followed by `Save`, a reload and `Restore`, lost the indentation, in both modes: `    KEY=v` came back as `KEY=v`. `Unset` put the comment marker at column zero (`#     KEY=v`), and a reload reads the blanks after a marker as part of the marker. `Unset` now puts the marker after the first line's indentation (`    # KEY=v`), which restores as `    KEY=v`. This covers spaces, tabs, mixed indentation, an indented `export` line and a first line after a byte order mark. Continuation lines of a multi-line value keep the marker at column zero. Within one session `Unset` then `Restore` was already exact and still is.
- A disabled pair indented before its marker (`  # KEY=v`, by hand or by `Unset`) kept the indentation on `Restore` but lost it on the next `Set`, which rewrote the line as `KEY=new`. The indentation is now part of the pair's prefix, so `Set` keeps it.
- Reading is unchanged: every line on disk reads as the same pair, comment or disabled pair as before. A line commented out by v0.1.11 or earlier (`#   KEY=v`) still restores as `KEY=v`, since it cannot be told apart from a hand-written `#   KEY=v`.

### Documentation

- The editing guide says where `Unset` puts the marker and lists the older-file case under Pitfalls. `TestUnsetKeepsIndentAcrossReload` pins each case in both modes through `Unset`, a reload, `Restore` and `Set`; `TestOnceDroppedLines` now also checks the restored bytes after a reload, and `FuzzDisableEnableIsReversible` checks the round trip across a reload.

## [0.1.11] - 2026-12-13

### Fixed

Three kinds of line were silently dropped by the default mode (`EscapeExtended`): `Get`, `Keys`, `Map` and `Read` did not see them, the line was kept on disk as an unrecognised line (`KindOther`), and `Set` on the same key appended a second line instead of editing it. They now read, as they already did under `EscapeCompose` and as Docker Compose reads them. Every pair the default mode read before reads exactly as before.

- **A leading UTF-8 byte order mark** made the first line invisible: `<BOM>KEY=value` was not a pair, and a commented first line was not a comment. The mark is now skipped when reading and kept when writing back: `Set`, `Unset` and `Restore` on the first line leave it first in the file.
- **An indented `export` line** was invisible: `  export KEY=value` was not a pair, while `  KEY=value` and `export KEY=value` were. It now reads like the unindented form, and the indentation is kept when the value is edited.
- **A key with a non-ASCII letter or digit** was invisible: `Ключ=v` and `é9=v` were not pairs. Keys now take any Unicode letter or digit plus `_ . - [ ]`, the same rule as `EscapeCompose` and Compose, and `Set` writes such a key instead of refusing it with `ErrInvalidKey`. The same holds for name-only inherited lines (`Ключ`) and commented-out pairs (`# Ключ=v`). What `${…}` may reference is unchanged.
- In both modes, an edit that changes the first line of a file with a byte order mark keeps the mark at the start of the file. `SetBefore` or `InsertBefore` on the first key used to push the mark onto the second line, which then read as nothing after a reload; `Unset(key, true)` on the first key removed the mark from the file; and a disabled first pair restored after a reload lost it on its next `Set`.

### Documentation

- The README, the syntax, expansion and editing guides, the package doc and the `EscapeMode` docs no longer say the default grammar is "unchanged since v0.1.4" or that keys are ASCII in the default mode, and list the byte order mark, indented `export` and Unicode keys as read in both modes. Sentences that applied a default-mode rule to both modes now name the mode: a tab before `#` starts an inline comment in the default mode only, and a backtick quotes a literal, multi-line, never-expanded value in the default mode only (under `EscapeCompose` it is plain text and is interpolated).
- `TestOnceDroppedLines`, `TestOnceDroppedInherited` and `TestBOMStaysFirst` pin each case in both modes through reading, `Set`, `Unset`, `Restore`, delete and a reload; the fuzz seeds cover them too.

## [0.1.10] - 2026-12-13

A full audit of the package against its own docs, against compose-go v2.18.0 and against godotenv v1.5.1. The default mode reads every file already on disk exactly as before; every fix there is on the writer side.

### Fixed

- `Set`, `Append` and the `Insert`/`SetAfter`/`SetBefore` family no longer lose a carriage return. A CR right before a line break inside quotes, or at the end of a bare value in an LF file, was written as raw bytes and read back as part of the line ending, in both modes. `Set` now reads every candidate rendering back with the file's grammar before it uses it, writes such a CR as the `\r` escape inside double quotes in the default mode, and keeps it raw where `EscapeCompose` keeps it. `FuzzSetRoundTrip`, `FuzzSetIsIdempotent` and `FuzzAppendRoundTrip` no longer skip values with a CR, and every fuzz property now runs both modes.
- `Set` no longer writes a bare value before an inline comment that bare text would absorb: after `K="v" note` (text after a closing quote that is not a comment), `Set("K", "w")` wrote `K=w note`, which read back as `w note`. It now writes `K="w" note`.
- A new key the grammar cannot read back is refused instead of written: `Set("K=V", "v")` used to append `K=V="v"`, which read back as key `K` with value `V="v"`; `Set("export K", …)` wrote an inherited declaration; a key with a space, `#` or a line break was written and then invisible. `Set` and `Append` now leave the file unchanged and `Save`, `SaveAs` and `Update` return the new `ErrInvalidKey`; `SetAfter`, `SetBefore`, `InsertAfter` and `InsertBefore` return it at once.
- `NewComment` with a line break in its text wrote the second line uncommented, so `NewComment("note\nB=1")` added an active `B`. Each line is now prefixed.
- A `KindPair` built as an `Entry` literal (no `NewPair`) was written without its key. `Append` now writes `KEY=value` for it.
- `Unset` on the first pair of a file with a UTF-8 byte order mark put the comment marker before the mark; the line then read back as a comment, not a disabled pair. The marker now goes after the mark.
- `EscapeCompose` now reads lines with Compose's grammar, not only quoted values, each rule pinned in `compose_grammar_test.go` against the compose-go line that decides it: only a space before `#` starts an inline comment (`K=a\t#b` is `a\t#b`); a CR before a line break inside a quoted value is kept; a backtick is plain text, not a quote, and the value is interpolated; a leading byte order mark is skipped; keys may hold any Unicode letter or digit; `\v`, `\f` and U+00A0 are blanks around a key and a value and before `export`; and a bare value is trimmed of any Unicode space. These were the three differences 0.1.9 documented plus four more a random comparison found. Behaviour change for `EscapeCompose` callers only.
- Under `EscapeCompose`, `Set` never writes backtick quotes (Compose would keep the backticks as text): a value with `$` and a single quote is written in single quotes with `\'`, and a CRLF file's line breaks inside a value are written as bare `\n`, so Compose reads no extra CR.
- A commented `# K='it\'s'` under `EscapeCompose` is now a disabled pair, as `\'` does not close the value there.

### Documentation

- The README's new "Line grammar by mode" section lists both grammars side by side, the differences from Compose that remain on purpose (text after a closing quote, forward references, a malformed `${`, lines Compose refuses), and where the default mode differs from godotenv v1.5.1. The `EscapeExtended` docs no longer claim it decodes "as Node dotenv and godotenv do": it is this package's own dialect.
- `Restore` documents that restoring a key that is active again leaves two active entries.
- Test tables for every edge case the audit covered, in both modes: empty files, BOM, CRLF, missing final newline, `export`, spacing, empty values, `=` values, duplicates, invalid and Unicode keys, a 1 MiB line, unterminated and nested quotes, `#` in values, inline comments, multi-line values, escapes in every quote style, and expansion (`${A}`, defaults, unset names, self-reference, cycles, `$$`).

## [0.1.9] - 2026-12-12

### Fixed

- `EscapeCompose` now reads quoted values exactly as Docker Compose does, as its docs promised; before, it decoded only `\"` and `\\`, which is not how Compose reads a `.env`. It follows compose-go's dotenv parser (checked against v2.18.0): inside double quotes `\n`, `\r`, `\t`, `\a`, `\b`, `\f`, `\v` and octal `\0NNN` are decoded, and `\$` becomes `$$`, so `GetExpanded` yields a literal `$` that is never read as a reference; any other sequence is kept as written. Inside single quotes `\'` is a quote that does not close the value. Behaviour change for `EscapeCompose` callers: a double-quoted `C:\new` now holds a newline, as it does in Compose; write Windows paths and regexes in single quotes. `EscapeExtended`, the default, is unchanged.
- Under `EscapeCompose`, `Set` no longer single-quotes a value that holds `$` and ends in a backslash, which Compose would read as an unterminated `\'`; it uses the next literal delimiter.

### Documentation

- The escape tables in the README and the syntax guide, the package doc and the `EscapeMode` docs describe both modes as they behave, and list the three differences from Compose that remain outside quote decoding (a tab before `#`, a CR inside a multi-line quoted value, backtick quotes). `compose_escapes_test.go` pins every rule against the compose-go line or test it comes from.

## [0.1.8] - 2026-11-25

No change to the package: the code is that of 0.1.6, tagged again with the rest of the repository. There is no 0.1.7.

## [0.1.6] - 2026-11-18

### Added

- `WithStrictExpand()`: `GetExpanded`, `ExpandedMap` and `Read` refuse an unset name (`*expand.UnsetError`), a `${scheme:ref}` no installed Resolver claims (`*expand.UnknownSchemeError`) and a `$(cmd)` with substitution off (`*expand.CommandOffError`), wrapped in a `*pos.Error` at the value's `file:line:col`; all match `expand.ErrStrict`. Defaults and `*RequiredError` are unchanged, and nothing changes without the option. Requires base v0.1.6.
- `Update(ctx, path, fn, opts...)`: a read-modify-write under the cross-process `atomicfile.Lock`: open, `fn`, save only when the rendered bytes changed, unlock. `fn`'s error is returned untouched and nothing is written; a no-op does not create or touch the file. Requires base v0.1.6.

## [0.1.5] - 2026-11-14

### Added

- `WithCommandContext(ctx)` bounds `$(command)` substitution: when the context is cancelled or its deadline passes, the running command is killed and `GetExpanded`, `ExpandedMap` and `Read` return an `*expand.CommandError` wrapping `shell.ErrTimeout` (a deadline) or `context.Canceled`. Without it, commands are unbounded, as before.

### Changed

- `$(command)` runs through the base `shell.Run` instead of a private `sh -c` copy (needs base `v0.1.5`). On macOS and Linux nothing changes: the same `sh -c`, the same trailing CR/LF trimming, stdin already at the null device. On Windows substitution now works, through `pwsh` when it is on `PATH`, else `powershell.exe`; a `.env` written for `sh` may need `WithCommandRunner(shell.Runner{Shell: ...}.RunCommand)` there. A failing command's error now unwraps to `*shell.ExitError` (exit code and the head of stderr) instead of `*exec.ExitError`.

## [0.1.4] - 2026-11-13

First public release. The earlier `dotenv/v0.1.1`–`dotenv/v0.1.2` tags were pre-releases; they are retracted in `go.mod`, and everything they contained is in this release.

### Added

- Moved from `github.com/ubgo/dotenv` (source commit cf531f4); every original test and fuzz seed passes unchanged; the old repo is deprecated and archived after this release (no forwarder); its tags stay downloadable.
- Expansion runs on the base `expand` engine; plugin interfaces are aliases of the base `plugin` package; saving goes through `atomicfile` and now writes through symlinks.
- `Resolver` plugins for `${scheme:ref}` and the cross-format `plugin.SaveGuard` (a `*File` is a `plugin.Document`).

### Changed during the pre-releases

- A `$(command)` that fails, exits non-zero or is refused by a `CommandRunner` now makes `GetExpanded`, `ExpandedMap` and `Read` return an `*expand.CommandError` naming the command (it unwraps to the runner's error) instead of expanding to `""`. Behaviour change: code that relied on a failing command reading as empty must make the command succeed (`$(cmd || true)`) or return a fallback from its runner.

### Fixed during the pre-releases

- `SetAfter`, `SetBefore`, `InsertAfter` and `InsertBefore` name the missing anchor: the error is `dotenv: anchor key not found: "NOPE"`, wrapping `ErrAnchorNotFound` (match it with `errors.Is`; a direct `==` comparison no longer matches).
- `WithPlugin` no longer silently installs a plugin whose only abilities are ones dotenv never uses (the `extends` Includer, a `Validator`). It is refused with `dotenv: plugin "<name>": no ability dotenv supports (<abilities>)`, wrapping the new `ErrUnsupportedPlugin`; `Open`, `ParseReader` and `Read` return it, and on a file from `Parse` so do `GetExpanded`, `ExpandedMap`, `Save` and `SaveAs`. A plugin with at least one supported ability still installs.
