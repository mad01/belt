package guard

import (
	"testing"

	"github.com/mad01/belt/v3/internal/config"
)

// TestFileDiscardUnsettledCd covers a relative path after one cd that may
// have failed, run from a folder that holds nothing at risk: it passes when
// the path is safe there and in the folder the cd names, and a second folder
// the shell may be in keeps the denial.
func TestFileDiscardUnsettledCd(t *testing.T) {
	const unsure = "the cd before it may not have run"
	runTempRows(t, []tempRow{
		{"committed file after ;", "cd REPO; cp x b.txt", ""},
		{"committed file after a newline", "cd REPO\nrm b.txt", ""},
		{"past the cd's && list", "cd REPO && ls; rm -f b.txt", ""},
		{"past a pipe in the list", "cd REPO && ls | head -3; rm -f b.txt", ""},
		{"after ||", "cd REPO && ls || echo no; : > b.txt", ""},
		{"a cd at the end of a list", "true && cd REPO; rm b.txt", ""},
		{"in a subshell of the folder", "cd REPO; (rm b.txt)", ""},
		{"in a loop of the folder", "cd REPO; for i in 1 2; do rm -f b.txt; done", ""},
		{"named through $PWD", `cd REPO; rm "$PWD/b.txt"`, ""},
		{"after a cd that leaves on failure", "cd /tmp || exit 1; cd REPO; rm b.txt", ""},
		{"before a cd that leaves on failure", "cd REPO; rm b.txt; cd TT || exit 1; rm none", ""},
		{"in a list of its own", "(cd TT && ls); cd REPO; rm b.txt", ""},

		{"dirty in the new folder", "cd REPO; rm a.txt", unsure},
		{"dirty past the list", "cd REPO && ls; cp x a.txt", unsure},
		{"dirty in the list, clean past it", "cd REPO && rm a.txt; rm b.txt", unsure},
		{"two cds that may fail", "cd REPO; cd TT; rm b.txt", "b.txt"},
		{"two cds with a write between", "cd REPO; rm b.txt; cd TT && ls; rm b.txt", unsure},
		{"a cd below the first one", "cd REPO; ls; cd sub && rm none; rm b.txt", unsure},
		{"a cd in the list", "cd REPO && cd /tmp; rm b.txt", "which path"},
		{"cd -", "cd REPO; ls; cd -; rm b.txt", "which path"},
		{"a cd to a variable", `cd "$X"; rm b.txt`, "which path"},
		{"a cd to a substitution", `cd "$(git rev-parse --show-toplevel)"; rm b.txt`, "which path"},
		{"a cd to a glob", "cd REP*; rm b.txt", "which path"},
		{"a cd after ||", "false || cd REPO; rm b.txt", "which path"},
		{"a cd in the background", "cd REPO & rm b.txt; rm b.txt", "which path"},
		{"pushd", "pushd REPO; rm b.txt", unsure},
		{"popd after it", "cd REPO; popd; rm b.txt", "which path"},
		{"a cd in a loop", "for i in 1 2; do ls; cd REPO; done; rm b.txt", unsure},
		{"a cd in an if", "if true; then ls; cd REPO; fi; rm b.txt", unsure},
		{"a cd in a group", "{ ls; cd REPO; }; rm b.txt", unsure},
		{"a cd in a function", "f() { ls; cd REPO; }; rm b.txt", unsure},
		{"a cd that leaves on failure in an if", "if ls; then ls; cd TT || exit 1; fi; cd REPO; rm b.txt", unsure},
		{"a cd in a subshell", "(cd REPO; rm b.txt)", unsure},
		{"a function that runs after the cd", "f() { rm a.txt; }; cd REPO; f; rm b.txt", unsure},
		{"a cd in an eval", `cd REPO; eval "cd /tmp"; rm b.txt`, "which path"},
		{"text belt cannot read", "cd REPO; rm b.txt\necho 'open", unsure},
	})
}

