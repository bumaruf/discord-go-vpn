---
name: to-spec
description: Turn the settled plan into a spec published as a GitHub issue, with the test seams and the end-to-end check agreed. Stage 2 of docs/process.md.
---

Synthesize what was settled (usually by `grill`) into a spec. Do not interview again; if a decision is missing, go back to `grill`.

1. Read the code the change touches. Use the names in `docs/glossary.md` and respect the **Decisions** in `AGENTS.md`.
2. Sketch the **seams** the feature will be tested at. Prefer existing seams and the highest one possible; the fewer, the better. Name the **end-to-end check**: what `make e2e` (or the preview smoke) will exercise to prove a person can use it. Confirm both with the owner.
3. Publish the spec as a GitHub issue (`gh api repos/bumaruf/discord-go-vpn/issues -f title=... -f body=... -f 'labels[]=spec'`; GitHub creates a missing label), in Brazilian Portuguese because people read it.

Spec template (headings may be in Portuguese):

```
## Problema
From the user's point of view.

## Solução
From the user's point of view.

## Histórias
A long numbered list: "Como <ator>, quero <recurso>, para <benefício>." Actors: quem usa o cliente (Linux, Windows, Android), o admin do painel, o operador do servidor.

## Decisões de implementação
Modules built or changed, their interfaces, wire shapes (testdata/contracts), Mongo names, renames (docs/legacy.md). No file paths or code: they go stale.

## Testes
The agreed seams, what each catches and misses, prior art in the repo, and the end-to-end check.

## Fora do escopo

## Notas
```
