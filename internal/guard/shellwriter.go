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
// the guards judge the command without it. Where belt is not sure that none
// runs, they judge the command with it as well (judgeWritten).

// judgeWritten runs judge over the command without the text it only writes to
// a file (maskWriter). When something may still run that text, judge also
// reads the command as written, and a denial it gives there says why. The
// second reading only adds denials, so a doubt never lets a command through.
func judgeWritten(in Input, judge func(Input) *Denial) *Denial {
	masked := in
	var doubt string
	masked.Command, doubt = maskWriter(in.Command)
	if d := judge(masked); d != nil || doubt == "" {
		return d
	}
	d := judge(in)
	if d == nil {
		return nil
	}
	_, reason, _ := strings.Cut(d.Reason, ": ")
	return Reasonf(
		d.Guard,
		"belt reads the text of the heredoc as commands, since %s: %s",
		doubt,
		reason,
	)
}

// maskWriter returns command, every offset kept, with the body of its one
// writer blanked out (inlineWriter), when every other command runs nothing
// the writer may have written (runsNothing). Any other command comes back as
// it is. The write itself stays in the text and is judged as any other. doubt
// says what may run the text of the body all the same, "" for nothing: where
// it goes (pathDoubt), a command beside it (mayRunFile), or a NUL, which bash
// drops, so a line of the body may be the delimiter.
func maskWriter(command string) (masked, doubt string) {
	if !strings.Contains(command, "<<") {
		return command, ""
	}
	cmds, _, ok := readShellLines(command)
	at := slices.IndexFunc(cmds, func(c shellCmd) bool { return len(c.docs) > 0 })
	if !ok || at < 0 {
		return command, ""
	}
	file, name, ok := inlineWriter(cmds[at])
	if !ok {
		return command, ""
	}
	doubt = pathDoubt(file)
	if strings.Contains(command, "\x00") {
		doubt = "the call holds a NUL byte"
	}
	for i, c := range cmds {
		if i == at {
			continue
		}
		if !runsNothing(c, name) {
			return command, ""
		}
		if doubt == "" && mayRunFile(c) {
			doubt = "`" + stepText(c.tokens()) + "` in the same call may run the file"
		}
	}
	text := []byte(command)
	maskDocs(text, cmds[at])
	return string(text), doubt
}

// writtenName matches the last part of a path inlineWriter takes: a literal
// name with no quote. A hidden file is left out, since a program run after
// the write may read one as its settings.
var writtenName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]*$`)

// inlineWriter reports whether c is `cat > FILE` or `tee [-a] FILE` with a
// heredoc whose delimiter is quoted as its only input, outside any pipe, and
// returns FILE and the last part of its path.
func inlineWriter(c shellCmd) (file placedWord, name string, ok bool) {
	if len(c.docs) != 1 || !c.docs[0].quoted || c.docs[0].odd || len(c.subshells) > 0 ||
		len(c.pieces()) > 0 || c.before == jointPipe || c.after == jointPipe ||
		c.after == jointBg || len(c.words) == 0 {
		return placedWord{}, "", false
	}
	var files []placedWord
	for i, r := range c.redirs {
		switch out := r.op == ">" || r.op == ">>"; {
		case strings.HasPrefix(r.op, "<<") && r.op != "<<<" && r.fd == "":
		case out && r.fd == "" && c.targets[i].raw != "/dev/null":
			files = append(files, c.targets[i])
		case !quietRedirect(r, c.targets[i]):
			return placedWord{}, "", false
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
		return placedWord{}, "", false
	}
	if len(args) > 0 || len(files) != 1 {
		return placedWord{}, "", false
	}
	raw := strings.TrimSuffix(files[0].raw, `"`)
	name = strings.TrimPrefix(raw[strings.LastIndex(raw, "/")+1:], `"`)
	return files[0], name, writtenName.MatchString(name)
}

// shellPattern are the characters that outside quotes make the shell write
// other words than the one it reads: a brace list and a glob.
const shellPattern = "{*?["