// TestFileDiscardUnseenMove covers a command that may move the shell where
// the walk does not see it, next to one cd that may have failed. The shell
// may then delete in a third folder, so the denial stands.
func TestFileDiscardUnseenMove(t *testing.T) {
	const unsure = "the cd before it may not have run"
	runTempRows(t, []tempRow{
		{"a sourced file", "cd /tmp; . /tmp/go.sh; rm a.txt", unsure},
		{"source", "cd /tmp; source /tmp/go.sh; rm a.txt", unsure},
		{"a sourced file after a test", "cd /tmp; [ 1 ] && . /tmp/go.sh; rm a.txt", unsure},
		{"a sourced file behind a wrapper", "cd /tmp; command . /tmp/go.sh; rm a.txt", unsure},
		{"a sourced file behind an assignment", "cd /tmp; X=1 . /tmp/go.sh; rm a.txt", unsure},
		{"a sourced file as a condition", "cd /tmp; if . /tmp/go.sh; then ls; fi; rm a.txt", unsure},
		{"a sourced file in a group", "cd /tmp; { . /tmp/go.sh; }; rm a.txt", unsure},
		{"a sourced file in the subshell of the delete", "cd /tmp; (. /tmp/go.sh; rm a.txt)", unsure},
		{"a sourced file past a group arm", "cd /tmp || { echo no; exit 1; }; . /tmp/go.sh; rm a.txt", unsure},
		{"a sourced file past a list", "true && cd /tmp || exit 1; . /tmp/go.sh; rm a.txt", "which path"},
		{"a cd in a case arm", "cd /tmp; case x in (x) cd REPO;; esac; rm a.txt", unsure},
		{"a sourced file in a case arm", "cd /tmp; case x in (x) . /tmp/go.sh;; esac; rm a.txt", unsure},
		{"repeat", "cd /tmp; repeat 1 cd REPO; rm a.txt", unsure},
		{"repeat with braces", "cd /tmp; repeat 1 { cd REPO }; rm a.txt", unsure},
		{"repeat of a sourced file", "cd /tmp; repeat 1 . /tmp/go.sh; rm a.txt", unsure},
		{"repeat of ..", "cd /tmp; repeat 1 ..; rm a.txt", unsure},
		{"a short for", "cd /tmp; for i (1) cd REPO; rm a.txt", unsure},
		{"a short if", "cd /tmp; if [[ 1 ]] cd REPO; rm a.txt", unsure},
		{"a short if of a sourced file", "cd /tmp; if [[ 1 ]] . /tmp/go.sh; rm a.txt", unsure},
		{"an always block", "cd /tmp; { ls } always { cd REPO }; rm a.txt", unsure},
		{"a short pushd", "cd /tmp; repeat 1 pushd REPO; rm a.txt", unsure},
		{"an alias before the cd", "alias x='cd REPO'\ncd /tmp; x; rm a.txt", unsure},
		{"an alias after the cd", "cd /tmp\nalias x='cd REPO'\nx; rm a.txt", unsure},
		{"a write of the alias table", "cd /tmp; aliases[x]='cd REPO'\nx; rm a.txt", unsure},
		{"an eval of a file", `cd /tmp; eval "$(cat /tmp/go.sh)"; rm a.txt`, unsure},
		{"an eval of a variable", `cd /tmp; eval "$X"; rm a.txt`, unsure},
		{"a trap", "cd /tmp; trap 'cd REPO' DEBUG; ls; rm a.txt", unsure},
		{"autocd", "cd /tmp; setopt AUTO_CD; REPO; rm a.txt", unsure},
		{"autocd by set -o", "cd /tmp; set -o autocd; REPO; rm a.txt", unsure},
		{"a command only the shell can name", "cd /tmp; $X REPO; rm a.txt", unsure},
		{"a command a substitution names", "cd /tmp; $(echo cd) REPO; rm a.txt", unsure},
		{"a substitution that runs in the shell", "cd /tmp; echo ${ cd REPO; }; rm a.txt", unsure},
		{"eval of a cd", `cd /tmp; eval "cd REPO"; rm a.txt`, "which path"},
		{"a quoted cd", `cd /tmp; "cd" REPO; rm a.txt`, unsure},
		{"an escaped cd", `cd /tmp; \cd REPO; rm a.txt`, unsure},
		{"command cd", "cd /tmp; command cd REPO; rm a.txt", "which path"},
		{"builtin cd", "cd /tmp; builtin cd REPO; rm a.txt", unsure},
		{"a cd a variable names", "cd /tmp; X=cd; $X REPO; rm a.txt", unsure},
		{"until cd", "cd /tmp; until cd REPO; do :; done; rm a.txt", "which path"},

		{"a plain command", "cd /tmp; ls; rm a.txt", ""},
		{"a build", "cd /tmp; go test ./... | tail -3; rm a.txt", ""},
		{"a dot as an argument", "cd /tmp; grep -rn foo .; ls ..; rm a.txt", ""},
		{"a mover's name as an argument", "cd /tmp; mytool eval source trap; rm a.txt", ""},
		{"a program in a folder a variable names", "cd /tmp; $X/bin/mytool; rm a.txt", ""},
		{"a cd in a subshell", "cd /tmp; (cd REPO && ls); rm a.txt", ""},
		{"an if and a loop", "cd /tmp; if ls; then for i in 1 2; do ls; done; fi; rm a.txt", ""},
		{"a move only named in text", "cd /tmp; echo 'cd REPO; . go.sh' # source x\nrm a.txt", ""},
	})
}

