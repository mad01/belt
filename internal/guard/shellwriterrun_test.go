package guard

import (
	"strings"
	"testing"

	"github.com/mad01/belt/v3/internal/config"
)

// longFolder is a folder whose path alone is longer than what a denial
// shows of a step.
var longFolder = "/work/" + strings.Repeat("nested-folder/", 8) + "repo"

// dirtyDiscard runs git-discard over command in /repo, which has uncommitted
// work, as longFolder has.
func dirtyDiscard(command string) *Denial {
	var warned []string
	fixture := discardFixture{dirty: map[string]bool{"/repo": true, longFolder: true}}
	g := newDiscardGuard(config.Config{}, fixture, &warned)
	return g.Check(Input{Event: EventBash, Command: command, Cwd: "/repo"})
}

// TestDiscardOneWrite pins the plainest form, a call that is one write of a
// document and nothing else: what the text says does not count. Each deny
// row breaks one condition of it.
func TestDiscardOneWrite(t *testing.T) {
	const text = "Never run:\ngit reset --hard\nrm -rf \"$OUT\"\n"
	tests := []struct {
		name, command string
		deny          bool
	}{
		{"markdown", "cat > /tmp/x/n.md <<'EOF'\n" + text + "EOF\n", false},
		{"html", "cat > page.html <<'EOF'\n<p>git reset --hard</p>\n" + text + "EOF", false},
		{"appended", "cat >> n.txt <<\"EOF\"\n" + text + "EOF\n\n", false},
		{"an escaped delimiter", "cat > n.md <<\\EOF\n" + text + "EOF\n", false},
		{"a delimiter with a space", "cat > n.md <<'THE END'\n" + text + "THE END\n", false},
		{"tabs stripped", "cat > n.md <<-'EOF'\n\t" + text + "\t\tEOF\n", false},
		{"over two lines", "cat > n.md \\\n  <<'EOF'\n" + text + "EOF\n", false},
		{"a body that ends in a backslash", "cat > n.md <<'EOF'\n" + text + "x\\\nEOF\n", false},

		{"an unquoted delimiter", "cat > n.md <<EOF\n" + text + "EOF\n", true},
		{"two heredocs", "cat > n.md <<'A' <<'B'\nx\nA\n" + text + "B\n", true},
		{"a here-string too", "cat > n.md <<'EOF' <<< x\n" + text + "EOF\n", true},
		{"two files", "cat > n.md > m.md <<'EOF'\n" + text + "EOF\n", true},
		{"an operand", "cat - a.sh > n.md <<'EOF'\n" + text + "EOF\n", true},
		{"another program", "bash > n.md <<'EOF'\n" + text + "EOF\n", true},
		{"no file", "cat <<'EOF'\n" + text + "EOF\n", true},
		{"a clobber", "cat >| n.md <<'EOF'\n" + text + "EOF\n", true},
		{"both streams", "cat &> n.md <<'EOF'\n" + text + "EOF\n", true},
		{"a numbered stream", "cat 3> n.md <<'EOF'\n" + text + "EOF\n", true},
		{"a numbered heredoc", "cat > n.md 3<<'EOF'\n" + text + "EOF\n", true},
		{"a pipe", "cat > n.md <<'EOF' | sh\n" + text + "EOF\n", true},
		{"into a pipe", "ls | cat > n.md <<'EOF'\n" + text + "EOF\n", true},
		{"the background", "cat > n.md <<'EOF' &\n" + text + "EOF\n", true},
		{"a subshell", "(cat > n.md <<'EOF'\n" + text + "EOF\n)", true},
		{"a group", "{ cat > n.md <<'EOF'\n" + text + "EOF\n}", true},
		{"an assignment", "A=b cat > n.md <<'EOF'\n" + text + "EOF\n", true},
		{"a hidden file", "cat > .n.md <<'EOF'\n" + text + "EOF\n", true},
		{"the git folder", "cat > .git/hooks/pre-commit <<'EOF'\n" + text + "EOF\n", true},
		{"a document in it", "cat > /r/.GIT/n.md <<'EOF'\n" + text + "EOF\n", true},
		{"a way round to it", "cat > a.md/../.g\"it\"/n.md <<'EOF'\n" + text + "EOF\n", true},
		{"a glob to it", "cat > .gi?/hooks/pre-commit <<'EOF'\n" + text + "EOF\n", true},
		{"a brace list", "cat > {.git,x}/hooks/a <<'EOF'\n" + text + "EOF\n", true},
		{"an escaped path", "cat > $'.git'/hooks/a <<'EOF'\n" + text + "EOF\n", true},
		{"a substitution", "cat > \"$(git reset --hard)/n.md\" <<'EOF'\nx\nEOF\n", true},
		{"zsh's index", "cat > $path['$(git stash)']/n.md <<'EOF'\n" + text + "EOF\n", true},
		{"a line that starts like the end", "cat > n.md <<'EOF'\nEOF;\n" + text + "EOF\n", true},
		{"a line that ends in a return", "cat > n.md <<'EOF'\nEOF\r\n" + text + "EOF\n", true},
		{"a NUL", "cat > n.md <<'EOF'\nE\x00OF\n" + text + "EOF\n", true},
		{"a discard after it", "cat > n.md <<'EOF'\nx\nEOF\ngit reset --hard", true},
		{"a discard on its line", "cat > n.md <<'EOF'; git reset --hard\nx\nEOF\n", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if d := dirtyDiscard(tt.command); (d != nil) != tt.deny {
				t.Errorf("Check(%q) = %v, want deny %v", tt.command, d, tt.deny)
			}
		})
	}
}

