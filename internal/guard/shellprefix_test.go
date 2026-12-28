package guard

import (
	"context"
	"strings"
	"testing"

	"github.com/mad01/belt/v3/internal/config"
)

// TestResolveLiteralPrefix covers how far the discard guards resolve a
// command's variables: want is the command as they walk it, "" for one that
// stays as written.
func TestResolveLiteralPrefix(t *testing.T) {
	t.Setenv("HOME", "/Users/tester")
	tests := []struct{ name, command, want string }{
		{
			"a loop after the use", `S=/tmp/x; cp a "$S/b"; for f in *; do rm "$S/$f"; done`,
			`S=/tmp/x; cp a "/tmp/x/b"; for f in *; do rm "$S/$f"; done`,
		},
		{"a status after the use", "S=/tmp/x\ncp a $S/b\necho $?", "S=/tmp/x\ncp a /tmp/x/b\necho $?"},
		{"a subshell after the use", "S=/a; cp a $S/b; (cd $S)", "S=/a; cp a /a/b; (cd $S)"},
		{"a heredoc after the use", "S=/a; cp a $S/b\ncat <<E\n$S\nE", "S=/a; cp a /a/b\ncat <<E\n$S\nE"},
		{"nothing to refuse", "S=/a; cp a $S/b", "S=/a; cp a /a/b"},
		{"built from another", "S=/a; T=$S/b; cp a $T; f=$(ls)", "S=/a; T=/a/b; cp a /a/b; f=$(ls)"},
		{"reassigned after the use", "S=/a; cp a $S/b; S=/c; cp a $S/b", "S=/a; cp a /a/b; S=/c; cp a $S/b"},
		{"read after the use", "S=/a; cp a $S/b; read S; cp a $S/b", "S=/a; cp a /a/b; read S; cp a $S/b"},
		{"separators in quotes", "S=/a; echo 'x; y\nz' $S; eval x", "S=/a; echo 'x; y\nz' /a; eval x"},
		{"in the background", "S=/a; cp a $S/b & S=/c", ""},
		{
			"a list sent to the background past a newline", "S=/a && cp a $S/b &&\nfg & cp a $S/c",
			"S=/a && cp a /a/b &&\nfg & cp a $S/c",
		},

		{"reassigned before the use", "S=/tmp/x; S=/c; cp a $S/b", ""},
		{"used before it is set", "cp a $S/b; S=/tmp/x; ls", ""},
		{"set in an if", "if true; then S=/tmp/x; fi; cp a $S/b", ""},
		{"set in a loop", "for i in 1; do S=/tmp/x; done; cp a $S/b", ""},
		{"set after &&", "true && S=/tmp/x; cp a $S/b", ""},
		{"set in a function", "f() { S=/tmp/x; }; f; cp a $S/b", ""},
		{"set in a string", `echo "a; S=/tmp/x; cp a $S/b; c"`, ""},
		{"set in a string over lines", "echo 'a\nS=/tmp/x\ncp a $S/b\n'; ls", ""},
		{"set in an escaped string", `echo "\"; S=/tmp/x; cp a $S/b; \""`, ""},
		{"set in a $'' string", `echo $'\'; S=/tmp/x; cp a $S/b; '`, ""},
		{"loop before the use", "S=/tmp/x; for i in 1; do :; done; cp a $S/b", ""},
		{"no variable", "cp a b; for f in *; do :; done", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { checkPrefix(t, tt.command, tt.want) })
	}
}

// checkPrefix fails t unless resolveLiteralPrefix turns command into want,
// "" for a command that stays as written.
func checkPrefix(t *testing.T, command, want string) {
	t.Helper()
	if want == "" {
		want = command
	}
	if got := resolveLiteralPrefix(command); got != want {
		t.Errorf("resolveLiteralPrefix(%q) = %q, want %q", command, got, want)
	}
}