// TestFileDiscardRenamedCdTarget covers a cd whose target a command in front
// of it may have made from work that is there already. The disk belt reads
// shows nothing at the target, so only the denial for the unsettled cd keeps
// the work. REPO-l is a path next to REPO, outside any temp folder.
func TestFileDiscardRenamedCdTarget(t *testing.T) {
	const unsure = "the cd before it may not have run"
	runTempRows(t, []tempRow{
		{"a link", "ln -s REPO REPO-l; cd REPO-l; rm a.txt", unsure},
		{"a link, past the cd's list", "ln -s REPO REPO-l; cd REPO-l && ls; cp b.txt a.txt", unsure},
		{"a moved folder", "mv REPO REPO-l; cd REPO-l; rm a.txt", unsure},
		{"a link over a folder that is there", "ln -sfn REPO REPO/d; cd REPO/d; rm a.txt", unsure},
		{"a link in a subshell", "(ln -s REPO REPO-l); cd REPO-l; rm a.txt", unsure},
		{"a link in a -c script", "bash -c 'ln -s REPO REPO-l'; cd REPO-l; rm a.txt", unsure},
		{"a link xargs makes", "echo REPO-l | xargs ln -s REPO; cd REPO-l; rm a.txt", unsure},
		{"a copy that keeps links", "cp -a REPO-k REPO-l; cd REPO-l; rm a.txt", unsure},
		{"a script", "./setup.sh; cd REPO-l; rm a.txt", unsure},
		{"a link, then a group arm", "ln -s REPO REPO-l; cd REPO-l || { echo no; exit 1; }; rm a.txt", unsure},
		{"a link past the cd, then a second cd", "cd /tmp; ln -s REPO REPO-l; cd REPO-l || exit 1; rm a.txt", unsure},
		{"the same in a subshell", "cd /tmp; (ln -s REPO REPO-l; cd REPO-l || exit 1; rm a.txt)", unsure},
		{"another home", "HOME=REPO; cd; rm a.txt", unsure},
		{"another home, exported", "export HOME=REPO; cd ~/; rm a.txt", unsure},

		{"a new folder", "mkdir -p TT; cd TT; rm a.txt", ""},
		{"a new folder in a test", "[ -d TT ] || mkdir TT; cd TT && ls; rm a.txt", ""},
		{"assignments and a set", "set -e; X=1; export Y=2; cd TT; rm a.txt", ""},
		{"a read and a delete", "git status; ls; rm -f TT/x; cd TT; rm a.txt", ""},
		{"a build past the cd", "cd TT; make; rm a.txt", ""},
	})
}

// TestFileDiscardUnsettledCdFromWork is TestFileDiscardUnsettledCd run from
// a clone with work no commit holds, where a cd that fails leaves the shell.
func TestFileDiscardUnsettledCdFromWork(t *testing.T) {
	unsure := []string{"the cd before it may not have run"}
	work := func(r discardRepos) { r.local(map[string]string{"a.txt": "mine\n", "new.txt": "n\n"}) }
	runRepoRows(t, []repoRow{
		{"committed here, missing there", work, "cd /tmp; rm b.txt", nil},
		{"missing in both", work, "cd /tmp; rm belt-none", nil},
		{"missing in both, past the list", work, "cd /tmp && ls; cp x belt-none", nil},

		{"dirty here", work, "cd /tmp; rm a.txt", unsure},
		{"dirty here, into a missing folder", work, "cd /tmp/belt-none; rm a.txt", unsure},
		{"dirty here, past the list", work, "cd /tmp && ls; cp x a.txt", unsure},
		{"dirty here, after ||", work, "cd /tmp || rm a.txt", unsure},
		{"dirty here, past an || that goes on", work, "cd /tmp || true; rm a.txt", unsure},
		{"dirty here, past || :", work, "cd /tmp || :; rm a.txt", unsure},
		{"dirty here, past || echo", work, "cd /tmp || echo no; rm a.txt", unsure},
		{"untracked here", work, "cd /tmp; rm new.txt", unsure},
		{"a tree here", work, "cd /tmp; rm -rf *", unsure},
		{"dirty here, in a subshell", work, "cd /tmp; (rm a.txt)", unsure},
		{"dirty here, through $PWD", work, `cd /tmp; rm "$PWD/a.txt"`, []string{"$PWD/a.txt"}},
		{"a list in the background", work, "cd /tmp && ls & rm a.txt", unsure},
	})
}

