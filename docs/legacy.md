# Nomes antigos que ainda funcionam

Cada renomeação mantém o nome antigo funcionando até o dono do projeto decidir
que todo mundo migrou; aí os antigos saem de uma vez. Esta lista diz o que sai
nesse dia.

## Salas: PC com a v1 na mesma sala

| Antigo | Novo | Onde o antigo continua valendo |
|---|---|---|
| o cliente da v1 passa o endereço do membro para o peer direto já no handshake, e só aceita dele por ali | sondas, e outros endereços dentro do peer direto (`internal/rooms/direct_packets.go`) | Um membro que manda pacotes pelo peer direto e nenhuma sonda em 3 s é da v1 (`path.tellV1`): o peer dele leva os endereços da sala, como antes, e o caminho só cai com o handshake velho de 3 minutos. |

## Programa: `govpn` → `shade` (Shade)

A troca vem da spec #47. O nome "Go VPN" saiu de todo texto que a pessoa lê;
ele só continua no código onde abaixo diz (a pasta antiga do Program Files e as
regras de firewall e NRPT), e a checagem `make check-names` (parte do `make lint`)
recusa um "Go VPN" novo fora desses pontos.

Não mudam de nome: o módulo Go, a imagem no ghcr, o Worker, as
coleções do Mongo, o `applicationId` do Android, o prefixo `dgv1_`, os domínios
e os nomes internos que ninguém lê (variáveis `VPN_*`, arquivos de trava, a
classe da janela e da bandeja, o namespace e o túnel do Discord e o
`ProgramName` do registro do app no Windows).

