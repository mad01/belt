package guard

import (
	"slices"
	"strings"
)

// This file holds how a git-discard denial names the step it is about: its
// words, cut so that git's subcommand stays in view (discardStep), and why
// belt takes it for git when its words do not say so (guessReason).

// guessReason is what the model reads when belt takes a step for git only
// because it cannot tell which program the step runs: cause (guessCause),
// and step as discardStep names it.
func guessReason(cause, step string) string {
	return cause + ", so " + step + " may run git. Write the program's path out, or put the " +
		"steps in a script file and run that file as a command of its own. " + gitGoAhead +
		": let the user run it with `! <command>`."
}

// guessCause says why belt cannot tell which program a command name runs,
// for guessReason: it is a variable, or another expansion.
func guessCause(word string) string {
	if variableWord.MatchString(word) {
		return "the program is named by a variable belt cannot read (`" + word + "`)"
	}
	return "belt cannot tell which program `" + word + "` names"
}

// maxStepWord is how many bytes of one word a denial shows of a step that
// is too long to show whole (discardStep).
const maxStepWord = 32

// discardStep names a step in a denial: its words as written, past a `do` or
// `then` in front of them. A step longer than maxStepText is cut, but never
// in front of git's subcommand: long words are shortened first, a path to
// its end, then the words between git and the subcommand go, and only then
// the words behind it.
func discardStep(tokens []string) string {
	tokens = skipOpeners(tokens)
	text := strings.Join(tokens, " ")
	if len(text) <= maxStepText {
		return "`" + text + "`"
	}
	words := make([]string, len(tokens))
	for i, w := range tokens {
		words[i] = shortWord(w)
	}
	at := slices.IndexFunc(tokens, isGitWord)
	if at < 0 {
		at = min(runAt(tokens), len(tokens)-1)
	}
	verb := at
	if c, ok := parseGitCmd(tokens[at+1:], ""); ok {
		verb = len(tokens) - len(c.args) - 1
	}
	text = strings.Join(words[:verb+1], " ")
	if len(text) > maxStepText {
		text = words[at] + " ... " + words[verb]
		if at > 0 {
			text = "... " + text
		}
	}
	for _, w := range words[verb+1:] {
		if len(text)+len(" ")+len(w) > maxStepText {
			text += " ..."
			break
		}
		text += " " + w
	}
	return "`" + text + "`"
}

// shortWord returns a word of at most maxStepWord bytes as it is, and the
// end of a longer path or the start of any other word.
func shortWord(w string) string {
	const dots = "..."
	keep := maxStepWord - len(dots)
	switch {
	case len(w) <= maxStepWord:
		return w
	case strings.Contains(w, "/"):
		return dots + strings.ToValidUTF8(w[len(w)-keep:], "")
	}
	return strings.ToValidUTF8(w[:keep], "") + dots
}
