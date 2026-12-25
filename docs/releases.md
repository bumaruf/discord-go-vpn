# Releases

Os arquivos que cada versão publica e como publicar uma.

## Arquivos da release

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
`ReleaseFiles` (`internal/update/manifest.go`), que o `make sign` assina. Não
há Shade para Linux arm64: nenhuma release traz arquivo nem chave `linux/arm64`, e o
`install.sh` diz isso e para.

## Publicando uma versão

Uma vez só, para criar a chave:

```sh
go run ./cmd/updatesign keygen
```

A linha `private` vira o secret `UPDATE_SIGNING_KEY` do repositório (Settings →
Secrets and variables → Actions) e não é guardada em mais lugar nenhum. A linha
`public` vai para `publicKey` em `internal/update/update.go`, num commit. Trocar
a chave depois exige que todo mundo baixe à mão um binário com a chave nova.

Depois, a cada versão, ponha o número novo no `FileVersion` e no `ProductVersion` de
`build/versioninfo.json`, a versão que o Windows mostra no `shade.exe`, rode `make syso`
e leve os dois num PR. Com ele na `main`, basta a tag:

```sh
git tag v1.2.3 && git push origin v1.2.3
```

O workflow recusa a tag que não for a versão do `versioninfo.json`.

Uma **beta** é a mesma tag com `-beta.N`, como `v1.2.4-beta.1`, sobre o `versioninfo.json`
da estável que ela antecede (`1.2.4`). Ela sai como *prerelease*, nunca vira a *latest* e
só chega a quem escolheu o canal Beta ([atualização automática](updates.md)).

A tag é uma versão semântica, `vMAJOR.MINOR.PATCH`, e nunca uma data: suba o
PATCH numa correção, o MINOR numa funcionalidade nova e o MAJOR quando algo
deixar de ser compatível. O cliente compara versões como semver e só sobe, então uma tag como
`v2026.10.21` ficaria acima de todas as versões seguintes e travaria o
auto-update. O workflow recusa, antes de compilar, uma tag fora do formato, com
zero à esquerda ou com cara de data. As tags `v2026.09.*` antigas são anteriores
ao auto-update e não contam.

Quando o site ou o servidor mudam junto com a versão, o servidor vai antes da tag e
o site, só depois que a release sair como a mais recente (*latest*), com o
`update.json`: os downloads dele apontam para os arquivos dela.

O workflow `.github/workflows/release.yml` roda `make test`, compila com
`make dist VERSION=<tag>`, assina com `make sign` e publica a release com os
binários, os instaladores do Windows, os pacotes do Linux, o APK do Android, o `SHA256SUMS`, o `update.json` e a assinatura. O `make sign` falha se o
secret não corresponder à `publicKey` do código, para nunca publicar uma versão
que os clientes recusariam.