// TestDiscardBesideWrite pins the steps beside a write that only look as if
// they may run the file: an ordinary pattern, glob or escape in a command that
// runs nothing. The deny rows are the same commands with a word that may be an
// option which does.
func TestDiscardBesideWrite(t *testing.T) {
	tests := []struct {
		beside string
		deny   bool
	}{
		{"rg foo src/*.go", false},
		{`printf '%s\n' *.md`, false},
		{"grep -c '`git' a.txt", false},
		{"grep -n '$(' a.txt", false},
		{`jq '.a | "${x}"' x.json`, false},
		{`echo $'done\n'`, false},
		{"rg $X src", false},
		{"rg 'a{2}|--pre' src", false},
		{"ls *.md {a,b}", false},
		{`printf "%s\n" "$(x)" 'a$(b)'`, true}, // a substitution runs its command
		{`printf '%s\n' 'a$(b)'`, false},
		{"bash -n *.sh", true},
		{"bash -n src/*.sh", false},

		{"rg foo *.md", true},
		{"rg foo -*", true},
		{"rg foo {--pre,n.md}", true},
		{"rg $'--pre=n.md' foo", true},
		{"rg --pre n.md foo", true},
		{"printf {-v,'x[$(n.md)]'} y", true},
		{"printf %d 'path[$(n.md)]'", true},
		{"ls $path['$(n.md)']", true},
	}
	for _, tt := range tests {
		t.Run(tt.beside, func(t *testing.T) {
			command := "cat > n.md <<'EOF'\ngit reset --hard\nEOF\n" + tt.beside
			if d := dirtyDiscard(command); (d != nil) != tt.deny {
				t.Errorf("Check(%q) = %v, want deny %v", command, d, tt.deny)
			}
		})
	}
}

// TestDiscardWriteDoubt pins that a denial for text belt reads although it
// only goes to a file names what may run the text.
func TestDiscardWriteDoubt(t *testing.T) {
	const doc = " <<'EOF'\ngit reset --hard\nEOF\n"
	tests := []struct{ name, command, want string }{
		{"the git folder", "cat > .git/hooks/pre-commit" + doc, "goes to `.git/hooks/pre-commit`"},
		{"a folder ending in .git", "cat > /r/a.git/x" + doc, "goes to `/r/a.git/x`"},
		{"a glob", "cat > .gi?/x" + doc, "may still change the path `.gi?/x`"},
		{
			"a step",
			"cat > n.md" + doc + "rg {--pre,n.md} x",
			"since `rg {--pre,n.md} x` in the same call may run",
		},
		{"a NUL", "cat > n.md" + doc + "echo \x00", "since the call holds a NUL byte"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := dirtyDiscard(tt.command)
			if d == nil {
				t.Fatalf("Check(%q) = allow, want deny", tt.command)
			}
			if !strings.HasPrefix(
				d.Reason,
				"belt[git-discard]: belt reads the text of the heredoc",
			) ||
				!strings.Contains(d.Reason, tt.want) ||
				!strings.Contains(d.Reason, "discards uncommitted work") {
				t.Errorf("Check(%q) reason = %q, want %q in it", tt.command, d.Reason, tt.want)
			}
		})
	}
	t.Run("no discard in the text", func(t *testing.T) {
		if d := dirtyDiscard("cat > .git/hooks/pre-commit <<'EOF'\nmake lint\nEOF\n"); d != nil {
			t.Errorf("Check = %v, want allow", d)
		}
	})
}

