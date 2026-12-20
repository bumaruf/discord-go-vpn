# Shade

Abre o Discord dentro de um túnel WireGuard **sem modificar o cliente** e sem
instalar uma VPN para o sistema todo.

Só o Discord passa pelo túnel. O resto do computador — navegador, jogos,
downloads — continua na rede normal. No celular, o app Android faz o mesmo.

```
╭──────────────────────────────────────────────────────╮
│  ●  conectado                                        │
│                                                      │
│  perfil     acesso do servidor                       │
│  discord    dentro do túnel                          │
│  há         12min 00s                                │
╰──────────────────────────────────────────────────────╯

  q sair
```

## Sumário

- [Visão geral](#visão-geral)
- [Arquitetura](#arquitetura)
- [Começando](#começando)
- [Linux e Windows](#linux-e-windows)
  - [Instalando no Linux](#instalando-no-linux)
- [Android](#android)
- [Compilando](#compilando)
- [Atualização automática](#atualização-automática)
  - [Arquivos da release](#arquivos-da-release)
- [Quando o Windows acusa o executável](#quando-o-windows-acusa-o-executável)
- [Decisões de projeto](#decisões-de-projeto)
- [Estrutura do repositório](#estrutura-do-repositório)
- [Limites conhecidos](#limites-conhecidos)
- [Outras documentações](#outras-documentações)

## Visão geral

O projeto tem três partes, e o cliente tem uma versão para Android:

| Parte | Onde roda | O que faz |
|---|---|---|
| **Cliente** (`cmd/shade`) | no computador de quem usa | sobe o túnel, põe o Discord dentro dele e mostra o estado na tela |
| **App Android** (`android/`, `mobile/`) | no celular de quem usa | o mesmo cliente, com a VPN do Android restrita ao app do Discord |
| **Servidor** (`server/`, `cmd/provisiond`) | numa VPS | o WireGuard e o `provisiond`, que entrega acessos temporários a quem roda o cliente |
| **Painel** (`panel/`) | Cloudflare Workers + MongoDB Atlas | onde o administrador vê quem está conectado e derruba acessos, e gera os convites que viram tokens de conexão |

Só o cliente é obrigatório. Com um arquivo `.conf` de qualquer provedor
WireGuard ele funciona sozinho; o servidor e o painel existem para distribuir
acesso a outras pessoas sem mandar arquivo nenhum.

## Arquitetura

```mermaid
flowchart LR
    subgraph PC["💻 Computador de quem usa"]
        CLI["shade<br/>interface + supervisor"]
        subgraph ISO["Isolamento por processo<br/>Linux: namespace de rede<br/>Windows: filtro WFP (WireSock)"]
            DC["Discord<br/>gateway + voz + vídeo"]
        end
        OUTROS["Resto do sistema"]
    end

    subgraph VPS["☁️ VPS · Docker"]
        WG["WireGuard wg0<br/>51820/udp"]
        PROV["provisiond<br/>51821/tcp"]
        CADDY["Caddy<br/>443/tcp · perfil panel"]
    end

    subgraph NUVEM["Serviços gerenciados"]
        PANEL["Painel Next.js<br/>Cloudflare Workers"]
        DB[("MongoDB Atlas")]
    end

    ADMIN["🧑‍💼 Administrador<br/>navegador"]
    NET(("Internet<br/>servidores do Discord"))

    CLI -- "① pede acesso com o token<br/>HTTPS, certificado fixado" --> PROV
    PROV -- "② cria o peer<br/>wg set" --> WG
    CLI -. "③ sobe o túnel e<br/>abre o Discord dentro" .-> ISO
    DC == "④ todo o tráfego<br/>TCP e UDP" ==> WG
    WG == "NAT" ==> NET
    OUTROS -- "rede normal" --> NET

    PROV -- "registra dispositivos, grava métricas,<br/>lê e grava para o painel" --> DB
    ADMIN -- "HTTPS" --> PANEL
    ADMIN -- "ao vivo, SSE 1/s" --> CADDY
    PANEL -- "dados e ações:<br/>convites, dispositivos, histórico" --> CADDY
    CADDY -- "/admin/*" --> PROV
```

**Lendo o diagrama:**

1. O cliente gera um par de chaves **na memória** e pede um acesso ao
   `provisiond` indicado no token de conexão, apresentando o convite que vem
   dentro dele, o nome da máquina e o usuário do sistema.
2. O `provisiond` confere o acesso, registra a máquina no MongoDB e registra a
   chave pública como um peer da `wg0`, com um endereço só dele.
3. O cliente sobe o túnel e **fecha e reabre o Discord dentro dele**. No Linux
   o Discord nasce num namespace de rede cuja única saída é o túnel; no Windows
   um filtro WFP captura os processos do Discord e só eles.
4. Todo o tráfego do Discord — o gateway (TCP) e a mídia da chamada (UDP) — sai
   pela VPS. O resto do computador não é tocado.

O painel fica ao lado, sem entrar no caminho do túnel: o `provisiond` grava
métricas no Atlas e transmite o estado ao vivo direto para o navegador do
administrador, passando pelo Caddy, que dá o certificado válido. O painel não
conecta no Atlas: convites, dispositivos e histórico também passam pelo
`provisiond`. Detalhes em
[`server/`](server/README.md) e [`panel/`](panel/README.md).

### Uma sessão, do começo ao fim

```mermaid
sequenceDiagram
    autonumber
    actor U as Pessoa
    participant C as shade
    participant P as provisiond
    participant W as wg0 no servidor
    participant D as Discord

    U->>C: abre o programa
    C->>C: gera o par de chaves só na memória
    C->>P: POST /lease com token, chave pública, nome da máquina e usuário
    P->>W: wg set, peer novo com IP 10.9.0.x
    P-->>C: endereço, chave do servidor, endpoint e prazo de 180 s
    C->>C: sobe o túnel (netns ou WireSock)
    C->>D: fecha e reabre o Discord dentro do túnel
    loop a cada 60 s
        C->>P: POST /renew
    end
    U->>C: q (sair)
    C->>P: POST /release
    P->>W: remove o peer
    C->>D: reabre o Discord na rede normal
```

Se o programa for fechado de forma abrupta (queda de energia, `kill -9`), o
acesso morre sozinho: sem renovação, o servidor remove o peer em até cerca de
3 minutos e meio.

## Começando

### Recebi um token de conexão

O programa não traz servidor nenhum: quem administra o servidor cria um convite
no painel e te manda um **token de conexão**, uma linha que começa com `dgv1_`
e carrega o endereço do servidor, a impressão digital do certificado dele e o
convite.

- **Linux:** instale uma vez e use pela bandeja (abaixo, em
  [Instalando no Linux](#instalando-no-linux)). Sem instalar, também dá para rodar
  avulso: `sudo ./shade`.
- **Windows:** duplo clique no `shade.exe` e aceite o aviso de administrador: ele
  se instala e abre já instalado ([Particularidades do Windows](#particularidades-do-windows)).

Na primeira vez, o programa **pede o token** na própria tela de início:

```
Cole o token de conexão que você recebeu
› dgv1_eyJzZXJ2ZXIiOi…
```

Colou e deu Enter, e pronto: nas próximas vezes o programa entra direto. No
Windows, cole o token na janela que abre depois do aviso de administrador.

O token fica guardado no diretório de configuração de quem executa o programa:
`%AppData%\shade\token` no Windows e `~/.config/shade/token`
no Linux (com `sudo`, normalmente o do root; instalado, em
`/var/lib/shade/shade/token`, só para o root; uma pasta com nome antigo é
movida na primeira vez). Não há `.conf` nem chave privada
para guardar: as chaves são geradas a cada execução e descartadas ao sair. No
painel, a máquina aparece pelo nome do computador e pelo usuário do sistema que
abriu o programa.

Para trocar de token, rode uma vez com `-token dgv1_…`: o novo substitui o
guardado, também no serviço instalado, que recebe o token e reconecta com ele.
Se o servidor não responder, o token continua guardado e o programa tenta de
novo.

Se o convite for revogado, o programa avisa e pede outro token — na partida, no
terminal, e também na tela do túnel, sem precisar fechar nada: aparece um campo
para colar o token novo, que vale na tentativa seguinte. O mesmo campo aparece
quando o servidor do token não responde a várias tentativas seguidas, caso de um
token com o endereço errado. Revogar atinge
todas as máquinas que entraram pelo mesmo convite, de uma vez: um convite
**individual** é de uma pessoa, um **global** é compartilhado por várias.

### Tenho um arquivo `.conf`

Sem servidor de acesso, vale qualquer perfil WireGuard: ProtonVPN (o tier gratuito
funciona), Mullvad ou um servidor seu; veja [`example.conf`](example.conf) para o
formato.

Deixe o `.conf` na mesma pasta do programa e rode sem argumentos:

```sh
make                 # ou: go build -o shade ./cmd/shade
sudo ./shade
```

O programa procura perfis na pasta do executável e na pasta atual e usa o mais
recente. Para indicar um arquivo específico, use `-c /caminho/arquivo.conf`.

> Um `.conf` na pasta **tem prioridade**: se existir, o túnel sobe com ele e o
> programa não pede token.

### Opções

| Opção | O que faz |
|---|---|
| `-c arquivo.conf` | usa este perfil em vez de procurar na pasta |
| `-token dgv1_…` | passa o token de conexão sem a pergunta (também: variável `VPN_TOKEN`) |
| `-discord caminho` | aponta o executável do Discord, se ele estiver fora do lugar comum |

Sem `-discord`, o programa abre o Discord como o menu da área de trabalho
abriria: no Linux, um `discord.desktop` seu em `~/.local/share/applications`
(um wrapper, um Flatpak, um hook) tem prioridade sobre o que está no `PATH`.
É assim que o [hook de decodificação NVIDIA](docs/discord-linux-h265.md) entra
no túnel.

Se o terminal não consegue desenhar a interface, o programa segue em modo texto,
uma linha por mudança de estado.

### Conta e salas pela linha de comando

A partir da v2, quem tem conta entra com o e-mail. O [app](#o-app) faz tudo
pela janela; pelo terminal fica assim:

```sh
shade login voce@exemplo.com                     # entra; confira o código e clique em Autorizar no e-mail
shade login -invite k2m9pdq4 -nickname bia voce@exemplo.com  # cria a conta pelo convite
shade rooms                                      # suas salas, membros, IPs e quem está online
shade rooms create "Sexta do Valheim" -max 5
shade rooms join K7Q-4MX
shade rooms up                                   # liga a rede das salas neste PC
shade rooms down
shade logout
```

A sessão fica em `session.json`, na pasta de configuração da pessoa. `-server`
troca o servidor (o padrão é `vpn-api.bumaruf.dev`). `rooms help`, `rooms down`
e `rooms status` funcionam sem entrar na conta; `sudo ... rooms up` usa a sessão
de quem chamou o `sudo` (em `~/.config`). Um comando que o programa não conhece
é recusado com a lista de uso, em vez de ligar o túnel.

`rooms up` cria a interface `shade0` com wireguard-go dentro do próprio
programa, com o endereço da pessoa em cada sala e o servidor como peer de todas
elas. Com o serviço instalado no Linux, ele segura a interface depois que o
comando termina; sem serviço, o comando fica aberto até o `Ctrl+C` e precisa de
root (no Windows, pede administrador). Entrar ou sair de uma sala, aqui ou em
outro PC, atualiza a interface sozinho: o servidor avisa pelo stream de eventos
e o cliente renova a conexão na hora.

Para cada membro online, o cliente cria também um peer direto e tenta os
endereços dele, 5 s cada: primeiro os da rede local, depois o IP:porta público
que o servidor vê. Os dois lados tentam ao mesmo tempo, o que abre o NAT. Quando
o handshake direto acontece, o `/32` do membro passa para esse peer e ganha do
`/24` do servidor; se o handshake fica com mais de 3 minutos, o `/32` volta e o
tráfego segue pelo servidor sozinho. `rooms status` mostra com quantos membros a
conexão é direta.

Jogos que procuram partidas na rede local também funcionam: um broadcast que o
PC manda para a sala (`10.20.n.255`), para `255.255.255.255` ou para um grupo
multicast vira uma cópia por membro, que chega a ele como pacote comum no
endereço dele (o socket do jogo, ouvindo em `0.0.0.0`, recebe igual). E cada
membro tem nome: `apelido.sala` (minúsculo, sem acento, espaço vira hífen)
responde com o IP dele em cada sala em comum, por um DNS que roda dentro do
próprio cliente em `10.20.255.53`. No Linux o domínio é configurado no
systemd-resolved; no Windows, por uma regra NRPT que sai quando a rede das
salas desliga.

### Transferir arquivos

Arquivos e pastas vão de um PC para outro **sempre direto**, nunca pelo
servidor, entre quaisquer duas contas (não precisam ter sala em comum). A rede
das salas precisa estar ligada nos dois PCs: o comando nunca a liga sozinho.

```sh
shade send fotos/ video.mp4      # mostra um código de 4 dígitos para passar a quem vai receber
shade receive 4821               # mostra quem manda e quanto, pergunta se aceita (-y aceita direto)
shade receive -dir ~/Mesa 4821   # o padrão é salvar em Downloads/Shade
```

O código vale 10 minutos e uma vez só. Quando quem recebe aceita, o servidor
dá a cada lado um endereço de par em `10.20.0.0/24` (fora de todas as salas) e
a chave e os endpoints do outro; o par entra na `shade0` só com peer direto, e a
`wg1` descarta essa faixa, então nada da transferência passa pelo relay. Sem
caminho direto em 30 segundos, a transferência falha com uma mensagem clara.
Cada arquivo é conferido por SHA-256; uma queda no meio pausa por até 60
segundos e então cancela, apagando o arquivo pela metade. Nome repetido vira
`nome (1).ext`.

No app, a aba **Transferências** faz o mesmo: arraste arquivos e pastas para a
área de envio e passe o código que aparece; quem recebe digita o código, vê
quem manda, quantos arquivos e o tamanho, e clica em **Receber**. Os dois lados
acompanham o progresso e podem cancelar. Com a rede das salas desligada, o app
pergunta antes de ligá-la.

### O app

O Shade é um app de janela (`shade-app`), feito com o Wails: o mesmo Go
do cliente por baixo e uma interface web por cima, no visual do painel. Ele
mostra o túnel do Discord (conectar, RTT, download e upload), as salas com quem
está online, o IP de cada um e se a conexão é direta ou via servidor, a
atividade das salas, a criação e a entrada por código, as transferências de
arquivos e as configurações. Fica na bandeja ao fechar a janela.

Quem segura a rede é sempre o serviço (Linux ou Windows): o app só conversa com
ele, como a bandeja e o `shade`, e empresta a sessão da conta para a rede das
salas subir. Depois do login, as salas sobem sozinhas; ao abrir, o túnel do
Discord liga se a opção estiver marcada (padrão).

- **Linux (amd64):** um arquivo só, o `shade`, que leva a janela dentro.
  Aberto sem argumentos (ou com `--hidden` ou um link), ele a carrega da memória
  quando o WebKitGTK 6 existe (`libwebkitgtk-6.0-4` no Debian e no Ubuntu
  24.04+, `webkitgtk6.0` no Fedora, `webkitgtk-6.0` no Arch); sem ele, diz no
  terminal e por notificação qual pacote instalar. O serviço não depende da
  janela e sobe nos dois casos. O Linux arm64 fica na v1: o `install.sh` instala
  a `v1.1.3` ali.
- **Windows:** o app é o próprio `shade.exe`, que também é o serviço e se
  instala sozinho na primeira abertura. Precisa do WebView2, que já vem no
  Windows 10 e 11.
- **Links:** os links de convite e de sala do painel abrem o app
  (`govpn://invite/<código>` e `govpn://room/<código>`; o app também abre
  `shade://`); colar o link da página
  também funciona.
- **Atualização:** a janela é o próprio executável, que o serviço atualiza
  (veja [Atualização automática](#atualização-automática)).

### Na tela

Ao abrir, o mascote do Shade (uma sombrinha redonda) atravessa uma lista de etapas:
**atualização**, **acesso** (token ou `.conf`), **túnel** e **Discord**. Cada
uma mostra o que está fazendo; o download de uma versão nova ganha uma barra de
progresso, que alguns terminais repetem na aba ou na barra de tarefas.

Com o túnel de pé, a tela vira um painel:

- **conexão:** endereço do servidor, IP no túnel, idade do último handshake e o
  RTT até o servidor de acesso (medido a cada 5 s; não há RTT com um `.conf`);
- **tráfego:** download e upload agora, o total da sessão e o pico da janela;
- **gráfico:** download para cima e upload para baixo, cada metade com sua
  escala, ou o RTT. Passe o mouse ou use as setas para ver um instante do
  passado; a roda do mouse ou `z` troca a janela entre 1, 5 e 15 minutos.

No Windows o WireSock não informa tráfego, então o painel mostra só o RTT.

| Tecla | O que faz |
|---|---|
| `q` / `Ctrl+C` | sai: desfaz o túnel e devolve o Discord à rede normal, com a tela aberta até terminar (`q` de novo sai na hora) |
| `Esc` | sai da inspeção do gráfico; sem inspeção, sai como `q` |
| `r` | reconecta agora, sem esperar (só aparece quando há o que apressar) |
| `Tab` | alterna o gráfico entre tráfego e RTT |
| `←` `→` | percorre o gráfico; `End` volta para agora |
| `z` | troca a janela do gráfico |

Como a tela usa o mouse, selecionar texto pede `Shift` enquanto arrasta, na
maioria dos terminais.

### Quando a conexão cai

O supervisor tenta reconectar sozinho, esperando de 3 s a 30 s entre as
tentativas. Depois de **3 falhas seguidas**, ele devolve o Discord à rede normal
(estado *sem túnel*), para a pessoa não ficar com um cliente morto, e continua
tentando em segundo plano. Quando o túnel volta, o Discord é posto de novo
dentro dele.

Uma renovação do acesso que falha aparece na tela como o último erro. O
supervisor trata como queda e reconecta, seguindo as mesmas regras, quando o
acesso acabou: o servidor responde que ele expirou (acesso desconectado pelo
painel, por exemplo) ou as renovações falham por todo o prazo de 3 minutos (como
depois de revogar o convite).

## Linux e Windows

O modo é escolhido pelo sistema.

| | Linux | Windows |
|---|---|---|
| **Modo** | `netns` | `wiresock` |
| **Mecanismo** | o Discord roda num namespace de rede cuja única saída é o túnel | o WireSock instala um filtro WFP no kernel que captura só os processos do Discord |
| **Privilégio** | `root`: o serviço instalado, ou `sudo` avulso | administrador (o `.exe` já pede, pelo UAC) |
| **Dependências** | `iproute2` (comando `ip`) | WireSock, instalado sozinho pelo `winget` na primeira execução |

Fora do Linux e do Windows não há modo: capturar um processo inteiro depende de
um mecanismo do sistema operacional. O programa diz isso e para, em vez de subir
um túnel por onde o Discord não passaria. No Android esse mecanismo existe, e o
app próprio o usa (abaixo).

### Instalando no Linux

```sh
curl -fsSL https://raw.githubusercontent.com/bumaruf/discord-go-vpn/main/install.sh | sudo sh
```

O instalador (`install.sh`) baixa a versão mais nova e a entrega ao próprio
programa (`shade system install`), que se põe em `/opt/shade/shade`, um
arquivo só (uma release de antes do Shade ainda é instalada pelo script, em
`/opt/govpn` e `govpn.service`), e cria:

- **um serviço systemd** (`shade.service`), que roda o próprio `shade` como
  root e é o único que mexe na rede. Ele fica parado até alguém pedir para
  conectar, e então faz o que o `sudo ./shade` faz avulso: atualização,
  acesso, túnel e Discord, aberto como o seu usuário, na sua sessão;
- **uma entrada no menu de aplicativos**, que abre o [app](#o-app) e também os
  links `shade://` e `govpn://`.

Ao terminar, o instalador abre o app na bandeja da sua sessão (instalando por
SSH, sem sessão aberta, abra pelo menu); aberto uma vez, o app liga o próprio
início no login (dá para desligar nas configurações).
Sem o WebKitGTK 6, o serviço é instalado assim mesmo e o instalador diz qual
pacote instalar para a janela abrir. Em Linux arm64, onde a v2 não existe,
ele avisa e instala a `v1.1.3`.

Para remover: `sudo sh install.sh --uninstall`. Saem o programa, o serviço, a
entrada de menu e os links; a sua conta e as configurações do app ficam, para
uma reinstalação já entrar logada, e o início no login fica desligado até lá.
`--purge` apaga também o token salvo pelo serviço.

Quem instalou com um nome antigo (`govpn` ou `discord-go-vpn`) não precisa
fazer nada: quando o update automático traz a versão do Shade, o serviço
passa a instalação para `shade.service` sozinho, com o token, e só remove o
antigo quando o novo responde; se algo falhar, o antigo segue rodando. Rodar o
instalador de novo faz a mesma troca ([nomes antigos](docs/legacy.md)).

### Particularidades do Windows

- **Um programa só.** O `shade.exe` é um programa de janela: aberto, mostra o
  app; o Windows roda o mesmo arquivo como o serviço `shade`. Sem console, o
  resultado de `shade.exe service install` e `uninstall` aparece numa caixa de
  mensagem (com `-quiet`, só se falhar, para o instalador).
- **Instalação.** Aberto de qualquer pasta que não seja a da instalação, o
  `shade.exe` pede o UAC uma vez, roda `service install` e reabre de
  `C:\Program Files\Shade\shade.exe`; já instalado, abre direto, e uma cópia
  baixada de novo só reabre a instalação. O `service install` copia o
  programa para lá, registra o serviço, o atalho no menu Iniciar, os links
  `shade://` e `govpn://` e a entrada na lista de apps do Windows, cujo
  "Desinstalar" roda `shade.exe service uninstall`: ele fecha o app aberto e
  remove o programa, o serviço, o atalho, os links e a entrada. A pasta de
  configuração de cada pessoa (`%AppData%\shade`, com a sessão da conta e as
  configurações do app) fica, e quem reinstala entra já logado. O
  `shade.exe` em uso pela própria desinstalação é apagado no próximo boot.
- **O serviço do Windows** tira o UAC do dia a dia: ele roda como SYSTEM de
  `C:\Program Files\Shade`, onde só um administrador escreve: numa pasta sua,
  qualquer programa seu poderia trocar o `.exe` e rodar como SYSTEM. O serviço segura o túnel do Discord e a rede
  das salas e abre o Discord na sua sessão. Com ele de pé, o `shade` e o
  `shade rooms up` não pedem elevação e falam com ele pelo pipe
  `\\.\pipe\shade`, que só aceita quem está logado no computador.
  Quem tem o serviço `govpn` não precisa fazer nada: a versão do Shade, ao
  subir, registra e sobe o serviço `shade` e só remove o `govpn` quando o
  novo responde; se algo falhar, o `govpn` segue rodando
  ([nomes antigos](docs/legacy.md)). O serviço da `v1.1.3` fica parado
  depois dessa atualização até o próximo boot; o app mostra "Reiniciar
  serviço" (pede o UAC) para a troca acontecer na hora, e `shade service
  start` faz o mesmo pelo terminal.
- **A rede das salas** usa o Wintun: o `.exe` oficial traz o `wintun.dll`
  embutido e o grava ao lado dele na primeira vez. A interface entra como rede
  Privada, com uma regra de firewall que libera só a faixa das salas.
- **A janela espera um Enter antes de fechar**, para dar tempo de ler uma
  mensagem de erro.
- **Ícone na bandeja:** o tooltip mostra se o túnel está de pé.
- O Discord é aberto direto pelo `Discord.exe` da versão mais recente, sem
  passar pelo `Update.exe` — essa execução não busca atualização.

## Android

O app (`android/`) usa a VPN do Android com o Discord como único app permitido:
o sistema põe no túnel tudo o que o Discord abre, voz e vídeo inclusive, e
nada mais. Por baixo roda o mesmo código Go do cliente desktop — token de
conexão, acesso temporário, supervisor e reconexão —, empacotado com o
`gomobile` a partir de `mobile/`. Os estados e as mensagens são os mesmos da
tela do desktop, e o visual segue o do painel.

Dá para entrar com a conta em vez do token. As salas ficam só no desktop.

Como instalar, usar e compilar: [`android/README.md`](android/README.md).

## Compilando

```sh
make          # binário para este sistema; no Linux amd64 ele leva a janela, compilada antes (precisa do mesmo que o make app)
make app      # o app de janela para este sistema (precisa de Node e, no Linux, de GTK 4 e WebKitGTK 6 de desenvolvimento)
make dist     # os executáveis da release (Linux amd64, Windows amd64 e arm64), com SHA256SUMS (VERSION=v1.2.3 numa versão publicada)
make test     # gofmt + go vet (Linux, Windows e Android) + gobind do mobile/ + testes
make lint     # golangci-lint (Linux e Windows), configurado em .golangci.yml
make e2e      # ponta a ponta: o cliente real contra um provisiond real (veja abaixo)
make android  # APK do app Android em dist/ (precisa do Android SDK e do NDK)
```

O CI (`.github/workflows/ci.yml`) roda `make test`, os testes Go no Windows, `make lint`, `make e2e` e o lint,
typecheck, Prettier, Vitest e build do painel em todo pull request e em todo
push no `main`. Os clientes, o app de janela e o APK só são compilados na
release (tag `v*`) e nos builds de teste
([`test-build.yml`](.github/workflows/test-build.yml), por push na branch
`test-build` ou em *Actions → Run workflow*): um erro que só aparece ao compilar
o app ou o Kotlin surge ali.

### Testes de ponta a ponta

`make e2e` (pasta `e2e/`) compila o `shade` e o `provisiond` e sobe, na própria
máquina, o que a VPS sobe: uma interface WireGuard (wireguard-go), o
`provisiond` com um banco MongoDB e um servidor que faz o papel do Discord. Aí
roda o `shade` como uma pessoa roda, com um token de conexão de um convite
criado pela rota do painel. Um `Discord` falso, aberto pelo próprio cliente,
confere que só alcança o servidor pelo túnel. Também confere que, ao sair, o
lease é liberado, o namespace some e o Discord reabre fora do túnel. O
cadastro por e-mail passa por um Resend falso (`RESEND_API_URL`) e por um proxy
TLS no lugar do Caddy: o `shade login` pede o link, o teste "clica" nele, e a
conta aparece no painel. O serviço do Linux (`shade service`) também é testado
como a bandeja e o app o usam, pelo socket de controle: com token pedido pelo
serviço, com a conta emprestada pelo app e no desligar. As salas também sobem
(uma segunda interface no lugar da `wg1`, com o `rooms-firewall.sh`): dois
"computadores", cada um num namespace de rede com o próprio serviço, entram na
mesma sala, se alcançam direto, sem o relay, e trocam uma conexão TCP; com o
UDP entre eles bloqueado, como num NAT restrito, a sala continua pelo relay. A
transferência de arquivos roda entre eles com `shade send` e `shade receive`:
uma pasta chega igual sem que a `wg1` carregue os bytes; sem caminho direto,
falha em 30 segundos; com o caminho cortado no meio, cancela depois de 60
segundos sem deixar arquivo pela metade.

Com `E2E_UPGRADE=1`, numa máquina com systemd (o CI liga; fora dele o teste é
pulado, porque ele instala e depois apaga com `--purge` qualquer instalação da
máquina), o upgrade também roda: a última release com o nome antigo
(`v1.1.3`, compilada da tag, que o CI baixa) é instalada pelo
`install.sh` dela e se atualiza por uma release servida pelo próprio teste,
assinada com uma chave só do teste (`publicKey` e `releasesURL` trocados por
`-X`). Ele confere que, quando o `shade.service` não sobe, o `govpn.service`
continua com o túnel, e que, no boot seguinte, a instalação vira `shade`
com o token, os atalhos e o túnel, e o `shade.service` volta sozinho no boot
depois desse. O boot é simulado: o teste para a unidade e sobe o
`multi-user.target`, como o systemd faz ao ligar, sem reiniciar a máquina do
CI.

No Windows, o job de testes do CI roda `go test -tags e2e ./e2e/winservice/`,
com o `shade.exe` de janela que a release publica: registra o serviço `govpn` como a `v1.1.3` fazia, da pasta onde a pessoa
baixou o programa, e confere a troca pelo `shade` no gerenciador de serviços
de verdade, também com o pipe novo ocupado por outro processo. A troca parte
da mesma função do botão "Reiniciar serviço" do app
(`servicemove.StartElevated`), e o `govpn.exe` baixado continua alcançando o
serviço `shade` depois dela (`govpn.exe service start`). O `go test` do
Windows também confere que o ícone de bandeja do console aparece na área de
notificação e sai no `Close`.

O CI não cobre (confira numa VM antes de uma release, nunca no PC de quem usa
o cliente):

- **O app de janela** (`shade-app`): o dono decidiu que o CI não compila o app,
  então nem o WebView2 no Windows, nem o WebKitGTK no Linux, nem a bandeja do
  app são exercitados. Use os binários do `test-build.yml`.
- **A bandeja do Linux** (`shade tray`) e o clique em qualquer ícone de
  bandeja.
- **Um atalho de verdade:** ele abre o `govpn.exe` sem argumentos, ou seja, a
  tela e o túnel; o teste só confere que o mesmo programa fala com o serviço.
- **O prompt do UAC:** o runner já é administrador, então o teste não vê o
  prompt nem a recusa, que deve manter o botão na tela.
- **Um boot de verdade:** no Linux ele é simulado (sem a ordem do boot nem uma
  sessão sem usuário); no Windows, o serviço da `v1.1.3` parado até o boot é
  simulado parando o serviço à mão.

O `make e2e` mexe na rede da máquina: rode só no CI ou numa máquina descartável, nunca
no computador onde o cliente está em uso (ele liga o `ip_forward` e mexe no
`iptables`). Precisa de root, `ip`, `iptables`, `wg` (wireguard-tools), `curl` e
um MongoDB:

```sh
docker run -d --rm -p 27017:27017 mongo:8   # ou E2E_MONGODB_URI=...
sudo env "PATH=$PATH" "HOME=$HOME" make e2e
```

Cada execução usa um banco `e2e_<hora>` próprio e o apaga no fim. O deploy de
produção ([`deploy.yml`](.github/workflows/deploy.yml), rodado à mão, em blocos de
PRs: veja [`docs/process.md`](docs/process.md)) recusa um commit em que ele não
passou.

Para compilar para Windows a partir de outro sistema sem o Makefile:

```sh
make app-web   # a interface que o shade.exe embute
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -tags app -trimpath -ldflags "-buildid= -H windowsgui" -o shade.exe ./cmd/shade-app
```

O binário não embute servidor, token nem impressão digital: o mesmo executável
serve para qualquer servidor, e o acesso vem do token de conexão (ou de um
`.conf`).

O build é **reproduzível** (`-trimpath` e `-buildid=`): o mesmo código gera
sempre o mesmo binário, e qualquer um pode conferir o hash.

Outros alvos: `make syso` regera os recursos do Windows (manifest, metadados e
ícone), `make icon` regera o `.ico` a partir do favicon do painel
(`panel/app/icon.svg`, precisa de ImageMagick) e
`make provisiond` compila o servidor para linux/amd64.

## Atualização automática

Quem atualiza o Shade instalado no Linux e no Windows é o serviço: quando uma conexão o
tira do ócio, antes de levantar o túnel, ele procura a versão mais nova nas
[Releases](https://github.com/bumaruf/discord-go-vpn/releases) deste repositório.
Achando uma maior que a sua, baixa o executável da sua plataforma, troca o
arquivo que ele mesmo roda e se reabre nele. Como isso acontece antes de
conectar, uma atualização nunca derruba uma chamada. Se o GitHub não responder
em 10 s, ou se algo falhar, ele segue com a versão atual.

É um arquivo só por plataforma, o mesmo que o serviço roda: `/opt/shade/shade` no
Linux e `%ProgramFiles%\Shade\shade.exe` no Windows. Por isso o Shade se atualiza
venha de onde vier a instalação (instalador, `install.sh`, pacote ou
autoinstalação), desde que ela deixe o serviço rodando esse arquivo. A janela
nunca se atualiza sozinha: ela é desse mesmo arquivo e abre na versão nova na
próxima vez que for aberta. O `shade` aberto no terminal ainda procura uma
versão nova ao abrir; `-no-update` pula essa verificação.

**Por que dá para confiar.** Cada release traz um `update.json`, com a versão e
o SHA-256 de cada binário, e o `update.json.sig`, a assinatura ed25519 dele. O
cliente só aceita um manifesto assinado pela chave pública que ele mesmo traz
embutida (`publicKey` em `internal/update/update.go`), só instala um binário cujo
tamanho e hash batem com o manifesto, e só sobe de versão, nunca desce. Então
quem tomar a conta do GitHub ou a release não consegue mandar um binário para os
clientes: para isso precisaria da chave privada, que existe só como secret do CI.

- **Linux:** o arquivo novo substitui o antigo com um `rename`, fica com o mesmo
  dono do antigo (e não com o root do `sudo`), e o processo se troca pelo novo
  via `exec`, mantendo o `sudo` e o terminal. Instalado, quem atualiza é o
  serviço, a cada conexão e antes do túnel subir; a bandeja vê a versão nova do
  serviço e se reabre nela.
- **Windows:** um `.exe` em execução não pode ser sobrescrito, mas pode ser
  renomeado: o antigo vira `shade.exe.old`, que a próxima verificação apaga. O
  serviço sai com erro, e o Windows o reinicia já no arquivo novo.
- **Android:** fica de fora por enquanto; o APK sai em cada release, mas se
  instala à mão.

Um binário compilado sem `VERSION` (o `make` comum, ou `go build`) nunca se
atualiza. Uma release publicada sem `update.json`, como todas as anteriores ao
auto-update, é tratada como "nada a fazer", sem aviso.

### Arquivos da release

Os nomes não mudam de uma versão para outra, então
`https://github.com/bumaruf/discord-go-vpn/releases/latest/download/<nome>`
sempre entrega a versão mais nova:

| Arquivo | O que é |
|---|---|
| `shade-linux-amd64` | o Shade do Linux amd64, com a janela dentro |
| `shade-windows-amd64.exe` | o Shade do Windows x64 |
| `shade-windows-arm64.exe` | o Shade do Windows arm64 |
| `shade.apk` | o app Android |
| `SHA256SUMS` | o SHA-256 de cada executável e do APK |
| `update.json`, `update.json.sig` | o manifesto de atualização e a sua assinatura |

O `update.json` traz as plataformas `linux/amd64`, `windows/amd64` e
`windows/arm64`, cada uma apontando para o seu executável; a lista está em
`ReleaseFiles` (`internal/update/manifest.go`), que o `make sign` assina. A
`v1.1.3` lê as mesmas chaves e é assim que ela chega na v2. O Linux arm64 fica
na v1: nenhuma release da v2 tem arquivo nem chave `linux/arm64` para ele, então
quem está lá não recebe a v2, e o `install.sh` instala a `v1.1.3` nessa
arquitetura.

### Publicando uma versão

Uma vez só, para criar a chave:

```sh
go run ./cmd/updatesign keygen
```

A linha `private` vira o secret `UPDATE_SIGNING_KEY` do repositório (Settings →
Secrets and variables → Actions) e não é guardada em mais lugar nenhum. A linha
`public` vai para `publicKey` em `internal/update/update.go`, num commit. Trocar
a chave depois exige que todo mundo baixe à mão um binário com a chave nova.

Depois, a cada versão, basta uma tag:

```sh
git tag v1.2.3 && git push origin v1.2.3
```

A tag é uma versão semântica, `vMAJOR.MINOR.PATCH`, e nunca uma data: suba o
PATCH numa correção, o MINOR numa funcionalidade nova e o MAJOR quando algo
deixar de ser compatível (um token de conexão antigo parar de funcionar, por
exemplo). O cliente compara versões como semver e só sobe, então uma tag como
`v2026.10.21` ficaria acima de todas as `v1.x` seguintes e travaria o
auto-update. O workflow recusa, antes de compilar, uma tag fora do formato, com
zero à esquerda ou com cara de data. As tags `v2026.09.*` antigas são anteriores
ao auto-update e não contam.

O workflow `.github/workflows/release.yml` roda `make test`, compila com
`make dist VERSION=<tag>`, assina com `make sign` e publica a release com os
binários, o APK do Android, o `SHA256SUMS`, o `update.json` e a assinatura. O `make sign` falha se o
secret não corresponder à `publicKey` do código, para nunca publicar uma versão
que os clientes recusariam.

## Quando o Windows acusa o executável

O SmartScreen avisa na primeira execução e o Defender pode marcar o arquivo como
`Trojan:Win32/Wacatac.B!ml`. O sufixo `!ml` indica um **classificador
estatístico**, não uma assinatura de vírus conhecido.

O que ele vê é um executável **sem assinatura digital** que pede administrador,
encerra processos (`taskkill /F`), instala software pelo `winget`, levanta um
filtro de rede no kernel e grava uma chave privada num arquivo temporário. Cada
item tem um motivo neste README; juntos, num binário que pouca gente baixou,
disparam a heurística.

**Não desligue o antivírus nem crie uma exclusão às cegas.** Confira o arquivo:

```powershell
Get-FileHash .\shade-windows-amd64.exe -Algorithm SHA256
```

O resultado tem de bater com a linha do `SHA256SUMS` publicado junto do binário.
Batendo, é falso positivo — vale reportar pelo formulário *Submit a file for
analysis* da Microsoft. A solução definitiva é assinar o executável com um
certificado de code signing; até lá, hash publicado e build reproduzível são a
alternativa honesta.

## Decisões de projeto

<details>
<summary><b>Por que o acesso é temporário e as chaves são efêmeras</b></summary>

No WireGuard uma chave é **um peer com um endereço**: duas máquinas com o mesmo
perfil se derrubam. Por isso cada execução gera o próprio par de chaves e pede um
endereço só dela. No Linux a chave privada fica só na memória; no Windows ela
passa por um arquivo temporário, legível só pelo dono, que o WireSock lê. O
acesso tem prazo curto e é renovado enquanto o programa roda — se ele morrer sem avisar, o
acesso morre junto.

</details>

## Estrutura do repositório

```
android/               o app Android (Kotlin, Jetpack Compose)
build/                 manifest, ícone e metadados do .exe (viram rsrc_windows_*.syso)
cmd/shade/             o cliente: opções e escolha do perfil
cmd/shade-app/         o app de janela (Wails, só com -tags app) e a sua interface em frontend/; no Windows, o shade.exe inteiro
cmd/provisiond/        o servidor de acessos: flags e a ligação dos pacotes de internal/provisiond/
cmd/updatesign/        cria a chave de atualização e assina o update.json de uma release
internal/apiclient/    fala com as rotas /v2 do servidor (login, salas, conexão de sala) e guarda a sessão
internal/app/          liga as peças e controla o ciclo de vida (TUI, modo texto, bandeja)
internal/contracttest/ confere os formatos de rede de testdata/contracts/ contra os tipos Go
internal/control/      o socket local entre o serviço Linux e seus clientes (bandeja e painel)
internal/desktop/      o que o app mostra e faz, fora da janela: conta, salas e o serviço
internal/discord/      encontra, fecha e reabre o cliente do Discord
internal/errtext/      traduz para pt-BR os erros mostrados a quem usa
internal/connectiontoken/ lê, pede, valida e guarda o token de conexão
internal/platform/     console, elevação e bandeja do Windows
internal/profile/      de onde vem a configuração: .conf local ou acesso do servidor
internal/provisiond/   o servidor de acessos por dentro: leases, convites, métricas, stream e ações do painel
internal/rooms/        a interface das salas (shade0) com wireguard-go
internal/roomsupervisor/ mantém a conexão de sala de pé, segue as mudanças de sala e reconecta
internal/routing/      os modos de rota (netns, wiresock)
internal/service/      o serviço Linux: segura o túnel como root e atende a bandeja e o painel
internal/servicemode/  a entrada do serviço (`shade service`), a mesma no shade e no app de janela
internal/sysinstall/   a instalação do Linux (unidade, /opt, menu) e a troca de uma instalação de nome antigo
internal/supervisor/   mantém o túnel de pé, reconecta e faz o fallback
internal/statustext/   os nomes dos estados e os textos que a tela, a bandeja e o app Android mostram
internal/transport/    põe o Discord no túnel: netns no Linux, WireSock no Windows, VpnService no Android
internal/trayapp/      a bandeja do Linux
internal/startup/      o que vem antes do túnel: atualização e acesso, etapa por etapa
internal/ui/           a interface de texto: início animado, painel e gráfico
internal/update/       a atualização automática: confere o manifesto assinado, troca o executável e reabre
internal/window/       abre a janela a partir do shade no Linux: confere as bibliotecas e a roda da memória
internal/wg/           lê o .conf
mobile/                a API Go que o gomobile empacota para o app Android
panel/                 painel de administração (Next.js num Cloudflare Worker)
server/                o que roda na VPS (Docker Compose, Caddy, scripts)
testdata/contracts/    os formatos de rede que o Go e o painel conferem
docs/                  glossário dos termos do domínio e notas de suporte
install.sh             o instalador do Linux: baixa a release e a entrega ao programa (internal/sysinstall)
```

## Limites conhecidos

- **A rede das salas fica com os broadcasts.** Com ela ligada, o que vai para
  `255.255.255.255` vai para as salas e não para a rede física da casa: a
  descoberta entre dois PCs da mesma casa (Steam In-Home Streaming, por exemplo)
  só volta com `rooms down`.
- **A qualidade depende da saída.** IPs de VPN pública gratuita costumam ser
  compartilhados e saturados; um servidor próprio dá banda dedicada (veja
  [`server/`](server/README.md)).
- **Só Linux, Windows e Android.** Fora deles não há mecanismo para capturar um
  processo inteiro; no iPhone, a VPN por app só existe em aparelhos gerenciados
  por MDM.
- **Um Discord já aberto não é capturado.** Ele precisa nascer dentro do túnel,
  por isso o programa fecha e reabre o que estiver rodando.
- **Nada é feito no cliente.** O Discord roda sem modificação — o programa só
  escolhe por qual rede ele sai.

## Outras documentações

| Documento | Conteúdo |
|---|---|
| [`server/README.md`](server/README.md) | montar a VPS, subir o servidor, painel com Caddy, migração e referência de rotas e variáveis |
| [`panel/README.md`](panel/README.md) | rodar e publicar o painel de administração |
| [`android/README.md`](android/README.md) | instalar, usar e compilar o app Android |
| [`docs/process.md`](docs/process.md) | a sequência de desenvolvimento: spec, tickets, TDD, revisão antes do PR, ponta a ponta com a `main` atual, preview e produção |
| [`docs/glossary.md`](docs/glossary.md) | o nome em inglês de cada termo do domínio |
| [`docs/discord-linux-h265.md`](docs/discord-linux-h265.md) | stream com "Error: 2012" no Discord Linux: o H265 e o hook de decodificação NVIDIA |

## Licença

GPL-3.0-or-later.
