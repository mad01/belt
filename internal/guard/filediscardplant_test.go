package guard

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mad01/belt/v3/internal/config"
)

// tempRow is one command run from /, with REPO for a clone whose a.txt holds
// uncommitted work, whose b.txt is clean and whose new.txt is untracked, and
// TT for a path under /tmp where nothing is. want is what the reason holds,
// "" for a pass.
type tempRow struct{ name, command, want string }

// runTempRows checks each row with the guard's real git backends over one
// clone, which the rows share since the guard only reads it.
func runTempRows(t *testing.T, rows []tempRow) {
	t.Helper()
	r := newDiscardRepos(t)
	r.local(map[string]string{"a.txt": "mine\n", "new.txt": "n\n"})
	names := strings.NewReplacer("REPO", r.clone, "TT", filepath.Join(tempFixture(t), "none"))
	for _, tt := range rows {
		t.Run(tt.name, func(t *testing.T) {
			command := names.Replace(tt.command)
			g := NewFileDiscard(config.Config{})
			g.lookPath = func(string) (string, error) { return "/usr/local/bin/toss-bin", nil }
			d := g.Check(Input{Event: EventBash, Command: command, Cwd: "/"})
			switch {
			case tt.want == "" && d != nil:
				t.Fatalf("Check(%q) = %q, want a pass", command, d.Reason)
			case tt.want != "" && d == nil:
				t.Fatalf("Check(%q) passed, want a deny holding %q", command, tt.want)
			case tt.want != "" && !strings.Contains(d.Reason, tt.want):
				t.Errorf("reason %q does not hold %q", d.Reason, tt.want)
			}
		})
	}
}

