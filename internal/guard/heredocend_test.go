package guard

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/mad01/belt/v3/internal/config"
)

// onlyGuards is a config that turns every built-in guard off but ids.
func onlyGuards(ids ...string) config.Config {
	off := false
	cfg := config.Config{Guards: map[string]config.Toggle{}}
	for _, g := range All(cfg) {
		if !slices.Contains(ids, g.ID()) {
			cfg.Guards[g.ID()] = config.Toggle{Enabled: &off}
		}
	}
	return cfg
}

// unsureHeredoc is UnsureHeredoc for command with git-discard on alone.
func unsureHeredoc(command string) *Denial {
	cfg := onlyGuards(GitDiscardID)
	in := Input{Event: EventBash, Command: command, Cwd: "/repo"}
	return UnsureHeredoc(in, ForEvent(EventBash, cfg), cfg)
}

// TestHeredocDelimiter holds belt to the shells on where a heredoc ends: when
// bash or zsh runs the line behind a body, readShell shows that line as a
// command or UnsureHeredoc denies the call, so no spelling of the delimiter
// hides a command from the guards.
func TestHeredocDelimiter(t *testing.T) {
	shells := slices.DeleteFunc(
		[]string{"/bin/bash", "bash", "zsh"},
		func(name string) bool { _, err := exec.LookPath(name); return err != nil },
	)
	tests := []struct {
		delim string
		sure  bool // belt knows where the body ends
	}{
		{"EOF", true},
		{"'EOF'", true},
		{`"EOF"`, true},
		{`\EOF`, true},
		{`E"O"F`, true},
		{"'E F'", true},
		{"EO\\\nF", true},
		{`"E\"F"`, true},
		{"''", true},
		{"-EOF", true},
		{"-'EOF'", true},
		{"$EOF", true},
		{"${EOF}", true},
		{"$(x)", true},
		{"'$EOF'", true},
		{`\$EOF`, true},
		{"'`x`'", true},
		{"'\tEOF'", true},
		{`'$E\'`, true},
		{"'EOF'<(x)", true},
		{"'EOF'(x)", true},
		{"$'EOF'", false},
		{`$"EOF"`, false},
		{"E$'O'F", false},
		{`$'E\x4fF'`, false},
		{`$'E\\'`, false},
		{`"$EOF"`, false},
		{`"${EOF}"`, false},
		{`"$(x)"`, false},
		{"\"`x`\"", false},
		{"-'\tEOF'", false},
		{"\\\n$'EOF'", false},
	}
	ends := []string{
		"EOF", "$EOF", "${EOF}", "$(x)", "`x`", "\tEOF", "E F", `E"F`, "", "EOF ", "EOF\r", `$E\`, `E\`,
	}
	for _, tt := range tests {
		t.Run(tt.delim, func(t *testing.T) {
			d := unsureHeredoc("cat > a.md <<" + tt.delim + "\nx\nEOF\n")
			if (d == nil) != tt.sure {
				t.Fatalf("UnsureHeredoc with delimiter %s = %v, want sure %v", tt.delim, d, tt.sure)
			}
			if d != nil && !strings.Contains(d.Reason, "`<<"+tt.delim+"`") {
				t.Errorf("reason %q does not name the delimiter %s", d.Reason, tt.delim)
			}
			if d != nil {
				return
			}
			for _, end := range ends {
				command := "cat <<" + tt.delim + "\nx\n" + end + "\necho R\"\"AN\n"
				if cmds, ok := readShell(command); !ok || len(cmds) > 1 {
					continue
				}
				for _, shell := range shells {
					// A shell warns about a body with no end, and runs on.
					out, _ := exec.Command(shell, "-c", command).Output()
					if strings.HasSuffix(string(out), "RAN\n") {
						t.Errorf(
							"%s runs the last line of %q, which belt reads as text",
							shell,
							command,
						)
					}
				}
			}
		})
	}
}

// TestUnsureHeredocDenies pins that a heredoc belt may not see the end of
// denies the whole call wherever a shell may run it, and that one that is only
// text, or a delimiter in plain quotes, does not.
func TestUnsureHeredocDenies(t *testing.T) {
	const doc = "<<$'EOF'\nx\nEOF\n"
	tests := []struct {
		name, command string
		deny          bool
	}{
		{"alone", "cat " + doc, true},
		{"into a file", "cat > n.md " + doc, true},
		{"behind another heredoc", "cat > n.md <<'A'\nx\nA\ncat " + doc, true},
		{"two on a line", "cat <<'A' " + "<<$'B'\nx\nA\ny\nB\n", true},
		{"in a subshell", "(cat " + doc + ")", true},
		{"in a substitution", "echo \"$(cat " + doc + ")\"", true},
		{"in a commit message", "git commit -m \"$(cat " + doc + ")\"", true},
		{"in a script", "bash -c \"cat <<\\$'EOF'\nx\nEOF\n\"", true},
		{"in a body a shell runs", "bash <<'A'\ncat " + doc + "A\n", true},
		{"read by an interpreter", "python3 - <<$'EOF'\nprint(1)\nEOF\n", true},

		{"plain quotes", "cat > n.md <<'EOF'\n$'x' \"$y\"\nEOF\n", false},
		{"no quotes", "cat > n.md <<$END\nx\n$END\n", false},
		{"in the text of a file", "cat > n.md <<'A'\nuse cat " + doc + "A\n", false},
		{"in a quoted word", "echo 'cat <<$\"EOF\"' \"$x\"", false},
		{"in a comment", "ls # cat <<$'EOF'", false},
		{"a here-string", "cat <<<\"$x\"; cat <<< $'a'", false},
		{"a here-string behind a fault", "cat <<<\"$x\" )) (", false},
		{"text in Python", "python3 - <<'A'\ns = 1 <<\"$x\"\nA\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if d := unsureHeredoc(tt.command); (d != nil) != tt.deny {
				t.Errorf("UnsureHeredoc(%q) = %v, want deny %v", tt.command, d, tt.deny)
			}
		})
	}
}

// TestOddDelimiterKeepsDenials pins that a delimiter with a $ or a quote in it
// costs no guard a denial: each still denies the command for its own reason,
// with the heredoc beside it or feeding it.
func TestOddDelimiterKeepsDenials(t *testing.T) {
	const beside = "cat > n.md <<$'EOF'\nx\nEOF"
	repo := widenRepo(t)
	for _, tt := range []struct{ guard, command string }{
		{FileDiscardID, "> CLAUDE.md; " + beside},
		{GitDiscardID, "python3 <<$'PY'\nimport subprocess as s\ns.run([\"git\",\"checkout\",\"--\",\".\"])\nPY"},
		{GitDiscardID, "node - <<'$EOF'\nrequire(\"child_process\").execFileSync(\"git\",[\"reset\",\"--hard\"])\n$EOF"},
		{GitDiscardID, "cat <<$'E\\\\'\nx\nE\\\ngit reset --hard"},
		{ScriptDenyListID, "echo 'kubectl delete ns x' | bash; " + beside},
		{GitPushMainID, "python3 - <<'$EOF'\nimport subprocess\nsubprocess.run([\"git\",\"push\",\"origin\",\"main\"])\n$EOF"},
		{GitPushMainID, "echo \"$X\" | sh; " + beside},
		{RmTempID, "rm -rf /tmp/x <<$'EOF'\nx\nEOF"},
	} {
		t.Run(tt.guard, func(t *testing.T) {
			in := Input{Event: EventBash, Command: tt.command, Cwd: repo}
			if d := Run(in, widenConfig(tt.guard)); d == nil || d.Guard != tt.guard {
				t.Errorf("Run(%q) = %v, want a denial by %s", tt.command, d, tt.guard)
			}
		})
	}
}

// TestUnsureHeredocGuards pins which guards make belt deny a heredoc it may
// not see the end of: each built-in Bash guard that can deny, on its own.
func TestUnsureHeredocGuards(t *testing.T) {
	const command = "cat > n.md <<$'EOF'\nx\nEOF\n"
	in := Input{Event: EventBash, Command: command, Cwd: t.TempDir()}
	denies := func(t *testing.T, cfg config.Config, want bool) {
		t.Helper()
		d := Run(in, cfg)
		if (d != nil) != want {
			t.Fatalf("Run(%q) = %v, want deny %v", command, d, want)
		}
		if d != nil && !strings.HasPrefix(d.Reason, "belt[heredoc]: ") {
			t.Errorf("reason %q does not start with belt[heredoc]", d.Reason)
		}
	}
	for _, g := range All(config.Config{}) {
		if g.Event() != EventBash {
			continue
		}
		t.Run(g.ID(), func(t *testing.T) {
			cfg := onlyGuards(g.ID())
			mode, denied := "soft", config.ModeDeny
			if slices.Contains(config.HintModeGuards, g.ID()) {
				mode = config.ModeHint
				cfg.Guards[g.ID()] = config.Toggle{Mode: denied}
			}
			denies(t, cfg, true)
			if mode == config.ModeHint || slices.Contains(config.SoftModeGuards, g.ID()) {
				cfg.Guards[g.ID()] = config.Toggle{Mode: mode}
				denies(t, cfg, false)
			}
		})
	}
	t.Run("no guard", func(t *testing.T) { denies(t, onlyGuards(), false) })
	t.Run("a guard's own denial comes first", func(t *testing.T) {
		in := Input{Event: EventBash, Command: "git stash drop; " + command, Cwd: in.Cwd}
		if d := Run(in, onlyGuards(GitDiscardID)); d == nil || d.Guard != GitDiscardID {
			t.Errorf("Run(%q) = %v, want git-discard's denial", in.Command, d)
		}
	})
}
