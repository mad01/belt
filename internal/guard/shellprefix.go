package guard

import (
	"bytes"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// This file holds how far the two discard guards resolve a command's literal
// variables (docs/adr/0010): up to the first thing the resolver cannot vouch
// for, where every other walker resolves the whole command or nothing.

// resolveLiteralPrefix is resolveLiteralVars for the longest leading part of
// command the resolver vouches for, cut after a top-level ; or newline: in
// `S=/tmp/x; cp a "$S/b"; for f in *; do rm "$S/$f"; done` the copy reads
// /tmp/x/b and the loop stays as written. The shell has run that part before
// it reads on, so nothing after the cut changes what a variable held in it.
// Nothing is open at the cut either: the part has balanced quotes and no
// group, reserved word or heredoc (plainShell, inertCommand). What can set no
// variable is out of the resolver's sight (maskInert). A longer part only
// adds text to refuse, so the search halves.
func resolveLiteralPrefix(command string) string {
	if !strings.Contains(command, "$") {
		return command
	}
	masked := maskInert(command)
	cuts := topLevelCuts(masked)
	n := sort.Search(len(cuts), func(i int) bool {
		_, ok := literalUses(masked[:cuts[i]])
		return !ok
	})
	if n == 0 {
		return command
	}
	uses, _ := literalUses(masked[:cuts[n-1]])
	return writeUses(command, uses)
}

// topLevelCuts are the offsets right after each ; and newline outside quotes,
// and the end of command. It reads quotes as plainShell does, so a cut past
// text plainShell refuses may be a wrong one, and the part up to it is
// refused with it.
func topLevelCuts(command string) []int {
	var cuts []int
	var quote byte
	for i := range len(command) {
		c := command[i]
		quote = nextQuote(quote, c)
		if quote == 0 && (c == ';' || c == '\n') {
			cuts = append(cuts, i+1)
		}
	}
	return append(cuts, len(command))
}

// maskInert returns command, every offset kept, with the text blanked out
// that the resolver refuses though it can set no variable: a comment, a
// heredoc body the shell expands nothing in (maskDocs), and the name of a
// builtin inertBuiltin vouches for. Past text the reader cannot follow
// everything stays as written.
func maskInert(command string) string {
	cmds, readTo, ok := readShellLines(command)
	if !ok {
		cmds, _ = readShell(command[:readTo])
	}
	masked := []byte(command)
	for _, c := range cmds {
		for _, at := range c.comments {
			blank(masked, span{at.from - 1, at.to})
		}
		maskDocs(masked, c)
		if as, ok := inertBuiltin(c.words); ok {
			blank(masked, c.words[0].at)
			masked[c.words[0].at.from] = as
		}
	}
	return string(masked)
}

func blank(text []byte, at span) {
	for i := at.from; i < at.to; i++ {
		text[i] = ' '
	}
}

// maskDocs blanks out each heredoc of c whose delimiter is quoted: the << and
// the delimiter, the body and the line that ends it.
func maskDocs(text []byte, c shellCmd) {
	docs := c.docs
	for i, r := range c.redirs {
		if r.op != "<<" && r.op != "<<-" {
			continue
		}
		if len(docs) == 0 {
			return
		}
		doc, delim := docs[0], c.targets[i].at
		docs = docs[1:]
		if !doc.quoted || doc.odd {
			continue
		}
		op := bytes.TrimRight(text[:delim.from], " \t")
		if !bytes.HasSuffix(op, []byte(r.op)) {
			continue
		}
		blank(text, span{len(op) - len(r.op), delim.to})
		end := len(text)
		if n := slices.Index(text[doc.body.to:], '\n'); n >= 0 {
			end = doc.body.to + n
		}
		blank(text, span{doc.body.from, end})
	}
}

// inertBuiltin reports whether words are a call of a shellDenyWords builtin
// that sets no variable but the ones it writes as NAME=value, and the byte
// the resolver reads in place of the builtin's name: a `set` with only the
// flags setFlags takes and a `printf` whose format printsOnlyText are a `:`,
// and an `export` of assignments is the assignments alone.
func inertBuiltin(words []placedWord) (as byte, ok bool) {
	if len(words) < 2 {
		return 0, false
	}
	args := words[1:]
	switch words[0].raw {
	case "set":
		return ':', setFlags(args)
	case "printf":
		return ':', printsOnlyText(args[0])
	case "export":
		return ' ', !slices.ContainsFunc(args, notAssignment)
	}
	return 0, false
}

// notAssignment reports whether w is anything but a NAME=value.
func notAssignment(w placedWord) bool { return !assignsOnly([]string{w.raw}) }

// setFlags reports whether args are only -e, -u, -x and -o pipefail, bundled
// or not. Any other option may change how the rest of the command reads, and
// a word of any other kind sets the arguments.
func setFlags(args []placedWord) bool {
	for i := 0; i < len(args); i++ {
		flags, bundled := strings.CutPrefix(args[i].raw, "-")
		letters, takesName := strings.CutSuffix(flags, "o")
		if !bundled || flags == "" || strings.Trim(letters, "eux") != "" {
			return false
		}
		if takesName {
			if i++; i == len(args) || args[i].raw != "pipefail" {
				return false
			}
		}
	}
	return true
}

// textFormat matches a printf format whose conversions all print their
// argument as text. The others can set a variable: %n stores a count in the
// one its argument names, and zsh works a numeric argument out as arithmetic,
// so `printf %d 'S++'` changes S.
var textFormat = regexp.MustCompile(`^([^%]|%%|%[-.0-9]*[bcqs])*$`)

// printsOnlyText reports whether format is a printf's first argument that
// makes it print and set nothing: literal text, no option such as -v, and
// only textFormat conversions.
func printsOnlyText(format placedWord) bool {
	text, ok := format.literal()
	return ok && !strings.HasPrefix(text, "-") && textFormat.MatchString(text)
}
