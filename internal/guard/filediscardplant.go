package guard

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// This file holds what an ln or mv puts in a temp or cache folder for the
// steps after it. belt reads the disk before the command runs, so in
// `ln -s ~/repo /tmp/l && cp x /tmp/l/f` the copy's path looks like a temp
// path where nothing is. belt judges it where the link leads too.

// plant is one name an ln or mv makes in a temp or cache folder: the path
// it stands at, and the path it leads to, "" when belt cannot tell. moved
// marks an mv, whose file itself lies at the name, and any a name in the
// folder at that belt cannot tell.
type plant struct {
	at, from   string
	moved, any bool
}

// maxLandings caps the places one operand may lead to, so links that lead
// into one another end.
const maxLandings = 32

// landing is one place an operand lies at: a path with its glob characters
// marked per byte. One in a folder mktemp makes starts with the variable in
// place of the folder (mktempLanding).
type landing struct {
	lit    string
	active []bool
}

func literalLanding(p string) landing { return landing{lit: p, active: make([]bool, len(p))} }

// mktempLanding is the landing of a word a mktemp variable starts, which
// rmScan.target has checked.
func mktempLanding(w shWord) landing {
	head := "$" + w.parts[0].text
	rest, active, _ := literalGlobs(w.parts[1:])
	return landing{lit: head + rest, active: append(make([]bool, len(head)), active...)}
}

func (l landing) inMktemp() bool { return strings.HasPrefix(l.lit, "$") }

func (l landing) globs() bool { return slices.Contains(l.active, true) }

// clean is l with its `..` parts and the symlinks on its way resolved as the
// disk is now, up to its last part or its first glob.
func (l landing) clean() landing {
	cut := len(l.lit)
	if i := slices.Index(l.active, true); i >= 0 {
		cut = strings.LastIndexByte(l.lit[:i], '/')
	}
	head := path.Clean(l.lit[:cut])
	switch {
	case l.inMktemp():
	case cut < len(l.lit):
		head = physical(path.Clean("/" + head))
	default:
		head = path.Join(physical(path.Dir(head)), path.Base(head))
	}
	return landing{lit: head + l.lit[cut:], active: append(make([]bool, len(head)), l.active[cut:]...)}
}

// below reports whether l may lie at or below the path at, and where in l
// what follows at starts. A glob in l matches the names it may expand to.
// Case is ignored, as macOS does.
func (l landing) below(at string) (rest int, ok bool) {
	i := 0
	for _, want := range strings.Split(strings.Trim(at, "/"), "/") {
		for i < len(l.lit) && l.lit[i] == '/' {
			i++
		}
		end := i
		for end < len(l.lit) && l.lit[end] != '/' {
			end++
		}
		name, active := l.lit[i:end], l.active[i:end]
		if slices.Contains(active, true) {
			hit, err := path.Match(globEscape(name, active), want)
			ok = hit || err != nil
		} else {
			ok = strings.EqualFold(name, want)
		}
		if !ok {
			return 0, false
		}
		i = end
	}
	return i, true
}

// reaches reports whether l may lie at or below the name p makes, and where
// in l what follows that name starts.
func (p plant) reaches(l landing) (rest int, ok bool) {
	rest, ok = l.below(p.at)
	if !ok || !p.any {
		return rest, ok
	}
	name := strings.TrimLeft(l.lit[rest:], "/")
	if name == "" {
		return 0, false
	}
	rest = len(l.lit) - len(name)
	if slash := strings.IndexByte(name, '/'); slash >= 0 {
		return rest + slash, true
	}
	return len(l.lit), true
}

// landings returns the places an operand lies at: at itself, then each path
// the plants on its way lead to, one after another. through says the command
// writes through a link in the last part; any other command takes a link
// there as itself, and an mv's file all the same. ok is false when a plant
// leads where belt cannot tell, or past maxLandings.
func (j *discardJudge) landings(at landing, through bool) (out []landing, ok bool) {
	out, ok = []landing{at}, true
	if len(j.plants) == 0 {
		return out, ok
	}
	todo := []landing{at, at.clean()}
	for len(todo) > 0 {
		l := todo[0]
		todo = todo[1:]
		for _, p := range j.plants {
			rest, hit := p.reaches(l)
			switch {
			case !hit || rest == len(l.lit) && !through && !p.moved:
				continue
			case p.from == "" || len(out) == maxLandings:
				ok = false
				continue
			}
			from := strings.TrimRight(p.from, "/")
			next := landing{
				lit: from + l.lit[rest:], active: append(make([]bool, len(from)), l.active[rest:]...),
			}
			if !slices.ContainsFunc(out, func(l landing) bool { return l.lit == next.lit }) {
				out, todo = append(out, next), append(todo, next)
			}
		}
	}
	return out, ok
}

