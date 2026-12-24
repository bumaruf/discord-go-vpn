<div align="center">

<img src="build/brand/shade-icon.svg" alt="" width="88">

# Shade

Rede privada para a turma jogar, conversar e trocar arquivos.

**[Baixar](#instalar)** · **[Primeiros passos](#primeiros-passos)** · **[Dúvidas](#dúvidas-comuns)** · **[Documentação](#documentação)** · **[shade.bumaruf.dev](https://shade.bumaruf.dev)**

<img src="docs/images/home.png" alt="Tela inicial do Shade: o Discord no túnel e duas salas ligadas" width="720">

</div>

O Shade junta os amigos em salas que funcionam como uma rede local, manda
arquivos direto do seu PC por um link e leva o Discord por um túnel só dele. O
resto do PC continua na rede normal.

| | O que faz |
|---|---|
| 🎮 **Salas** | Quem está na mesma sala se alcança como numa LAN e joga em rede pela internet. [Saiba mais](docs/rooms.md) |
| 📦 **Arquivos** (experimental) | Você manda um link, e quem recebe baixa pelo navegador, direto do seu PC, sem conta e sem instalar nada. [Saiba mais](docs/share-links.md) |
| 🎧 **Discord** | Abre dentro de um túnel WireGuard, sem modificar o cliente. Só ele passa pelo túnel. [Saiba mais](docs/architecture.md) |

No celular, o app Android faz só a parte do Discord.

## Instalar

| Sistema | Baixe |
|---|---|
| **Windows** 10 e 11 | [Instalador (x64)](https://github.com/bumaruf/shade/releases/latest/download/shade-setup-windows-amd64.exe) · [Instalador (ARM)](https://github.com/bumaruf/shade/releases/latest/download/shade-setup-windows-arm64.exe) |
| **Linux** (x86_64) | [`.deb`](https://github.com/bumaruf/shade/releases/latest/download/shade-linux-amd64.deb) · [`.rpm`](https://github.com/bumaruf/shade/releases/latest/download/shade-linux-amd64.rpm) · [Arch](https://github.com/bumaruf/shade/releases/latest/download/shade-linux-amd64.pkg.tar.zst) · ou o comando abaixo |
| **Android** 8 ou mais novo | [`shade.apk`](https://github.com/bumaruf/shade/releases/latest/download/shade.apk) |

Clique no seu sistema para ver o passo a passo:

<details>
<summary><b>Windows</b></summary>

1. Baixe o instalador da tabela acima e abra o arquivo. Se não souber qual, é o x64.
2. Aceite o pedido de administrador do Windows. Ele aparece uma vez só.
3. No fim, deixe **Abrir o Shade** marcado e clique em **Concluir**.

O Windows avisou que o arquivo é desconhecido? Veja
[por que isso acontece e como conferir o arquivo](docs/install.md#quando-o-windows-acusa-o-executável).

**Para remover:** *Configurações → Aplicativos → Shade → Desinstalar*.

</details>

<details>
<summary><b>Linux</b></summary>

Em qualquer distro, cole no terminal:

```sh
curl -fsSL https://raw.githubusercontent.com/bumaruf/shade/main/install.sh | sudo sh
```

Se preferir o pacote da sua distro, baixe o arquivo da tabela e instale:

```sh
sudo apt install ./shade-linux-amd64.deb            # Debian e Ubuntu 24.04+
sudo dnf install ./shade-linux-amd64.rpm            # Fedora
sudo pacman -U shade-linux-amd64.pkg.tar.zst        # Arch
```

Depois, abra o **Shade** pelo menu de aplicativos. Se faltar alguma biblioteca
para a janela, o instalador diz qual pacote instalar.

**Para remover:** `sudo apt remove shade`, `sudo dnf remove shade` ou
`sudo pacman -R shade`. Quem usou o comando `curl` roda:

```sh
curl -fsSL https://raw.githubusercontent.com/bumaruf/shade/main/install.sh | sudo sh -s -- --uninstall
```

</details>

<details>
<summary><b>Android</b></summary>

1. Baixe o `shade.apk` no celular e abra o arquivo.
2. Permita a instalação de apps dessa origem quando o Android pedir.
3. Tenha o Discord instalado: é ele que o Shade leva pelo túnel.

No celular, as versões novas são instaladas à mão, do mesmo jeito.
[Mais sobre o app Android](android/README.md).

</details>

No PC, o Shade [se atualiza sozinho](docs/updates.md). Detalhes de cada sistema:
[`docs/install.md`](docs/install.md).

## Primeiros passos

1. **Entre com o seu e-mail.** Na primeira vez, o app pede a **chave de acesso**
   (`SHADE-XXXX-XXXX-XXXX`), que quem administra o servidor te manda.
2. **Digite o código de 6 dígitos** que chega no e-mail. Não há senha.
3. **Escolha um apelido.** Ele vira o seu nome nas salas, como `rafa.shade`.
4. **Ligue o que quiser usar** no Início: o túnel do Discord e cada sala têm o
   próprio interruptor.

<details>
<summary><b>Jogar com os amigos numa sala</b></summary>

<br>

<img src="docs/images/room.png" alt="Uma sala do Shade, com o nome rafa.shade, o IP e quem está online" width="640">

1. Na aba **Salas**, crie uma sala ou use **Entrar com código**.
2. Clique em **Convidar** e mande o link para a turma.
3. No jogo, procure a partida na rede local ou conecte no nome de quem criou o
   jogo, como `rafa.shade`. Se o jogo só aceitar números, use o IP que aparece ao
   lado da pessoa.

Ao lado de cada pessoa o app mostra o caminho até ela: rede local, direto (P2P)
ou pelo servidor. [Como as salas funcionam](docs/rooms.md).

</details>

<details>
<summary><b>Mandar um arquivo por link</b></summary>

<br>

<img src="docs/images/files.png" alt="Envio de uma pasta em andamento na aba Arquivos" width="640">

1. Na aba **Arquivos**, arraste arquivos ou pastas.
2. Mande o link que aparece. Quem recebe abre no navegador e clica em **Baixar**.
3. Deixe o Shade aberto até o download acabar.

O arquivo vai direto do seu PC para o da outra pessoa, e os dois veem o IP um do
outro. [Limites e detalhes](docs/share-links.md).

</details>

<details>
<summary><b>Usar o Discord pelo túnel</b></summary>

<br>

Ligue o interruptor do Discord no Início. O Shade fecha o Discord e o reabre
dentro do túnel; ao desligar, ele volta para a rede normal. O resto do PC não
muda de rede. [Como o túnel funciona](docs/architecture.md).

</details>

<details>
<summary><b>Entrar no celular</b></summary>

<br>

No PC, clique em **Entrar no celular**, no Início. No celular, toque em **Entrar
com a minha conta** e em **Ler QR do PC**. O e-mail e o código também servem.
[Como usar no Android](android/README.md#usando).

</details>

## Dúvidas comuns

<details>
<summary><b>O Shade é uma VPN para o PC inteiro?</b></summary>

<br>

Não. Só o Discord passa pelo túnel, e só o tráfego entre os membros passa pelas
salas. O navegador, os downloads e o resto continuam na rede normal.

</details>

<details>
<summary><b>Não tenho uma chave de acesso. E agora?</b></summary>

<br>

Peça a quem te chamou para o Shade: quem administra o servidor cria as chaves no
painel. Se você já tem conta, bastam o e-mail e o código, em qualquer PC. Quem
usava a versão 1 neste PC também não precisa de chave: digite o e-mail, e o app
aproveita o token que ficou salvo.

</details>

<details>
<summary><b>Por que o Discord fecha quando ligo o túnel?</b></summary>

<br>

O Discord precisa nascer dentro do túnel. Um que já está aberto não pode ser
movido, então o Shade o fecha e reabre.

</details>

<details>
<summary><b>A conexão caiu. O que acontece?</b></summary>

<br>

O Shade tenta de novo sozinho. Depois de 3 falhas seguidas, o Discord volta para
a rede normal, e o Shade continua tentando por trás.
[Como ele reconecta](docs/app.md#quando-a-conexão-cai).

</details>

<details>
<summary><b>Minha sala está "pelo servidor". Tem problema?</b></summary>

<br>

Não, só o ping fica um pouco maior. Alguns roteadores e operadoras não deixam os
dois PCs se falarem direto, e aí o tráfego passa pelo servidor. Se um caminho
direto abrir, o Shade troca sozinho.

</details>

<details>
<summary><b>Com uma sala ligada, um PC da minha casa não acha mais o outro</b></summary>

<br>

Com uma sala ligada, a procura por outros PCs na rede local (como no Steam
In-Home Streaming) vai para a sala. Desligue as salas para ela voltar.
[Mais detalhes](docs/rooms.md#uma-sala-ligada-fica-com-os-broadcasts).

</details>

<details>
<summary><b>A transmissão do Discord dá "Error: 2012" no Linux</b></summary>

<br>

É uma limitação do Discord no Linux com vídeo H265. Veja o
[guia do H265](docs/discord-linux-h265.md).

</details>

<details>
<summary><b>Funciona no Mac, no iPhone ou em Linux ARM?</b></summary>

<br>

Ainda não há versão para Linux ARM. No Mac e no iPhone não há um jeito de levar
só o Discord pelo túnel que o Shade possa usar
([mais detalhes](docs/architecture.md#limites-conhecidos)).

</details>

## Documentação

**Para quem usa**

| Guia | O que tem |
|---|---|
| [Instalação](docs/install.md) | detalhes do Linux e do Windows, pacotes, remoção e o aviso do antivírus |
| [O app e a conta](docs/app.md) | entrada, bandeja, o que ele lembra e o que faz quando a conexão cai |
| [Salas](docs/rooms.md) | conexão direta, nomes `.shade` e jogos em LAN |
| [Arquivos por link](docs/share-links.md) | como o envio funciona e os limites |
| [Atualização automática](docs/updates.md) | quando o Shade se atualiza e o canal Beta |
| [App Android](android/README.md) | instalar, usar e compilar |

**Para quem administra um servidor**

| Guia | O que tem |
|---|---|
| [Servidor](server/README.md) | montar a VPS, deploy e a referência de rotas e variáveis |
| [Painel](panel/README.md) | rodar e publicar o painel de administração |

**Para quem desenvolve**

| Guia | O que tem |
|---|---|
| [Como funciona](docs/architecture.md) | diagramas, isolamento do Discord e decisões de projeto |
| [Desenvolvimento](docs/development.md) | compilar, testar e a estrutura do repositório |
| [Processo](docs/process.md) | da ideia à produção |
| [Releases](docs/releases.md) | os arquivos de cada versão e como publicar uma |
| [Site](site/README.md) | publicar a landing page |
| [Glossário](docs/glossary.md) · [Nomes antigos](docs/legacy.md) | os termos do domínio e o que ainda aceita o nome antigo |

## Licença

GPL-3.0-or-later.