// TestFileDiscardPlantedInTemp covers a temp path an earlier ln or mv of the
// command puts something at: belt judges the path where it leads.
func TestFileDiscardPlantedInTemp(t *testing.T) {
	const dirty, unread = "a.txt", "belt cannot tell"
	runTempRows(t, []tempRow{
		{"link to a dirty tree", "ln -s REPO TT/l && cp x TT/l/a.txt", dirty},
		{"moved dirty tree", "mv REPO TT/m && cp x TT/m/a.txt", dirty},
		{"after ;", "ln -s REPO TT/l; cp x TT/l/a.txt", dirty},
		{"forced link", "ln -sfn REPO TT/l && cp x TT/l/a.txt", dirty},
		{"gnu name behind a wrapper", "command gln -s REPO TT/l && cp x TT/l/a.txt", dirty},
		{"link by its own name", "ln -s REPO /tmp && cp x /tmp/clone/a.txt", dirty},
		{"link into -t", "ln -s -t /tmp REPO && cp x /tmp/clone/a.txt", dirty},
		{"hard link", "ln REPO/a.txt TT/h && cp x TT/h", dirty},
		{"link to a file", "ln -s REPO/a.txt TT/h && : > TT/h", dirty},
		{"moved file", "mv REPO/a.txt TT/m && cp x TT/m", dirty},
		{"moved file deleted", "mv REPO/a.txt TT/m; unlink TT/m", dirty},
		{"moved file into a new folder", "mkdir -p TT && mv REPO/a.txt TT && cp x TT/a.txt", dirty},
		{"copy into the folder of a moved file", "mkdir TT; mv REPO/a.txt TT/; cp /srcs/a.txt TT/", dirty},
		{"glob copy into that folder", "mkdir TT; mv REPO/a.txt TT/; cp /srcs/*.txt TT/", dirty},
		{"fed copy into that folder", "mkdir TT; mv REPO/a.txt TT/; find /srcs | xargs cp -t TT", dirty},
		{"copy into its mktemp folder", `D=$(mktemp -d); mv REPO/a.txt "$D"; cp /srcs/a.txt "$D"`, dirty},
		{"moved untracked file", "mv REPO/new.txt TT/m && cp x TT/m", "new.txt"},
		{"relative names", "cd /tmp && ln -s REPO belt-none && cp x belt-none/a.txt", dirty},
		{"relative link target", "ln -s ..REPO /tmp/belt-none && cp x /tmp/belt-none/a.txt", dirty},
		{"cd through the link", "ln -s REPO TT/l && cd TT/l && cp x a.txt", dirty},
		{"copy into the link", "ln -s REPO TT/l && cp /srcs/a.txt TT/l", dirty},
		{"move into the link", "ln -s REPO TT/l && mv /srcs/a.txt TT/l", dirty},
		{"redirect", "ln -s REPO TT/l && : > TT/l/a.txt", dirty},
		{"glob below the link", "ln -s REPO TT/l && rm TT/l/a*.txt", dirty},
		{"glob over the link", "ln -s REPO TT/l && rm TT/*/a.txt", dirty},
		{"find", "ln -s REPO TT/l && find TT/l/ -name a.txt -delete", dirty},
		{"link to a link", "ln -s REPO TT/a && ln -s TT/a TT/b && cp x TT/b/a.txt", dirty},
		{"moved link", "ln -s REPO TT/a && mv TT/a TT/b && cp x TT/b/a.txt", dirty},
		{"link below a link", "ln -s TT/w TT/l && ln -s REPO TT/w/d && cp x TT/l/d/a.txt", dirty},
		{"dot dot after the link", "ln -s REPO/d TT/l && cp x TT/l/../a.txt", dirty},
		{"other spelling", "ln -s REPO /tmp/belt-none && cp x /tmp/../tmp/belt-none/a.txt", dirty},
		{"other case", "ln -s REPO TT/l && cp x TT/L/a.txt", dirty},
		{"in a script", "bash -c 'ln -s REPO TT/l' && cp x TT/l/a.txt", dirty},
		{"mktemp folder", `D=$(mktemp -d /tmp/x.XXXXXX); ln -s REPO "$D/l"; cp x "$D/l/a.txt"`, dirty},
		{"mktemp folder in TMPDIR", `D=$(mktemp -d); mv REPO/a.txt "$D"; cp x "$D/a.txt"`, dirty},
		{"mktemp folder redirect", `D=$(mktemp -d); ln -s REPO "$D/l"; : > "$D/l/a.txt"`, dirty},
		{"unread source", `ln -s "$SRC" TT/l && cp x TT/l/a.txt`, unread},
		{"unread source into a folder", `mv "$SRC" TT/l/ && cp x TT/l/a.txt`, unread},
		{"glob source", "mv REPO/*.txt TT/l/ && cp x TT/l/a.txt", dirty},
		{"glob source deleted with its folder", "mv REPO/*.txt TT/l/ && find TT/l -delete", "work tree"},
		{"relative glob source", "cd REPO && mv *.txt TT/l/ && cp x TT/l/a.txt", dirty},
		{"linked glob source", "ln -s REPO/*.txt TT/l/ && cp x TT/l/a.txt", dirty},
		{"glob source under another name", "mv REPO/a*.txt TT/l && cp x TT/l", unread},
		{"glob in the source's folder", "mv REPO/*/a.txt REPO/*/*.txt TT/l/ && cp x TT/l/b.txt", unread},
		{"glob source with an expansion", `mv REPO/*"$X" TT/l/ && cp x TT/l/a.txt`, unread},
		{
			"glob over a link in a mktemp folder",
			`D=$(mktemp -d); ln -s REPO "$D/l"; mv "$D"/* TT/d/; cp x TT/d/l/a.txt`, dirty,
		},
		{"fed source", "find REPO -name a.txt | xargs -I{} mv {} TT/l/; cp x TT/l/a.txt", unread},
		{"loop source", `for r in REPO; do ln -s "$r" TT/l; done; cp x TT/l/a.txt`, unread},
		{"link that leads to itself", "ln -s TT/a/b TT/a && cp x TT/a/a.txt", unread},

		{"plain variable", `S=/tmp/x; cp a "$S/b"`, ""},
		{"link inside temp", "ln -s /tmp/a /tmp/b && cp x /tmp/b/f", ""},
		{"relative link inside temp", "cd /tmp && ln -s a b && cp x b/f", ""},
		{"move inside temp", "mv /tmp/a /tmp/b && cp x /tmp/b/f", ""},
		{
			"glob move inside a mktemp folder",
			`D=$(mktemp -d /tmp/x.XXXXXX); mkdir "$D/s" && mv "$D"/t/*.go "$D/s/" && unlink "$D"/s/a_test.go`, "",
		},
		{"glob move inside temp", "mv /tmp/a/*.go /tmp/b/ && cp x /tmp/b/f.go", ""},
		{"committed file", "ln -s REPO TT/l && cp x TT/l/b.txt", ""},
		{"missing file", "ln -s REPO TT/l && cp x TT/l/none", ""},
		{"moved committed file", "mv REPO/b.txt TT/m && cp x TT/m", ""},
		{"beside the link", "ln -s REPO TT/l && cp x TT/k/a.txt", ""},
		{"longer name", "ln -s REPO TT/l && cp x TT/link/a.txt", ""},
		{"beside the moved file", "mv REPO/a.txt TT/d/ && cp x TT/d/f", ""},
		{"glob copy elsewhere", "ln -s REPO TT/l; cp /srcs/b*.txt REPO/", ""},
		{"other copy into its folder", "mv REPO/a.txt TT/d/ && cp /srcs/b.txt TT/d/", ""},
		{"other copy into its mktemp folder", `D=$(mktemp -d); mv REPO/a.txt "$D"; cp /srcs/b.txt "$D"`, ""},
		{"beside an unread source", `mv "$SRC" TT/d/ && cp x TT/f`, ""},
		{"the link itself", "ln -s REPO TT/l && unlink TT/l", ""},
		{"link made again", "ln -sfn REPO TT/l && ln -sfn REPO TT/l", ""},
		{"link made after", "cp x TT/l/a.txt && ln -s REPO TT/l", ""},
		{"link in a mktemp folder left alone", `D=$(mktemp -d); ln -s REPO "$D/l"; cp x "$D/f"`, ""},
	})
}