| Antigo | Novo | Onde o antigo continua valendo |
|---|---|---|
| pasta de configuração `govpn` (token, sessão, ajustes do app) | `shade` | `appdir.Path` move para `shade` a pasta antiga mais nova que achar (`govpn`, depois `discord-go-vpn`) na primeira leitura; se não consegue mover, segue lendo a antiga. O `install.sh` ainda grava o token em `/var/lib/govpn/govpn` (o binário da release atual só lê ali) e não mexe nele se já existe `/var/lib/govpn/shade/token`. |
| link do app `govpn://` | `shade://` | Os apps abrem os dois esquemas, registrados no Windows pela instalação (e, para cada pessoa, pelo próprio app ao abrir) e no Linux pela entrada de menu do `install.sh`. O painel e os e-mails continuam gerando `govpn://`, o único que os apps anteriores ao Shade conhecem, até a limpeza do legado. |
| arquivo temporário `govpn.conf` (Windows) | `shade-<aleatório>.conf` | Nada lê o antigo; o serviço só apaga o que uma versão anterior deixou. |
| socket `/run/govpn/control.sock` | `/run/shade/control.sock` | `control.Dial` tenta o novo e depois os antigos. O serviço escuta em cada pasta que a unidade lista em `RuntimeDirectory`, e a `shade.service` lista `shade govpn`. |
| unidade `govpn.service`, `/opt/govpn`, `/var/lib/govpn` | `shade.service`, `/opt/shade`, `/var/lib/shade` | O serviço de uma release instalado como `govpn` (ou `discord-go-vpn`), ao subir ocioso (no boot, não no relançamento de um update), grava a instalação nova ao lado e chama `shade system handoff` por `systemd-run`. O handoff para o serviço antigo, copia de novo o estado, sobe o novo e só remove o antigo quando o novo responde no socket. Se falhar, ele desfaz o novo, grava a versão em `shade-migration-failed` na pasta de estado antiga (para não tentar de novo nessa versão) e volta o antigo. Rodar o `install.sh` de novo faz o mesmo handoff. `/opt/govpn/govpn` fica como link para o `/opt/shade/shade`; o `/opt/govpn/govpn-app` sai, porque a janela vem no próprio `shade`. |
| comando `/usr/local/bin/govpn` | `/usr/local/bin/shade` | Fica como link para `/opt/shade/shade`, como o `discord-go-vpn`. |
| entrada de menu, ícone e autostart `govpn*` | `shade*` | Removidos pela migração e pela instalação. |
| drop-ins da unidade em `/etc/systemd/system/govpn.service.d/` | `/etc/systemd/system/shade.service.d/` | A migração e a instalação copiam cada `*.conf` da unidade antiga que ainda existe para a nova, sem trocar um que a nova já tem, e o caminho do binário antigo (`/opt/govpn/govpn`) que aparece nele vira `/opt/shade/shade`: um `ExecStart` com `-discord` continua valendo e roda o arquivo que a atualização troca. A pasta antiga sai com a unidade antiga; se a troca falha, as cópias saem e a antiga fica como estava. |
| início com a sessão do app da `v1.1.3`: `~/.config/autostart/go-vpn.desktop` (`/opt/govpn/govpn-app --hidden`), e o do `shade-app` (`shade.desktop`) | `~/.config/autostart/shade.desktop` (`/opt/shade/shade --hidden`) | A migração e a instalação trocam, em cada pasta pessoal do `/etc/passwd`, a entrada que abre o app antigo pela da janela, do dono da pasta, para quem já tinha o app abrindo com a sessão continuar assim; a desinstalação só remove a antiga. |
| bandeja de sessão `govpn tray`, `shade tray` (em `/etc/xdg/autostart/*-tray.desktop` ou numa pasta pessoal) | a bandeja da própria janela | A entrada que abre a bandeja, de qualquer nome de instalação, é removida pela migração, pela instalação e pela desinstalação; a janela se põe para abrir com a sessão na primeira vez que abre. |
| serviço do Windows `govpn`, em `%ProgramFiles%\Go VPN\govpn.exe` | serviço `shade`, em `%ProgramFiles%\Shade\shade.exe` | Ao subir, antes de abrir o pipe, um serviço de release que não roda do binário do `shade` registra e sobe o serviço `shade` (`internal/servicemove`). Só quando o novo responde no pipe ele se apaga e para. Se falhar, ele desfaz o `shade`, grava a versão em `shade-migration-failed` ao lado do próprio binário e segue servindo. O `service install` também troca o `govpn`: para o antigo, que segura o pipe novo, e o volta se o novo não responder. Se o `shade` já estiver registrado (uma troca interrompida), o `govpn` só espera ele responder e se apaga. A troca, o `service install` e o `service uninstall` rodam um por vez: cada um segura `%ProgramFiles%\Shade.lock`, que o Windows solta quando o processo termina, mesmo morto (o arquivo vazio fica; a desinstalação o apaga no próximo boot). Quem chega depois espera até 2 minutos e continua do estado que encontrar; o `govpn` esperando ainda atende o pedido de parar, que a instalação faz. O serviço `shade` apaga a pasta `Go VPN` quando sobe e o `govpn` já não existe. Depois da troca, o serviço faz o resto da migração do `govpn.exe` (linha abaixo). O serviço da `v1.1.3` não volta sozinho depois de se atualizar (falta o reinício após uma saída sem falha) e ficaria parado até o boot: o app novo mostra "Reiniciar serviço", que roda `service start` como administrador, e o `govpn.exe` aberto na mão se instala. |
| executável `govpn.exe` (ou `govpn-arm64.exe`, `discord-go-vpn.exe`) onde a pessoa o deixou, com o `govpn-app.exe` ou o `shade-app.exe` ao lado | `%ProgramFiles%\Shade\shade.exe` | O atualizador da `v1.1.3` troca o arquivo pela v2 sob o nome antigo e o reabre (no console), ou o serviço `govpn` sobe com ele. Pelo serviço, na primeira execução da v2, o `govpn` troca para o `shade` e registra a instalação como o `service install` (atalho, links e a entrada na lista de apps). O app ao lado vira uma cópia do `shade.exe`, porque a sessão da pessoa o abre no login e os links dela (`HKCU`) apontam para ele, e o serviço não mexe nisso. No login seguinte, essa cópia reabre a instalação e sai, como abaixo. Aberto na mão, o `govpn.exe` (ou essa cópia) se instala com o UAC e reabre a instalação, ou só a reabre se ela já existe e o `govpn` já saiu; quando ele roda elevado, como o console da v1, a instalação é reaberta pelo Explorer, sem elevação. Em todos os casos, o `shade.exe` instalado (`service remove-v1`) apaga o que é da v1 depois que os processos antigos terminam: o executável antigo, os `.old` dos updates, o `shade-migration-failed` e o app. Antes, ele fecha o app e o console da v1 que ainda seguram esses arquivos. O que continuar preso sai no próximo boot, se ele rodou como administrador. Ao abrir da instalação, a janela aponta para o `shade.exe` os links da pessoa e o início com a sessão do app antigo (`HKCU\...\Run`). Um executável com outro nome, como o `shade.exe` baixado, nunca é apagado. |
| `install.sh` instalando o programa em shell | `shade system install` (`internal/sysinstall`) | Quando o binário baixado é de antes do Shade, o `install.sh` o instala com a `legacy_install`, nos nomes `govpn`. O `--uninstall` também cai na `legacy_uninstall` quando não acha `/opt/shade/shade`. |
| pipe `\\.\pipe\govpn` | `\\.\pipe\shade` | `control.Dial` tenta o novo e depois o antigo. O serviço escuta nos dois, e abre o antigo assim que o serviço anterior ao Shade o solta. |
| interface das salas `govpn0` | `shade0` | No Linux, a interface some com o processo. No Windows, ao subir as salas, o programa remove um adaptador `govpn0` que um crash tenha deixado. |
| regra de firewall e regra NRPT `Go VPN salas` (Windows) | `Shade salas` | Ao subir as salas, o programa remove as regras com os dois nomes. Ao descer, remove a NRPT com os dois nomes. |
| app `govpn-app`, `shade-app` ao lado do binário (Linux), `govpn-app.exe`, `shade-app.exe` (Windows) | o próprio `shade`/`shade.exe`, que é a janela e o serviço | Não é mais atualizado: o `update.json` da v2 não tem as chaves `GOOS/GOARCH/app`, que o app da `v1.1.3` lê, então ele fica na versão que tem. No Linux, o `shade system install` remove o `shade-app`, e a troca de uma instalação `govpn` remove o `govpn-app`; no Windows, a migração do `govpn.exe` o remove. |
| arquivos da release `govpn`, `govpn.exe`, `govpn-arm64.exe`, `govpn.apk` | `shade-linux-amd64`, `shade-windows-amd64.exe`, `shade-windows-arm64.exe`, `shade.apk` | O `update.json` é chaveado pela plataforma e dá o nome do arquivo, então a `v1.1.3` baixa o executável novo pela mesma chave e o arquivo no disco mantém o nome. O `install.sh` procura `shade-linux-amd64` e, sem ele, `govpn`, para as releases antigas. `govpn-app*` e `govpn-arm64` não têm sucessor: a janela é o executável, e ainda não há v2 para Linux arm64 (o `install.sh` diz isso e para). |
| repositório `bumaruf/discord-go-vpn` | `bumaruf/shade` | O GitHub redireciona o endereço antigo, inclusive o de `releases/latest/download` que o atualizador da v1 lê. **Nunca crie outro repositório com o nome antigo**: isso acaba com o redirecionamento e as v1 instaladas param de se atualizar. |

