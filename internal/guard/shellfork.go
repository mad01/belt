package guard

import (
	"regexp"
	"slices"
	"strings"
)

// This file holds how the walk follows a cd that may fail (docs/adr/0010).
// One whose || arm leaves the shell (exitArm) surely ran for every command
// after it. After any other one the two discard guards judge the command
// twice, once in the folder the cd names and once in the folder the shell
// was in, and pass it only when both readings pass (passesBothWays). A
// command that may move the shell where the walk does not see it, or make
// the cd's target from work that is there already, gets no such second look
// (cdFork.note).

// exitArm returns the index of the command that ends the || arm which leaves
// the shell when command i, a cd, fails, 0 for no such arm. The arm is an
// `|| exit [N]` (leavesOnFail), or for a cd at the top level an
// `|| { echo ...; exit [N]; }` whose commands before the exit only print. A
// redirection on the exit or the group may fail and leave the shell where it
// was, and a pipe or a & runs the group in a subshell. group marks that
// second arm, which only a walk with a cdFork reads: what voids the fork then
// voids the arm too. A command that redefines exit (redefinesExit) has
// neither.
func (w *shellWalk) exitArm(cmds []shellCmd, places []groupPlace, i int) (end int, group bool) {
	if w.mem.exitSet || i+1 >= len(cmds) || cmds[i+1].before != jointOr {
		return 0, false
	}
	first := cmds[i+1].tokens()
	if leavesOnFail(cmds[i+1], first) {
		return i + 1, false
	}
	if w.mem.fork == nil || len(first) == 0 || first[0] != "{" || !places[i].topLevel() {
		return 0, false
	}
	for k, c := range cmds[i+1:] {
		tokens := c.tokens()
		if k == 0 {
			tokens = tokens[1:]
		}
		switch at := i + 1 + k; {
		case leavesWith("exit", tokens):
			if k > 0 && joinedBy(cmds, at) != jointList || !endsGroup(cmds, at) {
				return 0, false
			}
			return at + 1, true
		case len(tokens) > 0 && tokens[0] != "echo" && tokens[0] != "printf":
			return 0, false
		}
	}
	return 0, false
}

// endsGroup reports whether command i is the last one of a { } group that
// runs in this shell, with no redirection on either.
func endsGroup(cmds []shellCmd, i int) bool {
	if i+1 >= len(cmds) || cmds[i].after != jointList || len(cmds[i].targets) > 0 {
		return false
	}
	end := cmds[i+1]
	return len(end.words) == 1 && end.words[0].raw == "}" && len(end.targets) == 0 &&
		end.after != jointPipe && end.after != jointBg
}

// redefinesExit reports whether command c, read from text, gives the name
// exit another meaning: a function or an alias of that name. After it an
// `|| exit` may leave the shell running where it was.
func redefinesExit(text string, c shellCmd) bool {
	tokens := c.tokens()
	if definesFunction(text, c, tokens) {
		if body := slices.Index(tokens, "{"); body >= 0 {
			tokens = tokens[:body]
		}
		return slices.Contains(tokens, "exit")
	}
	return slices.Contains(tokens, "alias") && slices.ContainsFunc(tokens, func(t string) bool {
		return strings.HasPrefix(t, "exit=")
	})
}

// cdArm is what followMove keeps of the last cd of a text: its exitArm, and
// for a cd at the top level the folder it went to.
type cdArm struct {
	end   int
	group bool
	dir   string
}

