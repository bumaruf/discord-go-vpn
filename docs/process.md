# Processo de desenvolvimento

Toda mudança neste repositório, feita por pessoa ou por agente, segue esta sequência. Uma etapa só começa quando a anterior cumpriu o critério de pronto dela. As skills citadas ficam em `.claude/skills/` (adaptadas de [mattpocock/skills](https://github.com/mattpocock/skills), MIT).

| # | Etapa | Skill | Pronto quando |
|---|---|---|---|
| 1 | Afiar o plano | `grill` | Toda decisão do plano foi respondida pelo dono, e os termos novos entraram em `docs/glossary.md`. |
| 2 | Spec | `to-spec` | A issue `spec` existe, com histórias, decisões, os seams de teste e a checagem de ponta a ponta combinados com o dono. |
| 3 | Tickets | `to-tickets` | O dono aprovou a quebra, e cada ticket é uma issue `ready-for-agent` com critérios de aceite e o que a bloqueia. |
| 4 | Implementar com TDD | `implement` + `tdd` | Cada comportamento novo tem um teste que falhou antes do código; `make test`, `make lint` e os scripts do painel passam; o build dos apps tocados foi feito ou o PR diz que não foi. |
| 5 | Ponta a ponta | `make e2e` | O cliente real passou pelo fluxo do ticket contra um provisiond real, e a saída está no PR. |
| 6 | Revisão | `review` | Dois revisores independentes (padrões e spec) comentaram no PR, os achados graves foram corrigidos e os critérios de aceite estão marcados. |
| 7 | Preview | — | O PR rodou no preview isolado, com a checagem manual descrita no PR feita e o resultado mostrado ao dono. |
| 8 | Produção | — | O dono deu ok depois de ver o resultado do preview. Só então o merge em `main`, que faz o deploy. |

## Regras

- **Um ticket, um PR pequeno.** Mudança maior que um PR passa pelas etapas 1 a 3.
- **Bug começa por um teste que reproduz o bug** (`diagnose`), e o PR diz qual era a causa.
- **Nada vai para produção sem a rodada de ponta a ponta** (etapas 5 e 7) com o resultado mostrado ao dono.
- **Teste de plataforma roda em algum lugar.** Lógica de Windows e Android fica atrás de um seam sem build tag, testada no CI; o que só um build ou um aparelho prova entra como checagem manual no PR.
- **Uma mudança pequena e óbvia** (texto, documentação, um ajuste de configuração) pode pular as etapas 1 a 3, nunca as outras. As etapas 5 e 7 só se dispensam quando a mudança não toca nada que roda (só documentação ou skills), e o PR diz isso.