// plantedIn judges the files a copy into dest, at p, writes over when dest
// is a folder a step before it filled: each plant of a source's name there,
// and every plant there for a source whose name belt cannot tell. A name no
// plant stands at is copyTo's to judge.
func (j *discardJudge) plantedIn(
	c copyCall, p landing, sources []shWord, dest shWord, s walkStep, in *copyInput,
) *fileLoss {
	if len(j.plants) == 0 || c.file {
		return nil
	}
	for _, src := range sources {
		at := landing{lit: "*", active: []bool{true}}
		if name, ok := copiedName(src, in); ok {
			at = literalLanding(name)
		}
		at.lit, at.active = p.lit+"/"+at.lit, slices.Concat(p.active, []bool{false}, at.active)
		if out, ok := j.landings(at, c.follows()); ok && len(out) == 1 {
			continue
		}
		if loss := j.landed(copyLoss("", s), lossOperand{word: dest, follows: c.follows()}, at); loss != nil {
			return loss
		}
	}
	return nil
}

// copiedName is the name a copy gives src in a folder, ok false when belt
// cannot tell it: an expansion, a glob, a brace expansion, or a consumer's
// input.
func copiedName(src shWord, in *copyInput) (string, bool) {
	name, ok := baseWord(src)
	return name.raw, ok && !in.holdsMark(src) && !strings.ContainsAny(name.raw, "*?[") && !braces.in(src)
}

// holdsMark reports whether a word is the input's mark or holds one.
func (in *copyInput) holdsMark(w shWord) bool {
	whole, part := in.marks(w)
	return whole || part
}

// bracePattern finds a brace expansion in the unquoted text of a word.
type bracePattern struct{ re *regexp.Regexp }

// braces matches any word the shell may brace-expand, and braceLists only a
// list, which surely makes two words or more.
var (
	braces     = bracePattern{regexp.MustCompile(`\{.*(?:,|\.\.).*\}`)}
	braceLists = bracePattern{regexp.MustCompile(`\{[^{}]*,[^{}]*\}`)}
)

func (b bracePattern) in(w shWord) bool {
	var text strings.Builder
	for _, p := range w.parts {
		if p.kind == partLit && !p.quoted {
			text.WriteString(p.text)
		} else {
			text.WriteByte('x') // stands for text that opens and closes no brace
		}
	}
	return b.re.MatchString(text.String())
}

// notePlants records the names an ln or mv makes in a temp or cache folder.
// A destination that may be a folder, as one a mkdir earlier in the command
// made, counts both as the name itself and as the folder of a file of the
// source's name. The files a glob or a brace expansion names keep their
// names, so in a sure folder they are that of the folder they are written in
// (globFolder). A mktemp variable's name is unknown and its path is not, so
// it may be any one name there (plant.any). Any other source whose name belt
// cannot tell may be any file there.
func (j *discardJudge) notePlants(c copyCall, s walkStep, in *copyInput) {
	sources, dest, ok := c.operands()
	if !ok || c.name != "ln" && c.name != "mv" {
		return
	}
	placed, temp := j.plantFolder(dest, s)
	if !temp {
		j.plantSomewhere(c, sources, dest, s, in)
		return
	}
	at, mv := placed.lit, c.name == "mv"
	folder := c.target != nil || len(sources) > 1 || strings.HasSuffix(at, "/") || c.folder(at) ||
		j.scan.vars[strings.TrimPrefix(at, "$")].folder || slices.ContainsFunc(sources, braceLists.in)
	for _, src := range sources {
		name, named := copiedName(src, in)
		inside, itself := "", ""
		if !in.holdsMark(src) {
			inside, itself = j.plantSource(c, src, at, s), j.plantSource(c, src, at+"/..", s)
		}
		if !named && inside == "" {
			if folder && !c.file {
				inside = j.sourceFolder(c, src, at, s, in)
			}
			j.plant(plant{at: at, from: inside, moved: mv})
			continue
		}
		if !c.file && named {
			j.plant(plant{at: at + "/" + name, from: inside, moved: mv})
		} else if !c.file {
			j.plant(plant{at: at, from: inside, moved: mv, any: true})
		}
		if !folder {
			j.plant(plant{at: at, from: itself, moved: mv})
		}
	}
}

// plantFolder places a destination in a temp or cache folder. ok is false
// for one elsewhere, one belt cannot place and one with a glob.
func (j *discardJudge) plantFolder(dest shWord, s walkStep) (at landing, ok bool) {
	at, temp, placed := j.placeDest(dest, s)
	if placed {
		real := physical(strings.TrimRight(at.lit, "/"))
		temp = j.inTemp(real+"/x") || j.inCache(real)
	}
	return at, temp && !at.globs()
}

// plantSomewhere records an ln or mv whose destination holds a glob, a brace
// expansion or another expansion: it puts something anywhere below the
// folder written before that (knownFolder), so belt cannot tell what a path
// there is. Sources that stay in temp folders lose nothing and are left out.
func (j *discardJudge) plantSomewhere(
	c copyCall, sources []shWord, dest shWord, s walkStep, in *copyInput,
) {
	folder, ok := knownFolder(dest)
	if !ok {
		return
	}
	at, ok := j.plantFolder(folder, s)
	if !ok {
		return
	}
	for _, src := range sources {
		if !j.staysInTemp(j.sourceFolder(c, src, at.lit, s, in)) {
			j.plant(plant{at: at.lit, moved: c.name == "mv"})
			return
		}
	}
}

