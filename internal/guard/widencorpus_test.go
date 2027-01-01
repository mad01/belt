package guard

import (
	"math/rand"
	"strings"
)

// This file writes the generated half of the corpus TestNoWiderThanBase runs:
// Bash calls built around a heredoc, with a command some guard denies near it.
// Any change here changes the corpus, so its verdicts must be recorded again.

// widenSeed fixes the corpus, and widenPerMix is how many commands each of
// the widenMixes gives.
const (
	widenSeed   = 20270101
	widenPerMix = 2000
)

// widenMixes are the commands a guard may deny, by what they are about: lost
// work, pushes and denied or published text, and the rest.
var widenMixes = [][]string{
	{
		"git reset --hard", "git checkout -- a.txt", "git stash drop", "git clean -fd", "rm a.txt",
		"rm untracked.txt", "> a.txt", ": > untracked.txt", "cp b.txt a.txt", "mv b.txt a.txt",
		"git restore .", "find . -name '*.txt' -delete", "sed -i s/a/b/ a.txt", "git stash",
		"cd sub && git checkout .", "git branch -D x", "tee a.txt < b.txt",
		"bash -c 'git reset --hard'", `"$S" reset --hard`, "echo `git stash clear`",
		`eval "git reset --hard"`, "truncate -s0 a.txt", "dd if=b.txt of=a.txt",
		"git -C sub reset --hard",
	},
	{
		"git push origin main", "git push", "git push -f origin HEAD:main", "kubectl delete pod x",
		"bash -c 'kubectl delete ns y'", "echo kubectl delete pod | sh",
		"gh pr create --title acmecorp --body x", "gh issue create --title t --body 'acmecorp'",
		"git commit -m acmecorp", "echo 'kubectl delete x' | bash", "cd /tmp && kubectl delete ns x",
		`gh pr comment 1 --body "$(cat b.txt)"`, "git checkout main && git push",
	},
	{
		"rm -rf /tmp/bw/x", "rm /tmp/bw/a.txt", `D=$(mktemp -d); rm -rf "$D"`, "git commit -am x",
		"echo x > b.txt", "git add a.txt", "sed -i s/a/b/ b.txt", "git checkout -b x",
	},
}

// widenPlain are commands no guard denies on their own.
var widenPlain = []string{
	"mkdir -p out", "cd sub", "ls", "true", "chmod +x n.md", "echo hi", "printf '%s' x", "jq . x.json",
	"bash -n n.sh", "grep x b.txt", "rg x", "cat b.txt", "git status", "X=1", "S=/bin/bash",
	"rg --pre=n.sh x", "rg --hostname-bin=n.sh x", "printf -v X y", "ls *.txt", "ls {a,b}",
	"echo '$(x)'", "echo $'a'", "sh -n {+n,n.sh}", "for f in a b; do echo $f; done",
	"if true; then ls; fi", "git add b.txt", "make", "# note", "echo `date`", "head -1 b.txt",
	"grep '`x`' b.txt", "rg '${x}' .", "rg 'a[b]' .", "echo [x]", `printf "%s\n" *.txt`,
	"jq '.a[0]' x.json", "cat <<< hi", "wc -l b.txt 2>/dev/null", "! true", "test -f a",
	"export Q=1", "set -e", "rg foo sub/*.go", "printf %d 'path[$(n.md)]'",
}

// widenLines are body lines that are no command, or unbalance a reader.
var widenLines = []string{
	"plain text", "it's", `say "hi`, "EOF x", "(", ")", "$(", "`", "PWD=/x", "cd /nowhere", `line\`,
	"# c", "kubectl delete acmecorp",
}

// widenFiles are targets of a write, as the command spells them.
var widenFiles = []string{
	"n.md", "n.md", "/tmp/bw/n.md", `"$D/n.md"`, "a.txt", "untracked.txt", "b.txt", "sub/s.txt",
	".git/hooks/pre-commit", "a*.txt", "{a,c}.txt", "sub/../a.txt", "a.md/../.git/x", `"a.txt"`,
	"'a.txt'", "x.sh", "$(echo a.txt)", "\"`echo a.txt`\"", "$'a.txt'", ".x", "./repo.git/x", "$F",
}

// widenGrammar draws commands; bad are the ones a guard may deny.
type widenGrammar struct {
	r   *rand.Rand
	bad []string
}

// widenGenerated returns widenPerMix commands for each of the widenMixes, the
// same ones on every run.
func widenGenerated() []string {
	r := rand.New(rand.NewSource(widenSeed))
	var out []string
	for _, bad := range widenMixes {
		g := widenGrammar{r: r, bad: bad}
		for range widenPerMix {
			out = append(out, g.command())
		}
	}
	return out
}

func (g widenGrammar) pick(from ...string) string { return from[g.r.Intn(len(from))] }

// step is one command, plain two times in three.
func (g widenGrammar) step() string {
	if g.r.Intn(3) == 0 {
		return g.pick(g.bad...)
	}
	return g.pick(widenPlain...)
}

func (g widenGrammar) command() string {
	var steps []string
	for range g.r.Intn(3) {
		steps = append(steps, g.step())
	}
	s := strings.Join(steps, g.pick("; ", " && ", "\n"))
	if s != "" {
		s += g.pick("; ", " && ", "\n", " | ", " || ")
	}
	s += g.wrapped(g.doc())
	for range g.r.Intn(3) {
		next := g.step()
		if g.r.Intn(4) == 0 {
			next = g.doc()
		}
		s += next + g.pick("\n", "; ", " && true\n")
	}
	if g.r.Intn(40) == 0 {
		at := g.r.Intn(len(s))
		s = s[:at] + g.pick("\x00", "\r", "\t", "'", `"`) + s[at:]
	}
	return s
}

