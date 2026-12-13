# Nomes antigos que ainda funcionam

Cada renomeação mantém o nome antigo funcionando até o dono do projeto decidir
que todo mundo migrou; aí os antigos saem de uma vez. Esta lista diz o que sai
nesse dia.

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