// pathDoubt says why a file written to the path w may run, "" for no reason:
// w goes through a folder whose name ends in .git, where git runs hooks and
// obeys settings, or the shell may still turn w into such a path. A variable
// may stand for the folder, and belt does not see what it holds.
func pathDoubt(w placedWord) string {
	if strings.Contains(strings.ToLower(literalText(w.parts)), ".git/") {
		return "it goes to `" + w.raw + "`, and git may run or obey what it finds in a .git folder"
	}
	if slices.ContainsFunc(w.parts, func(p wordPart) bool {
		return p.kind == partLit && !p.quoted && strings.ContainsAny(p.text, shellPattern)
	}) {
		return "the shell may still change the path `" + w.raw + "` it goes to"
	}
	return ""
}

// literalText is the text of parts the shell passes as it is, with the
// quotes removed and the escapes of a $'...' string read.
func literalText(parts []wordPart) string {
	var text strings.Builder
	for _, p := range parts {
		if p.kind == partLit || p.kind == partANSIC {
			text.WriteString(p.text)
		}
	}
	return text.String()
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
// mayRunFile says which of these calls are in doubt.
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

// mayRunFile reports whether a command runsNothing takes may run a file after
// all, in one of the ways seen to work:
//   - an option: `rg --pre=FILE`, `rg --hostname-bin=FILE`, `printf -v
//     'x[$(FILE)]'`, `bash -n {+n,FILE}`;
//   - code in a number: zsh works out `printf %d 'path[$(FILE)]'`;
//   - code in an index: zsh works out `$path['$(FILE)']`.
func mayRunFile(c shellCmd) bool {
	if len(c.words) < 2 {
		return false
	}
	args := c.words[1:]
	switch head := c.words[0].raw; {
	case slices.ContainsFunc(args, hasCodeIndex):
		return true
	case head == "rg":
		return slices.ContainsFunc(args, func(w placedWord) bool {
			return mayStartWith(w, "--pre") || mayStartWith(w, "--hostname-bin")
		})
	case head == "printf":
		return mayStartWith(args[0], "-v") || !printsOnlyText(args[0]) &&
			slices.ContainsFunc(args, func(w placedWord) bool { return holdsCode(w.parts) })
	case syntaxCheckers[head]:
		file := args[len(args)-1]
		return mayStartWith(file, "+") || mayStartWith(file, "-")
	}
	return false
}

// mayStartWith reports whether the shell may pass w as a word that starts
// with option: w says so, or a shellPattern in it stands where the rest of
// option may come from. So `*.md` and `{--pre,x}` may be --pre, and `src/*.go`
// and a plain `$X` are not.
func mayStartWith(w placedWord, option string) bool {
	for i, p := range w.parts {
		at := strings.IndexAny(p.text, shellPattern)
		if p.kind != partLit || p.quoted || at < 0 {
			continue
		}
		lead := literalText(w.parts[:i]) + p.text[:at]
		return strings.HasPrefix(lead, option) || strings.HasPrefix(option, lead)
	}
	return strings.HasPrefix(literalText(w.parts), option)
}

// hasCodeIndex reports whether w indexes a variable with text that holds code
// (`$path['$(cmd)']`).
func hasCodeIndex(w placedWord) bool {
	for i, p := range w.parts {
		rest := w.parts[i+1:]
		if (p.kind == partVar || p.kind == partUnknown) && len(rest) > 0 &&
			strings.HasPrefix(rest[0].text, "[") && holdsCode(rest) {
			return true
		}
	}
	return false
}

// holdsCode reports whether the text of parts spells a substitution or a
// ${...}, which is text where it stands and code where a shell works it out.
func holdsCode(parts []wordPart) bool {
	text := literalText(parts)
	return slices.ContainsFunc([]string{"$(", "${", "`"}, func(opener string) bool {
		return strings.Contains(text, opener)
	})
}
