# Painel

Interface web de administração do Shade: gerar convites, ver quem está conectado,
bloquear dispositivos e revogar acessos. **Next.js num Cloudflare Worker (OpenNext),
MongoDB no Atlas.**

- Arquitetura do projeto inteiro, com diagrama: [`../README.md`](../README.md#arquitetura)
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

**Na v2, quem usa o Shade tem uma conta.** O admin cria uma **chave de
acesso** (`SHADE-XXXX-XXXX-XXXX`, individual ou de grupo, com número de pessoas e
validade) e manda com a mensagem pronta; quem recebe instala o app, digita o
e-mail e a chave. Depois, entra só com o e-mail em qualquer PC: o servidor manda um
código de 6 dígitos, que se digita no app. Os apps da v1 ainda recebem um botão,
que abre `/auth/<token>` aqui no painel. O admin é uma conta como as
outras, com papel `admin`, e entra no painel do mesmo jeito. Salas, contas e
configurações têm telas próprias; os links de sala (`/s/<código>`) também abrem
aqui.

**A v1 fica numa área própria, "Versão 1"**, separada no fim do menu: o prazo
dos tokens, quantos dispositivos ainda usam, e as abas Tokens e Dispositivos. As
outras telas só falam da v2. Um dispositivo com conta é da v2, mesmo que guarde
o convite por onde entrou antes; sem conta e com convite, é da v1; uma máquina
no túnel sem nenhum dos dois aparece em "Quem está usando", para nenhuma ficar
de fora. A área some quando não há token nem dispositivo da v1, e fica se o
banco não responder. Depois do corte, o painel para de criar tokens novos.

O que segue descreve os tokens `dgv1_` da v1, que valem até a data de corte do
servidor (`LEGACY_CUTOFF`).

**Na v1, quem usa a VPN recebe um token de conexão.** O executável é o mesmo para
qualquer servidor; o token traz o endereço do servidor e o acesso, e a pessoa
cola uma vez. Não há cadastro, senha nem conta para quem entra assim.

**Cada máquina é o nome do computador mais o usuário do sistema** que roda o
Discord, e a lista mostra os dois (`notebook · ana`). O IP aparece na tela, mas
fica fora da identidade: o endereço do túnel muda a cada acesso e o IP público
muda quando a pessoa troca de rede.

**Todo acesso da v1 é um convite.** O admin gera o convite escolhendo o tipo —
**individual**, para uma pessoa, ou **global**, para ser usado por várias; a
diferença é só de organização — e o painel mostra, uma única vez, o **token de
conexão** `dgv1_…`. O token já leva o endereço do servidor, o fingerprint do
certificado e o acesso, então a pessoa só cola no programa quando ele pedir. A
lista de dispositivos da v1 se agrupa por token.

**Bloquear ≠ revogar:**

| Ação | Alcance | Efeito |
|---|---|---|
| **Bloquear** | um dispositivo | derruba o acesso atual e recusa os próximos, até desbloquear; o convite e os outros dispositivos dele seguem funcionando |
| **Desbloquear** | um dispositivo | volta a aceitar o dispositivo, que reconecta sozinho |
| **Revogar** | o convite inteiro | derruba todas as máquinas do convite e impede novas entradas |
| **Reativar** | o convite inteiro | libera o convite de novo (não reconecta ninguém sozinho) |
| **Excluir** | o convite inteiro | revoga e apaga o convite; o histórico das máquinas continua, como "Token removido". Não tem volta |

## Como as peças se falam

```mermaid
flowchart LR
    B["Navegador do admin"]
    N["Next.js (Cloudflare Worker)"]
    A[("MongoDB Atlas")]
    P["provisiond<br/>(atrás do Caddy)"]

    B -- "HTTPS: telas, login" --> N
    N -- "convites, dispositivos, histórico<br/>e ações, com VPN_PANEL_SECRET" --> P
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
cluster em São Paulo. Cada página faz poucas chamadas, em paralelo, e o
layout busca dispositivos e convites para o menu sem segurar a tela; o consumo
diário tem cache de 30 s no `provisiond`.

**O banco não fica no caminho do tempo real.** O `provisiond` transmite direto
para o navegador; o Atlas guarda o que precisa sobreviver a um restart.

Quando o stream cai, a tela **não finge estar ao vivo**: depois de 3 falhas
seguidas o cabeçalho troca "ao vivo" por "sem conexão ao vivo", a tela mantém
o último retrato e o gráfico de throughput mostra "indisponível", enquanto o
stream tenta voltar (espera de até 10 s). Não há fallback pelo banco: os dados
dele também vêm do `provisiond`, que é quem estaria fora.

## Rodando localmente

Os dados vêm de um `provisiond` (`PROVISIOND_URL` + `VPN_PANEL_SECRET`): o de
produção, ou um local apontado para um Mongo de desenvolvimento. Os scripts
(`setup`, `merge-devices`) falam com o banco direto, por `MONGODB_URI`; para
desenvolver, um container serve:

```sh
docker run -d --name mongo-painel -p 27017:27017 mongo:8
```

```sh
cp .env.example .env.local     # e preencha
npm install
npm run hash-password -- "sua senha"   # gera o ADMIN_PASSWORD_HASH para colar no .env
npm run setup                  # cria coleções e índices (idempotente)
npm run dev
```

Para juntar os dispositivos repetidos da mesma máquina (idempotente):

```sh
npm run merge-devices -- --dry-run   # só mostra o que juntaria
npm run merge-devices
npm run setup                        # troca o índice único pelo que ignora maiúsculas
```

Uma máquina é o nome do computador mais o usuário do sistema, sem diferenciar maiúsculas, em
qualquer convite. O dispositivo visto por último fica: recebe o consumo diário dos outros, o
`deviceId` das sessões e o primeiro acesso, e os outros são apagados. Um dispositivo sem usuário do
sistema entra na máquina do único usuário com aquele nome; se houver mais de um, o script só o
lista, para o dono decidir. Máquinas sem nome nunca são juntadas. As `samples` ficam de fora, porque
expiram em 48 h. O `setup` falha, sem mexer no índice antigo, enquanto houver dispositivos que só
diferem em maiúsculas.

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
  app, com o nome "Painel de administração", e consulta o pedido a cada 2 s; só
  entra conta com papel `admin` (as do `ADMIN_EMAILS` do servidor sempre são).
  Sem o Resend configurado no servidor, o link sai só no log do `provisiond`.
  O painel guarda a própria sessão (JWT) e fecha a sessão de conta na hora. A
  cada 5 minutos ele pergunta de novo ao `provisiond` se a conta segue admin e
  ativa, então suspender ou rebaixar um admin o tira do painel em até 5
  minutos. Com o `provisiond` fora do ar, a sessão continua. Tirar o admin de
  uma conta do `ADMIN_EMAILS` é recusado: o e-mail precisa sair de lá.
- **A senha da v1 continua como reserva** enquanto `ADMIN_USERNAME` estiver
  definido: o login mostra "Entrar com usuário e senha". Ela não passa pelo
  banco, então entra mesmo com o Atlas ou o `provisiond` fora do ar. As
  tentativas erradas são contadas no Workers KV `LOGIN_ATTEMPTS`: 10 falhas do
  mesmo IP (no IPv6, da mesma rede `/64`) bloqueiam o login dele por 15 min. Tire a variável para desligar a
  senha.
- **O hash sai em base64 de propósito.** O Next expande `$VAR` dentro de
  arquivos `.env`, e um hash argon2 é cheio de `$`. Colado cru, ele chega
  mutilado e o sintoma é só "senha incorreta" — e apenas na sua máquina, porque
  na Cloudflare o valor é injetado direto.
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
| `ADMIN_USERNAME` | não | liga a senha de reserva da v1; sem ela, só o login por e-mail |
| `ADMIN_PASSWORD_HASH` | com `ADMIN_USERNAME`* | hash da senha (`npm run hash-password`) |
| `ADMIN_PASSWORD` | não | alternativa em texto claro — evite |
| `AUTH_SECRET` | sim | assina a sessão (`openssl rand -base64 32`) |
| `AUTH_TRUST_HOST` | sim | `true` |
| `NEXTAUTH_URL` | sim | URL pública do painel |
| `MONGODB_URI`, `MONGODB_DB` | só nos scripts | o banco de `npm run setup` e `merge-devices` (padrão do nome: `vpn`); o Worker não usa |
| `PROVISIOND_URL` | sim | `https://` + o `PANEL_DOMAIN` do servidor; o host vai no link `govpn://` da página de sala |
| `VPN_PANEL_SECRET` | sim | autoriza as ações — **mesmo valor** do servidor |
| `VPN_LIVE_SECRET` | sim | assina os tíquetes do stream — **mesmo valor** do servidor |
| `PROVISIOND_LEASE_URL` | sim | endereço que os clientes usam para pedir acesso, `https://<ip-da-vps>:51821` (não é o `PROVISIOND_URL`); vai dentro do token de conexão |
| `PROVISIOND_FINGERPRINT` | sim | fingerprint do certificado que o `provisiond` imprime no log ao subir; vai dentro do token de conexão. Sem ele ou sem o `PROVISIOND_LEASE_URL`, gerar convite falha |
| `MONTHLY_QUOTA_GB` | não | desenha a barra de progresso do consumo do mês |
| `NEXT_PUBLIC_SERVER_NAME` | não | nome no cabeçalho e no login (padrão `wg0`) |
| `NEXT_PUBLIC_WG_PORT` | não | porta exibida na visão geral (padrão `51820/udp`) |

\* `ADMIN_PASSWORD_HASH` ou `ADMIN_PASSWORD`.

Uma variável vazia ou só com espaços conta como ausente e cai no padrão.

Sem as variáveis, o app **builda e não funciona** — a falha só aparece em
runtime.

## Publicando na Cloudflare

Em produção, o painel é o Worker **`discord-go-vpn-panel`** da conta pessoal
`bumaruf`, construído pelo [`@opennextjs/cloudflare`](https://opennext.js.org/cloudflare)
e configurado em [`wrangler.jsonc`](wrangler.jsonc), servindo **`vpn.bumaruf.dev`**
(Custom Domain do Worker). Precisa do **Workers Paid**:
o argon2 do login gasta ~150 ms de CPU, e o plano free para em 10 ms.

O workflow [`deploy-panel.yml`](../.github/workflows/deploy-panel.yml) publica:

- **Pull request** que muda `panel/`, depois do job `Panel` passar: um Workers
  Preview `pr-<n>`, com a URL comentada no PR. Fechar o PR apaga o Preview.
  Previews são **públicos** (o login do painel continua valendo); para fechá-los,
  ponha o Cloudflare Access na frente.
- **Produção:** um merge na `main` não publica nada. A produção sai em blocos de
  PRs, quando o dono roda *Actions → Deploy → Run workflow*
  ([`deploy.yml`](../.github/workflows/deploy.yml)), sempre depois do servidor
  ([`docs/process.md`](../docs/process.md)).

A landing page usa a mesma conta e os mesmos secrets:
[Publicando o site](../README.md#publicando-o-site).

### Montando do zero

1. **Token da API** (dash.cloudflare.com → *My Profile* → *API Tokens*), com o
   template *Edit Cloudflare Workers*: a conta inteira (inclui *Workers KV
   Storage: Edit*, que o binding `LOGIN_ATTEMPTS` exige) e, se for usar domínio
   próprio, *Workers Routes: Edit* na zona. Sem filtro de IP (os runners do
   GitHub mudam de IP). O de produção se chama
   `github-actions-discord-go-vpn-panel`.
2. **O namespace KV** `LOGIN_ATTEMPTS`: `npx wrangler kv namespace create
   LOGIN_ATTEMPTS`, com o id em `wrangler.jsonc` (produção e `previews`).
3. **Secrets do repositório:** `CLOUDFLARE_ACCOUNT_ID` e `CLOUDFLARE_API_TOKEN`.
   **Variáveis do repositório** (*Settings → Secrets and variables → Variables*):
   `NEXT_PUBLIC_SERVER_NAME` e `NEXT_PUBLIC_WG_PORT`, se usadas. O build embute
   as `NEXT_PUBLIC_*` no JavaScript do navegador, então elas vêm do build, não
   do Worker.
4. **Primeiro deploy**, que cria o Worker (os Previews da CI falham até ele
   existir). Sem `wrangler login`: o wrangler lê `CLOUDFLARE_ACCOUNT_ID` e
   `CLOUDFLARE_API_TOKEN` do `.env.local` do painel e os prefere ao login
   OAuth. Confira a conta com `npx wrangler whoami`, rode `npm run deploy` e
   tire as duas linhas do arquivo.
5. **Secrets do Worker**, as variáveis da tabela acima sem as `NEXT_PUBLIC_*` e
   sem `MONGODB_*`, que o Worker não usa: `npx wrangler secret bulk arquivo.json`
   (ou `secret put NOME`, num terminal interativo: pelo `!` do Claude Code o
   wrangler lê o valor vazio e grava o secret em branco) para produção.
   `NEXTAUTH_URL` é a URL pública do painel. Os Previews não herdam os de
   produção: recebem os seus do
   [ambiente de preview](../server/README.md#ambiente-de-preview), que os
   aponta para um `provisiond` só deles.
6. **Domínio próprio:** com a zona ativa na conta, o hostname em `routes` no
   `wrangler.jsonc` (`custom_domain: true`) e em `NEXTAUTH_URL`. Se o hostname
   já tem um registro (como o CNAME da Vercel tinha), o deploy falha com
   `code: 100117`, porque o token não tem `DNS Write`. Nesse caso, apague o
   registro e, no mesmo instante, ligue o domínio ao Worker com
   `PUT /accounts/{id}/workers/domains` (`hostname`, `service`, `zone_id`,
   `environment: production`): o site fica fora só esse intervalo. Depois disso,
   os deploys passam.
7. **No servidor:** `PANEL_ORIGIN` com a URL deste painel (CORS do stream) e as
   duas secrets com os mesmos valores. Veja [`../server/README.md`](../server/README.md#painel-perfil-panel).

O [`vercel.json`](vercel.json) é do projeto `vpn-painel` da Vercel, que
serviu o domínio antes da Cloudflare: ele pula o build da Vercel quando nada em
`panel/` mudou. Some junto com o projeto, quando ele for desligado.

## Estrutura

Nomes de arquivo em inglês e em kebab-case (`device-list.tsx`, `use-live.ts`).

```
app/
  login/                  login do administrador: e-mail com código (e a senha de reserva da v1)
  auth/[token]/           o botão Autorizar do e-mail de um app da v1
  s/[code]/               a página pública do link de sala
  dashboard/              visão geral (KPIs, throughput, consumo do período)
    header.tsx            cabeçalho único: servidor, status ao vivo, conta e as abas
    routes.ts             as páginas do painel, lidas pela navegação e pelos títulos
    peers/                quem está usando: os dispositivos das contas, conectados ou não, e o detalhe de cada um; a lista serve também à v1 (`device-scope.ts` separa as duas)
    invites/              chaves de acesso (criar, copiar, revogar)
    accounts/             contas: suspender, reativar, tornar admin
    rooms/                todas as salas, com membros, e apagar
    v1/                   Versão 1: prazo dos tokens e as abas Tokens (criar, revogar, limite) e Dispositivos
    settings/             limites do servidor (quem cria salas, salas por conta, pessoas por sala, PCs por conta)
  api/auth/               rotas do Auth.js
  api/ticket/             emite o tíquete curto do stream
  api/usage/              consumo diário de uma máquina
components/
  live-provider.tsx       provider do stream, compartilhado por cabeçalho e telas
  charts/                 Throughput (ao vivo) e DailyBars (consumo por dia do período), em Recharts
  public/                 a moldura das páginas públicas e o "Baixar o app", que segue o sistema de quem abre
  ui/                     componentes do shadcn/ui e os do painel (PageHeader, StatusDot, TrafficPair)
hooks/
  use-live.ts             SSE, fallback e backoff atrás de uma interface só
lib/
  env.ts                  toda leitura de env var e seus padrões
  api-response.ts         as respostas JSON das rotas do painel
  admin.ts                a conta fixa do painel, `server-only`
  require-admin.ts        confere a sessão de admin (401 sem sessão, 403 sem papel)
  action-result.ts        o tipo de retorno das Server Actions
  toast-result.ts         mostra o resultado de uma Server Action num toast
  utils.ts                `cn`, que junta classes do Tailwind (usado pelos componentes do shadcn)
  mongo-names.ts          nomes de coleção, campo e valor gravado no Mongo, usados pelos scripts
  documents.ts            os documentos gravados, como os scripts os leem
  password.ts             argon2id em JS puro (o Worker não carrega módulo nativo)
  accounts.ts, rooms.ts,  repositórios das telas novas, pelas rotas /admin do provisiond
  settings.ts, overview.ts,
  access-keys.ts
  account-api.ts          as rotas públicas /v2/auth/*, que o login e as páginas públicas usam
  room-app-link.ts        o link govpn:// que abre a sala no app
  downloads.ts            o que "Baixar o app" oferece a cada sistema, pelos nomes fixos dos arquivos da release
  invites.ts, devices.ts  repositórios: páginas, rotas e ações leem e gravam os dados só
                          por eles, que chamam as rotas de dados do provisiond
  audit.ts                grava a auditoria das ações
  login-attempts.ts       conta as falhas de login por rede no Workers KV
  provisiond.ts           o único lugar que conhece a secret do painel e fala com o provisiond
  provisiond-url.ts       monta as URLs do provisiond a partir de `PROVISIOND_URL`
  ticket.ts               assina o tíquete do stream (o Go confere)
  token.ts                gera o código do convite e o hash que o provisiond reconhece
  connection-token.ts     monta o token de conexão `dgv1_…` que o cliente decodifica
  usage.ts                repositório do histórico de consumo (diário e do mês)
  merge-devices.ts        junta os dispositivos repetidos de uma máquina, com o consumo
  live-snapshot.ts        formato do stream
  live-stream.ts          lê os eventos do stream
  indexes.ts              coleções e índices, usados pelo `npm run setup`
scripts/
  hash-password.ts        `npm run hash-password`
  setup.ts                `npm run setup`
  merge-devices.ts        `npm run merge-devices`
auth.ts, auth.config.ts   Auth.js (Credentials + sessão JWT; a duração vem de `lib/session-max-age.ts`)
proxy.ts                  protege a navegação de /dashboard
wrangler.jsonc            o Worker e seus bindings
open-next.config.ts       cache do OpenNext (páginas estáticas dos assets, sem R2/KV)
```

## O que sustenta o desenho

**O token de conexão aparece uma vez.** O banco guarda só o hash do convite
que vai dentro dele — quem ler o banco não entra no túnel. Perder o token custa
gerar outro convite.

**A chave de acesso fica legível no banco.** Diferente do token, ela não abre o
túnel: só deixa alguém criar uma conta, com um e-mail que a pessoa prova que é
dela, e o admin a revoga. Uma de grupo é mandada aos poucos, então o painel
precisa copiá-la a qualquer hora; e um hash de uma chave curta o bastante para
colar se quebra em horas, então ele protegeria pouco.

**Nem a secret de escrita nem a senha do admin chegam ao navegador.**
`lib/provisiond.ts` e `lib/admin.ts` começam com
`import 'server-only'`: se um componente de cliente os importar por engano, o
build quebra.

**Proxy é roteamento, não autorização.** O `proxy.ts` decide o que a navegação
mostra. As Server Actions e as rotas de API do painel revalidam a sessão com
`requireAdmin()`, porque é a Server Action que segura a secret. Cada página de
`/dashboard` faz o mesmo com `requireAdminPage()`: navegar entre elas não
renderiza o layout de novo, então a checagem dele não basta.

**Revogar acontece no servidor primeiro.** O painel chama o `provisiond`, que
derruba os acessos e só então grava "revogado" no banco. Na ordem inversa, uma
falha de rede faria a tela dizer que o grupo está fora enquanto ele continua
trafegando. Excluir segue a mesma regra: revoga no servidor e só então apaga o
convite.

**Toda ação fica registrada** na coleção `audit_log`: criar, revogar, reativar e
excluir convite e chave de acesso, e bloquear e desbloquear dispositivo.
