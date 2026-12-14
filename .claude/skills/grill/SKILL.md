---
name: grill
description: Interview the owner relentlessly about a plan or design until every decision is settled, checking terms against docs/glossary.md. Stage 1 of docs/process.md; use before writing a spec.
---

Interview the owner until you reach a shared understanding. Map the plan as a **design tree**: every decision branches into the decisions that hang off it.

Work the tree in **rounds**. The **frontier** is every decision whose prerequisites are already settled. Ask the whole frontier in one round: number each question and give your recommended answer, worded so "yes" accepts it. Then wait for the answers, recompute the frontier and ask the next round. A question that depends on another one still open belongs to a later round.

Facts are your job, never the owner's: look them up in the code, the READMEs, `server/README.md` → *Referência*, `panel/README.md`. Decisions are the owner's: put each to them and wait.

While you grill:

- **Challenge terms against `docs/glossary.md`.** When a word conflicts with or is missing from it, say so and propose the canonical English name; a new term becomes a new row there, agreed with the owner.
- **Cross-reference the code.** When the owner states how something works and the code disagrees, surface it.
- **Probe with concrete scenarios**: a lease that expires mid-call, the Windows service under SYSTEM, a phone with only Discord's tunnel, Atlas down, a token pasted into a console.
- **Name the seams to test** (see the `tdd` skill) and the end-to-end check that will prove it works.

Done when the frontier is empty and the owner confirms the shared understanding. Then go to `to-spec`.