// TestResolveLiteralPrefixInert covers the words, comments and heredoc
// bodies that set no variable, so the discard guards resolve past them, and
// their forms that may set one. What each form does was checked in zsh 5.9,
// bash 5.3 and bash 3.2.
func TestResolveLiteralPrefixInert(t *testing.T) {
	const use, used = "; cp a $S/b", "; cp a /a/b"
	resolves := func(name, front string) [3]string { return [3]string{name, front + use, front + used} }
	stays := func(name, front string) [3]string { return [3]string{name, front + use, ""} }
	for _, tt := range [][3]string{
		resolves("set -e", "set -e; S=/a"),
		resolves("set flags bundled", "set -euxo pipefail\nS=/a"),
		resolves("set flags apart", "S=/a; set -e -u -o pipefail"),
		stays("set of the arguments", "S=/a; set -- x"),
		stays("set of the arguments after a flag", "S=/a; set -e x"),
		stays("set of a word", "S=/a; set x"),
		stays("set -a", "S=/a; set -a"),
		stays("set -k in a bundle", "S=/a; set -ek"),
		stays("set of another option", "S=/a; set -o allexport"),
		stays("set -o alone", "S=/a; set -o"),
		stays("set from a variable", "X=-- S=/a; set $X S=/c"),

		resolves("printf", "S=/a; printf '%s\\n' hi"),
		resolves("printf into a file", "S=/a; printf >f 'x%5s\\n%%' S"),
		stays("printf -v", "S=/a; printf -v S /c"),
		stays("printf -v in one word", "S=/a; printf -vS /c"),
		stays("quoted printf -v", "S=/a; printf '-v' S /c"),
		stays("printf -v past a redirect", "S=/a; printf >f -v S /c"),
		stays("printf -v past a descriptor", "S=/a; printf 2>&1 -v S /c"),
		stays("printf --", "S=/a; printf -- '%s' x"),
		stays("printf -v behind a builtin", "S=/a; builtin printf -v S /c"),
		stays("printf %n", "S=/a; printf 'abc%n' S"),
		stays("printf %n with a width", "S=/a; printf 'abc%-5n' S"),
		stays("printf %n with a length", "S=/a; printf 'abc%hhn' S"),
		stays("printf of a format in a variable", "F=%n S=/a; printf $F S"),
		stays("printf of a sum zsh works out", "S=/a; printf '%d' '(S)++'"),
		stays("printf of a width zsh works out", "S=/a; printf '%*s' '(S)++' x"),

		resolves("export", "export S=/a"),
		resolves("export of two", "export T=/c S=/a"),
		resolves("export of another", "S=/a; export T='x y'"),
		stays("export after &&", "true && export S=/a"),
		stays("export after ||", "true || export S=/a"),
		stays("export in a pipeline", "export S=/a | cat"),
		stays("export in an if", "if true; then export S=/a; fi"),
		stays("second export", "S=/a; export S=/c"),
		stays("second export in quotes", `S=/a; export "S=/c"`),
		stays("export of a name", "S=/a; export S"),
		stays("export of a name set after &&", "true && S=/a; export S"),
		stays("export of a variable", "S=/a; export $X"),
		stays("export with an option", "export -n S=/a"),
		stays("export of a substitution", "S=/a; export T=$(ls)"),
		stays("export of HOME", "S=/a; export HOME=/c"),
		stays("export of what an env call gets", "env export S=/a"),
		stays("export behind an assignment", "T=/c export S=/a"),
		stays("quoted export, which zsh expands no ~ for", "ex'port' S=~/a"),
		stays("export in the background", "export S=/a &\nls"),
		stays("second export beside a quoted value", "S=/a; export T='x y' S=/c"),

		resolves("comment on its own line", "# it's a note; S=/c\nS=/a"),
		resolves("comment after a command", "S=/a # the $X folder (S=/c)\nls"),
		resolves("comment after a list", "S=/a && # note\nls"),
		stays("assignment in a comment", "ls # x; S=/a\nls"),
		stays("no comment inside a word", "S=/a#c"),
		stays("no comment in quotes", "S=/a; echo '\n# ' $(x)"),

		resolves("quoted heredoc", "S=/a; cat <<'E'\nS=/c $(x) `y` it's\nE\nls"),
		resolves("heredoc before it is set", "cat > f <<\"E\"\nx; S=/c\nE\nS=/a"),
		resolves("escaped delimiter", "S=/a; cat <<\\E > f\nx\nE\nls"),
		resolves("stripped heredoc", "S=/a; cat <<-'E' | sort\n\tx '\n\tE\nls"),
		resolves("two heredocs", "S=/a; cat <<'A' <<'B'\n(\nA\n)\nB\nls"),
		resolves("delimiter that reads as an assignment", "S=/a; cat <<'S=/c'\nx\nS=/c\nls"),
		stays("unquoted heredoc", "S=/a; cat <<E\n${S:=/c}\nE\nls"),
		stays("one unquoted heredoc of two", "S=/a; cat <<'A' <<B\nx\nA\n$((S=1))\nB\nls"),
		stays("here-string", "S=/a; cat <<<'x'"),
		stays("heredoc read into it", "S=/a; read S <<'E'\n/c\nE\nls"),
		stays("heredoc run in this shell", "S=/a; . /dev/stdin <<'E'\nS=/c\nE\nls"),
		stays("use in the heredoc", "S=/a; cat <<'E'\nx"),
	} {
		t.Run(tt[0], func(t *testing.T) { checkPrefix(t, tt[1], tt[2]) })
	}
	checkPrefix(t, "S=/a; cat > $S/f <<'E'\n$S\nE\nls $S # $S", "S=/a; cat > /a/f <<'E'\n$S\nE\nls /a # $S")
}