// TestFileDiscardPlantedByExpansion covers a plant whose source or
// destination the shell expands, and a write whose path it expands.
func TestFileDiscardPlantedByExpansion(t *testing.T) {
	const dirty, unread = "a.txt", "belt cannot tell where"
	runTempRows(t, []tempRow{
		{"brace source", "mv REPO/{a,new}.txt TT/m/; cp x TT/m/new.txt", "new.txt"},
		{"brace source, no slash", "mkdir -p TT/m && mv REPO/{a,new}.txt TT/m && cp x TT/m/new.txt", "new.txt"},
		{"brace source into a mktemp folder", `D=$(mktemp -d); mv REPO/{a,new}.txt "$D"; cp x "$D/new.txt"`, "new.txt"},
		{"brace folder and file", "ln -s REPO/../{clone,origin} TT/m/; cp x TT/m/clone/a.txt", dirty},
		{"brace over folders", "ln -s {REPO,/srcs} TT/m/; cp x TT/m/clone/a.txt", unread},
		{"brace with a slash in it", "mv REPO/{d/a,b}.txt TT/m/; cp x TT/m/a.txt", unread},
		{"brace range", "mv REPO/{a..c}.txt TT/m/; cp x TT/m/a.txt", dirty},
		{"brace in a brace", "mv REPO/{a,{b,new}}.txt TT/m/; cp x TT/m/new.txt", "new.txt"},
		{"brace range to one name", "mv REPO/{a..a}.txt TT/m; cp x TT/m", unread},
		{"brace copy into the folder", "mv REPO/a.txt TT/m/; cp /srcs/{a,b}.txt TT/m/", dirty},
		{"glob path in a mktemp folder", `D=$(mktemp -d); ln -s REPO "$D/l"; cp x "$D"/*/a.txt`, dirty},
		{"glob folder in a mktemp folder", `D=$(mktemp -d); ln -s REPO "$D/l"; cp /srcs/a.txt "$D"/*`, dirty},
		{"glob below the link", `D=$(mktemp -d); ln -s REPO "$D/l"; cp x "$D"/l/a*.txt`, "belt cannot tell which path"},
		{"glob destination", "ln -s REPO TT/m/*; cp x TT/m/clone/a.txt", unread},
		{"brace destination", "ln -s REPO /tmp/{l,}; cp x /tmp/l/a.txt", unread},
		{"brace name destination", "ln -s REPO TT/{l,k}; cp x TT/l/a.txt", unread},
		{"relative glob destination", "cd /tmp && ln -s REPO *; cp x /tmp/clone/a.txt", unread},
		{"variable destination", `ln -s REPO TT/m/"$N"; cp x TT/m/l/a.txt`, unread},
		{"glob destination in a mktemp folder", `D=$(mktemp -d); ln -s REPO "$D"/s*; cp x "$D/s/a.txt"`, unread},
		{"glob -t destination", "ln -s -t TT/m/* REPO; cp x TT/m/s/clone/a.txt", unread},
		{"planted temp source to a glob", "ln -s REPO TT/a; ln -s TT/a TT/m/*; cp x TT/m/a/a.txt", unread},
		{"temp folder with a plant to a glob", "ln -s REPO TT/a/l; ln -s TT/a TT/m/*; cp x TT/m/a/l/a.txt", unread},
		{"mktemp file from a tree", `T=$(mktemp); mv REPO/a.txt "$T"; cp y "$T"`, dirty},
		{
			"mktemp folder with a link moved",
			`T=$(mktemp -d); ln -s REPO "$T/l"; mv "$T" TT/o; cp x TT/o/l/a.txt`, dirty,
		},
		{
			"mktemp folder with a link moved into a folder",
			`T=$(mktemp -d); ln -s REPO "$T/l"; mv "$T" TT/o/; : > TT/o/tmp.x/l/a.txt`, dirty,
		},

		{"beside a brace source", "mv REPO/{a,new}.txt TT/m/; cp x TT/m/other.txt", ""},
		{"committed file of a brace source", "mv REPO/{a,b}.txt TT/m/; cp x TT/m/b.txt", ""},
		{"brace source inside temp", "mv /tmp/s/{a,b}.go TT/m/; cp x TT/m/a.go", ""},
		{"quoted brace", `mv REPO/"{a,new}.txt" TT/m/; cp x TT/m/new.txt`, ""},
		{"glob path beside the link", `D=$(mktemp -d); ln -s REPO "$D/l"; cp x "$D"/k*/a.txt`, ""},
		{"glob path, no plant", `D=$(mktemp -d); cp x "$D"/*/a.txt`, ""},
		{"outside the glob destination's folder", "ln -s REPO TT/m/*; cp x TT/k/a.txt", ""},
		{"temp source to a glob", "ln -s /tmp/belt-none/f.go TT/m/*; cp x TT/m/s/f.go", ""},
		{"temp glob source to a glob", "ln -s /tmp/belt-none/*.go TT/m/*/; cp x TT/m/s/f.go", ""},
		{"mktemp file moved", `T=$(mktemp); mv "$T" TT/out.json; cp y TT/out.json`, ""},
		{"mktemp file moved into a folder", `T=$(mktemp); mv "$T" TT/d/; cp y TT/d/out.json`, ""},
		{"mktemp folder linked", `T=$(mktemp -d); ln -s "$T" TT/l; cp y TT/l/f`, ""},
	})
}

