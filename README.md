# Shade

Rede privada para a turma jogar, conversar e trocar arquivos.

O Shade junta os amigos em salas que funcionam como uma rede local, manda
arquivos direto do seu PC por um link e leva o Discord por um túnel só dele. O
resto do PC continua na rede normal.

- **Salas:** quem está na mesma sala se alcança por IP, como numa LAN, e joga em
  rede pela internet.
- **Arquivos (experimental):** você manda um link, e quem recebe baixa pelo
  navegador, direto do seu PC, sem conta e sem instalar nada.
- **Discord:** abre dentro de um túnel WireGuard, **sem modificar o cliente**. Só
  o Discord passa por esse túnel: o Shade não é uma VPN para o sistema todo.

No celular, o app Android faz só a parte do Discord.

## Sumário

- [Visão geral](#visão-geral)
- [Arquitetura](#arquitetura)
- [Começando](#começando)
  - [Relatórios de erro](#relatórios-de-erro)
- [Linux e Windows](#linux-e-windows)
  - [Instalando no Linux](#instalando-no-linux)
- [Android](#android)
- [Compilando](#compilando)
- [Atualização automática](#atualização-automática)
  - [Arquivos da release](#arquivos-da-release)
- [Publicando o site](#publicando-o-site)
- [Quando o Windows acusa o executável](#quando-o-windows-acusa-o-executável)
- [Decisões de projeto](#decisões-de-projeto)
- [Estrutura do repositório](#estrutura-do-repositório)
- [Limites conhecidos](#limites-conhecidos)
- [Outras documentações](#outras-documentações)

## Visão geral

O projeto tem três partes, e o cliente tem uma versão para Android:

| Parte | Onde roda | O que faz |
|---|---|---|
| **Cliente** (`cmd/shade`, `cmd/shade-app`) | no computador de quem usa | um programa de janela com um serviço em segundo plano: sobe o túnel, põe o Discord dentro dele, liga a rede das salas e envia arquivos por link |
| **App Android** (`android/`, `mobile/`) | no celular de quem usa | só o túnel do Discord, com a VPN do Android restrita ao app dele; sem salas nem arquivos |
| **Servidor** (`server/`, `cmd/provisiond`) | numa VPS | o WireGuard e o `provisiond`, que entrega acessos temporários a quem roda o cliente |
| **Painel** (`panel/`) | Cloudflare Workers + MongoDB Atlas | onde o administrador vê quem está conectado e derruba acessos, e cria as chaves de acesso |

O cliente de PC entra com uma conta no servidor; o painel cria as
chaves de acesso que viram contas. O app Android também aceita um arquivo `.conf` de
qualquer provedor WireGuard.

## Arquitetura

```mermaid
flowchart LR
    subgraph PC["💻 Computador de quem usa"]
        CLI["Shade<br/>app + serviço"]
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

    CLI -- "① pede acesso com a conta<br/>HTTPS /v2" --> CADDY
    PROV -- "② cria o peer<br/>wg set" --> WG
    CLI -. "③ sobe o túnel e<br/>abre o Discord dentro" .-> ISO
    DC == "④ todo o tráfego<br/>TCP e UDP" ==> WG
    WG == "NAT" ==> NET
    OUTROS -- "rede normal" --> NET

    PROV -- "registra dispositivos, grava métricas,<br/>lê e grava para o painel" --> DB
    ADMIN -- "HTTPS" --> PANEL
    ADMIN -- "ao vivo, SSE 1/s" --> CADDY
    PANEL -- "dados e ações:<br/>convites, dispositivos, histórico" --> CADDY
    CADDY -- "/v2/*, /admin/*" --> PROV
```

**Lendo o diagrama:**

1. O cliente gera um par de chaves **na memória** e pede um acesso ao
   `provisiond`, pelo Caddy, com a sessão da conta, o nome da máquina e o
   usuário do sistema. (A v1 e um app Android sem conta pedem direto ao
   `provisiond`, com o convite que vem no token de conexão, até o
   [corte da v1](server/README.md#o-corte-da-v1).)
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

    U->>C: liga o túnel no app
    C->>C: gera o par de chaves só na memória
    C->>P: POST /v2/lease com a sessão da conta, chave pública, nome da máquina e usuário
    P->>W: wg set, peer novo com IP 10.9.0.x
    P-->>C: endereço, chave do servidor, endpoint e prazo de 180 s
    C->>C: sobe o túnel (netns ou WireSock)
    C->>D: fecha e reabre o Discord dentro do túnel
    loop a cada 60 s
        C->>P: POST /v2/renew
    end
    U->>C: desliga o túnel
    C->>P: POST /v2/release
    P->>W: remove o peer
    C->>D: reabre o Discord na rede normal
```

Se o programa for fechado de forma abrupta (queda de energia, `kill -9`), o
acesso morre sozinho: sem renovação, o servidor remove o peer em até cerca de
3 minutos e meio.

## Começando

O Shade de PC é um programa só, com janela: o `shade` no Linux (instale pelo
`install.sh` ou pelo pacote da sua distro, em [Instalando no Linux](#instalando-no-linux))
e o `shade.exe` no Windows (pelo instalador, `shade-setup-windows-amd64.exe` ou
`-arm64.exe`, ou pelo próprio `shade.exe`: duplo clique e aceite o aviso de
administrador, e ele se instala e abre já instalado, veja [Particularidades do Windows](#particularidades-do-windows)).
Quem mexe na rede é um serviço em segundo plano, com privilégio, que o mesmo
arquivo roda; a janela só conversa com ele. Não há tela de terminal nem
comandos para o dia a dia: tudo fica no [app](#o-app).

Para entrar, é preciso uma conta. Digite o seu e-mail: se ele ainda não tem uma, o
app pede a **chave de acesso** (`SHADE-XXXX-XXXX-XXXX`) que quem administra o
servidor cria no painel e te manda; dá para colar a mensagem inteira. Depois,
digite o código de 6 dígitos que chega no e-mail. No primeiro
login o app pergunta como você quer ser chamado; dá para deixar para depois, mas
só cria ou entra em sala quem tem apelido. Em outro PC, bastam o
e-mail e o código. A sessão fica em `session.json`, na sua pasta de configuração
(`%AppData%\shade` no Windows, `~/.config/shade` no Linux; uma pasta com nome
antigo é movida na primeira vez), e o serviço só a pega emprestada para subir
o túnel e as salas.

Na v2 de PC, o túnel do Discord e as salas vêm só da conta: o token de conexão
(`dgv1_`) e um `.conf` na pasta não valem mais. Quem vem da v1 com um token
salvo só digita o e-mail e o código: o app usa o token no lugar da chave, sem
mandá-lo a nenhum servidor além do que ele nomeia ([regras](server/README.md#quem-pode-criar-conta)).
Um token de outro PC também pode ser colado no campo da chave. Quando a conta liga
o túnel do Discord pela primeira vez, o token é apagado. As chaves
WireGuard são geradas a cada conexão e descartadas ao sair. No painel, a
máquina aparece pelo nome do computador e pelo usuário do sistema que abriu o
Discord.

O serviço abre o Discord como o menu da área de trabalho abriria: no Linux, um
`discord.desktop` seu em `~/.local/share/applications` (um wrapper, um Flatpak,
um hook) tem prioridade sobre o que está no `PATH`. É assim que o
[hook de decodificação NVIDIA](docs/discord-linux-h265.md) entra no túnel. Para
apontar outro executável, `shade service -user NOME -discord caminho`, num
drop-in da `shade.service`.

### Salas

Depois do login, o app pede a rede das salas ao serviço, que cria a interface
`shade0` com wireguard-go dentro do próprio programa, com o endereço da pessoa
em cada sala e o servidor como peer de todas elas. O serviço a segura depois
que o app fecha. Entrar ou sair de uma sala, aqui ou em outro PC, atualiza a
interface sozinho: o servidor avisa pelo stream de eventos e o cliente renova a
conexão na hora.

Dá para desligar uma sala sem sair dela e sem mexer nas outras. O pedido ao
serviço (`rooms_up` ou, com a rede de pé, `rooms_select`) leva os ids das salas
desligadas. O serviço tira da interface o endereço daquela sala e os dos membros
nela antes de avisar o servidor; se o aviso falha, tenta de novo em 3 segundos.
A escolha vale nas reconexões e também contra um servidor que ainda não a
conhece.

A conta tem uma conexão de sala por vez: o PC que a perde para outro espera um
minuto antes de tomá-la de volta, a não ser que a pessoa mexa nas salas nele.

Para cada membro online, o cliente cria também um peer direto e tenta os
endereços dele, de 6 a 8 s cada, começando com um handshake novo: primeiro os da rede local, depois o IP:porta público
que o servidor vê. Os dois lados tentam ao mesmo tempo, o que abre o NAT. Depois
do handshake, o cliente manda uma sonda por esse peer (29 bytes, por dentro do
WireGuard), e a resposta do outro cliente prova que o caminho vai e volta: só
então o tráfego passa por ele. As sondas seguem, uma por segundo com tráfego e
uma a cada 5 s sem, e só para quem tem ou já teve um caminho direto. Com 2 s sem resposta,
repetindo a sonda a cada meio segundo, o tráfego vai pelo servidor: um jogo fica
parado uns 3 a 4 segundos. Quem nunca responde mas continua mandando tráfego
não é dado como perdido. Um PC com a v1, que não conhece as sondas, é reconhecido
por isso e segue como antes: direto depois do handshake, com até 3 minutos para
notar uma queda.

Para voltar ao direto, o caminho tem de responder por 5 s seguidos; a espera
dobra a cada queda, até 5 minutos, e recomeça depois que o direto dura 5
minutos. Cada lado escolhe por onde manda e recebe pelos dois: o WireGuard só
aceita um endereço de cada peer, então no peer direto os pacotes levam outros
endereços (`10.21.x.y` na origem e `10.19.x.y` no destino), que nunca chegam ao
sistema. Assim nada se perde enquanto os dois lados estão em caminhos
diferentes.

Ao lado de cada membro o app mostra o caminho: **rede local**, **direto (P2P)**
pela internet ou **pelo servidor** (nos primeiros 30 segundos sem o direto,
**tentando direto…**), com a explicação do que isso faz com o ping. O que decide é o
endereço que respondeu, não a cara dele: só é rede local o endereço que o outro
PC anunciou como seu e que está numa rede em que este PC também está. Uma VPN
(menos as que imitam uma placa de rede, com adaptador TAP), o CGNAT da operadora ou dois PCs da mesma casa que se encontram pelo endereço
público do roteador aparecem como direto (P2P).

Jogos que procuram partidas na rede local também funcionam: um broadcast que o
PC manda para a sala (`10.20.n.255`), para `255.255.255.255` ou para um grupo
multicast vira uma cópia por membro, que chega a ele como pacote comum no
endereço dele (o socket do jogo, ouvindo em `0.0.0.0`, recebe igual). E cada
membro tem nome: `apelido.shade` (minúsculo, sem acento, espaço vira hífen)
responde com o IP dele em cada sala em comum, por um DNS que roda dentro do
próprio cliente em `10.20.255.53`. O apelido muda na própria sala ou em
**Configurações**, que mostram o endereço antes de salvar. Cada nome é
de uma pessoa só no servidor: quem escolhe um apelido que dá um nome já usado é
avisado e precisa escolher outro. No Linux o domínio é configurado no
systemd-resolved; no Windows, por uma regra NRPT que sai quando a rede das
salas desliga.

### Enviar arquivos por link (experimental)

Na aba **Arquivos** do app, arraste arquivos e pastas, ou clique em **Escolher
arquivos**, e mande o link que aparece. Quem recebe, com ou sem o Shade, abre no
navegador, vê o nome e o tamanho, clica em **Baixar** e o arquivo vai direto do
seu PC para ele. O servidor só apresenta os dois lados; ele não recebe o arquivo,
nem o nome, nem o segredo do link, que fica depois do `#`.

Um arquivo vai como está. Uma pasta, ou vários arquivos, vão em um `.zip` montado
enquanto é enviado, sem cópia no disco e sem compressão, o que deixa o tamanho
exato conhecido antes. A página diz que é um `.zip` e quantos arquivos ele tem.
Atalhos dentro das pastas e pastas vazias ficam de fora. Um nome que o Windows não
aceita troca o que não vale por `_`, e dois nomes iguais na mesma pasta viram
`nome (2).ext`. Se um arquivo mudar ou sumir antes de ir, o download para, e o
app diz qual foi.

É um recurso em teste, e o app e a página dizem isso. O que saber antes:

- O app precisa ficar aberto até o download acabar. Fechar o app encerra o link,
  que vale por até 24 horas. É um link e um download por vez. Quem só abriu a
  página e ainda não clicou em **Baixar** dá o lugar a quem abrir depois.
- Um download que passa 3 minutos quase sem avançar para, e os dois lados leem
  isso. O link continua valendo para outra tentativa.
- Os dois lados veem o IP um do outro, e o servidor STUN da Cloudflare vê o de
  ambos.
- Sem caminho direto, não funciona, e os dois lados leem isso em até 30
  segundos. As salas e o túnel do Discord nunca servem de caminho.
- Acima de 500 MB, só no Chrome ou no Edge de PC, que gravam direto no disco;
  os outros navegadores guardam o arquivo na memória.
- A página confere o tamanho e mostra o SHA-256 que o app calculou, para quem
  quiser comparar.

**Copiar detalhes**, dos dois lados, junta o resultado, a velocidade, o navegador
e o tipo de conexão, sem nomes, IPs nem o link, para quem testa contar o que
aconteceu. Nada é enviado sozinho.

### O app

O Shade é um app de janela, feito com o Wails: o mesmo Go do cliente por baixo
e uma interface web por cima, no visual do painel. Ele
mostra, no Início, um interruptor para o túnel do Discord (com RTT, download e
upload) e um para cada sala. As outras telas mostram as salas, com o mesmo
interruptor, quem está online, o IP de cada um e o caminho até ele (rede local,
direto ou pelo servidor), a criação e a entrada por código, o envio de arquivos
por link e as configurações. Fica na bandeja ao fechar a janela.

Quem segura a rede é sempre o serviço (Linux ou Windows): o app só conversa com
ele e empresta a sessão da conta para o túnel e a rede das salas subirem. O app
lembra, por conta, como a pessoa deixou o túnel do Discord e cada sala, e os
restaura ao abrir e ao entrar na conta. Na primeira entrada de uma conta, as
salas sobem ligadas e o túnel fica desligado, sem mexer no Discord aberto. Uma
queda, um erro e a saída da conta não mudam o que ficou lembrado. Se o serviço
cair e voltar com o app aberto, as salas e o túnel que estavam ligados voltam
sozinhos. Como cada volta do túnel reabre o Discord, o app só o religa três vezes
seguidas, contando a da abertura, quando o serviço torna a cair em menos de 5
minutos: depois disso o túnel fica desligado, com o aviso no Início, até a
pessoa ligar ou entrar de novo.

- **Linux (amd64):** um arquivo só, o `shade`, que leva a janela dentro.
  Aberto sem argumentos (ou com `--hidden` ou um link), ele a carrega da memória
  quando o WebKitGTK 6 existe (`libwebkitgtk-6.0-4` no Debian e no Ubuntu
  24.04+, `webkitgtk6.0` no Fedora, `webkitgtk-6.0` no Arch); sem ele, diz no
  terminal e por notificação qual pacote instalar. O serviço não depende da
  janela e sobe nos dois casos. Ainda não há v2 para Linux arm64.
- **Windows:** o app é o próprio `shade.exe`, que também é o serviço e se
  instala sozinho na primeira abertura. Precisa do WebView2, que já vem no
  Windows 10 e 11.
- **Links:** os links de sala do painel abrem o app (`govpn://room/<código>`; o
  app também abre `shade://`); colar o link da página em *Entrar com código*
  também funciona.
- **Atualização:** a janela é o próprio executável, que o serviço atualiza
  (veja [Atualização automática](#atualização-automática)).

### Relatórios de erro

Quando algo crítico falha, o app avisa o dono pelo [Sentry](https://sentry.io):

| Código | Quando |
|---|---|
| `crash` | o serviço, a janela ou o app Android morreu; quem envia é a execução seguinte |
| `tunnel_gave_up` | o túnel do Discord falhou 3 vezes seguidas com a internet funcionando (o Sentry respondeu); conta recusada, dispositivo bloqueado e limite atingido não contam |
| `discord_not_opened` | o Discord está instalado, mas não abriu no túnel |
| `update_failing` | a atualização falhou 5 vezes seguidas, cerca de meia hora, com a internet funcionando |
| `rooms_down` | a interface das salas falhou 3 vezes seguidas |

O relatório leva o código, a etapa, o tipo da causa, a versão, o sistema e o ID
da conta; num crash, também a pilha de chamadas. O texto do erro nunca vai. O
envio começa ligado, mas nada sai antes de a pessoa responder ao aviso, e se
desliga nas Configurações, para o PC inteiro (no Android, na tela inicial). O
que a pessoa lê sobre isso está em
[shade.bumaruf.dev/privacidade](https://shade.bumaruf.dev/privacidade).

O mesmo erro vai no máximo uma vez por dia por aparelho. Sem internet, até 20
relatórios esperam na pasta `error-reports`, ao lado da sessão ou, no serviço,
do canal de atualização. Só uma release envia: o endereço do Sentry entra no
build (`SENTRY_DSN` no `make`), e um build `dev` não envia nada. Os erros do
servidor estão em
[`server/README.md`](server/README.md#relatórios-de-erro).

### Quando a conexão cai

O supervisor tenta reconectar sozinho, esperando de 3 s a 30 s entre as
tentativas. Depois de **3 falhas seguidas**, ele devolve o Discord à rede normal
(estado *sem túnel*), para a pessoa não ficar com um cliente morto, e continua
tentando em segundo plano. Quando o túnel volta, o Discord é posto de novo
dentro dele.

Uma renovação do acesso que falha aparece no app como o último erro. O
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
| **Privilégio** | `root`: o serviço | SYSTEM: o serviço (instalá-lo pede o UAC uma vez) |
| **Dependências** | `iproute2` (comando `ip`) | WireSock, instalado sozinho pelo `winget` na primeira execução |

Fora do Linux e do Windows não há modo: capturar um processo inteiro depende de
um mecanismo do sistema operacional. O programa diz isso e para, em vez de subir
um túnel por onde o Discord não passaria. No Android esse mecanismo existe, e o
app próprio o usa (abaixo).

### Instalando no Linux

```sh
curl -fsSL https://raw.githubusercontent.com/bumaruf/shade/main/install.sh | sudo sh
```

O `install.sh` baixa a versão mais nova e a entrega ao próprio
programa (`shade system install`), que se põe em `/opt/shade/shade`, um
arquivo só (uma release de antes do Shade ainda é instalada pelo script, em
`/opt/govpn` e `govpn.service`), e cria:

- **um serviço systemd** (`shade.service`), que roda o próprio `shade` como
  root e é o único que mexe na rede. Ele se atualiza sozinho e, quando alguém
  pede para conectar, cuida do acesso, do túnel e do Discord,
  aberto como o seu usuário, na sua sessão;
- **uma entrada no menu de aplicativos**, que abre o [app](#o-app) e também os
  links `shade://` e `govpn://`.

Ao terminar, o `install.sh` abre o app na bandeja da sua sessão (instalando por
SSH, sem sessão aberta, abra pelo menu); aberto uma vez, o app liga o próprio
início no login (dá para desligar nas configurações).
Sem o WebKitGTK 6, o serviço é instalado assim mesmo e o `install.sh` diz qual
pacote instalar para a janela abrir. Em Linux arm64, onde a v2 ainda não existe,
ele diz isso e para, sem mudar nada.

Para remover: `sudo sh install.sh --uninstall`. Saem o programa, o serviço, a
entrada de menu e os links; a sua conta e as configurações do app ficam, para
uma reinstalação já entrar logada, e o início no login fica desligado até lá.
`--purge` apaga também o token salvo pelo serviço.

#### Por pacote

Cada release traz o Shade em pacote para o Debian e o Ubuntu 24.04+ (`.deb`),
o Fedora (`.rpm`) e o Arch (`.pkg.tar.zst`), só para amd64. O gerenciador de
pacotes instala junto o WebKitGTK 6, o `iproute2` e o `sudo`:

```sh
curl -fLO https://github.com/bumaruf/shade/releases/latest/download/shade-linux-amd64.deb
sudo apt install ./shade-linux-amd64.deb        # Fedora: sudo dnf install ./shade-linux-amd64.rpm
                                                 # Arch:   sudo pacman -U shade-linux-amd64.pkg.tar.zst
```

O pacote traz só o `/opt/shade/shade` e, depois de instalado, roda a mesma
instalação do `install.sh` (`shade system install`): serviço, entrada de menu e
a janela aberta na bandeja. O Discord que o túnel leva é o de quem pediu a
instalação: quem rodou o `sudo` (ou o `pkexec`), ou, numa instalação pela loja
de aplicativos, a única pessoa com sessão aberta. Numa atualização do pacote,
fica o mesmo de antes. Sem como saber (duas pessoas logadas, ou sem o
systemd), o pacote fica instalado e diz como terminar:
`sudo /opt/shade/shade system install -user SEU_USUARIO`.

O serviço atualiza o `/opt/shade/shade` sozinho, como em qualquer instalação;
por isso o gerenciador de pacotes vê o arquivo como modificado depois da
primeira atualização (`rpm -V`, `pacman -Qkk`), e a versão do pacote fica na
que você instalou. Remover o pacote (`apt remove shade`, `dnf remove shade`,
`pacman -R shade`) roda o `shade system uninstall`: saem o programa, o serviço
e a entrada de menu, e ficam a sua conta e as configurações do app. No Arch,
sobre uma instalação feita pelo `install.sh`, o `pacman` recusa o
`/opt/shade/shade` que já existe: rode `sudo sh install.sh --uninstall` antes.

#### De um nome antigo

Quem instalou com um nome antigo (`govpn` ou `discord-go-vpn`) não precisa
fazer nada: quando o update automático traz a versão do Shade, o serviço
passa a instalação para `shade.service` sozinho, com o token, e só remove o
antigo quando o novo responde; se algo falhar, o antigo segue rodando. Rodar o
`install.sh` de novo faz a mesma troca ([nomes antigos](docs/legacy.md)).

### Particularidades do Windows

- **Um programa só.** O `shade.exe` é um programa de janela: aberto, mostra o
  app; o Windows roda o mesmo arquivo como o serviço `shade`. Sem console, o
  resultado de `shade.exe service install` e `uninstall` aparece numa caixa de
  mensagem (com `-quiet`, só se falhar, para o instalador).
- **Instalação.** O instalador (`shade-setup-windows-<arquitetura>.exe`, feito
  com o NSIS no Linux pelo `make dist`) pede o UAC uma vez, roda o
  `shade.exe service install -quiet` que leva dentro e abre o app como a
  pessoa logada; recusa a arquitetura errada. Ele não tem desinstalador
  próprio: o do `service install` é o mesmo. Aberto de qualquer pasta que não
  seja a da instalação, o `shade.exe` também pede o UAC uma vez, roda `service install` e reabre de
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
  das salas e abre o Discord na sua sessão. O app não pede elevação e fala com
  ele pelo pipe `\\.\pipe\shade`, que só aceita quem está logado no computador.
  Quem tem o serviço `govpn` não precisa fazer nada: a versão do Shade, ao
  subir, registra e sobe o serviço `shade` e só remove o `govpn` quando o
  novo responde; se algo falhar, o `govpn` segue rodando
  ([nomes antigos](docs/legacy.md)). Depois só sobra a instalação: o
  `govpn.exe` que a pessoa baixou sai, e o `govpn-app.exe` ao lado sai no
  login seguinte, já abrindo o Shade. O serviço da `v1.1.3` fica parado
  depois dessa atualização até o próximo boot; o app mostra "Reiniciar
  serviço" (pede o UAC) para a troca acontecer na hora, e `shade service
  start` faz o mesmo pelo terminal.
- **A rede das salas** usa o Wintun: o `.exe` oficial traz o `wintun.dll`
  embutido e o grava ao lado dele na primeira vez. A interface entra como rede
  Privada, com regras de firewall que liberam só a faixa das salas, menos o
  compartilhamento de arquivos, a área de trabalho remota e a administração remota
  (RPC e WinRM) do Windows.
- **Ícone na bandeja:** o do app mostra se o túnel do Discord está de pé.
- O Discord é aberto direto pelo `Discord.exe` da versão mais recente, sem
  passar pelo `Update.exe` — essa execução não busca atualização.

## Android

O app (`android/`) usa a VPN do Android com o Discord como único app permitido:
o sistema põe no túnel tudo o que o Discord abre, voz e vídeo inclusive, e
nada mais. Por baixo roda o mesmo código Go do cliente desktop — token de
conexão, acesso temporário, supervisor e reconexão —, empacotado com o
`gomobile` a partir de `mobile/`. Os estados e as mensagens são os mesmos do
app de PC, e o visual segue o do painel.

Dá para entrar com a conta em vez do token. As salas ficam só no desktop.

Como instalar, usar e compilar: [`android/README.md`](android/README.md).

## Compilando

```sh
make          # o shade do Linux; no amd64 ele leva a janela, compilada antes (precisa do mesmo que o make app)
make app      # a janela sozinha (shade-app) para este sistema (precisa de Node e, no Linux, de GTK 4 e WebKitGTK 6 de desenvolvimento)
make dist     # os executáveis da release (Linux amd64, Windows amd64 e arm64), os instaladores do Windows e os pacotes do Linux, com SHA256SUMS (VERSION=v1.2.3 numa versão publicada; precisa também do makensis e do 7z, pacotes nsis e p7zip-full)
make test     # gofmt + go vet (Linux, Windows e Android) + gobind do mobile/ + testes
make lint     # golangci-lint (Linux e Windows), configurado em .golangci.yml
make e2e      # ponta a ponta: o cliente real contra um provisiond real (veja abaixo)
make android  # APK do app Android em dist/ (precisa do Android SDK e do NDK)
```

O CI (`.github/workflows/ci.yml`) roda `make test`, os testes Go no Windows, `make lint`, `make e2e` e o lint,
typecheck, Prettier, Vitest e build do painel em todo pull request e em todo
push no `main`. O Shade de PC com a janela, os pacotes e o APK só são compilados na
release (tag `v*`) e nos builds de teste
([`test-build.yml`](.github/workflows/test-build.yml), por push na branch
`test-build` ou em *Actions → Run workflow*): um erro que só aparece ao compilar
a janela ou o Kotlin surge ali.

### Testes de ponta a ponta

`make e2e` (pasta `e2e/`) compila o `shade` e o `provisiond` e sobe, na própria
máquina, o que a VPS sobe: uma interface WireGuard (wireguard-go), o
`provisiond` com um banco MongoDB e um servidor que faz o papel do Discord. Aí
roda o serviço do `shade` (`shade service`) e fala com ele pelo socket de
controle, como o app fala. O que a pessoa clica na janela passa pelo
`e2e/appdriver`, que roda o mesmo código do app (`internal/desktop`) sem a
janela. O cadastro por e-mail passa por um Resend falso (`RESEND_API_URL`) e
por um proxy TLS no lugar do Caddy: o app pede a chave de acesso e o código
do e-mail, o teste digita os dois, e a conta aparece no painel. Com a conta emprestada pelo app, um `Discord` falso,
aberto pelo serviço, confere que só alcança o servidor pelo túnel; ao desligar,
o lease é liberado, o namespace some e o Discord reabre fora do túnel. Também
confere a conta suspensa e a máquina que vem da v1: o token salvo para o
serviço vale no lugar da chave, e a conta criada com ele liga o túnel e apaga o
token. As salas também sobem
(uma segunda interface no lugar da `wg1`, com o `rooms-firewall.sh`): dois
"computadores", cada um num namespace de rede com o próprio serviço, entram na
mesma sala, se alcançam direto, sem o relay, e trocam uma conexão TCP; com o
UDP entre eles bloqueado, como num NAT restrito, a sala continua pelo relay, e
ligados por um cabo o caminho aparece como rede local. Com o caminho direto
cortado no meio de um jogo, o tráfego volta pelo relay em até 5 segundos, e pelo
direto quando ele abre. Com
duas salas em comum, um dos PCs desliga uma pelo app: ninguém se alcança por
ela, a outra segue de pé e o outro o vê como "desligado". Continua assim depois
que o app fecha e abre e que o serviço reinicia, e tudo volta quando ele a
religa. Um broadcast do PC chega à rede local dele com nenhuma sala ligada, e ao
outro membro com uma ligada. O envio por link tem o próprio teste, com o Chrome
(`npm run e2e` em `site/`).

Com um Sentry falso, um `Discord` que não abre, um crash do serviço e um
`provisiond` que não sobe viram relatórios de erro sem nada da pessoa; antes do
aviso e com o envio desligado, nada sai.

Um serviço no canal Beta recebe a versão beta de uma release servida pelo
próprio teste, e continua nela ao voltar para o Estável; um no Estável não a
recebe.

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
com o `shade.exe` de janela que a release publica, no lugar do `govpn.exe` da
`v1.1.3` (com o `govpn-app.exe` e o `govpn.exe.old` ao lado), na pasta onde a
pessoa baixou o programa. Ele registra o serviço `govpn` como a `v1.1.3` fazia
e confere a troca pelo `shade` no gerenciador de serviços de verdade, também
com o pipe novo ocupado por outro processo; a troca parte da mesma função do
botão "Reiniciar serviço" do app (`servicemove.StartElevated`). Também abre o
`govpn.exe` à mão, com o serviço `govpn` parado e sem ele. Nos dois caminhos,
confere que só sobra a instalação, igual à do `service install` (serviço,
atalho, links e a entrada na lista de apps), que a pasta do `govpn.exe` fica
vazia (depois da troca do serviço, só quando o app antigo, que virou cópia da
instalação, roda como no login) e que o início com a sessão do app antigo
passa a abrir a instalação.

O `shade.exe` instalado também se atualiza ali, no gerenciador de serviços de
verdade, por releases que o teste publica com uma chave dele: duas seguidas, com
a janela se reabrindo em cada uma, e uma terceira que diz ser a versão antiga e
só entra uma vez. No Linux, o `make e2e` faz o mesmo com o `shade`, sem ninguém
conectado, e confere que a troca espera o Discord no túnel e um jogo nas salas.

O CI não cobre (confira numa VM antes de uma release, nunca no PC de quem usa
o cliente):

- **A janela:** o dono decidiu que o CI não compila o app (a janela do `shade`
  e o `shade.exe`), então nem o WebView2 no Windows, nem o WebKitGTK no Linux,
  nem a bandeja do app são exercitados. Use os binários do `test-build.yml`.
- **O clique em qualquer ícone de bandeja.**
- **A `v1.1.3` de verdade se atualizando:** o teste põe a v2 no lugar do
  `govpn.exe` sem o atualizador da v1, e abre o `govpn.exe` sem o console da v1
  que o relança segurando o `govpn.exe.old`. Fica para o ensaio da migração.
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
  go build -tags app,production -trimpath -ldflags "-buildid= -H windowsgui" -o shade.exe ./cmd/shade-app
```

A tag `production` é do Wails: sem ela, a janela abre as ferramentas de
desenvolvedor e o menu do navegador. Para tê-las ao desenvolver, `make app
DEVTOOLS=1` (ou `make window DEVTOOLS=1`), e botão direito → *Inspecionar*.

O binário não embute token nem impressão digital: o acesso vem da conta, no
servidor padrão (`SERVER=host` no `make` compila para outro).

O build é **reproduzível** (`-trimpath` e `-buildid=`): o mesmo código gera
sempre o mesmo binário, e qualquer um pode conferir o hash.

Outros alvos: `make syso` regera os recursos do Windows (manifest, metadados e
ícone), `make icon` regera o `.ico` e o ícone do e-mail de login
(`panel/public/mail/`) a partir de `build/brand/shade-icon.svg` (precisa de
ImageMagick) e
`make provisiond` compila o servidor para linux/amd64.

## Atualização automática

Quem atualiza o Shade instalado no Linux e no Windows é o serviço, sozinho: sem
conta, sem janela aberta e sem pedir nada a ninguém. Ele procura a versão mais
nova nas [Releases](https://github.com/bumaruf/shade/releases) deste
repositório, baixa o executável da sua plataforma e, quando isso não atrapalha
ninguém, troca o arquivo que ele mesmo roda e se reabre nele. Como o serviço já
tem o privilégio, não há pergunta, botão nem UAC, também para quem não é
administrador do PC.

**Quando ele procura:** ao subir (no boot), quando uma janela se conecta e a
última procura tem mais de 10 minutos, a cada 50 a 70 minutos enquanto roda, e
antes de ligar o túnel do Discord. Uma falha não aparece para ninguém: ele tenta
de novo em 1 minuto, depois em 2, 4 e assim até 1 hora.

**Quando ele troca:** o download pode vir antes, mas a troca espera.

| O que está ligado | A troca espera |
|---|---|
| nada | nada: acontece assim que o download termina |
| salas | 5 minutos sem jogo, com uma janela aberta (ou na bandeja), que religa as salas. Há jogo quando passam 2 pacotes por segundo ou mais entre este PC e os outros, na média de um minuto; menos que isso é o que PCs parados trocam sozinhos |
| túnel com o Discord aberto | a pessoa desligar o túnel ou sair do Discord, ou o túnel cair |
| túnel com o Discord fechado há 5 minutos | nada além disso: o túnel volta, e o Discord continua fechado |
| túnel que não consegue conectar, com o Discord na rede normal | nada: o Discord não é tocado, e uma versão nova pode ser o conserto |

Com o Discord aberto no túnel não existe um momento seguro: atualizar fecha e
reabre o Discord, e nada diz ao serviço se a pessoa está lendo ou se o deixou
aberto. No Windows, o WireSock nem conta o tráfego, então uma chamada também não
aparece. Quando o túnel cai (o PC que dormiu mais de 3 minutos perde o acesso,
por exemplo), a chamada já acabou e o Discord vai ser reaberto de qualquer jeito,
então a troca aproveita. Um PC que nunca dorme, com o túnel ligado e o Discord
aberto, espera sem prazo.

Quem liga o túnel enquanto a procura ou o download está em andamento vê o que
está acontecendo no cartão do Discord e espera no máximo 30 segundos: depois
disso, ou assim que o GitHub não responder (10 segundos), o túnel sobe na versão
atual e o download segue. As salas nunca esperam. O que estava ligado volta
sozinho, porque a janela pede de novo ao serviço.

É um arquivo só por plataforma, o mesmo que o serviço roda: `/opt/shade/shade` no
Linux e `%ProgramFiles%\Shade\shade.exe` no Windows. Por isso o Shade se atualiza
venha de onde vier a instalação (instalador, `install.sh`, pacote ou
autoinstalação), desde que ela deixe o serviço rodando esse arquivo. A janela
nunca se atualiza sozinha: ela é desse mesmo arquivo e, quando o serviço volta
numa versão diferente da dela, se reabre dele na versão nova, escondida se
estava na bandeja e aberta na mesma tela se estava aberta. Ela espera se houver
um link de envio aberto, um texto digitado e não enviado, uma caixa de diálogo
aberta, o código de entrada por digitar, ou outra janela na frente dela.

**Quando uma versão sai com defeito.** Se o serviço cai antes de completar 1
minuto, ele procura uma atualização no começo do próximo início, antes de tudo o
que poderia falhar (no máximo uma vez por minuto), então uma versão que não sobe
ainda recebe o conserto. Isso segura o serviço por até 30 segundos, e mais a cada
queda seguida, para dar tempo a uma conexão lenta. Só não se salva a que nem chega a rodar esse começo. E
uma versão que se instala mas continua dizendo que é a antiga não entra em laço:
o serviço reconhece o próprio arquivo pelo hash e guarda, em `update-installed`,
o que instalou nas últimas 24 horas.

**Por que dá para confiar.** Cada release traz um `update.json`, com a versão e
o SHA-256 de cada binário, e o `update.json.sig`, a assinatura ed25519 dele. O
cliente só aceita um manifesto assinado pela chave pública que ele mesmo traz
embutida (`publicKey` em `internal/update/update.go`), só instala um binário cujo
tamanho e hash batem com o manifesto, e só sobe de versão, nunca desce. Então
quem tomar a conta do GitHub ou a release não consegue mandar um binário para os
clientes: para isso precisaria da chave privada, que existe só como secret do CI.

- **Linux:** o arquivo novo substitui o antigo com um `rename`, fica com o mesmo
  dono do antigo, e o serviço se troca pelo novo via `exec`. A janela, que o
  `shade` carrega da memória, vem junto no arquivo novo.
- **Windows:** um `.exe` em execução não pode ser sobrescrito, mas pode ser
  renomeado: o antigo vira `shade.exe.old`, que uma próxima verificação apaga,
  quando nenhuma janela roda mais dele. O serviço sai com erro, e o Windows o
  reinicia em 2 s, já no arquivo novo.
- **Android:** fica de fora por enquanto; o APK sai em cada release, mas se
  instala à mão.

Um binário compilado sem `VERSION` (o `make` comum, ou `go build`) nunca se
atualiza. Uma release publicada sem `update.json`, como todas as anteriores ao
auto-update, é tratada como "nada a fazer", sem aviso.

### Canais Estável e Beta

Todo PC começa no **Estável**. Em *Configurações → Este PC*, a pessoa pode mudar
para o **Beta** e passa a receber também as versões de teste, como a
`v2.1.0-beta.1`: vale a mais nova entre a beta e a estável. A escolha é do PC,
para todos que o usam, e quem a guarda é o serviço: em
`/var/lib/shade/shade/update-channel` no Linux e na pasta de configuração do
SYSTEM no Windows. Ela continua depois de atualizar, reiniciar e reinstalar; só o
`--uninstall --purge` do Linux a apaga.

Trocar de canal não atualiza nada na hora: a versão chega na próxima procura,
como qualquer outra. Quem volta ao Estável fica na
versão que tem até sair uma estável maior.

- **Onde cada canal olha.** O Estável, como a v1, lê o `update.json` de
  `releases/latest`, e o GitHub nunca aponta `latest` para uma *prerelease*, o que
  toda beta tem de ser. O Beta lê também uma prerelease fixa, de tag `beta`, só com
  o `update.json` e a assinatura da beta mais nova; o executável vem da release da
  própria beta. Nenhum dos dois usa a API do GitHub, que limita as consultas.
- **O que é conferido.** A beta é assinada com a mesma chave. No Estável, o
  cliente recusa uma versão de teste mesmo que ela apareça em `latest` com
  assinatura válida. Um manifesto antigo servido de novo não rebaixa ninguém, mas
  pode esconder a versão nova enquanto estiver no lugar.
- **Publicar uma beta** ainda não é possível: o `release.yml` recusa a tag. O
  `build/release.sh` faz a parte da release e do canal, mas falta o workflow
  chamá-lo.
- **Se um dos dois falhar**, ou a publicação parar no meio e a assinatura não
  bater, vale o que o outro oferecer.
- **Builds `v2.0.0-rc.N`**, feitos à mão para teste, ficam entre a
  `v2.0.0-beta.N` e a `v2.0.0`: nos dois canais recebem a `v2.0.0` quando ela
  sair; no Beta, também uma beta de versão maior, como a `v2.0.1-beta.1`, mas
  nunca uma `v2.0.0-beta.N`.

### Arquivos da release

Os nomes não mudam de uma versão para outra, então
`https://github.com/bumaruf/shade/releases/latest/download/<nome>`
sempre entrega a versão mais nova:

| Arquivo | O que é |
|---|---|
| `shade-linux-amd64` | o Shade do Linux amd64, com a janela dentro |
| `shade-linux-amd64.deb`, `shade-linux-amd64.rpm`, `shade-linux-amd64.pkg.tar.zst` | o mesmo Shade em pacote para Debian e Ubuntu, Fedora e Arch |
| `shade-windows-amd64.exe` | o Shade do Windows x64 |
| `shade-windows-arm64.exe` | o Shade do Windows arm64 |
| `shade-setup-windows-amd64.exe` | o instalador do Shade para Windows x64 |
| `shade-setup-windows-arm64.exe` | o instalador do Shade para Windows arm64 |
| `shade.apk` | o app Android |
| `SHA256SUMS` | o SHA-256 de cada executável, instalador e pacote e do APK |
| `update.json`, `update.json.sig` | o manifesto de atualização e a sua assinatura |

Os pacotes ficam fora do `update.json`: um Shade instalado por pacote se
atualiza pelo `shade-linux-amd64`, como qualquer outro.

O `update.json` traz as plataformas `linux/amd64`, `windows/amd64` e
`windows/arm64`, cada uma apontando para o seu executável; a lista está em
`ReleaseFiles` (`internal/update/manifest.go`), que o `make sign` assina. A
`v1.1.3` lê as mesmas chaves e é assim que ela chega na v2. O Linux arm64 ainda
não tem v2: nenhuma release traz arquivo nem chave `linux/arm64`, o `install.sh`
diz isso e para, e uma v1 que já está lá deixa de conectar no
[`LEGACY_CUTOFF`](server/README.md#o-corte-da-v1).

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
binários, os instaladores do Windows, os pacotes do Linux, o APK do Android, o `SHA256SUMS`, o `update.json` e a assinatura. O `make sign` falha se o
secret não corresponder à `publicKey` do código, para nunca publicar uma versão
que os clientes recusariam.

## Publicando o site

A landing page é um Worker só de arquivos estáticos, na mesma conta Cloudflare
do painel, configurado em [`site/wrangler.jsonc`](site/wrangler.jsonc). O que está
em `site/public/` vai ao ar como está; os cabeçalhos de segurança e de cache
ficam em [`_headers`](site/public/_headers). O workflow
[`deploy-site.yml`](.github/workflows/deploy-site.yml) publica:

- **Pull request** que muda `site/`: um Worker só dele, `shade-site-pr-<n>`, num
  endereço `workers.dev` comentado no PR. Ele é público, não conhece o domínio
  nem o Worker de produção, e some quando o PR fecha.
- **Produção:** o Worker `shade-site`, em **`shade.bumaruf.dev`**. Um merge na
  `main` não publica nada: o site sai por último no bloco, em *Actions → Deploy →
  Run workflow* ([`docs/process.md`](docs/process.md)).

Os secrets são os do painel (`CLOUDFLARE_API_TOKEN` e `CLOUDFLARE_ACCOUNT_ID`,
em [`panel/README.md`](panel/README.md#montando-do-zero)). O primeiro deploy cria o
Worker e o domínio, com o DNS e o certificado: o token precisa de *Workers
Scripts: Edit* na conta e *Workers Routes: Edit* na zona `bumaruf.dev`. Antes dele,
confira que `shade` não tem um registro de DNS: no CI, o wrangler tenta
substituí-lo sem perguntar.

A página do envio por link (`/share`) escolhe o servidor pelo próprio endereço: em
`shade.bumaruf.dev` fala com o de produção, e em qualquer outro, com o de preview.
Para testar um pull request, gere o app com `make app SERVER=<PREVIEW_DOMAIN>
SITE=<endereço do preview do site>`. `npm run e2e` abre a página num Chromium de
verdade contra o envio em Go.

Os botões de download apontam para a última release com os nomes da v2: antes de a
v2.0.0 sair, eles não abrem.

Para ver o site no computador: `cd site && npm ci && npm run dev`.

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
build/                 manifest, ícone e metadados do .exe (viram rsrc_windows_*.syso); em package/, os pacotes do Linux (nfpm)
cmd/shade/             o cliente do Linux: o serviço, a instalação (system install) e a janela que ele leva
cmd/shade-app/         o app de janela (Wails, só com -tags app) e a sua interface em frontend/; no Windows, o shade.exe inteiro
cmd/provisiond/        o servidor de acessos: flags e a ligação dos pacotes de internal/provisiond/
cmd/updatesign/        cria a chave de atualização e assina o update.json de uma release
internal/apiclient/    fala com as rotas /v2 do servidor (login, salas, conexão de sala) e guarda a sessão
internal/signin/       a entrada na conta (e-mail, chave de acesso, código), igual no PC e no Android
internal/accesskey/    a chave de acesso: sorteia no servidor, confere e acha no texto colado
internal/contracttest/ confere os formatos de rede de testdata/contracts/ contra os tipos Go
internal/control/      o socket (Linux) ou pipe (Windows) local entre o serviço e o app
internal/desktop/      o que o app mostra e faz, fora da janela: conta, salas e o serviço
internal/discord/      encontra, fecha e reabre o cliente do Discord
internal/errorreport/  os relatórios de erro: a fila em disco, o crash e o envio ao Sentry, iguais no app e no servidor
internal/errtext/      traduz para pt-BR os erros mostrados a quem usa
internal/connectiontoken/ lê, valida e guarda o token de conexão da v1
internal/platform/     console e elevação do Windows, pasta de configuração, usuário do sistema
internal/profile/      de onde vem a configuração: acesso do servidor ou, no Android, um .conf
internal/provisiond/   o servidor de acessos por dentro: leases, convites, métricas, stream e ações do painel
internal/rooms/        a interface das salas (shade0) com wireguard-go
internal/roomsupervisor/ mantém a conexão de sala de pé, segue as mudanças de sala e reconecta
internal/routing/      os modos de rota (netns, wiresock)
internal/sharelink/    o envio por link: manda um arquivo, ou um .zip feito na hora, a um navegador por WebRTC (experimental)
internal/service/      o serviço: segura o túnel com privilégio, atualiza e atende o app
internal/servicemode/  a entrada do serviço (`shade service`), a mesma no shade do Linux e no shade.exe
internal/sysinstall/   a instalação do Linux (unidade, /opt, menu) e a troca de uma instalação de nome antigo
internal/supervisor/   mantém o túnel de pé, reconecta e faz o fallback
internal/statustext/   os nomes dos estados e os textos que o app de PC e o app Android mostram
internal/transport/    põe o Discord no túnel: netns no Linux, WireSock no Windows, VpnService no Android
internal/update/       a atualização automática: confere o manifesto assinado, troca o executável e reabre
internal/window/       abre a janela a partir do shade no Linux: confere as bibliotecas e a roda da memória
internal/wg/           lê o .conf
mobile/                a API Go que o gomobile empacota para o app Android
panel/                 painel de administração (Next.js num Cloudflare Worker)
server/                o que roda na VPS (Docker Compose, Caddy, scripts)
site/                  a landing page e a página do envio por link: arquivos estáticos em public/, sem etapa de build, num Cloudflare Worker
testdata/contracts/    os formatos de rede que o Go, o painel e o site conferem
docs/                  glossário dos termos do domínio e notas de suporte
install.sh             o script de instalação do Linux: baixa a release e a entrega ao programa (internal/sysinstall)
```

## Limites conhecidos

- **Uma sala ligada fica com os broadcasts.** Com pelo menos uma sala ligada, o
  que vai para `255.255.255.255` vai para as salas e não para a rede física da
  casa: a descoberta entre dois PCs da mesma casa (Steam In-Home Streaming, por
  exemplo) para. Ela volta quando a pessoa desliga todas as salas, e não é
  afetada numa conta sem salas.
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