// TestLiteralPrefixIsForDiscards pins that only the discard guards resolve a
// leading part: git-push-main's walk still resolves every variable of a
// command or none.
func TestLiteralPrefixIsForDiscards(t *testing.T) {
	const command = "S=/a; git -C $S push; echo $?"
	if got := invocationDirs(gitCommandsAt(command, "/session", "push")); len(got) != 1 || got[0] != "" {
		t.Errorf("gitCommandsAt(%q) dirs = %q, want one unknown", command, got)
	}
	var dirs []string
	walkDiscards(command, "/session", func(s walkStep) {
		if c, ok := segmentGitCommand(s.tokens, s.dir); ok {
			dirs = append(dirs, c.dir)
		}
	})
	if len(dirs) != 1 || dirs[0] != "/a" {
		t.Errorf("walkDiscards(%q) dirs = %q, want /a", command, dirs)
	}
}

// TestFileDiscardLiteralPrefix covers a variable the command sets to a
// literal and uses before something belt cannot vouch for: the path is judged
// as if it were written out, and a use after that point stays unknown.
func TestFileDiscardLiteralPrefix(t *testing.T) {
	const (
		dirty  = "`a.txt` holds content no commit has"
		unread = "belt cannot tell which path"
		loop   = "; for i in 1 2; do echo $i; done"
	)
	runTempRows(t, []tempRow{
		{"temp path", `S=/tmp/x; cp a "$S/b"` + loop, ""},
		{"temp path deleted", `S=TT; rm -rf "$S/b"; echo $?`, ""},
		{"committed file", `S=REPO; cp x "$S/b.txt"` + loop, ""},
		{"named in-place edit", `F=REPO/a.txt; sed -i 's/a/b/' "$F"; echo $?`, ""},
		{"set again after the use", `S=/tmp/x; cp a "$S/b"; S=REPO; ls "$S"`, ""},
		{"into a folder a cd reached", `S=/tmp; cd "$S" && cp x belt-none; echo $?`, ""},

		{"dirty file", `S=REPO; cp x "$S/a.txt"` + loop, dirty},
		{"dirty file deleted", `S=REPO; rm "$S/a.txt"; echo $?`, dirty},
		{"dirty file truncated", `S=REPO; : > "$S/a.txt"; echo $?`, dirty},
		{"set again before the use", `S=/tmp/x; S=REPO; cp x "$S/a.txt"`, unread},
		{"set again before a later use", `S=/tmp/x; cp a "$S/b"; S=REPO; cp x "$S/a.txt"`, unread},
		{"used before it is set", `cp x "$S/a.txt"; S=/tmp/x; echo $?`, unread},
		{"used in the loop", `S=/tmp/x; for f in a; do cp x "$S/$f"; done`, unread},
		{"used after the loop", "S=/tmp/x" + loop + `; cp x "$S/a.txt"`, unread},
		{"set in an if", `S=REPO; if false; then S=/tmp/x; fi; cp x "$S/a.txt"`, unread},
		{"set in a string", `echo "a; S=/tmp/x; b"; cp x "$S/a.txt"; echo $?`, unread},
		{"in-place edit after the loop", "F=REPO/a.txt" + loop + `; sed -i 's/a/b/' "$F"`, "which path"},

		// What an ln, an mv, a cd or a rm before it does to the path.
		{"link to a dirty tree", `T=TT/l; ln -s REPO "$T" && cp x "$T/a.txt"` + loop, dirty},
		{"link named in the loop's shadow", `T=TT/l; ln -s REPO "$T"; ls $?; cp x TT/l/a.txt`, dirty},
		{"moved dirty tree", `T=TT/m; mv REPO "$T"; cp x "$T/a.txt"; echo $?`, dirty},
		{"dirty source in a variable", `R=REPO; ln -s "$R" TT/l; cp x TT/l/a.txt; echo $?`, dirty},
		{"a cd that may fail", `cd REPO; T=TT; cd "$T"; cp x a.txt; echo $?`, "a.txt"},
		{"a cd into a removed folder", `cd REPO; T=TT; rm -rf "$T"; cd "$T"; cp x a.txt; echo $?`, "a.txt"},
		{"a cd in an if", `cd REPO && T=/tmp; if false; then cd "$T"; fi; cp x a.txt`, "a.txt"},

		// Words, comments and heredoc bodies that set no variable (maskInert).
		{
			"a strict script",
			"#!/bin/bash\nset -euo pipefail\nexport S=TT # it's scratch\nmkdir -p \"$S\"\n" +
				"cat > \"$S/f\" <<'E'\nS=REPO\nE\ncp a \"$S/b\"\nfor i in 1; do :; done", "",
		},
		{"dirty file of an export", `set -e; export S=REPO; cp x "$S/a.txt"; echo $?`, dirty},
		{"set by printf %n", `S=TT; printf 'abc%n' S; cp x "$S/a.txt"`, unread},
		{"set by printf -v", `S=TT; printf -v S REPO; cp x "$S/a.txt"`, unread},
		{"set by a sourced heredoc", "S=TT; . /dev/stdin <<'E'\nS=REPO\nE\ncp x \"$S/a.txt\"", unread},
		{
			"heredoc script that deletes",
			"S=TT; cat > \"$S/r.sh\" <<'E'\nrm REPO/a.txt\nE\nbash \"$S/r.sh\"; echo $?", dirty,
		},
	})
}

