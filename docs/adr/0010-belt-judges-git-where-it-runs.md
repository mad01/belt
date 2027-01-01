# ADR-0010: belt judges each git command in the directory it runs in, and never guesses a directory only a shell can resolve

Moved from thismoon [ADR-0058](https://github.com/mad01/thismoon/blob/main/docs/adr/0058-belt-judges-git-where-it-runs.md) when belt left that repo.

**Date:** 2026-12-08
**Status:** Accepted, amended twice on 2026-12-28 and once on 2027-01-01

**Scope:** `internal/guard`: the directory walk in `gitutil.go`
(`gitCommandsAt`, `walkSegments`, `resolveDir`) and the guards that read
it, plus the commit-policy and lint-policy hints in
`internal/hint`. Recorded from the code on 2026-12-08; the
decision is older.

## Context

A belt hook gets the command text and the session cwd. A command often
runs git somewhere else: `cd <repo> && git push`, or `git -C <path> commit`.
Judged in the session cwd, such a command is judged in the wrong repo:

- git-push-main allowed `cd <other-repo> && git push origin main` when the
  session cwd was a repo the guard exempts.
- In a loom session the session cwd is the main checkout on main, and the
  commit runs in a linked worktree on a feature branch. commit-policy read
  the branch in the session cwd, so every worktree commit drew "landed on
  main". commit-guard and git-identity had the same gap.

A `git -C` target was also kept as written. `git -C ~/repo push` named a
path git never sees, so a push to a `direct_main_repos` entry was denied
with `~/repo` and allowed with the absolute path.

belt reads the command without running a shell, and some targets only a
shell can resolve: `cd -`, a CDPATH search, a substitution, a variable.
For those, belt can guess a directory or call it unknown. Guessing the
session cwd is the bug above.

git-push-main began tracking `cd` on 2026-09-08. The commit guards and
hints moved to the same walk, and `git -C` targets gained home expansion,
on 2026-10-02 (thismoon #182). Other alternatives were not recorded.

## Decision

- One walk places every git call in a command (`gitCommandsAt`, built on
  `walkSegments`). It starts in the session cwd, follows each `cd`, `pushd`
  and `popd`, and resolves a `git -C` target against the directory it has
  reached.
- A leading `~`, `$HOME` or `${HOME}` in a `cd` or `git -C` target expands
  the way the shell would, so each spelling names the same directory as the
  absolute path. A variable the command sets once to a literal path, or to
  a path built only from variables set that way earlier, with nothing that
  could change it, is substituted first. For the two discard guards that is
  nothing before the use (amendment below).
- A target only a shell can resolve leaves the directory unknown (`""`).
  So does a `cd` that may not have run (the two discard guards read one such
  `cd` both ways, second amendment below), and a `--git-dir`, `--work-tree`
  or `GIT_DIR` that points git at another repository.
- Nothing fills an unknown directory with a guess. The session cwd is not
  used, and `gitloc.Output` returns `""` for an empty directory without
  running git in belt's own process directory.
- Each reader decides what unknown means:
  - commit-guard and git-identity fail open, as they do for any repo they
    cannot resolve.
  - commit-policy and lint-policy stay quiet.
  - publish-internal-names resolves no repo there, so it scans nothing for
    that git call.
  - git-push-main fails closed. It denies the push, unless its refspecs
    name a non-default branch outright and it sweeps no other branch.
  - git-discard counts the directory as dirty.

## Consequences

- A commit that reaches its repo only through a shell construct gets no
  check from the commit guards and no advice from the hints.
- git-push-main denies such a push. Its message asks for an absolute path,
  `~` or `$HOME` in a plain `cd` or `git -C`, or a variable set to one of
  those.
- A shell form the walk misreads places a git call in a directory the shell
  does not run it in, and that is a way past git-push-main. The tests pin
  the known forms row by row (`shellDirGaps` and `unvouchedVarCommands` in
  `gitutil_test.go`).
- A new reader of the walk chooses its own meaning for unknown, and does not
  fall back to the session cwd.
- What would make the decision worth revisiting was not recorded.

## Amendment (2026-12-28)

The discard guards, git-discard and file-discard, deny a path they cannot
read. One loop, `$?` or `$(...)` anywhere in a command left every variable
in it unread, so `S=/tmp/x; cp a "$S/b"; for f in *; do ...; done` was
denied for the copy.

- **Decision.** These two guards resolve the longest leading part of the
  command that passes every check above, cut after a `;` or newline outside
  quotes (`resolveLiteralPrefix`). The rest stays as written and is judged as
  before.
- **Why it holds.** The shell runs that part before the rest, so nothing
  after the cut changes what a variable held in it. The part has balanced
  quotes and no group, reserved word or heredoc, so nothing is open at the
  cut.
- **Text that can set no variable does not end the part** (`maskInert`). That
  is a comment, a heredoc with a quoted delimiter, a `set` with only `-e`,
  `-u`, `-x` and `-o pipefail`, and a `printf` that prints only text. An
  `export` of plain assignments counts as the assignments.
- **No new pass.** A resolved path meets the rules a written-out path meets.
  An unread one still denies.
- **Every other reader keeps the whole-command rule.** git-push-main fails
  closed on an unknown directory, and a push rarely shares a command with a
  loop.

A command whose variable hid a script or a missing folder can now deny,
since the guard reads what the written-out path would have shown it.

## Second amendment (2026-12-28)

A `cd` that may not have run left the directory unknown, so the discard
guards denied `cd x; cp new.md notes.md`, though the shell can only be in two
folders. Three reads are added. The aim for each is to pass a command only
when the same command, with every write naming its real folder and path,
passes already. The gaps at the end list where that does not hold.

- **One `cd` that may have failed is judged both ways** (`passesBothWays`,
  `cdFork`). When the usual reading denies, the guard reads the command as if
  the `cd` ran, and again as if it failed and the shell was back in the
  folder it came from at the end of the `cd`'s own `&&` list. Both readings
  must pass. The walk that tracks the folder does both, so there is no second
  tracker.
- **Why only one, and only at the top level.** Two such `cd`s leave up to
  four folders, and one in a loop, a group or a function may run any number
  of times. A `pushd` and a second `cd` that may fail void the two readings,
  and the usual denial then stands. So do a `cd` below the top level, one to a
  target belt cannot read or from a folder it does not know, and text the
  reader cannot follow.
- **A step that may move the shell unseen voids them too** (`movesUnseen`).
  The readings hold only while the shell can be in no third folder. Such a
  step counts wherever it stands in the command, a subshell included:
  - a function definition or an `alias`, and a write of zsh's tables of them;
  - a command that runs text or a file in this shell: `.`, `source`, `eval`,
    `trap`, `emulate`, `autoload`, `mapfile`, `readarray`, `${ cmd; }`;
  - the shell option `autocd`, which makes a folder name a `cd`;
  - a `cd`, `chdir`, `pushd` or `popd` the walk did not follow, as in zsh's
    `repeat 1 cd x` and `if [[ 1 ]] cd x`, or `case x in (x) cd x;; esac`;
  - a command name only the shell knows (`$X dir`), unless it holds a `/`.

  An unknown program is no such step. It runs in a process of its own, and
  counting it would void the readings for every `make` and `go test`.
- **So does a step in front of the `cd` that may change what its target
  names** (`keepsNames`). After `ln -s ~/repo l; cd l` the shell is in
  `~/repo`, while the disk belt reads shows no `l`, and so nothing to lose.
  The list of steps that keep every name is closed: an assignment to any
  variable but `HOME`, an `export` of such, a plain `set`, `mkdir`, `touch`,
  `chmod`, `rm`, `rmdir`, `test`, `true`, `false`, `pwd`, `date`, `sleep`,
  `which`, `exit`, `return`, and commands that only read. Any other step in
  front of the `cd` voids the readings, a build or a `git clone` included.
- **A `cd` whose `||` arm leaves the shell ran** (`exitArm`). `|| exit [N]`
  counted before, for every reader of the walk. Two more forms count only when
  a discard guard judges a denied command again. One is an `|| { echo ...;
  exit [N]; }` at the top level. The other is either arm after a `cd` at the
  end of an `&&` list (`mkdir -p x && cd x || exit 1`). What voids the two
  readings voids these as well. Given to every reader, the folder of a `cd` in a list made
  git-push-main read scripts it had passed over, and deny them.
- **A function or an alias named `exit` ends that** (`redefinesExit`). With
  one in the command no arm counts, `|| exit [N]` included.
- **A `return` is no such arm.** Outside a function bash prints an error and
  runs on in the old folder, while zsh leaves. So `cd x || return 1` takes the
  two readings.
- **An `exit` or a `return` changes no file** (`leavesShell`), so it voids no
  clean-tree pass or proof when the folder of the discard is sure.
- **Text a command only writes to a file is no command** (`maskWriter`). With
  one quoted heredoc into `cat` or `tee`, and around it only commands that
  run no file, the two discard guards leave the body out. The list of those
  commands is closed, since any other may run the file. The third amendment
  says when the guards read the body all the same.

These gaps stay open:

- A `mkdir` in front of the `cd` makes a folder the disk does not show yet,
  so a `..` path through it reads as a missing file. `mkdir -p nn; cd nn; rm
  ../a.txt` passes, as it does with `&&`.
- `printf -v HOME dir` in front of a bare `cd` is read as a command that only
  reads, so the `cd` is judged in the old home.
- A command word built by a brace or a glob (`{cd,dir}`) is not seen as a
  step that may move the shell.

- A function or an alias from the shell's startup files may move the shell
  (`z dir`). It is not in the command, so belt cannot see it.
- An `ln` or `mv` after the `cd` is read as in `cd x && ...`. file-discard
  follows what they make in a temp or cache folder only. So `cd x; mv
  ~/repo/a.txt .; rm a.txt` passes, as it does with `&&`.

## Third amendment (2027-01-01)

The discard guards deny a command that writes a note with the words of a
discard in it, when a `git add` or another unlisted step stands beside the
write. Two wider rules were built for that and dropped, and so was a first way
to close the heredoc gap they brought to light. What is left only adds
denials: every call the guards denied before this amendment is denied still.

- **Decision: a heredoc whose end belt cannot place denies the whole call**
  (`UnsureHeredoc`, `heredocend.go`), as `belt[heredoc]`. Every Bash guard
  reads past a body with one lexer. Where the shell ends the body at an earlier
  line than the lexer does, the commands in between read as text. Three
  spellings of a delimiter are refused: a quote and an expansion in one word
  (`<<$'EOF'`, `<<"$END"`), a `$` in front of a double quote (`<<$"EOF"`), and
  under `<<-` one that starts with a tab. The lexer itself does not change, and
  the check comes after every guard, so a guard denies what it did before, for
  its own reason. It runs while a built-in Bash guard that can deny is on, one
  in soft or hint mode not counted.
- **Decision: written text is data until something may run it**
  (`judgeWritten`). The second amendment's rule stays as it was: one quoted
  heredoc into `cat` or `tee`, beside commands of the closed list. A discard
  guard judges the call without the body first. When belt is in doubt, it
  judges the call with the body too, and either denial counts. These are the
  doubts:
  - The path goes through a folder whose name ends in `.git`, or an unquoted
    glob or brace list in it may make it such a path (`pathDoubt`).
  - The command holds a NUL, which bash drops.
  - A step beside the write may run the file (`mayRunFile`). It has a word
    that may be `--pre` or `--hostname-bin` for `rg`, `-v` for `printf`, or an
    option for a shell with `-n`. Or it holds code in a number `printf` works
    out, or in the index of a variable. A glob counts only when such an option
    may match it: `*.md` does for `rg`, `src/*.go` does not.
- **Decision: a test holds the guards to the build before this amendment**
  (`TestNoWiderThanBase`). It keeps what each Bash guard decided on a fixed set
  of commands and fails when one that was denied passes. A change that means to
  let a command through names it in `widenAllowed`, with the reason.

**Rejected: a program named by a variable is not git when belt knows its
value.** `"$S" --in x` in a loop denies, since `$S` may be git. The rule let it
pass when the value named another program. A shell by another name was enough to
get round it (`/bin/Bash`), and so was any program with an option that runs a
command. The program stays git, and the denial says to write its path out.

**Rejected: written text is data beside a longer list of steps.** The rule let
git, `gh`, assignments and loops stand beside the write. Reviews found ways for
the same call to run the file after all. The shell did it in `$((X))`,
`${X@P}` and `[[ ... -eq 0 ]]`, which run a `$(...)` held in a value. Programs
did it through an `rg --pre` built by a substitution, and through a hook that
`git log --output` wrote. A list of safe commands cannot be proven complete, so
it does not grow.

**Rejected: the lexer stops at a delimiter it is unsure of.** Each guard then
went on with its reader for text it cannot parse (`walkUnread`), which sees
less: not what feeds a shell or an interpreter, and not what a redirection
empties. So calls that were denied before passed, such as `> a.txt; cat > n.md
<<$'EOF' ...`. A refusal has to deny the call, never hand it to a weaker
reader.

These gaps stay open. A path through a symlink or a variable may still lead
into `.git`. An alias or PATH may make `grep` or `cat` another program, and a
variable set by an earlier call may hold `--pre` for `rg $X foo`. And only the
command is checked for an unsure heredoc, not a script file a guard opens.
