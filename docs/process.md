# Processo de desenvolvimento

Toda mudança neste repositório, feita por pessoa ou por agente, segue esta sequência. Uma etapa só começa quando a anterior cumpriu o critério de pronto dela. As skills citadas ficam em `.claude/skills/` (adaptadas de [mattpocock/skills](https://github.com/mattpocock/skills), MIT).

| # | Etapa | Skill | Pronto quando |
|---|---|---|---|
| 1 | Afiar o plano | `grill` | Toda decisão do plano foi respondida pelo dono, e os termos novos entraram em `docs/glossary.md`. |
| 2 | Spec | `to-spec` | A issue `spec` existe, com histórias, decisões, os seams de teste e a checagem de ponta a ponta combinados com o dono. |
| 3 | Tickets | `to-tickets` | O dono aprovou a quebra, e cada ticket é uma issue `ready-for-agent` com critérios de aceite e o que a bloqueia. |
| 4 | Implementar com TDD | `implement` + `tdd` | Cada comportamento novo tem um teste que falhou antes do código; `make test`, `make lint` e os scripts do painel passam; o build dos apps tocados foi feito ou o PR diz que não foi. |
| 5 | Revisão, antes do PR | `review` | Dois revisores independentes (padrões e spec) revisaram o branch local, e os achados graves foram corrigidos antes de abrir o PR. Os relatórios vão no primeiro comentário do PR. |
| 6 | Ponta a ponta, com a `main` atual | `make e2e` | Depois do merge da `main` mais recente no branch (`git merge origin/main`), `make test`, `make lint` e `make e2e` passaram. O cliente real passou pelo fluxo do ticket contra um provisiond real, e a saída está no PR. |
| 7 | Merge | — | Com o CI verde e a revisão independente sem achado grave aberto, o agente que coordena o projeto faz o merge em `main` (decisão do dono). O merge não faz deploy: o PR entra no próximo bloco. |
| 8 | Bloco no preview | — | O bloco, os PRs que entraram em `main` desde o último deploy, tem o CI da `main` verde (`make e2e` incluso) e rodou no preview isolado com as checagens manuais dos PRs feitas. Enquanto o preview isolado não existe, as checagens manuais valem no preview de cada PR do painel e do site, e o PR diz o que ficou sem checar. |
| 9 | Produção | — | Com a etapa 8 cumprida, o agente que coordena o projeto roda *Actions → Deploy → Run workflow* (decisão do dono): o servidor sobe primeiro, o painel só depois que o servidor responde ao `/health`, e o site por último. Depois, o dono recebe um resumo do bloco: o que entrou, o resultado do ponta a ponta e do preview, e o deploy. |

## Regras

- **O dono delegou a gestão ao agente que coordena o projeto.** Onde a tabela diz "o dono", esse agente decide e responde no lugar dele. Só vai ao dono o que muda o produto para quem usa (escopo, comportamento, preço, dados) e o que não se desfaz. Merge e deploy de bloco ficam com o agente, e o dono recebe um resumo depois.
- **Um ticket, um PR pequeno.** Mudança maior que um PR passa pelas etapas 1 a 3.
- **Bug começa por um teste que reproduz o bug** (`diagnose`), e o PR diz qual era a causa.
- **Produção sai em blocos de PRs, nunca a cada merge.** O deploy (`.github/workflows/deploy.yml`) só aceita um commit que está na `main` e em que o CI passou, e deixa escolher os blocos: servidor, painel e site. Os clientes saem à parte, por tag de release (`v1.2.3`).
- **Antes de cada push, faça o merge da `main` e teste de novo.** O CI testa o PR já com o merge da `main`, então um branch que passa só sobre a `main` antiga quebra lá. Se a `main` mudou desde o último teste, faça o merge e rode de novo os checks da etapa 6.
- **Nada vai para produção sem a rodada de ponta a ponta** (etapas 6 e 8), e o resultado vai no resumo ao dono.
- **Teste de plataforma roda em algum lugar.** Lógica de Windows e Android fica atrás de um seam sem build tag, testada no CI; o que só um build ou um aparelho prova entra como checagem manual no PR.
- **Uma mudança pequena e óbvia** (texto, documentação, um ajuste de configuração) pode pular as etapas 1 a 3, nunca as outras. O `make e2e` da etapa 6 só se dispensa quando a mudança não toca nada que roda (só documentação ou skills), e o PR diz isso.