// TestGitDiscardUnsettledCd covers a git discard after one cd that may have
// failed, run in /session: it passes when the tree is clean there and in the
// folder the cd names, and any other folder the shell may be in keeps the
// denial.
func TestGitDiscardUnsettledCd(t *testing.T) {
	runFolderRows(t, []folderRow{
		{"clean in both", "/session", "ls && cd /clean; git reset --hard", false},
		{"clean in both, past the list", "/session", "ls && cd /clean && ls; git clean -fd", false},
		{"clean in both, in a subshell", "/session", "ls && cd /clean; (git clean -fd)", false},
		{"clean below it", "/session", "ls && cd /clean; git -C sub clean -fd", false},

		{"dirty before the cd", "/dirty", "ls && cd /clean; git reset --hard", true},
		{"dirty after the cd", "/session", "ls && cd /dirty; git reset --hard", true},
		{"dirty after the cd, past the list", "/session", "ls && cd /dirty && ls; git clean -fd", true},
		{"dirty in the list", "/session", "ls && cd /dirty && git clean -fd; git clean -fd", true},
		{"dirty below the new folder", "/", "ls && cd /up; git -C dirty clean -fd", true},
		{"dirty below the old folder", "/up", "ls && cd /clean; git -C dirty clean -fd", true},
		{"no repository before the cd", "/broken", "ls && cd /clean; git reset --hard", true},
		{"no repository after the cd", "/session", "ls && cd /broken; git reset --hard", true},
		{"two cds that may fail", "/session", "ls && cd /clean; ls && cd /b; git reset --hard", true},
		{"a second cd by name", "/session", "ls && cd /clean; ls; cd sub; git reset --hard", true},
		{"a cd in a loop", "/session", "for i in 1; do ls && cd /clean; done; git reset --hard", true},
		{"a cd in a function", "/session", "f() { ls && cd /clean; }; f; git reset --hard", true},
		{"pushd", "/session", "ls && pushd /clean; git reset --hard", true},
		{"a cd to a variable", "/session", `ls && cd "$X"; git reset --hard`, true},
		{"the tree changed first", "/session", "ls && cd /clean; cp x y; git reset --hard", true},
		{"an unknown folder in a script", "/session", "ls && cd /clean; (cd sub; git reset --hard)", true},
	})
}

// folderRow is one git discard judged in a cwd of the runFolderRows fixture.
type folderRow struct {
	name, cwd, command string
	deny               bool
}

// runFolderRows checks each row with git-discard, where /dirty and /up/dirty
// hold uncommitted work, /broken is no repository and any other folder is a
// clean one.
func runFolderRows(t *testing.T, rows []folderRow) {
	t.Helper()
	for _, tt := range rows {
		t.Run(tt.name, func(t *testing.T) {
			var warned []string
			g := newDiscardGuard(config.Config{}, discardFixture{
				dirty:  map[string]bool{"/dirty": true, "/up/dirty": true},
				broken: map[string]bool{"/broken": true},
			}, &warned)
			d := g.Check(Input{Event: EventBash, Command: tt.command, Cwd: tt.cwd})
			if (d != nil) != tt.deny {
				t.Errorf("Check(%q) in %s = %v, want deny %v", tt.command, tt.cwd, d, tt.deny)
			}
		})
	}
}