// TestGitDiscardLiteralPrefix is TestFileDiscardLiteralPrefix for
// git-discard, with /dirty the one dirty tree: a discard in the part belt
// resolves is judged where it runs, and every way to point git or the shell
// elsewhere denies as it does written out.
func TestGitDiscardLiteralPrefix(t *testing.T) {
	const loop = "; for i in 1 2; do echo $i; done"
	tests := []struct {
		name, command string
		deny          bool
	}{
		{"clean tree", `D=/clean; git -C "$D" reset --hard` + loop, false},
		{"cd to a clean tree", `D=/clean; cd "$D" && git clean -fd; echo $?`, false},
		{"set again after the use", `D=/clean; git -C $D reset --hard; D=/dirty; git -C $D status`, false},

		{"after a comment", "# it is clean\nD=/clean # x\ngit -C $D reset --hard" + loop, false},

		{"exported GIT_DIR", `export D=/clean GIT_DIR=/dirty/.git; git -C "$D" reset --hard; echo $?`, true},
		{"exported GIT_WORK_TREE", `D=/clean; export GIT_WORK_TREE=/dirty; git -C "$D" clean -fd; echo $?`, true},
		{"dirty tree", `D=/dirty; git -C "$D" reset --hard` + loop, true},
		{"cd to a dirty tree", `D=/dirty; cd "$D" && git clean -fd; echo $?`, true},
		{"set again before the use", `D=/clean; D=/dirty; git -C "$D" reset --hard; echo $?`, true},
		{"used after the loop", "D=/clean" + loop + `; git -C "$D" reset --hard`, true},
		{"used before it is set", `git -C "$D" reset --hard; D=/clean; echo $?`, true},
		{"GIT_DIR", `D=/dirty/.git; GIT_DIR=$D git -C /clean reset --hard; echo $?`, true},
		{"GIT_DIR for the rest", `D=/dirty/.git; GIT_DIR=$D; git -C /clean reset --hard; echo $?`, true},
		{"GIT_WORK_TREE", `D=/dirty; GIT_WORK_TREE=$D git -C /clean clean -fd; echo $?`, true},
		{"--git-dir", `D=/dirty/.git; git -C /clean --git-dir=$D reset --hard; echo $?`, true},
		{"--work-tree", `D=/dirty; git -C /clean --work-tree $D clean -fd; echo $?`, true},
		{"env -C", `D=/dirty; cd /clean; env -C $D git reset --hard; echo $?`, true},
		{"core.worktree", `D=/dirty; git -C /clean -c core.worktree=$D clean -fd; echo $?`, true},
		{
			"written core.worktree",
			`D=/dirty; git -C /clean config core.worktree $D; git -C /clean clean -fd; echo $?`, true,
		},
		{"a cd in an if", `D=/clean; if false; then cd "$D"; fi; git clean -fd`, true},
		{"a cd in a function", `D=/clean; f() { cd "$D"; }; git clean -fd`, true},
		{"a cd after ||", `D=/clean; true || cd "$D"; git clean -fd; echo $?`, true},
		{"a cd that may not run", `D=/clean; false && cd "$D"; git clean -fd; echo $?`, true},
		{"a cd into a removed folder", `D=/clean; rm -rf "$D"; cd "$D"; git clean -fd; echo $?`, true},
		{"a cd into a moved folder", `D=/clean; mv "$D" /gone; cd "$D"; git clean -fd; echo $?`, true},
		{"new ignore rules", `D=/clean; cp x "$D/.gitignore"; git -C "$D" clean -fd; echo $?`, true},
		{"after a git add", `D=/clean; cp x "$D/f"; git -C "$D" add f; git -C "$D" reset --hard; echo $?`, true},
		{"a dirty tree moved", `D=/clean; mv /dirty "$D"; git -C "$D" reset --hard; echo $?`, true},
		{"a link to a dirty tree", `D=/clean; ln -s /dirty "$D"; git -C "$D" clean -fd; echo $?`, true},
		{"git in a variable", `G=git; $G -C /dirty reset --hard; echo $?`, true},

		// The same past the text maskInert blanks out.
		{"rules from printf", `D=/clean; printf 'x\n' > "$D/.gitignore"; git -C "$D" clean -fd; echo $?`, true},
		{
			"rules from a heredoc",
			"D=/clean; cat > \"$D/.gitignore\" <<'E'\nx\nE\ngit -C \"$D\" clean -fd; echo $?", true,
		},
		{"exported link name", `export D=/clean; ln -s /dirty "$D"; git -C "$D" clean -fd; echo $?`, true},
		{"exported removed folder", `export D=/clean; rm -rf "$D"; cd "$D"; git clean -fd; echo $?`, true},
		{
			"script from a heredoc",
			"S=/tmp/x; cat > $S/r.sh <<'E'\ngit -C /dirty reset --hard\nE\nbash $S/r.sh; echo $?", true,
		},
		{
			"variable a heredoc script never gets",
			"D=/clean; cat > /tmp/r.sh <<'E'\ngit -C $D reset --hard\nE\nbash /tmp/r.sh; echo $?", true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var warned []string
			g := newDiscardGuard(config.Config{}, discardFixture{dirty: map[string]bool{"/dirty": true}}, &warned)
			d := g.Check(Input{Event: EventBash, Command: tt.command, Cwd: "/dirty"})
			if (d != nil) != tt.deny {
				t.Errorf("Check(%q) = %v, want deny %v", tt.command, d, tt.deny)
			}
		})
	}
}

// TestGitDiscardLiteralPrefixStatusDir pins that a resolved discard reads the
// status of the directory the variable names and of no other.
func TestGitDiscardLiteralPrefixStatusDir(t *testing.T) {
	var warned, dirs []string
	g := newDiscardGuard(config.Config{}, discardFixture{}, &warned)
	g.status = func(_ context.Context, dir string, _ ...string) (string, bool) {
		dirs = append(dirs, dir)
		return "", true
	}
	const command = `S=/a; git -C "$S/b" reset --hard; echo $?`
	if d := g.Check(Input{Event: EventBash, Command: command, Cwd: "/session"}); d != nil {
		t.Fatalf("Check(%q) = %q, want a pass", command, d.Reason)
	}
	if got := strings.Join(dirs, " "); got != "/a/b" {
		t.Errorf("status read %q, want /a/b", got)
	}
}