// knownFolder is the folder a path word names before its first glob, brace
// or other expansion, a variable it starts with aside. ok is false for a
// word with none.
func knownFolder(w shWord) (shWord, bool) {
	for i, p := range w.parts {
		cut := 0
		switch {
		case p.kind == partLit && p.quoted, p.kind == partVar && i == 0:
			continue
		case p.kind == partLit:
			if cut = strings.IndexAny(p.text, "*?[{"); cut < 0 {
				continue
			}
		}
		head := slices.Clone(w.parts[:i])
		if p.kind == partLit {
			head = append(head, wordPart{kind: partLit, text: p.text[:cut]})
		}
		for len(head) > 0 && head[len(head)-1].kind == partLit {
			last := &head[len(head)-1]
			if slash := strings.LastIndexByte(last.text, '/'); slash >= 0 {
				last.text = last.text[:slash+1]
				return shWord{raw: w.raw, parts: head}, true
			}
			head = head[:len(head)-1]
		}
		return literalWord("."), len(head) == 0
	}
	return shWord{}, false
}

// sourceFolder is the path src is taken from, or the folder of the names it
// matches (globFolder), "" when belt can tell neither.
func (j *discardJudge) sourceFolder(
	c copyCall, src shWord, dir string, s walkStep, in *copyInput,
) string {
	if in.holdsMark(src) {
		return ""
	}
	if from := j.plantSource(c, src, dir, s); from != "" {
		return from
	}
	return j.globFolder(c, src, dir, s)
}

// staysInTemp reports whether all that lies at from is a temp or cache
// folder's own: from is in one, and no plant stands on its way or below it.
func (j *discardJudge) staysInTemp(from string) bool {
	if from == "" {
		return false
	}
	l := literalLanding(from)
	if real := physical(from); !l.inMktemp() && !j.inTemp(real+"/x") && !j.inCache(real) {
		return false
	}
	return !slices.ContainsFunc(j.plants, func(p plant) bool {
		_, onWay := l.below(p.at)
		_, inside := literalLanding(p.at).below(from)
		return onWay || inside
	})
}

// plant records p under its name as written and as the disk resolves it.
func (j *discardJudge) plant(p plant) {
	for _, name := range slices.Compact([]string{path.Clean(p.at), literalLanding(p.at).clean().lit}) {
		p.at = name
		j.plants = append(j.plants, p)
	}
}

// plantSource is the path an ln or mv takes src from, "" when belt cannot
// tell. A symbolic link counts a relative target from its own folder dir.
func (j *discardJudge) plantSource(c copyCall, src shWord, dir string, s walkStep) string {
	lit, active, ok := j.scan.staticGlobs(src)
	if ok && c.symbolic && !c.relative && !path.IsAbs(lit) {
		if slices.Contains(active, true) || strings.HasPrefix(dir, "$") {
			return ""
		}
		return physical(path.Clean(dir)) + "/" + lit
	}
	if p, _, _ := j.placeDest(src, s); !p.globs() {
		return p.lit
	}
	return ""
}

// globFolder is the path of the folder a source glob matches names in
// (`/a/*.go`) or a brace expansion writes them in (`/a/{b,c}.go`), "" when
// belt cannot tell, as with either in the folder's own path. A link counts it from its own folder dir (plantSource).
func (j *discardJudge) globFolder(c copyCall, src shWord, dir string, s walkStep) string {
	for i, p := range slices.Backward(src.parts) {
		slash := strings.LastIndexByte(p.text, '/')
		if p.kind == partLit && slash < 0 && i > 0 {
			continue
		}
		if p.kind != partLit {
			return "" // an expansion in the name may hold a / of its own
		}
		name, folder := p, p
		name.text, folder.text = p.text[slash+1:], p.text[:slash+1]
		names := append([]wordPart{name}, src.parts[i+1:]...)
		if braces.in(src) {
			names = withoutBraces(names)
		}
		if _, _, ok := literalPath(names); !ok {
			return ""
		}
		if slash < 0 {
			folder.text = "."
		}
		parts := append(slices.Clone(src.parts[:i]), folder)
		return j.plantSource(c, shWord{raw: src.raw, parts: parts}, dir, s)
	}
	return ""
}

// withoutBraces is parts with the unquoted braces taken out, for a reader
// that asks only what else is in them.
func withoutBraces(parts []wordPart) []wordPart {
	out := slices.Clone(parts)
	for i, p := range out {
		if p.kind == partLit && !p.quoted {
			out[i].text = strings.NewReplacer("{", "", "}", "").Replace(p.text)
		}
	}
	return out
}

// plantedLoss is the loss for a path an ln or mv earlier in the command puts
// something at that belt cannot place.
func plantedLoss(call *lossCall, w shWord) *fileLoss {
	return &fileLoss{call: call, why: "belt cannot tell where `" + w.raw + "` leads: an `ln` or `mv` earlier " +
		"in the command puts something there that belt cannot place. Name the source of that step in full"}
}