// TestGitDiscardExitArm covers a git discard after a cd whose || arm leaves
// the shell when it fails: only the folder the cd names counts, so a dirty
// folder in front of it does not deny. An arm that may run on keeps the
// folder in front.
func TestGitDiscardExitArm(t *testing.T) {
	runFolderRows(t, []folderRow{
		{"exit with a status", "/dirty", "cd /clean || exit 1; git reset --hard", false},
		{"exit alone", "/dirty", "cd /clean || exit\ngit clean -fd", false},
		{"a cd at the end of a list", "/dirty", "ls && cd /clean || exit 1; git reset --hard", false},
		{"a group that prints and exits", "/dirty", "cd /clean || { echo no; exit 1; }; git reset --hard", false},
		{"a group over lines", "/dirty", "cd /clean || {\n  printf 'no\\n' >&2 # why\n  exit 1\n}\ngit reset --hard", false},
		{"a group that exits alone", "/dirty", "cd /clean || { exit 1; }; git reset --hard", false},
		{"a list and a group", "/dirty", "ls && cd /clean || { echo no; exit 1; }; git reset --hard", false},
		{"an exit for another command", "/clean", "ls /nope || exit 1; git reset --hard", false},
		{"return, clean in both", "/session", "cd /clean || return 1; git reset --hard", false},
		{"a group that returns, clean in both", "/session", "cd /clean || { echo no; return 1; }; git reset --hard", false},

		{"exit, dirty after the cd", "/session", "cd /dirty || exit 1; git reset --hard", true},
		{"a group, dirty after the cd", "/session", "cd /dirty || { echo no; exit 1; }; git reset --hard", true},
		{"a cd in a list, dirty after the cd", "/session", "ls && cd /dirty || exit 1; git reset --hard", true},
		{"return runs on in bash", "/dirty", "cd /clean || return 1; git reset --hard", true},
		{"a group that returns", "/dirty", "cd /clean || { echo no; return 1; }; git reset --hard", true},
		{"true runs on", "/dirty", "ls && cd /clean || true; git reset --hard", true},
		{": runs on", "/dirty", "ls && cd /clean || :; git reset --hard", true},
		{"echo runs on", "/dirty", "ls && cd /clean || echo no; git reset --hard", true},
		{"a group with no exit", "/dirty", "ls && cd /clean || { echo no; }; git reset --hard", true},
		{"an exit in a subshell", "/dirty", "ls && cd /clean || (echo no; exit 1); git reset --hard", true},
		{"a group in a pipe", "/dirty", "ls && cd /clean || { echo no; exit 1; } | cat; git reset --hard", true},
		{"a group in the background", "/dirty", "ls && cd /clean || { echo no; exit 1; } & git reset --hard", true},
		{"a redirection on the group", "/dirty", "ls && cd /clean || { echo no; exit 1; } > /nope/x; git reset --hard", true},
		{"an exit after &&", "/dirty", "ls && cd /clean || { echo no && exit 1; }; git reset --hard", true},
		{"an exit after && and a comment", "/dirty", "ls && cd /clean || { echo no &&\n# why\nexit 1; }; git reset --hard", true},
		{"an exit in a pipe", "/dirty", "ls && cd /clean || { echo no; exit 1 | cat; }; git reset --hard", true},
		{"an exit in an if", "/dirty", "ls && cd /clean || { if ls; then exit 1; fi; }; git reset --hard", true},
		{"a write before the exit", "/dirty", "cd /clean || { cp x y; exit 1; }; git reset --hard", true},
		{"a write into the group", "/clean", "cd /clean || { echo no > f; exit 1; }; git reset --hard", true},
		{"|| of another command", "/dirty", "ls && cd /clean && ls || exit 1; git reset --hard", true},
		{"after an unsettled cd", "/up", "cd /clean; cd dirty || exit 1; git reset --hard", true},
		{"after an unsettled cd, in a list", "/up", "cd /clean; ls && cd dirty || exit 1; git reset --hard", true},
		{"in an if that may not run", "/dirty", "if ls; then ls && cd /clean || exit 1; fi; git reset --hard", true},
		{"a group in an if", "/dirty", "if ls; then ls && cd /clean || { exit 1; }; fi; git reset --hard", true},
		{"the tree changed first", "/session", "cd /clean || exit 1; cp x y; git reset --hard", true},
		{"a trap an exit runs", "/session", "trap 'cp x y' EXIT; cd /clean || exit 1; git reset --hard", true},
	})
}

