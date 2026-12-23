# Como o Shade funciona

As partes do projeto, o caminho do tráfego e por que é assim.

## As partes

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
   usuário do sistema. (Num servidor sem o
   [corte da v1](../server/README.md#o-corte-da-v1), a v1 e um app Android sem
   conta ainda pedem direto ao `provisiond`, com o convite do token de conexão.)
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
[`server/`](../server/README.md) e [`panel/`](../panel/README.md).

## Uma sessão, do começo ao fim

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
[app próprio](../android/README.md) o usa.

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

## Limites conhecidos

- **Uma sala ligada fica com os broadcasts.** Com pelo menos uma sala ligada, o
  que vai para `255.255.255.255` vai para as salas e não para a rede física da
  casa: a descoberta entre dois PCs da mesma casa (Steam In-Home Streaming, por
  exemplo) para. Ela volta quando a pessoa desliga todas as salas, e não é
  afetada numa conta sem salas.
- **A qualidade depende da saída.** IPs de VPN pública gratuita costumam ser
  compartilhados e saturados; um servidor próprio dá banda dedicada (veja
  [`server/`](../server/README.md)).
- **Só Linux, Windows e Android.** Fora deles não há mecanismo para capturar um
  processo inteiro; no iPhone, a VPN por app só existe em aparelhos gerenciados
  por MDM.
- **Um Discord já aberto não é capturado.** Ele precisa nascer dentro do túnel,
  por isso o programa fecha e reabre o que estiver rodando.
- **Nada é feito no cliente.** O Discord roda sem modificação — o programa só
  escolhe por qual rede ele sai.
