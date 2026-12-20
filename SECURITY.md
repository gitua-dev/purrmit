# Security

purrmit reads files that other people wrote: settings of AI apps, skills, plugins, packages
and repositories you ask it to check. A file made to attack it is in scope.

## What counts as a vulnerability

- A file, extension, package or link that makes purrmit run code, start a program or install
  anything it was not asked to.
- purrmit writing, moving or deleting anything outside the change you confirmed, or a change
  it cannot undo from its history.
- purrmit sending anything over the network without your yes, or sending more than the
  package names and links it says it looks up.
- A secret from your settings shown on screen, in `--json` output or in a file purrmit writes.
  The one exception is the copy purrmit keeps to undo a change (in its own data folder, readable
  by your account alone, deleted as the README says): it holds the entry as it was, keys
  included. A copy readable by others, or kept longer than that, is in scope.
- Terminal output that a crafted file can use to move the cursor, rewrite earlier lines, change
  the window title or hide text.
- A known way to hide something from the checks (for example text a person cannot see, or a
  launch command written so purrmit reads it as harmless).

A check that misses a technique purrmit does not claim to catch is a feature request; open an
issue for it.

## How to report

Use GitHub's private reporting: **Security → Report a vulnerability** on
[gitua-dev/purrmit](https://github.com/gitua-dev/purrmit/security/advisories/new). Please do
not open a public issue for it.

Include the purrmit version (`purrmit --version`), your system, and the smallest file or link
that shows the problem. Leave real tokens and personal paths out of samples.

You will get an answer within a week. Fixes go into the next release, and the advisory names
you unless you ask otherwise.

## Supported versions

Only the latest release gets fixes.