// followMove takes command i, which the walk has just read, for the cd it may
// be or the arm it may end, and returns the arm of the last cd. from is the
// folder the shell was in before it, "" when belt cannot tell. The end of the
// arm makes the cd sure (settleMove). For a cd after &&, a walk with a cdFork
// then also takes back the folder join dropped: the shell left unless all of
// that list ran. That and the end of a group are places only such a walk
// knows (cdFork.placed).
func (w *shellWalk) followMove(
	cmds []shellCmd, places []groupPlace, i int, from string, arm cdArm,
) cdArm {
	if w.justMoved {
		arm = cdArm{}
		arm.end, arm.group = w.exitArm(cmds, places, i)
		if places[i].topLevel() {
			arm.dir = w.dir
		}
		w.forkMove(cmds[i], from, places[i], arm.end > 0)
	}
	if arm.end > 0 && arm.end == i {
		w.settleMove()
		if w.mem.fork != nil && (arm.group || w.dir == "") && arm.dir != "" && w.dirSure() {
			w.dir, w.mem.fork.placed = arm.dir, true
		}
	}
	return arm
}

// cdFork is one reading of a walk in which one cd may have failed: the cd
// ran, or with failed set it did not, so the shell is back where it was from
// the end of the cd's own && list on. taken marks that the walk met that cd,
// placed that it placed another one the first reading could not (followMove),
// and void that the command holds something the readings do not cover.
// renamed marks that a step so far may have changed what a path names
// (keepsNames), so belt cannot tell from the disk where a later cd leads.
type cdFork struct {
	failed              bool
	taken, placed, void bool
	renamed             bool
}

// voidFork gives up the walk's cdFork, if it has one.
func (m *walkMemory) voidFork() {
	if m.fork != nil {
		m.fork.void = true
	}
}

// note takes one step of the walk, in the order the walk meets them, for
// what it means to the fork, nil for none: a function definition, whose body
// runs in the folder of each call, and a step that may move the shell
// unseen (movesUnseen) void it, wherever in the command they stand.
func (f *cdFork) note(s walkStep) {
	if f == nil {
		return
	}
	f.void = f.void || s.defines || movesUnseen(s)
	f.renamed = f.renamed || !keepsNames(s)
}

// unseenMovers are the builtins that run text or a file belt may not have
// read in this shell, or define a command that does. `..` is what the Bash
// tool's shell reads as `cd ..`.
var unseenMovers = wordSet(". .. source eval trap emulate alias autoload mapfile readarray")

// setsAutocd reports whether a word names the option that makes a folder's
// name a cd to it. zsh takes it in any case and with any underscore.
func setsAutocd(word string) bool {
	return strings.EqualFold(strings.ReplaceAll(word, "_", ""), "autocd")
}

// tableWrite matches an assignment to the zsh tables that hold the functions
// and the aliases (`functions[f]='cd x'`).
var tableWrite = regexp.MustCompile(`^(?:dis_)?(?:functions|[gs]?aliases)[\[+=]`)

// shellSubst matches bash's `${ cmd; }` and `${| cmd; }`, which run cmd in
// this shell.
var shellSubst = regexp.MustCompile(`\$\{[\s|]`)

// shortForms are the reserved words after which zsh takes a command in the
// same words, with no ; in front of it: `repeat 2 cd x`, `for i (1) cd x`,
// `if [[ 1 ]] cd x`, `{ ls } always { cd x }`, and `- cd x`. bash and zsh
// both read `case x in (x) cd x;; esac` that way.
var shortForms = wordSet("if elif while until for foreach select repeat case { -")

// movesUnseen reports whether a step may move the shell where the walk does
// not see it. A step is never a cd the walk followed, so any cd, chdir,
// pushd or popd among its words may be one it did not. The unseenMovers are
// common arguments too (`ls .`), so one counts as the command the step runs
// and anywhere after one of the shortForms. A command only the shell can
// name may be any of these; one with a / in it is a file.
func movesUnseen(s walkStep) bool {
	if s.prose || s.interp {
		return false
	}
	at, short := runAt(s.tokens), false
	for i, tok := range s.tokens {
		if moveWords[tok] || setsAutocd(tok) || tableWrite.MatchString(tok) ||
			shellSubst.MatchString(tok) || unseenMovers[tok] && (short || i == at) {
			return true
		}
		short = short || shortForms[tok]
	}
	return at < len(s.tokens) && strings.ContainsAny(s.tokens[at], "$`") &&
		!strings.Contains(s.tokens[at], "/")
}

