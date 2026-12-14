---
name: to-tickets
description: Break a spec into tracer-bullet tickets (GitHub issues) with their blocking edges, each small enough for one pull request. Stage 3 of docs/process.md.
---

Break the spec into **tickets**: tracer-bullet vertical slices, each declaring the tickets that **block** it.

1. Read the spec issue in full, comments included.
2. Look for prefactoring that makes the change easy; it comes first, as its own ticket.
3. Draft vertical slices:
   - each cuts a narrow but complete path through every layer it needs (provisiond, wire shape, client, panel, tests);
   - each is verifiable on its own and becomes **one small pull request**;
   - each fits one fresh context window.
   A wide refactor is the exception: expand (new form beside the old, `docs/legacy.md`), migrate in batches, contract later.
4. Show the owner a numbered list: title, blocked by, what it delivers. Ask whether the granularity and the edges are right; iterate until approved.
5. Publish one issue per ticket, blockers first, in Brazilian Portuguese, with the label `ready-for-agent` (`-f 'labels[]=ready-for-agent'`), linking the spec:

```
## Spec
#<n>

## O que construir
The end-to-end behaviour, from the user's point of view.

## Critérios de aceite
- [ ] ...
- [ ] Teste no seam combinado
- [ ] Checagem de ponta a ponta: ...

## Bloqueado por
#<n>, or "Nada".
```

Work the **frontier**: tickets whose blockers are all closed. Do not edit the spec issue.
