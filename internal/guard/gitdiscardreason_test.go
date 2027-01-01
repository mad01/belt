package guard

import (
	"strings"
	"testing"
)

// TestGitDiscardProgramByVariable pins that a program named by a variable
// denies, whatever the command set the variable to: belt does not follow the
// value past a loop, a block or a step that may change it.
func TestGitDiscardProgramByVariable(t *testing.T) {
	const call = `"$S" --norc -c 'git reset --hard'`
	const loop = `; for f in a b; do ` + call + `; done`
	for _, command := range []string{
		// A program that runs its words, by a name belt does not expect.
		"S=/bin/bash" + loop, "S=/bin/Bash" + loop, "S=/p/gen.sh" + loop,
		`S=/opt/homebrew/bin/genv; for f in a; do "$S" --split-string='git reset --hard'; done`,
		`S=/usr/bin/xargs; for f in a; do "$S" --verbose "$f"; done`,
		`S=$(pick); "$S" --in "$X"`, `"$S" --in "$X"`,

		// The assignment may not run, or not in this shell, or not yet.
		`false && S=/p/gen.sh; ` + call, `true || S=/p/gen.sh; ` + call, call + `; S=/p/gen.sh`,
		`for i in 1 2; do ` + call + `; S=/p/gen.sh; done`, `{ S=/p/gen.sh; }; ` + call,
		`if false; then S=/p/gen.sh; fi; ` + call, `( S=/p/gen.sh ); ` + call,
		`S=/p/gen.sh | cat; ` + call, `S=/p/gen.sh & ` + call, `S=/p/gen.sh true; ` + call,
		`S=/p/gen.sh ` + call, `f() { S=/p/gen.sh; }; ` + call,

		// A step in between may change it.
		`S=/p/gen.sh; . ./env.sh; ` + call, `S=/p/gen.sh; builtin . ./env.sh; ` + call,
		`S=/p/gen.sh; if [[ -n a ]] . ./env.sh; ` + call, `S=/p/gen.sh; eval "$X"; ` + call,
		`S=/p/gen.sh; { ls } always { . ./env.sh }; ` + call,
		`S=/p/gen.sh; functions[ls]='. ./env.sh'; ls; ` + call,
		`S=/p/gen.sh; read -r "$N"; ` + call, `S=/p/gen.sh; printf -v "$N" %s /bin/bash; ` + call,
		`S=/p/gen.sh; export $'\x53=/bin/bash'; ` + call, `S=/p/gen.sh; S+=/../sh; ` + call,
		`S=/p/gen.sh; : ${S:=/bin/bash}; ` + call, `S=/p/gen.sh; : ${(P)N::=/bin/bash}; ` + call,
		`S=/p/gen.sh; trap '. ./env.sh' DEBUG; ` + call, `S=/p/gen.sh; exec {S}<f; ` + call,
		`_=/p/gen.sh; : /bin/bash; "$_" --norc -c 'git reset --hard'`,
		`SHELL=/p/gen.sh; for f in a; do "$SHELL" --norc "$f"; done`,
	} {
		t.Run(command, func(t *testing.T) {
			if dirtyDiscard(command) == nil {
				t.Errorf("Check(%q) = allow, want deny", command)
			}
		})
	}
}

// TestGitDiscardReasonNamesTheStep pins that a denial names the step belt
// takes for the discard with its git subcommand in view, and, when belt only
// guesses that a step runs git, why it guesses and how to write the call.
func TestGitDiscardReasonNamesTheStep(t *testing.T) {
	const advice = " may run git. Write the program's path out, or put the steps in a script " +
		"file and run that file as a command of its own. Nothing ran."
	tests := []struct{ name, command, want string }{
		{
			"discard after a step", "mkdir -p x; git reset --hard",
			"this discards uncommitted work (`git reset --hard`): " +
				"`mkdir -p x` runs in the same command",
		},
		{"a stash drop", "git stash drop", "this deletes stash entries (`git stash drop`)."},
		{
			"a program by variable",
			`S=/p/gen.sh; for v in a; do "$S" --in "$v" y; done`,
			"belt[git-discard]: the program is named by a variable belt cannot read (`\"$S\"`), " +
				"so `\"$S\" --in \"$v\" y`" + advice,
		},
		{
			"a program by substitution", `"$(pick)" --in "$X"`,
			"belt cannot tell which program `\"$(pick)\"` names, so `\"$(pick)\" --in \"$X\"`" + advice,
		},
		{
			"a guess with a discard in view", `"$TOOL" reset --hard`,
			"this discards uncommitted work (`\"$TOOL\" reset --hard`; " +
				"the program is named by a variable belt cannot read (`\"$TOOL\"`), so it may run git)",
		},
		{
			"a long folder", "git -C " + longFolder + " reset --hard HEAD",
			"/nested-folder/repo reset --hard HEAD`)",
		},
		{
			"many long options",
			"git -c core.editor=" + strings.Repeat("x", 40) + " -c core.pager=" +
				strings.Repeat("y", 40) + " --no-pager reset --hard",
			"(`git ... reset --hard`",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := dirtyDiscard(tt.command)
			if d == nil {
				t.Fatalf("Check(%q) = allow, want deny", tt.command)
			}
			if !strings.Contains(d.Reason, tt.want) {
				t.Errorf("Check(%q) = %q, want it to hold %q", tt.command, d.Reason, tt.want)
			}
		})
	}
}