// TestFileDiscardMktempVarSettled covers when file-discard counts a variable
// set from mktemp as the path mktemp made: nothing else in the command sets
// it, and it is used where the step that sets it surely ran before, in that
// shell or one it starts.
func TestFileDiscardMktempVarSettled(t *testing.T) {
	const unread = "belt cannot tell which path"
	const set = `S=$(mktemp -d /tmp/x.XXXXXX)`
	const use = `cp x "$S/a.txt"`
	runTempRows(t, []tempRow{
		{"if that may not run", "S=REPO; if false; then " + set + "; fi; " + use, unread},
		{"else", "S=REPO; if true; then :; else " + set + "; fi; " + use, unread},
		{"if condition", "S=REPO; if " + set + "; then :; fi; " + use, unread},
		{"while", "S=REPO; while false; do " + set + "; done; " + use, unread},
		{"for", "S=REPO; for i in; do " + set + "; done; " + use, unread},
		{"case", "S=REPO; case a in b) " + set + ";; esac; " + use, unread},
		{"function not called", "S=REPO; f() { " + set + "; }; " + use, unread},
		{"function on more lines", "S=REPO\nf() {\n:\n" + set + "\n}\n" + use, unread},
		{"group after &&", "S=REPO; false && { " + set + "; }; " + use, unread},
		{"after &&", "S=REPO; false && " + set + "; " + use, unread},
		{"after ||", "S=REPO; true || " + set + "; " + use, unread},
		{"in a pipeline", "S=REPO; " + set + " | true; " + use, unread},
		{"background", "S=REPO; " + set + " & " + use, unread},
		{"subshell", "S=REPO; (" + set + "); " + use, unread},
		{"set twice", set + "; S=REPO; " + use, unread},
		{"set again later in a loop", set + "; for i in 1 2; do " + use + "; S=REPO; done", unread},
		{"set in a function", set + "; f() { S=REPO; }; f; " + use, unread},
		{"set by a loop", set + "; for S in REPO; do " + use + "; done", unread},
		{"set by read", set + "; read -r S < f; " + use, unread},
		{"set by declare", set + "; declare S=REPO; " + use, unread},
		{"set by a quoted export", set + `; export "S=REPO"; ` + use, unread},
		{"set by printf -v", set + "; printf -v S %s REPO; " + use, unread},
		{"set by a name glued to read -a", set + "; read -raS < f; " + use, unread},
		{"set by a name glued to printf -v", set + "; printf -vS %s REPO; " + use, unread},
		{"set by ::=", set + "; : ${S::=REPO}; " + use, unread},
		{"set by a quoted :=", set + `; : "${S:=REPO}"; ` + use, unread},
		{"set by =", set + "; echo ${S=REPO}; " + use, unread},
		{"unset", set + "; unset S; " + use, unread},
		{"unset -v among others", set + "; unset -v A S; " + use, unread},
		{"set in eval", set + "; eval S=REPO; " + use, unread},
		// One assignment, but S may come from the environment.
		{"once in an if", "if true; then " + set + "; fi; " + use, unread},
		{"once after &&", "true && " + set + "; " + use, unread},
		{"once in a background list", set + " && true & " + use, unread},
		{"once in a subshell", "(" + set + "); " + use, unread},
		{"once in a script", "bash -c '" + set + "'; " + use, unread},
		{"once in a heredoc script", "bash <<'E'\n" + set + "\nE\n" + use, unread},
		{"once in a group belt cannot match", "repeat 0 {\n:\n" + set + "\n}\n" + use, unread},
		{"redirect", "if true; then " + set + `; fi; : > "$S/a.txt"`, unread},
		{"delete", "if true; then " + set + `; fi; unlink "$S"`, unread},
		{"after && and a comment", "false && # note\n" + set + "\n" + use, unread},
		{"past the && list", "true && " + set + " && true\n" + use, unread},
		{"past the || of the && list", "true && " + set + " && true || " + use, unread},
		{"past an && list with a group", "true && " + set + " && { true; }; " + use, unread},
		{"after || and before &&", "true || " + set + " && " + use, unread},
		{"in the pipeline of an && list", "true && " + set + " | true && " + use, unread},
		{"past a background && list", "true && " + set + " && true & " + use, unread},
		{"next branch", "if false; then " + set + "; elif true; then " + use + "; fi", unread},
		{"else branch", "if false; then " + set + "; else " + use + "; fi", unread},
		{"past an inner if", "for i in 1 2; do if false; then " + set + "; fi; " + use + "; done", unread},
		{"past its loop", "for i in 1 2; do " + set + "; done; " + use, unread},
		{"past its group", "true && { " + set + "; }; " + use, unread},
		{"conditional in a loop", "for i in 1 2; do true && " + set + "; " + use + "; done", unread},
		{"next case arm", "case a in b) " + set + ";; a) " + use + ";; esac", unread},
		{"in the background in a loop", "for i in 1 2; do " + set + " && true & " + use + "; done", unread},
		{"set to another path in the && list", "true && " + set + " && S=REPO && " + use, unread},
		{"set to another path in a loop", "for i in 1 2; do " + set + "; S=REPO; " + use + "; done", unread},
		{"set from another mktemp and a path", set + "; " + set + "; S=REPO; " + use, unread},
		{"zsh loop with no do", "true && " + set + " && for i in 1; true; " + use, unread},
		{"literal in the background", `S=/tmp/x & cp x "$S/a.txt"`, unread},
		{"literal in a background list", `S=/tmp/x && true & cp x "$S/a.txt"`, unread},

		{"set once", set + "; " + use, ""},
		{"used after &&", set + " && " + use, ""},
		{"used in its && list", "cd / && " + set + " && echo a && " + use, ""},
		{"used in a pipeline of its && list", "cd / && " + set + " && echo a | tee b && " + use, ""},
		{"used past a pipe of its && list", "cd / && " + set + " && echo x | xargs -I{} cp {} \"$S/a.txt\"", ""},
		{"used past a group of its && list", "cd / && " + set + " && { echo a; echo b; } && " + use, ""},
		{"used in a group of its && list", "cd / && " + set + " && { echo a; " + use + "; }", ""},
		{"used in a subshell of its && list", "cd / && " + set + " && (cd /tmp; " + use + ")", ""},
		{"used past a comment of its && list", "cd / && " + set + " && # note\n" + use, ""},
		{"used in its background && list", "cd / && " + set + " && " + use + " &", ""},
		{"used past an exit", set + " || exit 1; " + use, ""},
		{"set and used in an if", "if true; then " + set + "; echo a; " + use + "; fi", ""},
		{"set and used in an else", "if true; then :; else " + set + "; " + use + "; fi", ""},
		{"set and used in a loop", "for i in 1 2; do " + set + "; echo a; " + use + "; done", ""},
		{"set and used in a group", "{ " + set + "; " + use + "; } | tee b", ""},
		{"set and used in a function", "f() {\n" + set + "\n" + use + "\n}\nf", ""},
		{"used in an inner if", "for i in 1 2; do " + set + "; if true; then " + use + "; fi; done", ""},
		{"set and used in a case arm", "case a in a) " + set + " && " + use + ";; esac", ""},
		{"set twice from the same mktemp", set + "; " + use + "; " + set + "; " + use, ""},
		{
			"script run twice",
			"cat > /tmp/belt-none.sh <<'E'\n" + set + "\n" + use + "\nE\n" +
				"bash /tmp/belt-none.sh; bash /tmp/belt-none.sh", "",
		},
		{"after other steps", "cd /\necho a && echo b\n" + set + "\n" + use, ""},
		{"after a closed if", "if true; then :; fi; " + set + "; " + use, ""},
		{"used in an if", set + "; if true; then " + use + "; fi", ""},
		{"used in a loop", set + "; for i in 1 2; do " + use + "; done", ""},
		{"used in a subshell", set + "; (" + use + ")", ""},
		{"used in a function", set + "; f() { " + use + "; }; f", ""},
		{"exported", "export " + set + "; " + use, ""},
		{"exported after", set + "; export S; " + use, ""},
		{"printed", set + `; echo "S=$S"; ` + use, ""},
		{"unset after", set + "; " + use + "; unset S", ""},
		{"unset and set again", set + "; unset S; " + set + "; " + use, ""},
		{"another unset", set + "; unset R; " + use, ""},
		{"read by a default", set + "; echo ${S:-REPO} ${R:=S}; " + use, ""},
		{"another name glued to read -a", set + "; read -raR < f; printf -vR x; " + use, ""},
		{"named to a command", set + "; make S=x; " + use, ""},
		{"set and used in a script", "bash -c '" + set + "; " + use + "'", ""},
		{"set and used in a heredoc script", "bash <<'E'\n" + set + "\n(" + use + ")\nE", ""},
		{"background step after", set + "; true & " + use, ""},
		{"literal then a background step", `S=/tmp/x; true & cp x "$S/a.txt"`, ""},
	})
}
