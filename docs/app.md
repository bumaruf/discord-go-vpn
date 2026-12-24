# O app e a conta

O Shade de PC é um programa só, com janela: o `shade` no Linux e o `shade.exe` no
Windows ([instalação](install.md)). Quem mexe na rede é um serviço em segundo
plano, com privilégio, que o mesmo arquivo roda. Não há tela de terminal nem
comandos para o dia a dia: tudo fica no [app](#o-app).

## Entrar na conta

É preciso uma conta. Digite o seu e-mail: se ele ainda não tem uma, o
app pede a **chave de acesso** (`SHADE-XXXX-XXXX-XXXX`) que quem administra o
servidor cria no painel e te manda; dá para colar a mensagem inteira. Depois,
digite o código de 6 dígitos que chega no e-mail. No primeiro
login o app pergunta como você quer ser chamado; dá para deixar para depois, mas
só cria ou entra em sala quem tem apelido. Em outro PC, bastam o
e-mail e o código. A sessão fica em `session.json`, na sua pasta de configuração
(`%AppData%\shade` no Windows, `~/.config/shade` no Linux), e o serviço só a pega emprestada para subir
o túnel e as salas.

No PC, o túnel do Discord e as salas vêm só da conta. As chaves
WireGuard são geradas a cada conexão e descartadas ao sair. No painel, a
máquina aparece pelo nome do computador e pelo usuário do sistema que abriu o
Discord.

## O app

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
  janela e sobe nos dois casos. Ainda não há Shade para Linux arm64.
- **Windows:** o app é o próprio `shade.exe`, que também é o serviço e se
  instala sozinho na primeira abertura. Precisa do WebView2, que já vem no
  Windows 10 e 11.
- **Links:** os links de sala do painel abrem o app (`shade://room/<código>`); colar o link da página em *Entrar com código*
  também funciona.
- **Atualização:** a janela é o próprio executável, que o serviço atualiza
  (veja [Atualização automática](updates.md)).

## Quando a conexão cai

O supervisor tenta reconectar sozinho, esperando de 3 s a 30 s entre as
tentativas. Depois de **3 falhas seguidas**, ele devolve o Discord à rede normal
(estado *sem túnel*), para a pessoa não ficar com um cliente morto, e continua
tentando em segundo plano. Quando o túnel volta, o Discord é posto de novo
dentro dele.

Uma renovação do acesso que falha aparece no app como o último erro. O
supervisor trata como queda e reconecta, seguindo as mesmas regras, quando o
acesso acabou: o servidor responde que ele expirou (acesso desconectado pelo
painel, por exemplo) ou as renovações falham por todo o prazo de 3 minutos (como
com o servidor fora do ar).

## Relatórios de erro

Quando algo crítico falha, o app avisa o dono pelo [Sentry](https://sentry.io):

| Código | Quando |
|---|---|
| `crash` | o serviço, a janela ou o app Android morreu; quem envia é a execução seguinte |
| `tunnel_gave_up` | o túnel do Discord falhou 3 vezes seguidas com a internet funcionando (o site do Shade respondeu); conta recusada, dispositivo bloqueado e limite atingido não contam |
| `discord_not_opened` | o Discord está instalado, mas não abriu no túnel |
| `update_failing` | a atualização falhou 5 vezes seguidas, cerca de meia hora, com a internet funcionando |
| `rooms_down` | a interface das salas falhou 3 vezes seguidas |

O relatório leva o código, a etapa, o tipo da causa, a versão, o sistema e o ID
da conta; num crash, também a pilha de chamadas. O texto do erro nunca vai. O
envio começa ligado, mas nada sai antes de a pessoa responder ao aviso, e se
desliga nas Configurações, para o PC inteiro (no Android, na tela inicial). O
que a pessoa lê sobre isso está em
[shade.bumaruf.dev/privacy](https://shade.bumaruf.dev/privacy).

O mesmo erro vai no máximo uma vez por dia por aparelho. Sem internet, até 20
relatórios esperam na pasta `error-reports`, ao lado da sessão ou, no serviço,
do canal de atualização. Só uma release envia: o endereço do Sentry entra no
build (`SENTRY_DSN` no `make`), e um build `dev` não envia nada. Os erros do
servidor estão em
[`server/README.md`](../server/README.md#relatórios-de-erro).

## Qual Discord ele abre

O serviço abre o Discord como o menu da área de trabalho abriria: no Linux, um
`discord.desktop` seu em `~/.local/share/applications` (um wrapper, um Flatpak,
um hook) tem prioridade sobre o que está no `PATH`. É assim que o
[hook de decodificação NVIDIA](discord-linux-h265.md) entra no túnel. Para
apontar outro executável, `shade service -user NOME -discord caminho`, num
drop-in da `shade.service`.
