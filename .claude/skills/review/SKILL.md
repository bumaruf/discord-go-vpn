---
name: review
description: Independent two-axis review (standards and spec) of a branch before its PR opens, run by fresh sub-agents. Stage 5 of docs/process.md; mandatory before every PR.
---

Two-axis review of the changes since a fixed point (default: `origin/main`):

- **Standards**: does the code follow this repo's rules?
- **Spec**: does it do what the ticket and spec asked, and is it proven by tests?

The reviewers must not be the context that wrote the code: run both as **parallel sub-agents with fresh context**, then aggregate.

## 1. Pin the fixed point

The diff is `git diff --merge-base <fixed-point>` plus untracked files; the commits are `git log <fixed-point>..HEAD --oneline`. Confirm the ref resolves and the diff is not empty before starting the sub-agents.

## 2. Find the spec

`Closes #n` in the PR or commits, then that ticket's spec issue. Without one, the PR description's plan is the spec; if there is none, the Spec axis reports "no spec".

## 3. Standards sources

`AGENTS.md` (above all **Decisions**), `panel/AGENTS.md` when `panel/` changed, `docs/glossary.md`, `docs/legacy.md`, and the smell baseline below. A documented rule overrides the baseline; each smell is a judgement call, never a hard violation. Skip what gofmt, vet, golangci-lint, eslint and prettier enforce.

Smell baseline (Fowler, *Refactoring* ch. 3): Mysterious Name, Duplicated Code, Feature Envy, Data Clumps, Primitive Obsession, Repeated Switches, Shotgun Surgery, Divergent Change, Speculative Generality, Message Chains, Middle Man, Refused Bequest.

Repo-specific checks the Standards reviewer always makes:

- English in code, Brazilian Portuguese for people; user-facing errors through `errtext.Translate`.
- A rename keeps the old name working and lands in `docs/legacy.md`.
- A wire change updates `testdata/contracts/` and both sides.
- A `_linux.go`/`_windows.go` called from untagged code has an `_other.go` stub.
- Comments only where necessary.

## 4. Sub-agents, in parallel

**Standards** gets the diff commands, the commit list, the sources above with the baseline pasted in, and: "Report per file/hunk (a) each violation of a documented rule, citing file and rule, and (b) each baseline smell, quoting the hunk. Hard violations apart from judgement calls. Under 400 words."

**Spec** gets the diff commands, the commit list, the spec and ticket, and: "Report (a) requirements missing or partial; (b) behaviour not asked for; (c) requirements that look implemented but wrong; (d) acceptance criteria and agreed seams with no test that would fail if they broke, and whether the end-to-end check ran. Quote the spec for each. Under 400 words."

## 5. Aggregate

Keep both reports under `## Standards` and `## Spec`, unmerged and unranked, with one summary line: findings per axis and the worst within each. Fix the hard findings and the missing tests before opening the PR, then post the reports as its first comment, ending with the repo's comment footer, listing the judgement calls you chose not to act on, with why. A review of a PR that is already open goes straight into a comment.