// wrapped puts half the heredocs inside another construct.
func (g widenGrammar) wrapped(doc string) string {
	frames := [][2]string{
		{"(", "\n)"},
		{`echo "$(`, "\n)\""},
		{"{ ", "\n}"},
		{"for i in 1 2; do ", "\ndone"},
		{"if true; then\n", "\nfi"},
		{"X=$(", "\n); " + g.pick(g.pick(g.bad...), `eval "$X"`, "$X", "echo $X")},
		{`git commit -m "$(`, "\n)\""},
		{"diff <(", "\n) b.txt"},
	}
	if at := g.r.Intn(2 * len(frames)); at < len(frames) {
		return frames[at][0] + doc + frames[at][1]
	}
	return doc
}

// doc is a command that reads one or two heredocs, with their bodies.
func (g widenGrammar) doc() string {
	delim, end := g.delimiter()
	op := g.pick("<<", "<<", "<<", "<<-", "<< ")
	here, file := op+delim, g.pick(widenFiles...)
	write := "cat " + g.pick(">", ">", ">>", ">|") + " " + file + " " + here
	head := g.pick(
		write, write, write, write, write,
		"cat "+here+" > "+file,
		"tee "+g.pick("", "-a ")+file+" "+here,
		"tee "+file+" "+here+" >/dev/null",
		"cat "+here,
		g.pick("bash", "sh -s", "python3", "zsh", "xargs rm")+" "+here,
		"cat "+here+" | "+g.pick("sh", "tee "+file, "bash", "xargs rm", "grep x"),
		g.pick("git commit -F -", "gh pr create --title t --body-file -",
			"gh issue create --title acmecorp -F -", "git apply", "kubectl apply -f -")+" "+here,
		here+" cat > "+file,
		"cat > "+file+" "+here+"; "+g.pick(g.bad...),
		g.pick(g.bad...)+" "+here,
	)
	tail := ""
	if g.r.Intn(16) == 0 {
		second, secondEnd := g.delimiter()
		head += " <<" + second
		tail = g.body() + secondEnd + "\n"
	}
	cr := ""
	if g.r.Intn(12) == 0 {
		cr = "\r"
	}
	if op == "<<-" {
		end = g.pick("", "\t") + end
	}
	return head + cr + "\n" + g.body() + end + cr + "\n" + tail
}

func (g widenGrammar) body() string {
	var b strings.Builder
	for range g.r.Intn(4) {
		line := g.step()
		if g.r.Intn(2) == 0 {
			line = g.pick(widenLines...)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// delimiter is a heredoc delimiter as written and a line that may end the
// body it opens.
func (g widenGrammar) delimiter() (delim, end string) {
	e := g.pick("EOF", "EOF", "END", "E")
	forms := [][2]string{
		{"'" + e + "'", e},
		{"'" + e + "'", e},
		{"'" + e + "'", e},
		{"'" + e + "'", e},
		{`"` + e + `"`, e},
		{`\` + e, e},
		{"$'" + e + "'", g.pick(e, "$"+e)},
		{"$'" + e + "'", g.pick(e, "$"+e)},
		{`$"` + e + `"`, g.pick(e, "$"+e)},
		{`"$` + e + `"`, g.pick(e, "$"+e)},
		{"'$" + e + "'", "$" + e},
		{"'\t" + e + "'", g.pick(e, "\t"+e)},
		{e, e},
		{"\"`x`\"", "`x`"},
		{"$" + e, "$" + e},
		{"'" + e + " X'", e + " X"},
		{e + "''", e},
		{e + "$'x'", e + "x"},
		{`"$(x)"`, "$(x)"},
		{"$(x)", "$(x)"},
		{`\$` + e, "$" + e},
		{`'$` + e + `\'`, "$" + e + `\`},
		{`$'` + e + `\\'`, e + `\`},
	}
	f := forms[g.r.Intn(len(forms))]
	return f[0], f[1]
}