## Programa: `discord-go-vpn` → `govpn` (v2.0)

| Antigo | Novo | Onde o antigo continua valendo |
|---|---|---|
| executável `discord-go-vpn`, `discord-go-vpn.exe` | `govpn`, `govpn.exe` | O `update.json` dá o nome do arquivo, então quem tem a v1 atualiza para o binário novo e o arquivo no disco mantém o nome antigo. O `install.sh` deixa `/usr/local/bin/discord-go-vpn` como link para o novo. |
| pasta de configuração `discord-go-vpn` (token, sessão) | `govpn` | `appdir.Path` move a pasta antiga para o nome novo na primeira leitura; se não consegue mover, segue lendo a antiga. |
| socket `/run/discord-go-vpn/control.sock` | `/run/govpn/control.sock` | O serviço escuta na `RuntimeDirectory` da própria unidade (a antiga, enquanto ela existir), e `control.Dial` tenta o caminho novo e depois o antigo. |
| unidade `discord-go-vpn.service`, `/opt/discord-go-vpn`, `/var/lib/discord-go-vpn` | `govpn.service`, `/opt/govpn`, `/var/lib/govpn` | A unidade antiga segue rodando o binário atualizado. Rodar o `install.sh` de novo a remove, instala a nova e copia o token salvo. |
| entrada de menu, ícone e autostart `discord-go-vpn*` | `govpn*` | Removidos pelo `install.sh` novo. |
| arquivos da release `discord-go-vpn*` | `govpn*` | Só as releases até a v1 têm os nomes antigos. |

