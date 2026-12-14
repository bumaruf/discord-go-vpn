---
name: implement
description: Build one ticket (or a small agreed plan) test-first and deliver it as a reviewed pull request. Stage 4 of docs/process.md; use for any code change in this repo.
---

Build the work described by the ticket. Do not reopen the plan: if the ticket is wrong or ambiguous, stop and ask.

1. **Read** the ticket and its spec (`gh api repos/bumaruf/discord-go-vpn/issues/<n>`) and state the ticket's title. If there is no ticket, restate the agreed plan in the PR description instead; anything bigger than one small PR needs `to-spec` and `to-tickets` first.
2. **Branch** from the latest `main`; one ticket, one branch, one PR.
3. **Build with `tdd`** at the agreed seams, one red → green slice at a time. Run single test packages as you go (`go test ./internal/<pkg> -run <Test>`, the panel's `npm test -- <file>`).
4. **Run the checks** once at the end: `make test`, `make lint`, and the panel's scripts when `panel/` changed. After changing `android/`, `cmd/govpn-app` or `server/Dockerfile`, also run `make android`, `make app` or a `docker build`, or say in the PR that it is unchecked.
5. **Run the end-to-end check** the ticket names (`make e2e`; where it cannot reach the change yet, write the manual check instead) and keep its output for the PR.
6. **Commit** as `type(scope): description`.
7. **Review** with the `review` skill on the local branch, before the PR exists, and commit the fixes. CI then runs on code that already passed the review instead of running again for its fixes.
8. **Merge the latest `main`** (`git fetch origin main && git merge origin/main`) and run steps 4 and 5 again on the merged tree, where anything changed. CI tests the PR merged with `main`, so a branch that passes only on its own `main` fails there. Repeat this before every later push.
9. **Open the PR.** Its description says, in Portuguese: what changed, `Closes #<ticket>`, the tests added (seam and what they catch), the commands run with their results, the end-to-end output, and the manual check to do (or done) on the preview. Post the review as its first comment and tick the ticket's acceptance criteria that are met.

The PR is not ready while any check is red, the review has open hard findings, or the end-to-end check has not run.
