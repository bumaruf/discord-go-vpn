# Nomes antigos que ainda funcionam

Cada renomeação mantém o nome antigo funcionando até o dono do projeto decidir
que todo mundo migrou; aí os antigos saem de uma vez. Esta lista diz o que sai
nesse dia.

## Programa: `govpn` → `shade` (Shade)

A troca começa pela spec #47. Cada PR dela traz aqui as linhas do que renomeou.

| Antigo | Novo | Onde o antigo continua valendo |
|---|---|---|
| pasta de configuração `govpn` (token, sessão, ajustes do app) | `shade` | `appdir.Path` move para `shade` a pasta antiga mais nova que achar (`govpn`, depois `discord-go-vpn`) na primeira leitura; se não consegue mover, segue lendo a antiga. O `install.sh` ainda grava o token em `/var/lib/govpn/govpn` (o binário da release atual só lê ali) e não mexe nele se já existe `/var/lib/govpn/shade/token`. |
| link do app `govpn://` | `shade://` | Os apps abrem os dois esquemas, registrados pelo próprio app no Windows e pela entrada de menu do `install.sh` no Linux. O painel e os e-mails continuam gerando `govpn://`, o único que os apps anteriores ao Shade conhecem, até a limpeza do legado. |
| socket `/run/govpn/control.sock` | `/run/shade/control.sock` | `control.Dial` tenta o novo e depois os antigos. O serviço escuta em cada pasta que a unidade lista em `RuntimeDirectory`; a unidade só passa a listar `shade` com a migração do serviço (#51), porque um binário anterior ao Shade não entende uma lista. |
| pipe `\\.\pipe\govpn` | `\\.\pipe\shade` | `control.Dial` tenta o novo e depois o antigo. O serviço escuta nos dois, e abre o antigo assim que o serviço anterior ao Shade o solta. |
| interface das salas `govpn0` | `shade0` | No Linux, a interface some com o processo. No Windows, ao subir as salas, o programa remove um adaptador `govpn0` que um crash tenha deixado. |
| regra de firewall e regra NRPT `Go VPN salas` (Windows) | `Shade salas` | Ao subir as salas, o programa remove as regras com os dois nomes. Ao descer, remove a NRPT com os dois nomes. |
| app `govpn-app` ao lado do binário | `shade-app` | O atualizador atualiza cada um dos dois nomes que achar ao lado do binário. |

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
