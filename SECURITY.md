# Security

belt runs as a hook inside coding-agent sessions on your own machine. It
reads each tool call and denies the risky ones before they run. These count
as security issues:

- A guard that is on lets through a plain form of a command its docs say it
  denies.
- A broken belt config lets calls run instead of denying them.
- An allow answers for a call its docs leave to the permission prompt.
- A repository belt looks at switches a guard off, or makes belt run a
  command that repository names.
- The pi package lets a call run when belt is missing or fails.
- belt sends session data to a place its docs and your config don't name.

belt is a guardrail against habit, not a sandbox. It reads commands without
running a full shell, so a command written to hide from it can get past. Two
things are normal bugs, so open a public issue for them: a form the docs list
as out of reach, and a guard that fails open where its docs say it does.

## Reporting a vulnerability

Use GitHub's private vulnerability reporting: open the Security tab of this
repository and choose "Report a vulnerability". That keeps the details out of
the public issue list until a fix has shipped.

Include the output of `belt version -o json`, the tool call, and the part of
your belt config it depends on. Leave private names out of the report.

## What to expect

This is a one-person project. Reports get an acknowledgement within a week.
Fixes ship as a normal release, with a line in `CHANGELOG.md`.

## Supported versions

Only the latest release gets fixes. Releases are tagged `vX.Y.Z`.
