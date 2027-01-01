package guard

import (
	"strings"
	"testing"

	"github.com/mad01/belt/v3/internal/config"
)

// writerBody is a script body whose lines deny when a guard reads them as
// commands run in the shell's folder.
const writerBody = `set -e
cd "$1"
git reset --hard
rm -rf "$OUT"
`

// TestDiscardWriter covers a command that only writes one file from inline
// text: neither discard guard reads the body as commands. A step that may run
// the file, or a body the shell expands, keeps the body in view.
func TestDiscardWriter(t *testing.T) {
	doc := func(head, tail string) string { return head + "\n" + writerBody + "EOF\n" + tail }
	tests := []struct {
		name, command string
		deny          bool
	}{
		{"alone", doc("cat > run.sh <<'EOF'", ""), false},
		{"with an echo", doc("cat > run.sh <<'EOF'", "echo ok"), false},
		{"made runnable", doc("cat > run.sh <<'EOF'", "chmod +x run.sh && ls -l run.sh"), false},
		{"in a folder it makes", doc("mkdir -p out && cat > out/run.sh <<'EOF'", "echo ok"), false},
		{"after a cd", doc("cd /clean && cat > run.sh <<'EOF'", "echo ok"), false},
		{"with its syntax checked", doc("cat > run.sh <<'EOF'", "chmod +x run.sh && bash -n run.sh && echo ok"), false},
		{"with a linter", doc("cat > run.sh <<'EOF'", "sh -n run.sh; shellcheck run.sh 2>&1 | head -20"), false},
		{"appended", doc("cat <<'EOF' >> run.sh", "echo ok"), false},
		{"through tee", doc("tee run.sh <<'EOF'", "echo ok"), false},
		{"through tee, kept quiet", doc("tee -a run.sh > /dev/null <<'EOF'", "echo ok"), false},
		{"with an escaped delimiter", doc(`cat > run.sh <<\EOF`, "echo ok"), false},
		{"into a variable's folder", doc(`cat > "$DIR/run.sh" <<'EOF'`, "echo ok"), false},

		{"run by its path", doc("cat > run.sh <<'EOF'", "chmod +x run.sh && ./run.sh"), true},
		{"run by a shell", doc("cat > run.sh <<'EOF'", "bash run.sh"), true},
		{"run by a shell after a check", doc("cat > run.sh <<'EOF'", "bash -n run.sh && bash run.sh"), true},
		{"run by a shell with -n and more", doc("cat > run.sh <<'EOF'", "bash -n +n run.sh"), true},
		{"sourced", doc("cat > run.sh <<'EOF'", ". ./run.sh"), true},
		{"run by its name", doc("cat > jq <<'EOF'", "jq . x"), true},
		{"run by its name in another case", doc("cat > JQ <<'EOF'", "jq . x"), true},
		{"run in a substitution", doc("cat > run.sh <<'EOF'", `echo "$(bash run.sh)"`), true},
		{"run in a subshell", doc("cat > run.sh <<'EOF'", "(bash run.sh)"), true},
		{"run before it is written", doc("bash run.sh; cat > run.sh <<'EOF'", ""), true},
		{"run by a git hook", doc("cat > .git/hooks/pre-commit <<'EOF'", "git commit -m x"), true},
		{"piped to a shell", doc("cat <<'EOF' | bash", "echo ok"), true},
		{"piped by tee to a shell", doc("tee run.sh <<'EOF' | bash", "echo ok"), true},
		{"fed to a shell", doc("bash <<'EOF'", "echo ok"), true},
		{"in the background", doc("cat > run.sh <<'EOF' &", "echo ok"), true},
		{"in a loop", doc("for i in 1 2; do cat > run.sh <<'EOF'", "done"), true},
		{"in a function", doc("f() { cat > run.sh <<'EOF'", "}; f"), true},
		{"into a hidden file", doc("cat > .zshrc <<'EOF'", "echo ok"), true},
		{"two writers", doc("cat > run.sh <<'EOF'", doc("cat > b.sh <<'EOF'", "")), true},
		{"copied on", doc("cat > run.sh <<'EOF'", "cat run.sh > b.sh"), true},
		{"a body the shell expands", "cat > run.sh <<EOF\n$(git reset --hard)\nEOF\necho ok", true},
		{"a discard next to it", doc("cat > run.sh <<'EOF'", "git reset --hard"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var warned []string
			fixture := discardFixture{dirty: map[string]bool{"/dirty": true}}
			git := newDiscardGuard(config.Config{}, fixture, &warned)
			d := git.Check(Input{Event: EventBash, Command: tt.command, Cwd: "/dirty"})
			if (d != nil) != tt.deny {
				t.Errorf("git-discard on %q = %v, want deny %v", tt.command, d, tt.deny)
			}
		})
	}
}

// TestMaskWriter pins what the guards read of a writer: the write, with every
// offset of the command kept.
func TestMaskWriter(t *testing.T) {
	const command = "cat > run.sh <<'EOF'\ngit reset --hard\nEOF\necho ok"
	got, doubt := maskWriter(command)
	if doubt != "" {
		t.Errorf("maskWriter(%q) doubts %q, want none", command, doubt)
	}
	if len(got) != len(command) {
		t.Errorf("maskWriter changed the length from %d to %d", len(command), len(got))
	}
	if words := strings.Fields(got); strings.Join(words, " ") != "cat > run.sh echo ok" {
		t.Errorf("maskWriter(%q) = %q, want the write and the echo alone", command, got)
	}
}

// TestFileDiscardWriter is TestDiscardWriter for file-discard, run from a
// clone with work no commit holds. The syntax check is no run of the script,
// and what the command itself writes or deletes is judged as before.
func TestFileDiscardWriter(t *testing.T) {
	const doc = "cat > run.sh <<'EOF'\n" + writerBody + "EOF\n"
	work := func(r discardRepos) { r.local(map[string]string{"a.txt": "mine\n"}) }
	onDisk := func(r discardRepos) {
		work(r)
		r.write(r.clone, "run.sh", writerBody)
	}
	runRepoRows(t, []repoRow{
		{"syntax check", work, doc + "bash -n run.sh", nil},
		{"syntax check of a file on disk", onDisk, doc + "chmod +x run.sh && zsh -n run.sh && echo ok", nil},
		{"with a linter", work, doc + "sh -n run.sh && shellcheck run.sh", nil},

		{"run after the check", work, doc + "bash -n run.sh && bash run.sh", []string{`"$OUT"`}},
		{
			"run by its path",
			work,
			"cat > run.sh <<'EOF'\nrm \"$OUT\"\nEOF\nchmod +x run.sh && ./run.sh",
			[]string{`"$OUT"`},
		},
		{"a delete next to it", work, doc + "rm a.txt", []string{"`a.txt`"}},
		{"a copy next to it", work, doc + "cp run.sh a.txt", []string{"`a.txt`"}},
		{"a truncation next to it", work, doc + ": > a.txt", []string{"`a.txt`"}},
	})
}
