package guard

import "slices"

// shellGroup is the body of a ( ) subshell, a { } group or a compound
// command (if, while, until, for, select, case) whose output a step's
// redirections take (walkStep.group): its commands, read from text, from
// the one that opens it up to the one before the command that closes it.
// Each keeps the reserved words it starts with (`{ :`, `if false`). A ( )
// body is one command of the subshells alone. function names the function
// a { } body defines, "" for none: its redirections open at each call, not
// where it is defined.
type shellGroup struct {
	text     string
	cmds     []shellCmd
	function string
}

// subshellGroup is the group of a command of ( ) bodies and redirections
// alone, read from text.
func subshellGroup(text string, c shellCmd) *shellGroup {
	return &shellGroup{text: text, cmds: []shellCmd{{subshells: c.subshells}}}
}

// groupPairs maps each reserved word that opens a compound command to the
// one that closes it (groupClosers).
var groupPairs = map[string]string{
	"{": "}", "if": "fi", "while": "done", "until": "done", "for": "done", "select": "done",
	"case": "esac",
}

// groupHeads are the openers a head follows, not a command (`for x in a`),
// and groupMiddles the reserved words that may stand in front of an opener
// or of the command a group runs (`then {`, `! {`, `do :`).
var (
	groupHeads   = wordSet("for select case")
	groupMiddles = wordSet("! then elif else do")
)

// openGroup is a compound command groupsOf has seen open: the command that
// opens it, the word that closes it, and for a function's body its name and
// where the { stands in that command's words.
type openGroup struct {
	at, brace        int
	closer, function string
}

// groupsOf finds the commands of cmds, read from text, that close a { }
// group or a compound command, and returns the group each closes, by the
// closer's index. A closer is a command of one word, the closing reserved
// word. A function head with no { (`f()` on a line of its own) makes a { at
// the start of the next command its body. A closer out of place drops every
// group open at that point, so none ends at the wrong command.
func groupsOf(text string, cmds []shellCmd) map[int]*shellGroup {
	groups, _ := readGroups(text, cmds)
	return groups
}

// groupPlace is where a command stands among the groups of its text: how
// many are open once it is read (depth), the word that closes the innermost
// one, "" for none, and whether the command opens a group, so it is the
// first one in it. unread marks a command that may be in a group belt cannot
// match to its end.
type groupPlace struct {
	depth         int
	closer        string
	opens, unread bool
}

// topLevel reports whether the command is in no group.
func (p groupPlace) topLevel() bool { return p.depth == 0 && !p.unread }

// readGroups is groupsOf that also returns each command's groupPlace. A
// closer out of place means a group belt cannot match, so every command may
// be in one.
func readGroups(text string, cmds []shellCmd) (groups map[int]*shellGroup, places []groupPlace) {
	var open []openGroup
	groups, places = map[int]*shellGroup{}, make([]groupPlace, len(cmds))
	unread := len(cmds)
	head := ""
	for i, c := range cmds {
		pending := head
		head = ""
		if len(c.words) > 0 && groupClosers[c.words[0].raw] {
			n := len(open)
			if len(c.words) > 1 || n == 0 || open[n-1].closer != c.words[0].raw {
				open, unread = nil, 0
				continue
			}
			groups[i] = open[n-1].group(text, cmds[:i])
			open = open[:n-1]
			places[i] = placeIn(open)
			continue
		}
		before := len(open)
		open, head = opensIn(text, c, i, pending, open)
		places[i] = placeIn(open)
		places[i].opens = len(open) > before
	}
	if len(open) > 0 {
		unread = min(unread, open[0].at)
	}
	for i := unread; i < len(places); i++ {
		places[i].unread = true
	}
	return groups, places
}

// placeIn is the place of a command read with the groups open around it.
func placeIn(open []openGroup) groupPlace {
	if len(open) == 0 {
		return groupPlace{}
	}
	return groupPlace{depth: len(open), closer: open[len(open)-1].closer}
}

// blockEnds are the indexes of the first command past what a command of one
// group is in: the branch of the group (block), the list up to a ;, a & or a
// newline (list), and its run of && and | (run). background marks a list a
// lone & sends to the background.
type blockEnds struct {
	block, list, run int
	background       bool
}

func endsAt(i int) blockEnds { return blockEnds{block: i, list: i, run: i} }

