# Desenvolvimento

Como compilar e testar o Shade, e onde fica cada coisa. A sequência de trabalho, da ideia à produção, está em [`process.md`](process.md).

- [Compilando](#compilando)
- [Testes de ponta a ponta](#testes-de-ponta-a-ponta)
- [Estrutura do repositório](#estrutura-do-repositório)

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
typecheck, Prettier, Vitest e build do painel, os testes da interface do app e os do site em todo pull request e em todo
push no `main`. O Shade de PC com a janela, os pacotes e o APK só são compilados na
release (tag `v*`) e nos builds de teste
([`test-build.yml`](../.github/workflows/test-build.yml), em *Actions → Test build →
Run workflow*, no branch que se quer testar): um erro que só aparece ao compilar
a janela ou o Kotlin surge ali. O artefato `shade-test` traz o Shade de Linux e de
Windows e o APK na versão `dev`, que nunca se atualiza. O APK se instala ao lado do
app de verdade, como **Shade (teste)**; o de PC substitui o instalado, então teste-o
numa VM ou em outro PC.

### Testes de ponta a ponta

<details>
<summary><b>O que os testes de ponta a ponta conferem</b></summary>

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
confere a conta suspensa. As salas também sobem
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

No Windows, o job de testes do CI roda `go test -tags e2e ./e2e/winservice/`,
com o `shade.exe` de janela que a release publica, no gerenciador de serviços de
verdade: a instalação (serviço, atalho, links e a entrada na lista de apps) e a
desinstalação.

O `shade.exe` instalado também se atualiza ali, por releases que o teste publica com uma chave dele: duas seguidas, com
a janela se reabrindo em cada uma, e uma terceira que diz ser a versão antiga e
só entra uma vez. No Linux, o `make e2e` faz o mesmo com o `shade`, sem ninguém
conectado, e confere que a troca espera o Discord no túnel e um jogo nas salas.

</details>

<details>
<summary><b>O que o CI não cobre</b></summary>

O CI não cobre (confira numa VM antes de uma release, nunca no PC de quem usa
o cliente):

- **A janela:** o dono decidiu que o CI não compila o app (a janela do `shade`
  e o `shade.exe`), então nem o WebView2 no Windows, nem o WebKitGTK no Linux,
  nem a bandeja do app são exercitados. Use os binários do `test-build.yml`.
- **O clique em qualquer ícone de bandeja.**
- **A instalação no Linux com systemd de verdade:** os testes de
  `internal/sysinstall` usam um systemd falso.
- **O prompt do UAC:** o runner já é administrador, então o teste não vê o
  prompt nem a recusa, que deve manter o botão na tela.
- **Um boot de verdade**, no Linux e no Windows.

</details>

O `make e2e` mexe na rede da máquina: rode só no CI ou numa máquina descartável, nunca
no computador onde o cliente está em uso (ele liga o `ip_forward` e mexe no
`iptables`). Precisa de root, `ip`, `iptables`, `wg` (wireguard-tools), `curl` e
um MongoDB:

```sh
docker run -d --rm -p 27017:27017 mongo:8   # ou E2E_MONGODB_URI=...
sudo env "PATH=$PATH" "HOME=$HOME" make e2e
```

Cada execução usa um banco `e2e_<hora>` próprio e o apaga no fim. O deploy de
produção ([`deploy.yml`](../.github/workflows/deploy.yml), rodado à mão, em blocos de
PRs: veja [`docs/process.md`](process.md)) recusa um commit em que ele não
passou.

Para compilar para Windows a partir de outro sistema sem o Makefile:

```sh
make app-web   # a interface que o shade.exe embute
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -tags app,production -trimpath -ldflags "-buildid= -H windowsgui -compressdwarf=false" -o shade.exe ./cmd/shade-app
```

A tag `production` é do Wails: sem ela, a janela abre as ferramentas de
desenvolvedor e o menu do navegador. Para tê-las ao desenvolver, `make app
DEVTOOLS=1` (ou `make window DEVTOOLS=1`), e botão direito → *Inspecionar*.

O binário não embute credencial: o acesso vem da conta, no
servidor padrão (`SERVER=host` no `make` compila para outro).

O build é **reproduzível** (`-trimpath` e `-buildid=`): o mesmo código gera
sempre o mesmo binário, e qualquer um pode conferir o hash.

Outros alvos: `make syso` regera os recursos do Windows (manifest, metadados e
ícone), `make icon` regera o `.ico` e o ícone do e-mail de login
(`panel/public/mail/`) a partir de `build/brand/shade-icon.svg` (precisa de
ImageMagick) e
`make provisiond` compila o servidor para linux/amd64.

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
internal/platform/     console e elevação do Windows, pasta de configuração, usuário do sistema
internal/product/      o que o Shade é, nas mesmas palavras em todo lugar que o apresenta
internal/profile/      de onde vem a configuração: acesso do servidor ou, no Android, um .conf
internal/provisiond/   o servidor de acessos por dentro: contas, leases, métricas, stream e ações do painel
internal/rooms/        a interface das salas (shade0) com wireguard-go
internal/roomsupervisor/ mantém a conexão de sala de pé, segue as mudanças de sala e reconecta
internal/roomname/     o nome de cada pessoa nas salas (apelido.shade), igual no cliente e no servidor
internal/routing/      os modos de rota (netns, wiresock)
internal/sharelink/    o envio por link: manda um arquivo, ou um .zip feito na hora, a um navegador por WebRTC (experimental)
internal/service/      o serviço: segura o túnel com privilégio, atualiza e atende o app
internal/servicemode/  a entrada do serviço (`shade service`), a mesma no shade do Linux e no shade.exe
internal/serviceinstall/ a instalação do serviço do Windows, uma por vez
internal/sysinstall/   a instalação do Linux (unidade, /opt, menu)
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
e2e/                   os testes de ponta a ponta: o cliente real contra um provisiond real
docs/                  os guias, um por assunto
install.sh             o script de instalação do Linux: baixa a release e a entrega ao programa (internal/sysinstall)
```
