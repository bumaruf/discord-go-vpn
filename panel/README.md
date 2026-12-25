# Painel

Interface web de administração do Shade: criar chaves de acesso, ver quem está
conectado, bloquear dispositivos e suspender contas. **Next.js num Cloudflare Worker
(OpenNext), MongoDB no Atlas.**

- Arquitetura do projeto inteiro, com diagrama: [`../docs/architecture.md`](../docs/architecture.md)
- O lado do servidor (Caddy, secrets, rotas): [`../server/README.md`](../server/README.md)

## Sumário

- [O modelo](#o-modelo)
- [Como as peças se falam](#como-as-peças-se-falam)
- [Rodando localmente](#rodando-localmente)
- [Variáveis de ambiente](#variáveis-de-ambiente)
- [Publicando na Cloudflare](#publicando-na-cloudflare)
- [Estrutura](#estrutura)
- [O que sustenta o desenho](#o-que-sustenta-o-desenho)

## O modelo

**Quem usa o Shade tem uma conta.** O admin cria uma **chave de
acesso** (`SHADE-XXXX-XXXX-XXXX`), dizendo para quem é, quantas pessoas e a
validade, e a manda com a mensagem pronta; quem recebe instala o app, digita o
e-mail e a chave. Depois, entra só com o e-mail em qualquer PC: o servidor manda um
código de 6 dígitos, que se digita no app. O admin é uma conta como as
outras, com papel `admin`, e entra no painel do mesmo jeito. Os links de sala
(`/s/<código>`) também abrem aqui, sem login.

**Quatro abas, e a conta no centro.** *Auditoria* e *Configurações* ficam no menu
da conta, no canto do cabeçalho, e a busca de lá acha contas, dispositivos e
chaves em qualquer tela.

| Tela | O que responde |
|---|---|
| **Visão geral** | está tudo bem? Quem está conectado, os túneis, o tráfego do mês e as salas contra o limite; avisa a partir de 90% dos túneis ou da cota |
| **Contas** | quem está conectado, com problema ou parado há mais de 15 dias, e quanto cada conta usou |
| **Uma conta** (`/dashboard/accounts/<id>`) | por que ela não conecta, com o botão que resolve; dispositivos, salas, consumo e histórico; suspender e mudar o papel |
| **Salas** | cada sala com os seus membros, e apagar |
| **Convites** | as chaves de acesso e as contas criadas com cada uma |
| **Auditoria** | o que cada administrador fez, inclusive o que não deu certo |
| **Configurações** | os limites que mudam sem reiniciar o servidor |

**Cada dispositivo é o nome do computador mais o usuário do sistema** que roda o
Discord, e a lista mostra os dois (`notebook · ana`). O IP aparece na tela, mas
fica fora da identidade: o endereço do túnel muda a cada acesso e o IP público
muda quando a pessoa troca de rede.

O dispositivo se abre dentro da página da conta e mostra a **versão do Shade** que
rodava no último acesso. Quem usa um app antigo, que não manda a versão, aparece
com "—".

**O consumo por conta** é a soma dos dispositivos dela no período; o que não é de
nenhuma conta fica fora.

**Bloquear ≠ suspender ≠ revogar ≠ excluir.** O que derruba alguém ou não tem
volta pede confirmação e diz o que cai; desbloquear, reativar e revogar são
diretos.

| Ação | Alcance | Efeito |
|---|---|---|
| **Bloquear** | um dispositivo | derruba o túnel do Discord e a conexão das salas dele e recusa as próximas, até desbloquear; a conta e os outros dispositivos dela seguem funcionando |
| **Desbloquear** | um dispositivo | volta a aceitar o dispositivo, que reconecta sozinho |
| **Suspender** | a conta inteira | derruba as sessões, os túneis e a conexão de sala, em todos os dispositivos, até reativar |
| **Reativar** | a conta inteira | volta a aceitar a conta; onde o app já saiu dela, a pessoa entra de novo com o código do e-mail |
| **Revogar** | uma chave de acesso | impede contas novas com ela; quem já criou a sua continua entrando |
| **Reativar** | uma chave de acesso | volta a aceitar contas novas |
| **Excluir** | uma chave de acesso | revoga e apaga a chave; as contas criadas com ela continuam. Não tem volta |
| **Apagar** | uma sala | a sala some para todos os membros, com a rede dela, e o código para de valer. Não tem volta |

## Como as peças se falam

```mermaid
flowchart LR
    B["Navegador do admin"]
    N["Next.js (Cloudflare Worker)"]
    A[("MongoDB Atlas")]
    P["provisiond<br/>(atrás do Caddy)"]

    B -- "HTTPS: telas, login" --> N
    N -- "chaves, contas, dispositivos, histórico<br/>e ações, com VPN_PANEL_SECRET" --> P
    N -- "tíquete de 5 min" --> B
    B -- "SSE, 1 evento/s,<br/>com o tíquete" --> P
    P -- "o único pool<br/>de conexões" --> A
```

**O painel não conecta no banco.** Tudo o que ele lê ou grava no Atlas passa
pelas rotas `/admin/*` do `provisiond`
([`../server/README.md`](../server/README.md#rotas-do-provisiond)), que mantém
o único pool de conexões, perto do banco. Um Worker não guarda conexões entre
requests: abrir uma a cada página custaria o handshake TLS + autenticação do
Atlas toda vez, e um Durable Object não roda na América do Sul, longe do
cluster em São Paulo. Cada página faz poucas chamadas, em paralelo; o consumo
diário tem cache de 30 s no `provisiond`.

**O banco não fica no caminho do tempo real.** O `provisiond` transmite direto
para o navegador; o Atlas guarda o que precisa sobreviver a um restart.

Quando o stream cai, a tela **não finge estar ao vivo**: depois de 3 falhas
seguidas o cabeçalho troca "ao vivo" por "sem conexão ao vivo", a tela mantém
o último retrato, com a hora dele, e o gráfico do último minuto para, enquanto o
stream tenta voltar (espera de até 10 s). Não há fallback pelo banco: os dados
dele também vêm do `provisiond`, que é quem estaria fora.

## Rodando localmente

Os dados vêm de um `provisiond` (`PROVISIOND_URL` + `VPN_PANEL_SECRET`): o de
produção, ou um local apontado para um Mongo de desenvolvimento. O script
`setup` fala com o banco direto, por `MONGODB_URI`; para
desenvolver, um container serve:

```sh
docker run -d --name mongo-painel -p 27017:27017 mongo:8
```

```sh
cp .env.example .env.local     # e preencha
npm install
npm run setup                  # cria coleções e índices (idempotente)
npm run dev
```

Antes de abrir um PR:

```sh
npm run lint                   # ESLint, falha com qualquer aviso
npm run typecheck              # tsc --noEmit, depois de gerar os tipos da Cloudflare (cf-typegen)
npm run format:check           # Prettier (npm run format corrige)
npm test                       # Vitest; os testes ficam ao lado do arquivo, em *.test.ts
npm run build
```

Para rodar no runtime da Cloudflare (workerd) em vez do Node, com as variáveis
num `.dev.vars` (mesmo formato do `.env.local`, ignorado pelo git):

```sh
npm run preview                # build do OpenNext + wrangler dev em http://localhost:8787
```

Três armadilhas que custam uma tarde:

- **O login por e-mail passa pelo `provisiond`.** O painel pede o login como o
  app, com o nome "Painel de administração", e manda o código digitado; só entra conta com papel `admin` (as do `ADMIN_EMAILS` do servidor sempre são).
  Sem o Resend configurado no servidor, o código sai só no log do `provisiond`.
  O painel guarda a própria sessão (JWT) e fecha a sessão de conta na hora. A
  cada 5 minutos ele pergunta de novo ao `provisiond` se a conta segue admin e
  ativa, então suspender ou rebaixar um admin o tira do painel em até 5
  minutos. Com o `provisiond` fora do ar, a sessão continua. Tirar o admin de
  uma conta do `ADMIN_EMAILS` é recusado: o e-mail precisa sair de lá.
- **`AUTH_TRUST_HOST=true` é obrigatório**, também na Cloudflare (o Auth.js só
  detecta a Vercel sozinho). Sem ele toda rota de autenticação responde 500, com
  um erro que não diz o que fazer.
- **No `npm run preview`, o `/dashboard` volta para o login** mesmo logado:
  sem `X-Forwarded-Proto`, o proxy do Auth.js supõe `https` e procura o cookie
  `__Secure-…`, que um login em `http` não grava. Em produção a Cloudflare manda
  o header; localmente, teste com `curl -H "X-Forwarded-Proto: http"`.

## Variáveis de ambiente

O [`.env.example`](.env.example) tem os comentários completos.

| Variável | Obrigatória | Para quê |
|---|---|---|
| `AUTH_SECRET` | sim | assina a sessão (`openssl rand -base64 32`) |
| `AUTH_TRUST_HOST` | sim | `true` |
| `NEXTAUTH_URL` | sim | URL pública do painel |
| `MONGODB_URI`, `MONGODB_DB` | só no `setup` | o banco de `npm run setup` (padrão do nome: `vpn`); o Worker não usa |
| `PROVISIOND_URL` | sim | `https://` + o `PANEL_DOMAIN` do servidor; o host vai no link `shade://` da página de sala |
| `VPN_PANEL_SECRET` | sim | autoriza as ações — **mesmo valor** do servidor |
| `VPN_LIVE_SECRET` | sim | assina os tíquetes do stream — **mesmo valor** do servidor |
| `MONTHLY_QUOTA_GB` | não | a cota do mês, em GB de 1024 MB: `10240` para 10 TB. Sem ela, a visão geral mostra o tráfego sem limite e não avisa |
| `NEXT_PUBLIC_SERVER_NAME` | não | nome do servidor na tela de login (padrão `wg0`) |

Uma variável vazia ou só com espaços conta como ausente e cai no padrão.

Sem as variáveis, o app **builda e não funciona** — a falha só aparece em
runtime.

## Publicando na Cloudflare

Em produção, o painel é o Worker **`discord-go-vpn-panel`** da conta pessoal
`bumaruf`, construído pelo [`@opennextjs/cloudflare`](https://opennext.js.org/cloudflare)
e configurado em [`wrangler.jsonc`](wrangler.jsonc), servindo **`vpn.bumaruf.dev`**
(Custom Domain do Worker). A conta usa o **Workers Paid**.

O painel sai por dois workflows:

- **Pull request** que muda `panel/`
  ([`preview.yml`](../.github/workflows/preview.yml)): um Workers Preview `pr-<n>`, com a URL comentada no PR. Fechar o PR apaga o Preview.
  Previews são **públicos** (o login do painel continua valendo); para fechá-los,
  ponha o Cloudflare Access na frente.
- **Produção:** um merge na `main` não publica nada. A produção sai em blocos de
  PRs, por *Actions → Deploy → Run workflow*
  ([`deploy.yml`](../.github/workflows/deploy.yml)), sempre depois do servidor
  ([`docs/process.md`](../docs/process.md)).

A landing page usa a mesma conta e os mesmos secrets:
[Publicando o site](../site/README.md#publicando-o-site).

### Montando do zero

1. **Token da API** (dash.cloudflare.com → *My Profile* → *API Tokens*), com o
   template *Edit Cloudflare Workers*: a conta inteira e, se for usar domínio
   próprio, *Workers Routes: Edit* na zona. Sem filtro de IP (os runners do
   GitHub mudam de IP). O de produção se chama
   `github-actions-discord-go-vpn-panel`.
2. **Secrets do repositório:** `CLOUDFLARE_ACCOUNT_ID` e `CLOUDFLARE_API_TOKEN`.
   **Variáveis do repositório** (*Settings → Secrets and variables → Variables*):
   `NEXT_PUBLIC_SERVER_NAME`, se usada. O build embute as `NEXT_PUBLIC_*` no
   código, então ela vem do build, não do Worker.
3. **Primeiro deploy**, que cria o Worker (os Previews da CI falham até ele
   existir). Sem `wrangler login`: o wrangler lê `CLOUDFLARE_ACCOUNT_ID` e
   `CLOUDFLARE_API_TOKEN` do `.env.local` do painel e os prefere ao login
   OAuth. Confira a conta com `npx wrangler whoami`, rode `npm run deploy` e
   tire as duas linhas do arquivo.
4. **Secrets do Worker**, as variáveis da tabela acima sem as `NEXT_PUBLIC_*` e
   sem `MONGODB_*`, que o Worker não usa: `npx wrangler secret bulk arquivo.json`
   (ou `secret put NOME`, num terminal interativo: pelo `!` do Claude Code o
   wrangler lê o valor vazio e grava o secret em branco) para produção.
   `NEXTAUTH_URL` é a URL pública do painel. Os Previews não herdam os de
   produção: recebem os seus do
   [ambiente de preview](../server/README.md#ambiente-de-preview), que os
   aponta para um `provisiond` só deles.
5. **Domínio próprio:** com a zona ativa na conta, o hostname em `routes` no
   `wrangler.jsonc` (`custom_domain: true`) e em `NEXTAUTH_URL`. Se o hostname
   já tem um registro (um CNAME, por exemplo), o deploy falha com
   `code: 100117`, porque o token não tem `DNS Write`. Nesse caso, apague o
   registro e, no mesmo instante, ligue o domínio ao Worker com
   `PUT /accounts/{id}/workers/domains` (`hostname`, `service`, `zone_id`,
   `environment: production`): o site fica fora só esse intervalo. Depois disso,
   os deploys passam.
6. **No servidor:** `PANEL_ORIGIN` com a URL deste painel (CORS do stream) e as
   duas secrets com os mesmos valores. Veja [`../server/README.md`](../server/README.md#painel-perfil-panel).

## Estrutura

Nomes de arquivo em inglês e em kebab-case (`account-view.ts`, `use-live.ts`).

```
app/
  login/                  login do administrador: e-mail com código
  s/[code]/               a página pública do link de sala
  dashboard/              visão geral: estado, avisos, limites e quem está conectado
    header.tsx            cabeçalho único: abas, busca, status ao vivo e menu da conta
    routes.ts             as páginas do painel, as abas e os links para uma conta, chave ou sala
    search/               a busca do cabeçalho
    accounts/             a lista de contas, a página de cada uma e, nela, a gaveta do dispositivo
    invites/              chaves de acesso (criar, copiar, revogar, excluir)
    rooms/                todas as salas, com membros, e apagar
    audit/                o que foi feito no painel
    peers/                o endereço antigo da lista de dispositivos; redireciona para Contas
    settings/             limites do servidor (quem cria salas, salas por conta, pessoas por sala, dispositivos por conta)
  api/auth/               rotas do Auth.js
  api/ticket/             emite o tíquete curto do stream
components/
  live-provider.tsx       provider do stream, compartilhado por cabeçalho e telas
  charts/                 Throughput (ao vivo) e DailyBars (consumo por dia do período), em Recharts
  public/                 a moldura das páginas públicas e o "Baixar o app", que segue o sistema de quem abre
  ui/                     componentes do shadcn/ui e os do painel (PageHeader, Notice, StatusDot)
hooks/
  use-live.ts             o último retrato do stream e o último minuto, para as telas
  use-keep-fresh.ts       lê de novo os dados da página a cada minuto, com o servidor no ar
  use-action.ts           roda uma Server Action e mostra o resultado
  use-return-focus.ts     devolve o foco quando um diálogo fecha
lib/
  env.ts                  toda leitura de env var e seus padrões
  api-response.ts         as respostas JSON das rotas do painel
  admin-recheck.ts        pergunta de novo ao provisiond se a conta da sessão ainda é admin
  require-admin.ts        confere a sessão de admin (401 sem sessão, 403 sem papel)
  action-result.ts        o tipo de retorno das Server Actions
  toast-result.ts         mostra o resultado de uma Server Action num toast
  utils.ts                `cn`, que junta classes do Tailwind (usado pelos componentes do shadcn)
  mongo-names.ts          nomes de coleção, campo e valor gravado no Mongo, usados pelo `setup` e pelas ações
  accounts.ts, rooms.ts,  repositórios de contas, salas e configurações, pelas rotas /admin do provisiond
  settings.ts, overview.ts,
  access-keys.ts
  directory.ts            lê contas, dispositivos e salas de uma vez
  account-view.ts         o modelo único de uma conta: junta o que o banco guarda com o stream e diz por que ela não conecta
  listed-devices.ts       junta os dispositivos registrados com os túneis do stream
  account-api.ts          as rotas públicas /v2/auth/*, que o login usa
  room-app-link.ts        o link shade:// que abre a sala no app
  downloads.ts            o que "Baixar o app" oferece a cada sistema, pelos nomes fixos dos arquivos da release
  invites.ts, devices.ts  repositórios: páginas, rotas e ações leem e gravam os dados só
                          por eles, que chamam as rotas de dados do provisiond
  audit.ts                grava e lê a auditoria das ações
  audit-text.ts           a auditoria nas palavras que o painel mostra
  provisiond.ts           o único lugar que conhece a secret do painel e fala com o provisiond
  provisiond-url.ts       monta as URLs do provisiond a partir de `PROVISIOND_URL`
  ticket.ts               assina o tíquete do stream (o Go confere)
  usage.ts                repositório do histórico de consumo (diário, do mês e por conta)
  live-snapshot.ts        formato do stream
  live-client.ts          abre o stream e reconecta; 10 s de silêncio contam como servidor fora
  live-stream.ts          lê os eventos do stream
  dates.ts                as datas em texto, sempre no horário de São Paulo
  indexes.ts              coleções e índices, usados pelo `npm run setup`
scripts/
  setup.ts                `npm run setup`
auth.ts, auth.config.ts   Auth.js (Credentials + sessão JWT; a duração vem de `lib/session-max-age.ts`)
proxy.ts                  protege a navegação de /dashboard
wrangler.jsonc            o Worker e seus bindings
open-next.config.ts       cache do OpenNext (páginas estáticas dos assets, sem R2/KV)
```

## O que sustenta o desenho

**A chave de acesso fica legível no banco.** Ela não abre o túnel: só deixa
alguém criar uma conta, com um e-mail que a pessoa prova que é dela, e o admin a
revoga. Uma para várias pessoas é mandada aos poucos, então o painel precisa copiá-la a
qualquer hora; e um hash de uma chave curta o bastante para colar se quebra em
horas, então ele protegeria pouco.

**A secret de escrita não chega ao navegador.** `lib/provisiond.ts` começa com
`import 'server-only'`: se um componente de cliente o importar por engano, o
build quebra.

**Proxy é roteamento, não autorização.** O `proxy.ts` decide o que a navegação
mostra. As Server Actions e as rotas de API do painel revalidam a sessão com
`requireAdmin()`, porque é a Server Action que segura a secret. Cada página de
`/dashboard` faz o mesmo com `requireAdminPage()`: navegar entre elas não
renderiza o layout de novo, então a checagem dele não basta.

**Excluir uma chave revoga primeiro.** O painel pede a revogação ao `provisiond`
e só então apaga a chave: se a segunda chamada falhar, ela já não cria contas.

**Toda ação fica registrada** na coleção `audit_log`: criar, revogar, reativar e
excluir chave de acesso, bloquear e desbloquear dispositivo, suspender, reativar
e mudar o papel de uma conta, apagar sala e salvar as configurações. Uma ação que
falhou também entra, com o erro. A tela *Auditoria* mostra tudo, e a página de
cada conta, o que foi feito com ela.
