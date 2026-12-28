# ADR-0007: belt lets a named in-place edit pass

Moved from thismoon [ADR-0033](https://github.com/mad01/thismoon/blob/main/docs/adr/0033-belt-named-in-place-edit-passes.md) when belt left that repo.

**Date:** 2026-11-23
**Status:** Accepted, amended 2026-12-28

**Scope:** belt, the file-discard guard.

## Context

file-discard judges a `sed -i` or `perl -i` with no backup the way it
judges an overwrite. Each file it rewrites must be in a temp or cache
folder, missing or empty, ignored, or committed. Judged like that, any
`sed -i` on a file with changes would deny, and that is the form agents
use most to edit a file they just changed.

## Decision

An in-place edit passes for every file it names as plain text, with no
expansion and no unquoted glob character, even when that file holds work
no commit has. An agent edits a file it names on purpose, and the Edit
tool is the way to make the same change with a diff. A variable the same
command sets to a literal before the edit, with nothing before the use
that could change it, counts as that name (docs/adr/0010):
`f=notes.md; sed -i 's/a/b/' "$f"` names one file, as the shell runs it.
Only the files a glob, a `$(...)`, a feeder or `find -exec` hands the
edit, a variable the command does not set to a literal, and a loop
variable take the ladder. This is a false allow by design:
`sed -i 's/.*//' notes.md` passes and empties the file's lines.

## Consequences

The deny text for a rewrite asks to commit first, add a backup suffix, or
use the Edit tool. A wrong script over a named file is not caught. A named
edit of a build file still leaves a later build in the same command unread.

## Amendment (2026-12-28)

A named edit passes whatever folder the shell is in, so it never turned on a
`cd` that may have failed. The files a glob hands the edit do. After one such
`cd`, as in `cd x; sed -i 's/a/b/' *.md`, they now take the ladder in both
folders the shell may be in, and the edit passes when both pass
(docs/adr/0010, second amendment).
