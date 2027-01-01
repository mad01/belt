package guard

import (
	"regexp"
	"slices"
	"strings"

	"github.com/mad01/belt/v3/internal/config"
)

// This file holds the denial of a Bash call with a heredoc whose end belt
// cannot place (docs/adr/0010, third amendment). Every Bash guard reads past
// a heredoc body with one lexer. Where that lexer ends a body at a later line
// than the shell does, the commands in between read as text, and no guard
// judges them.

// HeredocDenyID labels that denial, in the belt[...] prefix and the event
// tags, as a guard's id labels its own.
const HeredocDenyID = "heredoc"

// UnsureHeredoc denies a Bash call that runs a heredoc belt may not see the
// end of (unsureDelimiter), when one of guards, the enabled ones for the
// event, can deny a command it reads (deniesCommands). It is asked after the
// guards and only adds a denial, so a call a guard denies stays denied for
// that guard's reason.
func UnsureHeredoc(in Input, guards []Guard, cfg config.Config) *Denial {
	if in.Event != EventBash || !unsureLine.MatchString(in.Command) ||
		!slices.ContainsFunc(guards, func(g Guard) bool { return deniesCommands(g, cfg) }) {
		return nil
	}
	w := newShellWalk(in.Command, in.Cwd)
	w.walk(func(walkStep) {})
	if w.mem.unsureDoc == "" {
		return nil
	}
	return Reasonf(HeredocDenyID, "belt cannot tell at which line the heredoc `%s` ends, so a "+
		"command behind it may look like its text. Nothing ran. Write the delimiter in plain "+
		"quotes, such as `<<'EOF'`, and run the call again.", w.mem.unsureDoc)
}

// unsureLine matches a line with a heredoc and, behind its <<, a character
// every delimiter unsureDelimiter reports holds. Most calls stop here.
var unsureLine = regexp.MustCompile("<<(?:[^\n]|\\\\\n)*[$`\t]")

// deniesCommands reports whether g denies a command it reads: a built-in
// guard that is not in soft or hint mode. A custom guard reads the command
// itself.
func deniesCommands(g Guard, cfg config.Config) bool {
	if _, custom := g.(*Custom); custom {
		return false
	}
	mode := cfg.Guards[g.ID()]
	return !mode.Soft() && (mode.Denies() || !slices.Contains(config.HintModeGuards, g.ID()))
}

// noteHeredocs keeps the first heredoc of c whose end belt may not see, its
// operator and delimiter as written.
func (m *walkMemory) noteHeredocs(c shellCmd) {
	for i, r := range c.redirs {
		if m.unsureDoc == "" && (r.op == "<<" || r.op == "<<-") &&
			unsureDelimiter(c.targets[i].shWord, r.op == "<<-") {
			m.unsureDoc = r.op + c.targets[i].raw
		}
	}
}

// heredocStart matches a heredoc operator, no here-string's, and what follows
// it on its line, as far as noteUnreadHeredocs reads a delimiter.
var heredocStart = regexp.MustCompile("(?:^|[^<])(<<[^<\n][^\n]{0,80})")

// noteUnreadHeredocs is noteHeredocs for text the reader could not follow
// (walkUnread), where belt cannot tell a heredoc from text that names one. A
// heredoc in a $( ) that belt reads past the closing ) ends up here.
func (m *walkMemory) noteUnreadHeredocs(text string) {
	for _, start := range heredocStart.FindAllStringSubmatch(text, -1) {
		l := shLexer{src: start[1]}
		if m.unsureDoc == "" && l.redirect() && unsureDelimiter(l.target, l.op == "<<-") {
			m.unsureDoc = l.op + l.target.raw
		}
	}
}

// unsureDelimiter reports whether the shell may end a heredoc at another line
// than belt does. belt compares each line with the delimiter's text, its
// quotes removed, or with the word as written when it holds an expansion. The
// shells differ from that, and some from each other:
//   - an expansion and a quote in one word (`<<$'EOF'`, `<<"$END"`);
//   - a $ in front of a double quote (`<<$"EOF"`);
//   - a delimiter that starts with a tab under <<-, which drops the tabs of
//     each line (`<<-'<tab>EOF'`).
//
// TestHeredocDelimiter holds this to the shells.
func unsureDelimiter(w shWord, stripTabs bool) bool {
	if !strings.ContainsAny(w.raw, `'"\`) {
		return false
	}
	text, literal := w.literal()
	return !literal || stripTabs && strings.HasPrefix(text, "\t") ||
		slices.ContainsFunc(w.parts, func(p wordPart) bool {
			return !p.quoted && strings.Contains(p.text, "$")
		})
}
