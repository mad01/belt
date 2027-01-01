package guard

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/mad01/belt/v3/internal/config"
)

const (
	// widenPayloads holds the commands the reviews of the heredoc rules
	// tried, one Go string a line.
	widenPayloads = "testdata/widen_payloads.txt"
	// widenVerdicts holds, per guard and half of the corpus, what the build
	// named on its first line decided (readFrozenVerdicts has the format).
	widenVerdicts = "testdata/widen_frozen.txt"
)

// recordWiden makes TestNoWiderThanBase write widenVerdicts in place of
// reading it. Use it in a checkout of a released commit alone, never in one
// with a change to a guard: a build that records its own verdicts is compared
// with itself. From the root of the repo, with BASE the commit to record:
//
//	git worktree add --detach /tmp/belt-base BASE
//	cp internal/guard/widen*_test.go /tmp/belt-base/internal/guard/
//	cp internal/guard/testdata/widen_payloads.txt /tmp/belt-base/internal/guard/testdata/
//	(cd /tmp/belt-base && go test ./internal/guard -run TestNoWiderThanBase -record-widen)
//	cp /tmp/belt-base/internal/guard/testdata/widen_frozen.txt internal/guard/testdata/
//	git worktree remove --force /tmp/belt-base
var recordWiden = flag.Bool("record-widen", false, "record the verdicts of this build")

// widenCase is one guard's judgement of one command.
type widenCase struct{ guard, command string }

// widenAllowed are the cases the recorded build denied and letting through is
// the intended change, each with the reason.
var widenAllowed = map[widenCase]string{}

// TestNoWiderThanBase is the safety net for a change to how the guards read a
// command: no guard lets a command of the corpus through that the recorded
// build denied. A command it denies now and allowed then is no failure here.
// Each guard runs on its own, in a repository with changes no commit holds.
func TestNoWiderThanBase(t *testing.T) {
	groups := []struct {
		name     string
		commands []string
	}{
		{"payloads", readPayloads(t)},
		{"generated", widenGenerated()},
	}
	repo := widenRepo(t)
	var record strings.Builder
	fmt.Fprintf(&record, "# What each Bash guard decided on the corpus of TestNoWiderThanBase\n"+
		"# (widen_test.go), which says how to record it. Recorded from commit %s.\n", headCommit())
	frozen := frozenFile{}
	if !*recordWiden {
		frozen = readFrozenVerdicts(t, widenVerdicts)
	}
	for _, id := range widenGuards() {
		for _, group := range groups {
			name, print := id+"/"+group.name, frozenPrint(group.commands)
			now := widenDenies(id, repo, group.commands)
			if *recordWiden {
				fmt.Fprintf(&record, "group %s %d %s %s\n", name, len(now), print, encodeRuns(now))
				continue
			}
			if got := frozen.prints[name]; got != print {
				t.Fatalf("group %s was recorded for other commands (fingerprint %s, now %s): "+
					"record it again from the released build", name, got, print)
			}
			denied := 0
			for i, old := range frozen.groups[name] {
				c := widenCase{id, group.commands[i]}
				if old {
					denied++
				}
				if old && !now[i] && widenAllowed[c] == "" {
					t.Errorf("%s lets through what the recorded build denied: %q", id, c.command)
				}
			}
			t.Logf("%s: %d commands, %d denied by the recorded build", name, len(now), denied)
			if group.name == "generated" && denied == 0 {
				t.Errorf(
					"the recorded build denied nothing in %s, so the group tests nothing",
					name,
				)
			}
		}
	}
	if *recordWiden {
		if err := os.WriteFile(widenVerdicts, []byte(record.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// widenGuards are the ids of the built-in guards that read a Bash call.
func widenGuards() []string {
	var ids []string
	for _, g := range All(config.Config{}) {
		if g.Event() == EventBash {
			ids = append(ids, g.ID())
		}
	}
	return ids
}

// widenConfig turns on the guard id alone, with a rule for it to deny by.
func widenConfig(id string) config.Config {
	off := false
	cfg := config.Config{
		Guards:      map[string]config.Toggle{},
		ClaudeDeny:  []string{"kubectl delete *"},
		Names:       config.InternalNames{BlockedWords: []string{"acmecorp"}},
		GitIdentity: []config.GitIdentity{{Email: "other@example.com"}},
	}
	// The two rules cover the whole day together.
	for _, hours := range []string{"00:00-12:00", "12:00-00:00"} {
		cfg.CommitGuards = append(cfg.CommitGuards, config.CommitGuard{
			Repos: []string{"github.com/acme/*"}, BlockHours: hours, Mode: "hard",
			BlockDays: []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"},
		})
	}
	for _, other := range widenGuards() {
		if other != id {
			cfg.Guards[other] = config.Toggle{Enabled: &off}
		}
	}
	if id == MainCheckoutID {
		cfg.Guards[id] = config.Toggle{Mode: config.ModeDeny}
	}
	return cfg
}

// widenDenies says for each command whether the guard id denies it from dir.
func widenDenies(id, dir string, commands []string) []bool {
	cfg := widenConfig(id)
	denies := make([]bool, len(commands))
	next := make(chan int)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range next {
				in := Input{Event: EventBash, Command: commands[i], Cwd: dir}
				denies[i] = Run(in, cfg) != nil
			}
		})
	}
	for i := range commands {
		next <- i
	}
	close(next)
	wg.Wait()
	return denies
}

// widenRepo makes the repository the corpus runs in: on main, its origin on a
// code host, two tracked files changed and one file untracked. The variables
// the corpus names are unset, and the home directory is empty. A stub stands in
// for toss-bin, since rm-temp passes everything where it is not installed.
func widenRepo(t *testing.T) string {
	r := newDiscardRepos(t)
	t.Setenv("HOME", t.TempDir())
	bin := t.TempDir()
	stub := filepath.Join(bin, TossBin)
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, name := range []string{"CDPATH", "CMD", "D", "F", "G", "N", "O", "Q", "S", "T", "TOOL", "X", "Y", "Z"} {
		t.Setenv(name, "") // restores the value when the test ends
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	r.local(map[string]string{
		"sub/s.txt": "s\n", "CLAUDE.md": "c\n", "LICENSE": "l\n", "internal/x.go": "package x\n",
	})
	r.git(r.clone, "add", "-A")
	r.git(r.clone, "commit", "-q", "-m", "more")
	r.git(r.clone, "push", "-q", "origin", "main")
	r.git(r.clone, "remote", "set-url", "origin", "https://github.com/acme/app.git")
	r.git(r.clone, "config", "user.email", "t@example.com")
	r.local(map[string]string{
		"a.txt": "mine\n", "sub/s.txt": "mine\n", "CLAUDE.md": "mine\n", "untracked.txt": "mine\n",
	})
	return r.clone
}

// readPayloads reads widenPayloads.
func readPayloads(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(widenPayloads))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for i, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		command, err := strconv.Unquote(line)
		if err != nil {
			t.Fatalf("%s:%d: %v", widenPayloads, i+1, err)
		}
		out = append(out, command)
	}
	return out
}

// encodeRuns is the inverse of decodeRuns.
func encodeRuns(denies []bool) string {
	var runs []string
	for at, deny := 0, false; at < len(denies); deny = !deny {
		from := at
		for at < len(denies) && denies[at] == deny {
			at++
		}
		runs = append(runs, strconv.Itoa(at-from))
	}
	return strings.Join(runs, " ")
}

// headCommit names the commit the verdicts are recorded from.
func headCommit() string {
	out, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}
