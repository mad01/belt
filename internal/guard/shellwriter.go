package guard

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// This file holds how the two discard guards read a command that only writes
// one file from inline text (docs/adr/0010): `cat > run.sh <<'EOF' ... EOF`,
// with steps around it that run nothing. No line of the body runs there, so
// the guards judge the command without it.

// maskWriter returns command, every offset kept, with the body of its one
// writer blanked out (inlineWriter), when every other command runs nothing
// the writer may have written (runsNothing). Any other command comes back as
// it is. The write itself stays in the text and is judged as any other.
func maskWriter(command string) string {
	if !strings.Contains(command, "<<") {
		return command
	}
	cmds, _, ok := readShellLines(command)
	at := slices.IndexFunc(cmds, func(c shellCmd) bool { return len(c.docs) > 0 })
	if !ok || at < 0 {
		return command
	}
	name, ok := inlineWriter(cmds[at])
	if !ok {
		return command
	}
	for i, c := range cmds {
		if i != at && !runsNothing(c, name) {
			return command
		}
	}
	masked := []byte(command)
	maskDocs(masked, cmds[at])
	return string(masked)
}

// writtenName matches the last part of a path inlineWriter takes: a literal
// name with no quote. A hidden file is left out, since a program run after
// the write may read one as its settings.
var writtenName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]*$`)

// inlineWriter reports whether c is `cat > FILE` or `tee [-a] FILE` with a
// heredoc whose delimiter is quoted as its only input, outside any pipe, and
// returns the last part of FILE's path.
func inlineWriter(c shellCmd) (name string, ok bool) {
	if len(c.docs) != 1 || !c.docs[0].quoted || c.docs[0].odd || len(c.subshells) > 0 ||
		len(c.pieces()) > 0 || c.before == jointPipe || c.after == jointPipe ||
		c.after == jointBg || len(c.words) == 0 {
		return "", false
	}
	var files []placedWord
	for i, r := range c.redirs {
		switch out := r.op == ">" || r.op == ">>"; {
		case strings.HasPrefix(r.op, "<<") && r.op != "<<<" && r.fd == "":
		case out && r.fd == "" && c.targets[i].raw != "/dev/null":
			files = append(files, c.targets[i])
		case !quietRedirect(r, c.targets[i]):
			return "", false
		}
	}
	args := c.words[1:]
	switch c.words[0].raw {
	case "cat":
	case "tee":
		if len(args) > 0 && args[0].raw == "-a" {
			args = args[1:]
		}
		files, args = append(files, args...), nil
	default:
		return "", false
	}
	if len(args) > 0 || len(files) != 1 {
		return "", false
	}
	raw := strings.TrimSuffix(files[0].raw, `"`)
	name = strings.TrimPrefix(raw[strings.LastIndex(raw, "/")+1:], `"`)
	return name, writtenName.MatchString(name)
}

// quietRedirect reports whether a redirection writes no file: it goes to
// /dev/null or copies a descriptor.
func quietRedirect(r redirOp, target placedWord) bool {
	if r.op == ">&" || r.op == "<&" {
		return len(target.raw) == 1 && '0' <= target.raw[0] && target.raw[0] <= '9'
	}
	return strings.HasPrefix(r.op, ">") && target.raw == "/dev/null"
}

// quietCommands are commands next to an inlineWriter that run no other
// program and no file, on top of the readOnlyCommands.
var quietCommands = wordSet("cd mkdir chmod shellcheck jq true")

// syntaxCheckers are the shells that read a script with -n and run none of
// it.
var syntaxCheckers = wordSet("bash sh zsh dash")

// runsNothing reports whether c is a plain call of a command that runs no
// file, so none of what a writer put in the file name: a quietCommands or
// readOnlyCommands command or a `bash -n FILE`, with no substitution, no
// heredoc and no redirection that writes a file. A command of the written
// file's own name, whatever its case, may be that file, found on PATH.
func runsNothing(c shellCmd, name string) bool {
	if c.commentOnly() {
		return true
	}
	if len(c.words) == 0 || len(c.subshells) > 0 || len(c.docs) > 0 || len(c.pieces()) > 0 {
		return false
	}
	for i, r := range c.redirs {
		if !quietRedirect(r, c.targets[i]) {
			return false
		}
	}
	head, tokens := c.words[0].raw, c.tokens()
	switch {
	case strings.EqualFold(head, name) || head != path.Base(head) || head != tokens[0]:
		return false
	case syntaxCheckers[head]:
		return len(tokens) == 3 && tokens[1] == "-n" && !strings.HasPrefix(tokens[2], "-")
	}
	return quietCommands[head] || readOnlyCommand(tokens)
}