// TestDiscardWrittenThenRun pins that the text stays in view when the same
// call may run the file: by its path or a name belt cannot tell from it, by
// the shell itself, or by an ordinary program an option or a setting points
// at it.
func TestDiscardWrittenThenRun(t *testing.T) {
	const file = "/tmp/x/n.md"
	const doc = "<<'EOF'\ngit reset --hard\nEOF\n"
	const written = "cat > " + file + " " + doc + "chmod +x " + file + "; "
	for _, after := range []string{
		"bash " + file, "bash < " + file, "cat " + file + " | bash", ". " + file, file,
		"source " + file, "cd /tmp/x && ./n.md", "bash /tmp/x/*.md", "bash " + file + " &",
		"G=" + file + `; bash "$G"`, `"$(echo ` + file + `)"`, "f() { " + file + "; }; f",
		"for f in /tmp/x/*; do bash \"$f\"; done", "cp " + file + " b; bash b",
		"find /tmp/x -name '*.md' -exec bash {} \\;", "/p/gen.sh --prompt-file " + file,
		"if [[ -n a ]] bash " + file, "{ ls } always { bash " + file + " }",
		"bash -n {+n," + file + "}", "zsh -n {+n," + file + "}",

		// The shell runs it.
		"X='path[$(" + file + ")]'; echo $((X))", "[[ 'path[$(" + file + ")]' -eq 0 ]]",
		"X='$(" + file + ")'; echo ${X@P}", "X='f(e:" + file + ":)'; echo $~X",
		"ls *(e:" + file + ":)", "ls $path['$(" + file + ")']",
		"printf -v 'x[$(" + file + ")]' y", "printf {-v,'x[$(" + file + ")]'} y",
		"printf %d 'path[$(" + file + ")]'", "printf %d 'path[`" + file + "`]'",
		"printf %d 'path[${ " + file + "; }]'", "printf -v PATH %s /tmp/x; rg -z x a.gz",
		"printf {-v,PATH} /tmp/x; rg -z x a.gz",

		// A program runs it.
		"rg $(echo --pre=" + file + ") foo f", "rg --pre=" + file + " foo f",
		"for P in --pre; do rg $P=" + file + " foo f; done",
		"rg {--pre," + file + "} foo f", "rg $'--pre=" + file + "' foo f",
		"rg --hostname-bin=" + file + " --hyperlink-format '{host}' foo f",
		"export RIPGREP_CONFIG_PATH=" + file + "; rg x",
		"git -c core.fsmonitor=" + file + " status", "GIT_CONFIG_GLOBAL=" + file + " git diff",
		"git commit --allow-empty -F " + file + "; O=$(echo --output=.git/hooks/pre-commit); " +
			"git log -1 --format=%B $O; chmod +x .git/hooks/pre-commit; " +
			"git commit --allow-empty -m x",
		"git add a.txt && git commit -m x",
	} {
		t.Run(after, func(t *testing.T) {
			if command := written + after; dirtyDiscard(command) == nil {
				t.Errorf("Check(%q) = allow, want deny", command)
			}
		})
	}
	for name, command := range map[string]string{
		"a hook":            "cat > .git/hooks/pre-commit " + doc + "git commit -m x",
		"a filter":          "cat > .gitattributes " + doc + "git add a.txt",
		"a makefile":        "cat > Makefile " + doc + "make",
		"a shell's setting": "cat > ~/.zshenv " + doc + "zsh -n /tmp/x/a",
		"a name on PATH":    "cat > ls " + doc + "PATH=.:$PATH; ls",
		"an unseen name":    `F=/tmp/x/a; cat > "$F" ` + doc + `"$F"`,
		"echo, then run":    "echo 'git reset --hard' > /tmp/x/a; bash /tmp/x/a",
		"cat into tee":      "cat <<'EOF' | tee /tmp/x/a\ngit reset --hard\nEOF\nsh /tmp/x/a",
		"a shell as a file": "cat > >(bash) " + doc,
		"in a substitution": "zsh -c \"$(cat " + doc + ")\"",
	} {
		t.Run(name, func(t *testing.T) {
			if dirtyDiscard(command) == nil {
				t.Errorf("Check(%q) = allow, want deny", command)
			}
		})
	}
}