// heldUntil returns, for each command of cmds, the index of the first
// command after it that may run without it having run, or not in the shell
// it ran in (blockEnds.held). Every command from it up to there finds what
// it set. A command in a group belt cannot match holds for nothing, and one
// before that group holds up to it.
func heldUntil(cmds []shellCmd, places []groupPlace) []int {
	until := make([]int, len(cmds))
	depth, read := 0, len(cmds)
	for i, p := range slices.Backward(places) {
		depth = max(depth, p.depth)
		if p.unread {
			read = i
		}
	}
	ends := make([]blockEnds, depth+1)
	ends[0] = endsAt(read)
	for i, c := range slices.Backward(cmds) {
		until[i] = i + 1
		if places[i].unread || c.commentOnly() {
			continue
		}
		in := &ends[places[i].depth]
		switch c.after {
		case jointList, jointBg:
			in.list, in.run, in.background = i+1, i+1, c.after == jointBg
		case jointOr:
			in.run = i + 1
		}
		if c.after != jointPipe {
			until[i] = max(i+1, in.held(joinedBy(cmds, i), places[i]))
		}
		if i == 0 {
			break
		}
		// The group the command before is in, or its branch, ends here.
		outer := places[i-1].depth
		if outer > places[i].depth || len(c.words) > 0 && hasWord("else elif", c.words[0].raw) {
			ends[outer] = endsAt(i)
		}
	}
	return until
}

// held is the index a command at place, joined by before to the one in
// front of it, holds up to, 0 for one that holds for nothing: one after ||
// or a pipe. The first command of a list holds to the end of its group's
// branch: the whole text, a { } or loop body, or an if up to its next elif or
// else. One after && holds as long as && and | go on. The arms of a case look
// like one list after another, so there, and in a list a lone & sends to the
// background, a command holds to the end of its list.
func (in blockEnds) held(before joint, place groupPlace) int {
	if place.opens {
		before = jointList // the joint in front is the group's
	}
	switch {
	case before == jointPipe, before == jointOr:
		return 0
	case before == jointAnd:
		return in.run
	case in.background, place.closer == "esac":
		return in.list
	}
	return in.block
}

// joinedBy is the joint in front of command i. A comment on a line of its
// own after && or || does not end the list, so the joint in front of the
// comment counts.
func joinedBy(cmds []shellCmd, i int) joint {
	before := cmds[i].before
	for k := i - 1; k >= 0 && before == jointList && cmds[k].commentOnly(); k-- {
		before = cmds[k].before
	}
	return before
}

// opensIn pushes the groups command c, at index i, opens onto open: each
// opener among its reserved words, up to the command it runs or the head of
// a for, select or case. pending names a function whose { may start c. A
// function head with no { comes back as head.
func opensIn(
	text string, c shellCmd, i int, pending string, open []openGroup,
) ([]openGroup, string) {
	defines := definesFunction(text, c, c.tokens())
	for k := 0; k < len(c.words); k++ {
		v := c.words[k].raw
		switch closer, opens := groupPairs[v]; {
		case k == 0 && v == "{" && pending != "":
			open = append(open, openGroup{at: i, brace: 0, closer: "}", function: pending})
		case groupMiddles[v]:
		case opens:
			open = append(open, openGroup{at: i, closer: closer})
			if groupHeads[v] {
				return open, ""
			}
		case defines:
			if v == "function" && k+1 < len(c.words) {
				k++
			}
			if k+1 < len(c.words) && c.words[k+1].raw == "{" {
				fn := openGroup{at: i, brace: k + 1, closer: "}", function: c.words[k].raw}
				return append(open, fn), ""
			}
			return open, c.words[k].raw
		default:
			return open, ""
		}
	}
	return open, ""
}

// group is the group g closes, read from text, with cmds the commands up to
// its closer. A function's first command keeps only what follows its {.
func (g openGroup) group(text string, cmds []shellCmd) *shellGroup {
	body := slices.Clone(cmds[g.at:])
	if g.function != "" {
		body[0] = afterBrace(body[0], g.brace)
	}
	return &shellGroup{text: text, cmds: body, function: g.function}
}

// afterBrace is c with its words up to and including the { at index brace
// dropped, and with them the empty ( ) of a function head in front of it.
func afterBrace(c shellCmd, brace int) shellCmd {
	at := c.words[brace].at.to
	c.words = c.words[brace+1:]
	c.subshells = slices.DeleteFunc(slices.Clone(c.subshells), func(s span) bool {
		return s.from < at
	})
	return c
}

// withGroup is fn with group set on each step it sees; fn itself for a nil
// group.
func withGroup(fn func(walkStep), group *shellGroup) func(walkStep) {
	if group == nil {
		return fn
	}
	return func(s walkStep) {
		s.group = group
		fn(s)
	}
}
