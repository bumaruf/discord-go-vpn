# Agent skills

The development sequence in `docs/process.md` runs through these skills. Adapted from
[mattpocock/skills](https://github.com/mattpocock/skills) (MIT, see `LICENSE-mattpocock-skills`):
the issue tracker is this repo's GitHub Issues, the glossary is `docs/glossary.md`, decisions are
the **Decisions** in `AGENTS.md`, and every change ends in a reviewed pull request.

| Stage | Skill |
|---|---|
| 1. Sharpen the plan | `grill` |
| 2. Spec | `to-spec` |
| 3. Tickets | `to-tickets` |
| 4. Build, test-first | `implement` (drives `tdd`) |
| 5. Review, before the PR | `review` |
| 6. End to end, with `main` merged in | `make e2e` |
| 7–9. Merge, block on the preview, production | `deploy.yml`, by hand |
| Bugs | `diagnose` |
