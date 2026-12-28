package guard

import (
	"regexp"
	"strings"
)

// This file holds when file-discard takes a variable for the path mktemp
// made: nothing else in the command sets it, and the step that uses it runs
// only after the one that sets it has.

// assign applies a command made only of assignments (rmScan.assign). A
// variable it sets from mktemp holds that path as long as the steps run only
// after this one (walkStep.held), when nothing else in the command sets the
// name (sets). An unset forgets the variable until the next step that sets
// it.
func (j *discardJudge) assign(words []shWord, s walkStep) bool {
	for _, name := range unsetNames(words) {
		delete(j.scan.vars, name)
	}
	if !j.scan.assign(words) {
		return false
	}
	for _, set := range varSets(words, false) {
		if v, ok := j.scan.vars[set.name]; ok && len(j.sets[set.name]) == 1 {
			v.held = s.held
			j.scan.vars[set.name] = v
		}
	}
	return true
}

// madeByMktemp reports whether the variable name surely holds the path a
// mktemp made at the step the walk is at.
func (j *discardJudge) madeByMktemp(name string) bool {
	return j.scan.vars[name].held.open()
}

// unsettled says on a loss why a variable the command does set from mktemp
// (madeByMktemp) does not count.
func (j *discardJudge) unsettled(loss *fileLoss, name string) *fileLoss {
	if _, ok := j.scan.vars[name]; ok {
		loss.why += ": belt counts `" + name + "` as the path mktemp made only when nothing else in the command " +
			"sets it, and only where the step that sets it surely ran before: later in the same && list, or after " +
			"a step that sets it on its own (not after && or ||), in the same shell and the same if, loop or " +
			"function body"
	}
	return loss
}

// unsetNames returns the names an unset command names.
func unsetNames(words []shWord) []string {
	for len(words) > 0 && (words[0].raw == "builtin" || words[0].raw == "command") {
		words = words[1:]
	}
	if len(words) == 0 || !isCommandWord(words[0], "unset") {
		return nil
	}
	var names []string
	for _, w := range words[1:] {
		if name, ok := w.literal(); ok {
			names = append(names, name)
		}
	}
	return names
}

// setsIn collects how the code of a command sets each variable (varSets),
// the scripts and substitutions the walk finds included. The same word twice
// counts once: a script the command runs twice, or a second mktemp of the
// same kind, leaves the variable a path mktemp made. Only a variable set
// from mktemp is ever looked up, so a command that names no mktemp is not
// walked.
func setsIn(command, cwd string) map[string]map[string]bool {
	sets := map[string]map[string]bool{}
	if !strings.Contains(command, "mktemp") {
		return sets
	}
	walkCommandsBare(command, cwd, func(s walkStep) {
		if s.prose {
			return
		}
		words := make([]shWord, len(s.words))
		for i, w := range s.words {
			words[i] = w.shWord
		}
		for _, set := range varSets(words, s.defines) {
			if sets[set.name] == nil {
				sets[set.name] = map[string]bool{}
			}
			sets[set.name][set.word] = true
		}
	})
	return sets
}

// nameTakers are the words after which a bare name is a variable the shell
// sets, and nameDeclarers the ones after which a NAME=value is.
var (
	nameTakers = wordSet(
		"for foreach select read readarray mapfile vared getln getopts print printf sysread strftime zstat",
	)
	nameDeclarers = wordSet("declare typeset local export readonly integer float private nameref let")
	// nameOptions are the option letters of a nameTakers word that take the
	// name, which may be glued to them (`read -raD`, `printf -vD`).
	nameOptions = map[string]string{
		"read": "a", "printf": "v", "print": "v", "strftime": "s", "zstat": "AH",
	}
)

// expansionSet matches an expansion that sets the variable it names:
// ${D=x}, ${D:=x} and zsh's ${D::=x}.
var expansionSet = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?:\[[^]]*\])?:{0,2}=`)

// varSet is a variable one command may set and the word that says so, as
// written.
type varSet struct{ name, word string }

// varSets returns the variables one command may set: each NAME=value in
// front of its name, each one after a nameDeclarers word, each name after a
// nameTakers word or glued to its option (nameOptions), and each expansion
// that sets one (expansionSet). A command that defines a function may set any
// NAME=value in it.
func varSets(words []shWord, defines bool) []varSet {
	var sets []varSet
	front, takes, declares := true, false, defines
	options := ""
	for _, w := range words {
		v, lit := w.literal()
		name, assigns := setName(w)
		for _, m := range expansionSet.FindAllStringSubmatch(w.raw, -1) {
			sets = append(sets, varSet{m[1], m[0]})
		}
		switch {
		case assigns && (front || takes || declares):
			sets = append(sets, varSet{name, w.raw})
		case takes && lit && isShellName(v):
			sets = append(sets, varSet{v, w.raw})
		case gluedName(v, options) != "":
			sets = append(sets, varSet{gluedName(v, options), w.raw})
		case !shellReserved[w.raw]:
			front = false
		}
		takes = takes || lit && nameTakers[v]
		options += nameOptions[v]
		declares = declares || lit && nameDeclarers[v]
	}
	return sets
}

// setName reads the name of a NAME=value, NAME+=value or NAME[i]=value
// word, quoted or not.
func setName(w shWord) (string, bool) {
	if len(w.parts) == 0 || w.parts[0].kind != partLit {
		return "", false
	}
	name, _, ok := strings.Cut(w.parts[0].text, "=")
	name, _, _ = strings.Cut(strings.TrimSuffix(name, "+"), "[")
	return name, ok && isShellName(name)
}

// gluedName reads the variable name glued to one of the option letters in
// the option word v, "" for none.
func gluedName(v, letters string) string {
	if len(v) < 2 || v[0] != '-' {
		return ""
	}
	i := strings.IndexAny(v, letters)
	if i < 0 {
		return ""
	}
	name, _, _ := strings.Cut(v[i+1:], "[")
	if !isShellName(name) {
		return ""
	}
	return name
}