// nameKeepers are commands that put nothing already on disk under another
// name, on top of the readOnlyCommands, and the words that close a group.
var nameKeepers = wordSet(`
	[ [[ test : true false pwd date sleep which mkdir touch chmod rm rmdir exit return } fi done esac
`)

// homeWrite matches a write of HOME, which a cd may start from.
var homeWrite = regexp.MustCompile(`\bHOME(?:\+|::?)?=`)

// keepsNames reports whether, after a step, every path surely names what it
// named before, a new empty folder aside: an assignment, a nameKeepers
// command or one that only reads. After any other (`ln -s ~/repo l`, `mv`, a
// script) the disk belt reads now may not show where a cd leads.
func keepsNames(s walkStep) bool {
	switch {
	case s.prose:
		return true
	case s.unread || s.defines || homeWrite.MatchString(strings.Join(s.tokens, " ")):
		return false
	}
	words := s.tokens[runAt(s.tokens):]
	if len(words) == 0 {
		return true
	}
	_, inert := inertBuiltin(s.words)
	return inert || nameKeepers[words[0]] || readOnlyCommand(words) || !mayChangeTree(s)
}

// forked makes the walk read the command as fork says, nil for the reading
// every other walker has.
func (w *shellWalk) forked(fork *cdFork) *shellWalk {
	w.mem.fork = fork
	return w
}

// passesBothWays reports whether passes holds for both readings of the one
// cd in command that may have failed, or for the one reading there is when
// no cd may have but the walk placed one (cdFork.placed). It is false for a
// command with neither, or with a cd the readings do not cover (forkMove).
// A guard asks only once it has denied, so what passed before still does.
func passesBothWays(command, cwd string, passes func(*cdFork) bool) bool {
	fork := &cdFork{}
	newDiscardWalk(command, cwd).forked(fork).walk(func(walkStep) {})
	return (fork.taken || fork.placed) && !fork.void && passes(&cdFork{}) &&
		(!fork.taken || passes(&cdFork{failed: true}))
}

// forkMove reads the move command c just made as the walk's cdFork says.
// from is the folder the shell was in, "" when belt cannot tell, and place
// where the command stands among the groups of the text. settled marks a
// move that surely ran for every command after it, which needs no second
// reading. The two readings cover one cd in the command's own text, outside
// any group, from a sure folder to a target written as a path. A pushd, a
// second move that may fail and a move in a group void the fork: the shell
// may then be in a third folder. So does a step in front of the move that
// may have changed what its target names (cdFork.renamed). A subshell keeps
// the rules it has, but a settled move there needs that much too.
func (w *shellWalk) forkMove(c shellCmd, from string, place groupPlace, settled bool) {
	fork := w.mem.fork
	if fork == nil || w.depth > 0 && !settled {
		return
	}
	target, _ := parseCd(c.tokens())
	switch {
	case fork.renamed:
		fork.void = true
		return
	case w.depth > 0 || settled && place.topLevel():
		return
	case fork.taken || !place.topLevel() || from == "" || w.dir == "" ||
		c.words[0].raw != "cd" || namesHere(target):
		fork.void = true
		return
	}
	fork.taken, w.andOnly = true, false
	if fork.failed {
		w.forkFrom = from
		return
	}
	w.moved, w.outerSure = false, true
}

// endFork puts the shell of a failed cdFork back where it was once the
// cd's own && list is over: a command past it runs though the cd failed. A
// folder that is unknown by then stays unknown.
func (w *shellWalk) endFork() {
	if w.forkFrom == "" || w.run == w.moveRun {
		return
	}
	if w.dir != "" {
		w.dir = w.forkFrom
	}
	w.forkFrom, w.moved, w.outerSure = "", false, true
}