## Painel

| Antigo | Novo | Onde o antigo continua valendo |
|---|---|---|
| query string de "Quem está usando" `?inactive=1` | `?status=inactive` | O antigo somava os inativos à lista; o novo lista só os inativos. O painel lê o antigo como o novo quando não há `status` (`panel/app/dashboard/peers/device-filters.ts`). |
| área "Versão 1": `/dashboard/v1` (tokens), `/dashboard/v1/devices` (dispositivos) e o que mais houver abaixo | `/dashboard/invites`, `/dashboard/peers` e `/dashboard` | O painel redireciona, com a query string (`redirects`, em `panel/next.config.ts`). |
| filtro de "Quem está usando" por token da v1, `?invite=<id do convite>` | `?invite=account:<id da conta>` | O id de um convite é ignorado, e a lista abre sem esse filtro (`panel/app/dashboard/peers/device-filters.ts`). |

## Entrada na conta

| Antigo | Novo | Onde o antigo continua valendo |
|---|---|---|
| token de conexão `dgv1_` ligando o túnel (`/lease`, `/renew`, `/release`) | a conta (`/v2/lease`) | Até o `LEGACY_CUTOFF` do servidor; depois, as três rotas respondem `410` a qualquer token ([o corte da v1](../server/README.md#o-corte-da-v1)). |
| token de conexão `dgv1_` no lugar da chave de acesso (`/v2/auth/pass`) | chave de acesso `SHADE-…` | Sem prazo, também depois do `LEGACY_CUTOFF`: um convite ativo ainda cria a conta. Revogar o convite acaba com isso. |
| e-mail com o botão Autorizar e o código de 4 dígitos (`/v2/auth/poll`, `/link`, `/confirm`, a página `/auth/<token>` do painel) | código de 6 dígitos digitado no app (`typed_code`, `/v2/auth/code`) | Os apps `v1.1.x` e o `govpn login` não têm onde digitar: um `/v2/auth/login` sem `typed_code` ainda manda o botão. O código de 4 dígitos nunca entra pelo `/v2/auth/code`, porque o app que pediu o vê. |
| `invite_code` no `/v2/auth/login` | `access_key` | O servidor lê os dois: o `govpn login -invite` da `v1.1.x` cria conta com uma chave de acesso. |

Os links de convite (`/i/<código>`, `shade://invite`, `/admin/signup-links`,
`/v2/signup-links`, a ação `create_signup_link` da auditoria) **saíram sem nome
antigo**, por decisão do dono: nada foi lançado com eles. Um link que ainda exista
não cria conta e some do painel; o documento fica no banco, e as contas feitas por
ele continuam.

## Saíram do painel com a v1

Decisão do dono: a v1 para no lançamento da v2, então o painel não tem mais nada
dela. Saíram **sem nome antigo** a criação de tokens `dgv1_` e o limite de
conexões deles, e a entrada com usuário e senha (`ADMIN_USERNAME`,
`ADMIN_PASSWORD_HASH`, `ADMIN_PASSWORD`, `npm run hash-password`, o KV
`LOGIN_ATTEMPTS`), que só aceita e-mail agora. O painel também deixou de ler
`PROVISIOND_LEASE_URL` e `PROVISIOND_FINGERPRINT`. No banco nada saiu: os convites,
os dispositivos e o consumo da v1 continuam lá. O `provisiond` ainda aceita os
tokens que existem, até o `LEGACY_CUTOFF`.
