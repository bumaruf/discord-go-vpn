# Servidor

O que roda na VPS: o **WireGuard** e o **`provisiond`**, que entrega acessos
temporários a quem roda o cliente. Opcionalmente, o **Caddy**, que dá certificado
válido para o painel.

**Por que um servidor próprio:** os IPs de VPN pública gratuita são
compartilhados por muita gente e vivem saturados. Um servidor seu tem um IP e
uma banda só seus.

## Sumário

- [Visão geral](#visão-geral)
- [Passo a passo](#passo-a-passo)
  1. [Escolha a região](#1-escolha-a-região)
  2. [Crie a VPS](#2-crie-a-vps)
  3. [Suba o servidor](#3-suba-o-servidor)
  4. [Libere as portas](#4-libere-as-portas)
  5. [Distribua o acesso](#5-distribua-o-acesso)
  6. [Confira](#6-confira)
- [Painel (perfil `panel`)](#painel-perfil-panel)
- [Migrando um servidor que já está no ar](#migrando-um-servidor-que-já-está-no-ar)
- [Deploy contínuo](#deploy-contínuo)
- [Liberando a v2 aos poucos](#liberando-a-v2-aos-poucos)
- [O corte da v1](#o-corte-da-v1)
- [Ambiente de preview](#ambiente-de-preview)
- [Referência](#referência)
- [Por que é assim](#por-que-é-assim)

## Visão geral

```mermaid
flowchart TB
    CLI["shade<br/>(clientes)"]
    ADM["Painel na Cloudflare<br/>e navegador do admin"]
    DB[("MongoDB Atlas")]

    subgraph VPS["VPS · docker compose"]
        subgraph PILHA["uma pilha de rede compartilhada"]
            WG["wireguard<br/>interface wg0"]
            PROV["provisiond"]
            CADDY["caddy<br/>(perfil panel)"]
        end
        VOL[("volume dgb-wg-data<br/>/etc/wireguard")]
    end

    CLI -- "51820/udp · túnel" --> WG
    CLI -- "51821/tcp · /lease /renew /release<br/>certificado autoassinado, fixado" --> PROV
    ADM -- "443/tcp · /admin/*<br/>Let's Encrypt" --> CADDY
    CADDY -- "localhost:51821" --> PROV
    PROV -- "wg set / wg show" --> WG
    PROV -- "confere convites<br/>grava métricas" --> DB
    WG --- VOL
    PROV --- VOL
```

- **`wireguard`** levanta a `wg0` e o NAT para a internet.
- **`provisiond`** roda com `network_mode: "service:wireguard"`: compartilha a
  pilha de rede do vizinho e enxerga a **mesma** `wg0`, que manipula com
  `wg set`. Por isso todas as portas são publicadas no serviço `wireguard`.
- **`caddy`** (só com `--profile panel`) repassa `/admin/*` para o
  `provisiond`. As rotas dos clientes não passam por ele.
- **O volume `dgb-wg-data`** guarda chaves, secrets e certificado. **Apagá-lo
  invalida todos os tokens de conexão já distribuídos**, que fixam a impressão
  digital do certificado — é o único comando destrutivo por aqui.

## Passo a passo

### 1. Escolha a região

Escolha pela latência — ela vai direto para a qualidade da transmissão.

| Região | Latência a partir de SP | Onde |
|---|---|---|
| Santiago / Valparaíso (CL) | ~40 ms | Oracle (free tier), Vultr |
| Bogotá (CO) | ~90 ms | Oracle (free tier) |
| Miami (EUA) | ~120 ms | Vultr, DigitalOcean |
| México | ~148 ms | *medido no perfil que testamos* |
| Europa | ~200 ms | Hetzner |

> **Oracle:** a *home region* é definida no cadastro e **não pode ser
> alterada**, e o Always Free só existe nela. Se a conta ficou com outra região, é
> preciso outra conta (Santiago ou Bogotá) ou uma VPS paga em outro provedor.

### 2. Crie a VPS

Na Oracle Cloud (free tier):

- **Shape:** `VM.Standard.A1.Flex` (ARM) — o mais generoso do free tier. Sem
  capacidade, `VM.Standard.E2.1.Micro` (x86) serve; um túnel WireGuard não
  precisa de força.
- **Imagem:** Ubuntu 22.04 ou 24.04.
- **Guarde a chave SSH** oferecida no fim — é o único acesso à máquina.

O free tier inclui 10 TB de saída por mês, muito mais do que uma transmissão
consome.

### 3. Suba o servidor

> **Servidor já no ar, com clientes usando?** Pare aqui e veja
> [Migrando um servidor que já está no ar](#migrando-um-servidor-que-já-está-no-ar).
> Subir o compose direto gera credenciais novas e invalida os tokens de conexão já distribuídos.

```sh
# na sua máquina
ssh ubuntu@SEU_IP mkdir -p discord-go-vpn
# a imagem também empacota o setup do banco do painel (ver server/Dockerfile)
ssh ubuntu@SEU_IP mkdir -p discord-go-vpn/panel/lib discord-go-vpn/panel/scripts
scp -r server go.mod go.sum cmd internal ubuntu@SEU_IP:~/discord-go-vpn/
scp panel/package-lock.json ubuntu@SEU_IP:~/discord-go-vpn/panel/
scp panel/scripts/setup.ts ubuntu@SEU_IP:~/discord-go-vpn/panel/scripts/
scp panel/lib/env.ts panel/lib/mongo-names.ts panel/lib/indexes.ts ubuntu@SEU_IP:~/discord-go-vpn/panel/lib/

# no servidor
ssh ubuntu@SEU_IP
curl -fsSL https://get.docker.com | sudo sh

cd ~/discord-go-vpn/server
sudo docker compose up -d --build
sudo docker compose logs provisiond     # a impressão digital do certificado sai aqui
```

O servidor precisa de Docker e de mais nada — nem Go, nem WireGuard instalado. O
`provisiond` é compilado dentro da imagem, na arquitetura da VPS (funciona em
ARM).

Antes de subir, crie o `server/.env` com o `MONGODB_URI` — veja o
[`.env.example`](.env.example). É no Mongo que ficam os convites que dão acesso:
sem ele, ou com o banco inacessível na partida, o `provisiond` encerra, e o
Compose tenta de novo. Na primeira subida o container gera o que falta e
**preserva no volume** (lista completa em [Arquivos no volume](#arquivos-no-volume)).

> As portas 80 e 443 são publicadas mesmo sem o perfil `panel`. Se algo no host
> já usa essas portas, o `docker compose up` falha.

### 4. Libere as portas

| Porta | Para quê | Quando |
|---|---|---|
| **51820/udp** | o túnel | sempre |
| **51821/tcp** | clientes pedirem acesso | sempre |
| **51822/udp** | as salas | sempre |
| **80/tcp e 443/tcp** | Caddy e Let's Encrypt | só com o painel |

Na Oracle há **duas barreiras**, e o sintoma das duas é o mesmo: o handshake
nunca acontece, sem mensagem de erro.

**1. A Security List da VCN** (console web):

> Networking → Virtual Cloud Networks → sua VCN → Security Lists → Default
> Security List → **Add Ingress Rule** — Source `0.0.0.0/0`, uma regra para
> cada porta da tabela acima, com o protocolo certo (UDP ou TCP).

**2. O iptables da imagem.** A imagem Ubuntu da Oracle tem um `REJECT` no fim
das cadeias `INPUT` e `FORWARD`. O Docker costuma inserir as próprias regras
acima dele, mas se o handshake não acontecer, confira com
`sudo iptables -L FORWARD -n --line-numbers` e libere à mão:

```sh
sudo iptables -I INPUT 1 -p udp --dport 51820 -j ACCEPT
sudo iptables -I INPUT 1 -p tcp --dport 51821 -j ACCEPT
sudo iptables -I INPUT 1 -p udp --dport 51822 -j ACCEPT
# com o painel:
sudo iptables -I INPUT 1 -p tcp --dport 80  -j ACCEPT
sudo iptables -I INPUT 1 -p tcp --dport 443 -j ACCEPT
```

### 5. Distribua o acesso

O cliente não embute nada: o mesmo executável serve para qualquer servidor.
Quem usa entra com uma conta, criada com uma **chave de acesso** que o
[painel](#painel-perfil-panel) gera e que dá para mandar com a mensagem pronta
(veja [Quem pode criar conta](#quem-pode-criar-conta)).

O **token de conexão** (`dgv1_…`) é o acesso da v1 e de um app Android sem conta. O painel não
cria nem revoga mais nenhum, e os que existem só ligam o túnel até o
[corte da v1](#o-corte-da-v1). O Shade v2 de PC não aceita token: entra com uma conta, criada
com uma **chave de acesso** que o painel gera. Quem vem da v1 não precisa de uma:
o app acha o token que ficou no PC e o usa no lugar dela (veja
[Quem pode criar conta](#quem-pode-criar-conta)).

### 6. Confira

```sh
sudo docker compose exec wireguard wg show
```

Um cliente conectado aparece com `latest handshake` recente. Se ele nunca
aparecer, o problema é uma das [duas barreiras da Oracle](#4-libere-as-portas).

## Painel (perfil `panel`)

O painel na Cloudflare e o navegador do admin precisam de um certificado que uma
autoridade conheça, e o do `provisiond` é [autoassinado](#por-que-é-assim). O
Caddy resolve isso sem tocar no certificado que os clientes fixam.

**1. DNS:** crie um registro A de um subdomínio (ex.: `vpn-api.seudominio.com`)
para o IP da VPS, e libere 80/443 ([passo 4](#4-libere-as-portas)).

**2. `server/.env`:**

```sh
PANEL_DOMAIN=vpn-api.seudominio.com
PANEL_ORIGIN=https://painel.seudominio.com    # a URL do painel, para o CORS
MONGODB_URI=mongodb+srv://...                  # usuário do Atlas só do servidor
VPN_LIVE_SECRET=...                            # openssl rand -base64 32
# VPN_PANEL_SECRET vazio: é gerada e guardada no volume
```

**3. Suba com o perfil:**

```sh
sudo docker compose --profile panel up -d
```

**4. Leve os valores para os secrets do Worker do painel.** Os dois lados precisam do **mesmo valor**:

| No painel (Cloudflare) | Vem de |
|---|---|
| `PROVISIOND_URL` | `https://` + `PANEL_DOMAIN` |
| `VPN_PANEL_SECRET` | `sudo docker compose exec provisiond cat /etc/wireguard/panel-actions.token` (num volume antigo, veja [Arquivos no volume](#arquivos-no-volume)) |
| `VPN_LIVE_SECRET` | o valor que você definiu no `.env` |

O Caddy expõe só `/admin/*`, sem buffer (o stream precisa disso); qualquer outro
caminho responde 404.

> **O Mongo não é só métrica.** É nele que o `provisiond` confere os convites e
> registra as máquinas, por isso o `MONGODB_URI` é obrigatório. Com o Atlas fora
> do ar depois da partida, um convite que está no cache continua entrando; os
> outros recebem `503` até o banco voltar a responder, sem esperar o cache. O
> `503` não apaga o token guardado no cliente; um `401` apagaria, e por isso o
> `provisiond` não sobe sem o banco.

## Migrando um servidor que já está no ar

Os tokens de conexão distribuídos fixam a impressão digital do certificado, que
mora em arquivos no servidor; um volume vazio faria o container gerar um
certificado novo e inutilizar esses tokens de forma permanente.

Com a `wg0` já de pé no host (`wg-quick@wg0`), suba só o `provisiond` em
container, sem derrubar ninguém. Ele usa as credenciais de `/etc/wireguard`, e o
Caddy sobe junto, na rede do host:

```sh
sudo docker compose -f docker-compose.host.yml up -d
```

Pré-requisito: `/etc/wireguard` com as credenciais atuais. A VPS não precisa do
código-fonte: o compose roda a imagem publicada no GHCR para o commit em
`PROVISIOND_TAG` no `.env` (o [deploy contínuo](#deploy-contínuo) cuida disso);
sem `PROVISIOND_TAG`, roda a tag `latest` local, que `up --build` gera com o
código presente.

> Esse arquivo não traz `ENDPOINT` nem `PANEL_DOMAIN`: **defina os dois no
> `.env`**. Sem `ENDPOINT`, o IP público é descoberto na partida.

O `wg0.conf` do host não é gerado pelo `wg-up.sh`, então copie de lá o `PostUp`
e o `PostDown`, trocando `${NIC}` e `${BLOCKED_DESTINATIONS}` pelos valores. Sem
os `REJECT`, quem tem um convite alcança pelo túnel a rede privada da VPS, os
outros peers e o serviço de metadata da nuvem (`169.254.169.254`).

## Deploy contínuo

Vale para o servidor no modo acima (`docker-compose.host.yml`). Um merge na
`main` não faz deploy: a produção sai em blocos de PRs
([`docs/process.md`](../docs/process.md)), quando o dono roda *Actions → Deploy
→ Run workflow* ([`deploy.yml`](../.github/workflows/deploy.yml)). Esse workflow
confere que o CI passou no commit (`make e2e` incluso) e chama o
[`deploy-server.yml`](../.github/workflows/deploy-server.yml) antes do painel:

1. constrói a imagem e publica em `ghcr.io/bumaruf/discord-go-vpn/provisiond:<sha>`;
2. entra por SSH na VPS com uma chave que só executa o [`deploy.sh`](deploy.sh),
   mandando pela entrada as [configurações do `.env`](#configurações-pelo-github);
3. o `deploy.sh` baixa a imagem; se o `deploy.sh` dela for diferente, instala e
   roda o novo; grava as configurações e o commit (`PROVISIOND_TAG`) no `.env`,
   instala o `docker-compose.host.yml` e o `Caddyfile` da imagem, roda o
   `npm run setup` do painel (empacotado na imagem como `db-setup.cjs`, com o
   `MONGODB_URI` do `.env`), que cria o que faltar de coleções e índices, sobe os
   serviços (só os que mudaram são recriados), recarrega o Caddy se o
   `Caddyfile` mudou e espera o `GET /health` responder `200` por até ~1 min. Se
   o setup falhar, nenhum serviço é tocado; se o `/health` não responder, `.env`,
   `Caddyfile` e compose voltam ao que eram. Nos dois casos o workflow falha.

Recriar o `provisiond` não derruba ninguém: os acessos atravessam o restart
(veja [Tempos e limites](#tempos-e-limites)). Como o `deploy.sh` se atualiza
pela imagem, quem faz merge na `main` e roda o deploy controla o que ele roda
como root na VPS. O painel só sobe se este deploy passar.

### Configurações pelo GitHub

No environment `vps`, estes valores vão para o `.env` a cada deploy. Cada um
substitui a sua linha; um que não estiver cadastrado esvazia a sua. As outras
linhas do `.env`, como `MONGODB_URI` e os segredos do painel, ficam como estão.

| No GitHub | Tipo | Valor |
|---|---|---|
| `ADMIN_EMAILS` | secret | o da [tabela de variáveis](#variáveis-de-ambiente); o log do Actions é público e mostraria uma variable |
| `APP_URL`, `MAIL_FROM`, `ROOMS`, `ROOMS_ENDPOINT`, `LEGACY_CUTOFF` | variable | os da [tabela de variáveis](#variáveis-de-ambiente) |
| `SENTRY_DSN` | variable | o DSN do projeto do servidor no Sentry. Cadastre **depois** do primeiro deploy de uma versão com os [relatórios de erro](#relatórios-de-erro): um `deploy.sh` anterior recusa a chave. Esvaziar a variable não apaga a linha do `.env`; apague-a na VPS |
| `RESEND_API_KEY` | secret | a chave da API do Resend |
| `PREVIEW_DOMAIN`, `PREVIEW_DEPLOY_KEY` | variable | os do [ambiente de preview](#ambiente-de-preview) |

Para mudar só uma configuração, sem commit novo: *Actions → Deploy server →
Run workflow* na `main`.

**Rollback:** em *Actions → Deploy server → Run workflow*, informe o SHA de um
commit anterior; a imagem é reconstruída se não existir.

### Preparação (uma vez)

Na VPS, na pasta do `docker-compose.host.yml` (aqui `~/dgb/server`). Um
`deploy.sh` anterior às configurações pelo GitHub não se atualiza sozinho:
reinstale-o com as duas primeiras linhas abaixo, uma vez.

```sh
# o script, com dono root: quem o edita ganha root pelo sudo abaixo
curl -fsSL -o /tmp/deploy.sh https://raw.githubusercontent.com/bumaruf/shade/main/server/deploy.sh
sudo install -o root -g root -m 755 /tmp/deploy.sh ~/dgb/server/deploy.sh

# fixe a versão que já roda, para o primeiro deploy ter para onde voltar
sudo docker tag dgb-provisiond:latest ghcr.io/bumaruf/discord-go-vpn/provisiond:<sha atual>
echo "PROVISIOND_TAG=<sha atual>" >> ~/dgb/server/.env

# usuário só para o deploy, que pode rodar como root apenas o deploy.sh
sudo adduser --disabled-password --gecos "" deploy
echo "deploy ALL=(root) NOPASSWD: /home/ubuntu/dgb/server/deploy.sh" | sudo tee /etc/sudoers.d/deploy
sudo chmod 440 /etc/sudoers.d/deploy
```

Gere a chave fora da VPS (`ssh-keygen -t ed25519 -N "" -f deploy_key`) e
autorize a pública no usuário `deploy` com comando forçado: qualquer coisa que
a chave peça vira só o argumento do `deploy.sh`, que recusa o que não for um
SHA, e a entrada só aceita as configurações da tabela acima.

```text
# /home/deploy/.ssh/authorized_keys
restrict,command="sudo -n /home/ubuntu/dgb/server/deploy.sh \"$SSH_ORIGINAL_COMMAND\"" ssh-ed25519 AAAA… github-deploy
```

No GitHub:

- *Settings → Environments → `vps`*: em *Deployment branches*, só a
  `main`; os secrets `DEPLOY_SSH_KEY` (a chave privada), `DEPLOY_HOST` (IP da
  VPS) e `DEPLOY_KNOWN_HOSTS` (saída de `ssh-keyscan -t ed25519 <IP>`,
  conferida contra a da VPS).
- O GHCR cria o pacote privado no primeiro push, e o deploy falha no `docker
  pull`, sem mexer no servidor. Em *Packages → provisiond → Package settings*,
  deixe a imagem **pública** e rode o workflow de novo: a VPS baixa sem login, e
  a imagem não contém segredos (eles ficam no `.env` e em `/etc/wireguard`).

## Quem pode criar conta

Só três coisas criam uma conta; quem já tem a sua entra só com o e-mail:

- **Uma chave de acesso** (`SHADE-XXXX-XXXX-XXXX`), criada em *Convites* no
  painel: individual (uma pessoa) ou de grupo, com número de pessoas e validade.
  Revogar impede contas novas e não mexe nas que já existem.
- **Um convite da v1 ainda ativo.** O app manda o token só para o servidor que o
  próprio token nomeia, com o certificado conferido, e recebe um passe que vale
  10 minutos e só para aquele e-mail. O convite não dá mais do que dava como
  token: o individual cria **uma** conta; o de grupo, tantas quanto o seu limite
  de conexões, ou quantas forem se ele não tem limite. Revogado ou vencido, não
  cria nenhuma; o `LEGACY_CUTOFF` não muda isso. Criar a conta não gasta nem revoga
  o token: até o [corte](#o-corte-da-v1), os outros PCs e o app Android seguem com ele.
- **Estar no `ADMIN_EMAILS`.**

## Liberando a v2 aos poucos

A v2 entra no servidor de produção sem mudar nada para quem usa a v1. Os tokens
`dgv1_`, a rota `/lease` e a `wg0` seguem iguais (com o `LEGACY_CUTOFF`
vazio). Quem entra na v2 é quem tem uma chave ou um token; as salas ficam atrás de
uma variável do ambiente `vps` do GitHub, que o deploy grava no `.env` (editar o
`.env` à mão não dura até o próximo deploy):

- **`ROOMS`**: no `docker-compose.host.yml` ela vem desligada (`0`). O
  `provisiond` sobe só com a `wg0`, e as salas ficam fora do ar, mesmo com a
  `wg1` de pé, até você ligar a chave. Para desligar de novo, volte a
  variável para `0` (ou apague) e rode o *Deploy server*; os peers que já
  estavam na `wg1` só saem com `sudo systemctl stop wg-quick@wg1`.

Os clientes da v1 só mudam quando sai uma release: **não marque tag** enquanto
a v2 estiver em teste. Quem testa usa os builds de teste (abaixo), que nunca se
atualizam sozinhos.

**1. Antes do merge da v2 na `main`**, que publica o servidor e o painel,
cadastre as [configurações no GitHub](#configurações-pelo-github): pelo menos
`ADMIN_EMAILS`, `APP_URL` (o painel, que tem a página das salas e a do botão do
e-mail da v1), `MAIL_FROM` e `RESEND_API_KEY`, e
reinstale o `deploy.sh` na VPS ([Preparação](#preparação-uma-vez)). O deploy
cria os índices novos, instala o `Caddyfile` que serve `/v2/*` e recarrega o
Caddy.

No painel se entra só por e-mail, com uma conta de administrador: sem o seu
e-mail em `ADMIN_EMAILS`, você fica de fora.

**2. Clientes de teste.** `git push origin main:test-build` roda o
[`test-build.yml`](../.github/workflows/test-build.yml), que gera o artefato
`shade-test`: o Shade de Linux (o executável e os pacotes), o de Windows (o
`.exe` e o instalador) e o APK, com a versão `dev`, que nunca se atualiza. O
APK se instala ao lado do app de verdade, como **Shade (teste)**. Num PC que
usa a v1, não rode o `install.sh`, um pacote, o instalador nem o `shade.exe`
da v2 (que se instala sozinho ao abrir): eles substituem o cliente instalado;
teste a v2 numa VM ou em outro PC. Os dois clientes usam a mesma
interface no PC, então pare o túnel da v1 antes de subir o da v2.

**3. Salas.** Elas precisam da `wg1` no host. Copie o
[`rooms-firewall.sh`](rooms-firewall.sh) para `/usr/local/bin/`, gere as
chaves com `wg genkey | tee rooms-private.key | wg pubkey > rooms-public.key`
em `/etc/wireguard` (com `umask 077`) e crie o `/etc/wireguard/wg1.conf`:

```ini
[Interface]
Address = 10.20.0.1/16
ListenPort = 51822
PrivateKey = <o conteúdo de rooms-private.key>
PostUp = /usr/local/bin/rooms-firewall.sh up %i
PostDown = /usr/local/bin/rooms-firewall.sh down %i
```

Suba com `sudo systemctl enable --now wg-quick@wg1`, libere a 51822/udp
([passo 4](#4-libere-as-portas)), ponha a variável `ROOMS` em `1` no ambiente
`vps` do GitHub e rode o workflow *Deploy server*. As regras
do `rooms-firewall.sh` só pegam o tráfego da `wg1`; a `wg0` não muda.

**4. Abrindo para todos:** siga [o corte da v1](#o-corte-da-v1).

## O corte da v1

A partir do `LEGACY_CUTOFF`, um token `dgv1_` não liga mais o túnel, mas ainda
cria a conta da v2: quem vem da v1 só digita o e-mail e o código.

| O quê | Depois do corte |
|---|---|
| `/lease`, `/renew` e `/release` com um token | `410` com o aviso para atualizar e entrar com o e-mail. Um `401` faria a v1 apagar o token salvo, que ainda serve para criar a conta |
| `/v2/auth/pass` (o token no lugar da chave) | igual a antes: vale para um convite ativo, com o mesmo limite de tentativas |
| Um túnel da v1 de pé | cai no deploy que liga o corte: o `provisiond` não readota o acesso e tira o peer da `wg0`. Com uma data futura, cai em até 30 s depois dela. O programa da v1 percebe na renovação seguinte, em até 60 s, tenta mais três vezes em uns 10 s e devolve o Discord à rede normal. Se o `provisiond` anterior caiu sem gravar o `leases.json`, o túnel dura até essa renovação, e o peer sai depois, na limpeza de [peers órfãos](#tempos-e-limites) |
| Contas: túneis e salas | nada muda, também para quem entrou com a conta no app da `v1.1.3` ou da `v1.1.4` |

**No dia do lançamento, nesta ordem:**

1. Faça o deploy do servidor e do painel (*Actions → Deploy* na `main`, com o
   site desmarcado) e o `LEGACY_CUTOFF` ainda vazio, para o servidor já responder `410`, e não `401`, quando o corte valer.
2. Marque a tag `v2.0.0` e espere a release sair como a mais recente
   (*latest*), com o `update.json`: é por ela que a v1 se atualiza ao abrir. Aí faça o
   deploy do site: os downloads dele apontam para os arquivos dessa release.
3. No environment `vps`, ponha em `LEGACY_CUTOFF` a data do dia (uma data já
   passada também serve; a data sozinha é a meia-noite UTC, 21h do dia anterior
   em Brasília) e rode *Actions → Deploy server* na `main`. A v1 cai aí.
4. Confira: um PC com a v1, fechado e aberto, vira v2 e cria a conta só com o
   e-mail e o código.
5. Só então apague as releases antigas, se quiser. **Mantenha a tag `v1.1.3` no
   git**: o `make e2e` compila a v1 a partir dela.

Para voltar atrás, esvazie o `LEGACY_CUTOFF` e rode o *Deploy server*: os
tokens continuam salvos e a v1 volta a conectar sozinha.

## Ambiente de preview

Os Previews do painel (`pr-<n>-…workers.dev`) falam com um `provisiond` só
deles, na mesma VPS, para que testar num Preview nunca mexa em quem usa a
produção. Ele roda o [`docker-compose.preview.yml`](docker-compose.preview.yml)
no projeto `govpn-preview`, com o WireGuard dentro do próprio contêiner:

| | Produção | Preview |
|---|---|---|
| túnel, rotas dos clientes, salas | 51820/udp, 51821/tcp, 51822/udp | 51830/udp, 51831/tcp, 51832/udp |
| sub-rede | `10.9.0.0/24` (`wg0` do host) | `10.9.1.0/24` (`wg0` do contêiner) |
| banco | `vpn` | `vpn_preview` |
| `.env`, volume | `.env`, `/etc/wireguard` | `preview/.env`, `govpn-preview-wg-data` |
| rotas do painel | `PANEL_DOMAIN` | `PREVIEW_DOMAIN`, no mesmo Caddy |

**Como sobe.** Um pull request que muda a imagem do `provisiond` roda, depois
de `make test` e `make lint`, o
[`deploy-preview-server.yml`](../.github/workflows/deploy-preview-server.yml):
publica a imagem do commit, entra na VPS com a chave do preview, que só roda
`deploy.sh preview <sha>` ([`deploy-preview.sh`](deploy-preview.sh)), e grava
na configuração base dos Previews da Cloudflare o endereço e os segredos desse
servidor. Vale o último pull
request publicado. Para publicar outro commit (a `main`, por exemplo): *Actions
→ Deploy preview server → Run workflow*. Um Preview já no ar só pega
configurações novas no próximo push do seu pull request.

O `deploy-preview.sh` só toma da imagem do pull request o `provisiond` e o
setup do banco: o compose e o próprio script vêm do deploy de produção, e ele
nunca toca nos serviços, no `.env` ou na `wg0` da produção. Na primeira vez,
gera no `preview/.env` os segredos do painel (`VPN_PANEL_SECRET`,
`VPN_LIVE_SECRET`, `AUTH_SECRET`), que se mantêm entre deploys.

**Preparação (uma vez):**

1. **DNS:** um registro `A` do `PREVIEW_DOMAIN` (por exemplo
   `vpn-api-preview.bumaruf.dev`) para o IP da VPS, sem proxy da Cloudflare.
2. **Chave:** `ssh-keygen -t ed25519 -N "" -f preview_deploy_key`.
3. **Environment `vps`:** as variables `PREVIEW_DOMAIN` e
   `PREVIEW_DEPLOY_KEY` (o conteúdo de `preview_deploy_key.pub`). O próximo
   deploy de produção instala o compose e o script do preview, autoriza a chave
   no usuário `deploy` com o comando forçado do preview e serve o
   `PREVIEW_DOMAIN` no Caddy.
4. **Environment `vps-preview`**, aberto a todas as branches:
   - secrets `DEPLOY_SSH_KEY` (a chave privada `preview_deploy_key`),
     `DEPLOY_HOST` e `DEPLOY_KNOWN_HOSTS` (os mesmos do `vps`),
     `PREVIEW_ADMIN_EMAILS` (quem entra nos Previews como admin) e
     `PREVIEW_MONGODB_URI`: um usuário do Atlas só com acesso ao
     `vpn_preview`. Nunca o da produção, porque o código do pull request roda
     com ele;
   - variable `PREVIEW_PANEL_ORIGIN`
     (`https://*-discord-go-vpn-panel.<subdomínio>.workers.dev`, para o CORS
     do ao vivo).
5. Rode *Actions → Deploy preview server → Run workflow*.

**Entrar num Preview:** o login é por e-mail, e o servidor de preview não tem o
Resend. O código sai no log dele, na VPS:
`sudo docker compose -p govpn-preview logs provisiond`.

Para clientes de teste entrarem no preview, libere também 51830/udp,
51831/tcp e 51832/udp ([passo 4](#4-libere-as-portas)) e gere os builds de
teste com `TEST_SERVER` apontando para o `PREVIEW_DOMAIN`; o painel não precisa
delas.

Para desligar: `sudo docker compose -p govpn-preview down` na VPS (o volume
fica, com as chaves do preview) e esvazie `PREVIEW_DEPLOY_KEY`.

## Referência

### Variáveis de ambiente

Só o `MONGODB_URI` é obrigatório; o [`.env.example`](.env.example) é um modelo do `server/.env`.

| Variável | Padrão | Para quê |
|---|---|---|
| `ENDPOINT` | descoberto sozinho | endereço que os clientes discam, **`host:porta`**: definido, a porta não é acrescentada |
| `ROOMS_ENDPOINT` | o host do `ENDPOINT` com a porta 51822 | endereço das salas que os clientes discam, **`host:porta`** |
| `ROOMS` | `1`; `0` no `docker-compose.host.yml` | `0` sobe o `provisiond` sem esperar a `wg1` e com as salas desligadas, mesmo que a `wg1` exista |
| `PANEL` | `1` | `0` impede a geração automática da secret das ações do painel* |
| `MONGODB_URI`, `MONGODB_DB` | obrigatório, `vpn` | convites, dispositivos e métricas; sem o banco, o `provisiond` não sobe |
| `VPN_PANEL_SECRET` | gerada | ações do painel |
| `VPN_LIVE_SECRET` | — | assina o stream ao vivo; sem ela, `/admin/live` responde 404 |
| `PANEL_ORIGIN` | — | URL do painel liberada no CORS do stream; um `*` vale por um trecho sem `.`, como o `pr-20` dos Previews |
| `WG_SUBNET` | `10.9.0.0/24` | sub-rede do túnel, sempre um `/24`: a `wg0` fica com o `.1` e os clientes recebem de `.10` a `.250` |
| `PANEL_DOMAIN` | — | domínio do Caddy, que serve `/admin/*` ao painel e `/v2/*` ao app |
| `APP_URL` | — | endereço das páginas públicas (sala, botão Autorizar do e-mail da v1), ex.: `https://vpn.seudominio.com` |
| `ADMIN_EMAILS` | — | e-mails, separados por vírgula, que criam conta sem chave de acesso e sempre têm papel de admin |
| `RESEND_API_KEY` | — | envia os e-mails de login pelo [Resend](https://resend.com); sem ela, o código só aparece no log (serve para testes) |
| `RESEND_API_URL` | API do Resend | outro endereço para a API do Resend; só os testes de ponta a ponta usam, apontando para um Resend falso |
| `LEGACY_CUTOFF` | — | data (`AAAA-MM-DD`, meia-noite UTC) ou hora RFC 3339 em que os tokens `dgv1_` da v1 deixam de ligar o túnel; eles ainda criam a conta ([o corte da v1](#o-corte-da-v1)). Vazia, continuam ligando |
| `SENTRY_DSN` | — | para onde vão os [relatórios de erro](#relatórios-de-erro); vazia, nada é enviado |
| `SENTRY_ENVIRONMENT` | `production` | separa os relatórios de outro servidor; o preview usa `preview` |
| `PROVISIOND_TAG` | — | o commit no ar, que o `deploy.sh` grava; é a versão nos relatórios de erro |
| `MAIL_FROM` | — | remetente dos e-mails, ex.: `Shade <login@seudominio.com>`; obrigatório com `RESEND_API_KEY` |
\* `PANEL=0` **não** desliga as rotas por completo: uma rota continua ativa se
a secret dela for definida explicitamente, e `/admin/live` depende só de
`VPN_LIVE_SECRET`.

### Arquivos no volume

Em `/etc/wireguard` (volume `dgb-wg-data`). Para ler um:
`sudo docker compose exec provisiond cat /etc/wireguard/<arquivo>`.

| Arquivo | O que é | Gerado quando |
|---|---|---|
| `server-private.key`, `server-public.key` | chaves do servidor | primeira subida |
| `wg0.conf` | configuração da interface | toda subida |
| `provisiond.crt`, `provisiond.key` | certificado autoassinado (fixado pelos clientes) | primeira subida |
| `panel-actions.token` | secret das ações do painel | se `VPN_PANEL_SECRET` vazia e `PANEL=1` |
| `rooms-private.key`, `rooms-public.key` | chaves da `wg1` (salas) | primeira subida |
| `wg1.conf` | configuração da interface das salas | toda subida |
| `rooms.json` | conexões de sala ativas, para atravessar um restart | ao parar o `provisiond`; apagado assim que o seguinte o lê |
| `error-reports/` | relatórios de erro à espera de envio, os códigos enviados no último dia e o último crash | no primeiro erro |
| `leases.json` | acessos ativos, para atravessar um restart | ao parar o `provisiond`; apagado assim que o seguinte o lê |

Um `provisiond.token` que tenha sobrado de versões antigas não é mais lido. Um arquivo de token vazio é tratado como ausente e gerado de novo; se a geração
falhar, o `provisiond-up.sh` para sem gravar nada.

### Rotas do `provisiond`

HTTPS na porta 51821. Pelo Caddy, as `/admin/*` (painel) e as `/v2/*` (app da v2, com o certificado público do domínio).

| Método | Rota | Autenticação | O que faz |
|---|---|---|---|
| `POST` | `/lease` | convite (individual ou global) no corpo; recusado com `410` depois do `LEGACY_CUTOFF`, como em `/renew` e `/release` | cria um acesso e registra a máquina: `{token, pubkey, label, os_user}` → endereço, chave do servidor, endpoint e `ttl_seconds` |
| `POST` | `/renew` | o mesmo token do `/lease` | renova o acesso; `410` se já expirou ou se o acesso é de outro convite |
| `POST` | `/release` | idem | devolve o acesso na hora; `ok` sem efeito se ele não existe ou é de outro convite |
| `GET` | `/health` | nenhuma | `200` enquanto o `wg` lê a interface, `503` quando não; não consulta o Mongo |
| `GET` | `/v2/health` | nenhuma | o mesmo, pelo domínio público: é o que o monitor de uptime consulta |
| `GET` | `/admin/live` | `Bearer` com tíquete assinado por `VPN_LIVE_SECRET` | stream SSE, 1 evento/s, fecha após 10 min |
| `POST` | `/admin/leases/{id}/disconnect` | `Bearer VPN_PANEL_SECRET` | derruba um acesso; o painel não chama |
| `POST` | `/admin/devices/{id}/block` | `Bearer VPN_PANEL_SECRET` | bloqueia o dispositivo: grava `blockedAt`, derruba seus acessos (também a conexão de sala da conta, se for dele) e recusa os próximos; `400` se o dispositivo não existe |
| `POST` | `/admin/devices/{id}/unblock` | `Bearer VPN_PANEL_SECRET` | desbloqueia o dispositivo |
| `POST` | `/admin/invites/{id}/revoke` | `Bearer VPN_PANEL_SECRET` | revoga o convite e derruba suas máquinas |
| `POST` | `/admin/invites/{id}/reactivate` | `Bearer VPN_PANEL_SECRET` | reativa o convite |
| `GET` | `/admin/invites` | `Bearer VPN_PANEL_SECRET` | os 100 convites mais novos, com a contagem de dispositivos |
| `POST` | `/admin/invites` | `Bearer VPN_PANEL_SECRET` | grava um convite da v1, só com o hash do código; o painel não chama mais; `409` depois do `LEGACY_CUTOFF` |
| `DELETE` | `/admin/invites/{id}` | `Bearer VPN_PANEL_SECRET` | apaga o convite (o painel revoga antes); `404` se não existe |
| `PUT` | `/admin/invites/{id}/max-leases` | `Bearer VPN_PANEL_SECRET` | troca o limite de acessos de um convite da v1 (`null` tira) e já vale no próximo `/lease`; o painel não chama mais |
| `GET` | `/admin/devices` | `Bearer VPN_PANEL_SECRET` | as 500 máquinas vistas por último e os nomes dos convites |
| `GET` | `/admin/usage?from=AAAA-MM-DD[&device=id]` | `Bearer VPN_PANEL_SECRET` | consumo somado por dia, do servidor ou de uma máquina; cache de 30 s |
| `POST` | `/admin/audit` | `Bearer VPN_PANEL_SECRET` | grava uma linha da auditoria das ações do painel |
| `POST` | `/admin/access-keys` | `Bearer VPN_PANEL_SECRET` | cria uma chave de acesso `{label, kind, max_signups, expires_at, created_by}` → `key`; `individual` vale para uma pessoa |
| `GET` | `/admin/accounts` | `Bearer VPN_PANEL_SECRET` | as contas, com papel, status e se o app está nas salas agora |
| `POST` | `/admin/accounts/{id}/suspend`, `/activate` | `Bearer VPN_PANEL_SECRET` | suspender derruba na hora as sessões, os túneis e a conexão de sala; reativar devolve o acesso |
| `PUT` | `/admin/accounts/{id}/role` | `Bearer VPN_PANEL_SECRET` | `{role}`: `user` ou `admin` (quem está em `ADMIN_EMAILS` é sempre admin) |
| `GET`, `DELETE` | `/admin/rooms`, `/admin/rooms/{id}` | `Bearer VPN_PANEL_SECRET` | todas as salas com membros; apagar qualquer sala, `404` se ela não existe mais |
| `GET`, `PUT` | `/admin/settings` | `Bearer VPN_PANEL_SECRET` | quem cria salas (`everyone`, `admins`), salas por conta, limite padrão de pessoas e túneis do Discord por conta; vale em até 30 s |
| `GET` | `/admin/overview` | `Bearer VPN_PANEL_SECRET` | contas, salas, conexões de sala, caminhos diretos e o `LEGACY_CUTOFF` (`null` sem data) |
| `POST` | `/v2/auth/login` | nenhuma | começa um login: `{email, device_name, typed_code, access_key?, nickname?}` → `request_id` e `poll_secret`; manda o e-mail com um código de 6 dígitos, que nunca vai na resposta. Um e-mail sem conta e sem chave recebe só `access_key_required`. Sem `nickname`, a conta nova fica sem apelido (`""`) até um `PATCH /v2/me`. Sem `typed_code` (os clientes da v1), o e-mail leva o botão Autorizar, a resposta traz o código de 4 dígitos que o app mostra, a chave pode vir em `invite_code` e sem conta e sem chave é `404`. `410` chave que não vale; `429` nos [limites](#tempos-e-limites) |
| `POST` | `/v2/auth/code` | `poll_secret` no corpo | `{request_id, poll_secret, code}`: o código digitado; cria a conta no cadastro e devolve a sessão `gvs_`, como o `poll` aprovado. `422` código errado; `410` na última tentativa errada, vencido, já usado ou de um pedido com botão; `429` nos [limites](#tempos-e-limites) |
| `POST` | `/v2/auth/pass` | o convite da v1 no corpo | `{token, email}` → `access_key`: um passe que vale como chave só para esse e-mail, por 10 min. O app chama no endereço do token (`:51821`), com o certificado conferido; `401` revogado; vale também depois do `LEGACY_CUTOFF` |
| `POST` | `/v2/auth/poll` | `poll_secret` no corpo | só os clientes da v1: `pending` até o link ser confirmado; depois `approved` com o token `gvs_` da sessão, entregue uma vez só; `410` expirado ou já usado |
| `POST` | `/v2/auth/link` | token do link no corpo | o que a página do botão Autorizar mostra (e-mail, PC, código); não muda nada |
| `POST` | `/v2/auth/confirm` | token do link no corpo | aprova o pedido e cria a conta no cadastro |
| `POST` | `/v2/auth/logout` | `Bearer gvs_…` | encerra a sessão |
| `POST` | `/v2/auth/login-qr` | `Bearer gvs_…` | cria um QR de entrada: → `code` e `expires_at` |
| `POST` | `/v2/auth/login-qr/redeem` | o código no corpo | `{code, device_name}`: gasta o QR de entrada e devolve, como o `poll` aprovado, uma sessão `gvs_` nova da mesma conta; `410` vencido, usado ou desconhecido, sem dizer qual; `403` conta suspensa |
| `GET`, `PATCH` | `/v2/me` | `Bearer gvs_…` | a conta da sessão; `{nickname}` muda o apelido, também nas salas e na atividade que já passou: `400` fora das regras, `409` se o nome na sala que ele dá já é de outra conta do servidor |
| `GET`, `POST` | `/v2/rooms` | `Bearer gvs_…` | lista as salas da conta, com membros, endereços e o status de cada um: `online` (conectado, com a sala ligada), `switched_off` (conectado, com a sala desligada) ou nenhum dos dois, e `name_taken` para quem o nome na sala é de outro membro, que entrou antes; cria uma sala `{name, max_members}` com a conta como dona no `.1` |
| `GET` | `/v2/room-codes/{código}` | `Bearer gvs_…` | o que a tela de entrar mostra antes de entrar: nome, dono, membros e limite |
| `POST` | `/v2/rooms/join` | `Bearer gvs_…` | entra pelo código `{code}`; aqui e ao criar, `409` para uma conta sem apelido |
| `GET`, `PATCH`, `DELETE` | `/v2/rooms/{id}` | `Bearer gvs_…` | lê (só membros), renomeia ou muda o limite, apaga (só o dono) |
| `POST` | `/v2/rooms/{id}/leave`, `/kick`, `/transfer`, `/code` | `Bearer gvs_…` | sair; expulsar e passar a sala `{account_id}` e trocar o código (só o dono); expulsar também troca o código; passar para quem já é dono do máximo de salas recebe `409` |
| `POST` | `/v2/rooms/connection` | `Bearer gvs_…` | põe o peer do dispositivo na `wg1` `{pubkey, label, p2p, lan_endpoints, switched_off}` → endereços e rotas das salas ligadas, chave e endpoint da `wg1`; `switched_off` são os ids das salas desligadas naquele PC, e sem ele todas ficam ligadas; derruba a conexão anterior da conta; `409` para uma chave que outra conta ou a própria `wg1` usa; `423` para um dispositivo bloqueado da conta com o mesmo nome, qualquer que seja o usuário do sistema |
| `POST` | `/v2/rooms/connection/renew`, `/close` | `Bearer gvs_…` | `{id, direct, switched_off}`; a renovação devolve os endereços atuais das salas ligadas, então salas novas aparecem sem reconectar; `switched_off` troca as salas desligadas (ausente mantém, vazio liga todas, id que não é de uma sala da conta é ignorado), e `direct` conta para o painel com quem o app fala direto |
| `GET` | `/v2/rooms/peers` | `Bearer gvs_…` | quem a conta alcança nas suas salas, com os endereços das salas ligadas dos dois lados e, se os dois lados deixam, endpoints para a conexão direta |
| `GET` | `/v2/activity?limit=` | `Bearer gvs_…` | o feed de atividade das salas da conta, mais novo primeiro (30 por padrão, até 100) |
| `GET` | `/v2/events` | `Bearer gvs_…` | SSE: `peers` (a lista acima, a cada mudança e no início), `rooms` (busque as salas de novo; vem também quando um membro conecta, desconecta, liga ou desliga uma sala, ou muda o apelido) e `account` (busque a conta de novo); fecha a cada 30 min com `end` |
| `POST` | `/v2/links` | `Bearer gvs_…` | cria um envio por link (experimental): → `id` e `expires_at`; `429` com 3 links da conta em uso |
| `DELETE` | `/v2/links/{id}` | `Bearer gvs_…` | encerra o link |
| `GET` | `/v2/links/{id}/offer` | `Bearer gvs_…` | espera até 10 s alguém abrir o link: `{visit, sdp, mac}`, ou `204` se ninguém abriu |
| `POST` | `/v2/links/{id}/visits/{visit}/answer` | `Bearer gvs_…` | a resposta do app a quem abriu: `{sdp, mac}`, ou `{refused}` com `wrong_secret`, `busy` ou `failed`; `410` se a pessoa já saiu |
| `POST`, `OPTIONS` | `/v2/links/{id}/offer` | nenhuma, de qualquer origem (CORS) | o navegador deixa a oferta `{sdp, mac}` e espera até 10 s a resposta do app: `403` link com o segredo errado, `404` link que não existe, `409` quem enviou está offline, `423` outra pessoa está baixando, `429` tentativas demais, `502` o app não conseguiu abrir a conexão, `503` visitas demais esperando |
| `POST` | `/v2/lease` | `Bearer gvs_…` | o `/lease` de uma conta: `{pubkey, label, os_user}`; até 5 túneis do Discord ao mesmo tempo por conta |
| `POST` | `/v2/renew`, `/v2/release` | `Bearer gvs_…` | `{id}`; como `/renew` e `/release`, só para os acessos da própria conta |

O painel não tem conexão própria com o Atlas: tudo o que ele lê ou grava no
banco passa por essas rotas. Sem banco, elas respondem `503`.

As rotas de administração respondem **404** a qualquer método quando a secret
delas não está configurada.

### Salas (`wg1`)

A `wg1` escuta em **51822/udp** (libere essa porta no firewall da nuvem, como a 51820) e usa `10.20.0.0/16`: a sala *n* é `10.20.n.0/24`, até 254 salas e 253 membros cada. Ela não tem NAT e não alcança a internet, a `wg0` nem os serviços do próprio servidor (o host com `wg1` própria precisa da cópia atual do `rooms-firewall.sh`); o `rooms-firewall.sh` só encaminha pacotes dentro da mesma `/24`, e os allowed IPs de cada peer, que o `provisiond` define, já prendem a origem aos endereços daquela conta. Sem a `wg1` no ar, o `provisiond` sobe com as salas desligadas e as rotas delas respondem `404`.

**Conexão direta.** O servidor só apresenta os PCs: a cada 2 s ele lê na `wg1` de onde ouve cada um (o mapeamento do NAT dele) e manda esse endereço, mais os IPs da rede local que o app informou, para os colegas de sala conectados pelo `/v2/events`. Os apps então abrem o caminho direto entre si; enquanto ele não sai, o tráfego vai pela `wg1`. Quem desliga a conexão direta no app não tem os endereços mostrados nem recebe os dos outros.

**Envio por link (experimental).** O servidor só faz o encontro, em memória: guarda a oferta WebRTC do navegador pelos segundos que o app leva para responder. Ele não recebe os arquivos nem os nomes deles. As duas mensagens vão assinadas com o segredo que fica depois do `#` do link, que nunca chega ao servidor, então nem ele consegue abrir o link ou se pôr no meio. Um restart do `provisiond` apaga os links: o app avisa e a pessoa gera outro. Esse encontro não usa a `wg1`, e funciona num servidor sem salas.

### Tempos e limites

| O quê | Valor |
|---|---|
| Duração de uma conexão de sala | 180 s, renovada pelo app a cada 60 s |
| Salas por conta (como dona) | 10 |
| Pessoas por sala | 8 por padrão, de 2 a 253 |
| Envio por link | até 24 h, com o app aberto; 3 links por conta (no limite, o novo toma o lugar de um cujo app fechou); o app conta como offline depois de 30 s sem consultar |
| Quem abre um link, sem conta | em cada link, por rede (o IPv4, ou o `/64` do IPv6): 30 ofertas por minuto e 2 visitas esperando; cada oferta tem até 32 KiB, cada link até 8 visitas esperando, e o servidor todo até 256. Um link que não existe recebe `404` antes de o pedido ser lido e não gasta o limite de ninguém; o id tem 128 bits aleatórios |
| Leitura dos endpoints na `wg1` | a cada 2 s |
| Feed de atividade (`room_events`) | apagado depois de 90 dias |
| Validade de um pedido de login (código ou link) | 10 min, uma vez só |
| Pedidos de login | 5 e-mails por endereço de e-mail e 20 pedidos por rede (o IPv4, ou o `/64` do IPv6) a cada 15 min |
| Códigos digitados | 5 por pedido, certos ou errados. Errados: 20 por rede a cada 15 min e 20 por e-mail por hora, somando todos os IPs; daí em diante esse e-mail não recebe código por até uma hora (quem já entrou continua dentro, e um código certo zera a conta). Quem insiste o dia inteiro em adivinhar o código de alguém tem perto de 1 chance em 2 mil por dia, e manda uns 100 e-mails para a pessoa |
| Validade de um QR de entrada | 2 min, uma vez só |
| Duração de um acesso | 180 s, renovado pelo cliente a cada 60 s |
| Limpeza de acessos vencidos | a cada 30 s (um cliente morto sai em ~3,5 min) |
| Restart | ao parar (`SIGTERM`), o `provisiond` grava os acessos em `leases.json`; o seguinte readota os que não venceram e cujo peer continua na `wg0` com o mesmo endereço, e ninguém reconecta (menos os acessos de token depois do [corte da v1](#o-corte-da-v1), que caem). O tráfego dos segundos em que nenhum dos dois roda não entra no consumo |
| Peers órfãos | um restart sem `leases.json` (queda, `kill -9`) deixa na `wg0`, sem acesso, os peers de quem está conectado: o próximo `/renew` deles recebe `410` e o cliente reconecta; o endereço antigo não vai para ninguém, e a limpeza remove o peer quando o último handshake passa de 15 min |
| Peers órfãos na `wg1` | 3 min depois de subir, e a cada 30 s, saem os peers que nenhuma conexão de salas tem: sem isso, um peer deixado por uma queda continuaria nas salas mesmo depois de uma expulsão ou suspensão |
| Acessos simultâneos | 50 no total (`-max`) — acima disso, `429` |
| Conexões por convite | o limite gravado no convite da v1 (sem limite quando vazio) — acima dele, `429`; baixar o limite não derruba quem já está conectado |
| Dispositivo bloqueado | `423` no `/lease` e no `/v2/rooms/connection`, que não apaga o token guardado no cliente (um `401` ou `403` apagaria); ele segue tentando e volta sozinho ao ser desbloqueado. Com o banco fora do ar a checagem não acontece e o acesso é concedido |
| Tokens recusados | 20 por minuto por rede em `/lease`, `/renew`, `/release` e `/v2/auth/pass`; depois disso, `429` sem consultar o banco até o minuto acabar. Um token fora do formato `vpn_…` é recusado sem consulta |
| Segredos recusados na v2 | 20 por minuto por rede (o IPv4, ou o `/64` do IPv6) para cada tipo, contados à parte: sessões de conta, links de entrada, QRs de entrada, códigos de sala. Os códigos de sala contam também por conta, então trocar de IP não dá mais tentativas; errar um não trava o túnel nem a entrada. Nas rotas que o painel chama do Worker, o IP contado é o do visitante, que o painel manda em `X-Visitor-Addr` com uma assinatura feita com o `VPN_PANEL_SECRET` e válida por até 5 minutos (`X-Visitor-Signature`); sem assinatura válida, vale o endereço da conexão |
| Faixa de endereços | `.10` a `.250` de `WG_SUBNET` (`10.9.0.10` a `10.9.0.250` no padrão) — esgotada, `503` |
| Cache de convites | 60 s (as rotas que revogam, apagam ou mudam o limite de um convite limpam na hora; falha do banco não entra no cache) |
| Métricas | leitura a cada 1 s; gravação no Mongo a cada 5 s (servidor) e 30 s (por máquina), em segundo plano |
| Fila de gravação com o Atlas lento ou fora | até 2000 escritas de cada tipo; cheia, sai a mais antiga |
| Desligamento (`SIGTERM`) | streams ao vivo encerrados na hora; até 10 s para as outras requisições em andamento, depois até 10 s para enviar a fila de gravação e o consumo ainda não gravado; o Compose espera 30 s |

### Relatórios de erro

Com `SENTRY_DSN`, o `provisiond` avisa o [Sentry](https://sentry.io) quando algo crítico falha:

| Código | Quando |
|---|---|
| `server_start` | não conseguiu subir; a etapa diz onde (`settings`, `wireguard`, `certificate`, `database`, `serve`) |
| `crash` | o processo morreu; quem envia é a partida seguinte |
| `panic` | uma rota falhou e respondeu `500` |
| `wireguard_read` | a `wg0` não pôde ser lida por 30 s |
| `login_email` | um e-mail de entrada não saiu |
| `database_writes` | o Mongo recusou as gravações por 5 min |

O mesmo erro (código, etapa e causa) vai no máximo uma vez por dia. O relatório
leva só o código, a etapa, o tipo da causa, o commit e, num crash ou `panic`, a
pilha de chamadas. O texto do erro e o log ficam na VPS: podem ter e-mail, IP ou
código de entrada.

A queda da própria VPS quem vê é o monitor de uptime do Sentry, apontado para
`https://<PANEL_DOMAIN>/v2/health`, que responde `200`, ou `503` quando a `wg0`
não pode ser lida.

Preparação no Sentry, uma vez: crie a organização com os dados na **União
Europeia** (não dá para mudar depois); um projeto para o servidor, um para o PC
e um para o Android; ligue *Prevent Storing of IP Addresses* em cada um; e deixe
um alerta por e-mail para cada issue nova. O DSN do servidor vai na variable
`SENTRY_DSN` do environment `vps`; os dos apps, nas variables do repositório
`SENTRY_DSN_DESKTOP` e `SENTRY_DSN_ANDROID`, que a release compila nos
executáveis. Um DSN só permite enviar, por isso não é segredo.

### Flags do `provisiond`

Úteis fora do Docker: `-listen` (`:51821`), `-interface` (`wg0`), `-endpoint`,
`-dns` (`1.1.1.1`), `-cert`, `-key`, `-max` (`50`), `-leases`
(`/etc/wireguard/leases.json`) e `-error-reports`
(`/etc/wireguard/error-reports`). Das salas: `-rooms-interface` (`wg1`; vazia ou
ausente, as salas ficam desligadas), `-rooms-endpoint` (o `ROOMS_ENDPOINT`,
obrigatório com a `wg1` no ar) e `-rooms-connections`
(`/etc/wireguard/rooms.json`, as conexões de sala que atravessam um reinício).

## Por que é assim

<details>
<summary><b>Por que o certificado é autoassinado</b></summary>

Sem domínio não há certificado público possível. Em vez de aceitar qualquer
autoridade, o cliente exige **exatamente** o certificado cuja impressão digital
conhece — mais rígido que TLS comum. Trocá-lo invalidaria todo token de conexão
distribuído, e por isso o painel usa o Caddy em vez de mudar o certificado.

</details>

<details>
<summary><b>Por que o servidor não gera perfis <code>.conf</code></b></summary>

O `provisiond` usa `wg set`, que é incremental: adicionar uma pessoa não encosta
em quem já está conectado, e nenhum perfil distribuído precisa ser trocado. Por que
cada cliente gera a própria chave está em
[Decisões de projeto](../README.md#decisões-de-projeto).

</details>

<details>
<summary><b>Por que o acesso vem da conta, e não do binário</b></summary>

O código é aberto, então nada que vá dentro de um executável distribuído é
segredo. O cliente sai sem credencial, e o acesso vem da conta de cada pessoa:
suspender uma no painel tira o acesso só dela. Na v1, quem levava o acesso era o
token de conexão, com o endereço, a impressão digital e um convite, que o Mongo
guarda como hash.

</details>

<details>
<summary><b>Por que cada papel tem a sua credencial</b></summary>

São três: os convites dos clientes, as ações do painel (`VPN_PANEL_SECRET`) e os
tíquetes do stream (`VPN_LIVE_SECRET`). O convite viaja no token de conexão que
cada pessoa recebe, então quem usa a VPN não pode ganhar com ele poder de ação
nem leitura sobre quem mais está conectado. Pelo mesmo motivo, uma secret do painel que vaze não dá
poder sobre os clientes.

</details>