// TestForkPlacesCdAfterList pins who learns the folder of a cd at the end of
// a list that leaves the shell on failure: a walk with a cdFork does, and any
// other reader finds it unknown, as before.
func TestForkPlacesCdAfterList(t *testing.T) {
	const command = "ls && cd /clean || exit 1; git status"
	for _, tt := range []struct {
		name, want string
		fork       *cdFork
	}{
		{"any reader", "", nil},
		{"a discard guard's second look", "/clean", &cdFork{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := "unset"
			newDiscardWalk(command, "/session").forked(tt.fork).walk(func(s walkStep) {
				if s.tokens[0] == "git" {
					dir = s.dir
				}
			})
			if dir != tt.want {
				t.Errorf("git in %q runs in %q, want %q", command, dir, tt.want)
			}
		})
	}
}

// TestFileDiscardExitArm is TestGitDiscardExitArm for a relative path, run
// from a clone with work no commit holds.
func TestFileDiscardExitArm(t *testing.T) {
	unsure := []string{"the cd before it may not have run"}
	work := func(r discardRepos) { r.local(map[string]string{"a.txt": "mine\n", "new.txt": "n\n"}) }
	runRepoRows(t, []repoRow{
		{"a group that prints and exits", work, "cd /tmp || { echo no; exit 1; }; rm belt-none a.txt", nil},
		{"a group over lines", work, "cd /tmp || {\n  echo no >&2\n  exit 1\n}\nrm a.txt", nil},
		{"a cd at the end of a list", work, "true && cd /tmp || exit 1; rm a.txt", nil},
		{"and back", work, "cd /tmp || { echo no; exit 1; }; cd - || exit 1; rm a.txt", []string{"which path"}},

		{"return runs on in bash", work, "cd /tmp || return 1; rm a.txt", unsure},
		{"a group that returns", work, "cd /tmp || { echo no; return 1; }; rm a.txt", unsure},
		{"a group with no exit", work, "cd /tmp || { echo no; }; rm a.txt", unsure},
		{"an exit in a subshell", work, "cd /tmp || (echo no; exit 1); rm a.txt", unsure},
		{"a group in a pipe", work, "cd /tmp || { echo no; exit 1; } | cat; rm a.txt", unsure},
		{"a write in the arm", work, "cd /tmp || { rm a.txt; exit 1; }; rm belt-none", unsure},
		{"a group in an if", work, "if ls; then cd /tmp || { exit 1; }; fi; rm a.txt", []string{"which path"}},
		{"a group in a function", work, "f() { cd /tmp || { exit 1; }; }; rm a.txt", []string{"no commit has"}},
	})
}

// TestFileDiscardRedefinedExit covers a cd whose || arm runs an exit the
// command gave another meaning: the shell may run on in the folder in front
// of the cd, which holds work.
func TestFileDiscardRedefinedExit(t *testing.T) {
	unsure := []string{"the cd before it may not have run"}
	work := func(r discardRepos) { r.local(map[string]string{"a.txt": "mine\n"}) }
	runRepoRows(t, []repoRow{
		{"a function, a group", work, "exit() { :; }; cd /tmp || { exit 1; }; rm a.txt", unsure},
		{"a function, an exit alone", work, "exit() { :; }; cd /tmp || exit 1; rm a.txt", unsure},
		{"the function keyword", work, "function exit { :; }; cd /tmp || exit 1; rm a.txt", unsure},
		{"a brace on the next line", work, "exit()\n{ :; }\ncd /tmp || exit 1; rm a.txt", unsure},
		{"a function named return", work, "return() { :; }; cd /tmp || { exit 1; }; rm a.txt", unsure},
		{"an alias, a group", work, "alias exit=:\ncd /tmp || { exit 1; }; rm a.txt", unsure},
		{"an alias, an exit alone", work, "alias exit=:\ncd /tmp || exit 1; rm a.txt", unsure},
		{"an exit in a subshell", work, "exit() { :; }; (cd /tmp || exit 1; rm a.txt)", unsure},

		{"a function that exits", work, "die() { echo no; exit 1; }; cd /tmp || exit 1; rm a.txt", nil},
		{"a function that only exits", work, "die() { exit 1; }; cd /tmp || exit 1; rm a.txt", nil},
		{"another alias", work, "alias x=exit\ncd /tmp || exit 1; rm a.txt", nil},
	})
}
