# App Android

O Shade no Android. No celular ele faz uma coisa: põe **só o Discord** dentro do
túnel WireGuard; o resto do celular continua na rede normal. As salas e os
arquivos ficam no app do PC.

## Sumário

- [Como funciona](#como-funciona)
- [Instalando](#instalando)
- [Usando](#usando)
- [Compilando](#compilando)
- [Estrutura](#estrutura)
- [Limites conhecidos](#limites-conhecidos)

## Como funciona

O Android deixa uma VPN valer só para alguns apps. O app cria a VPN com o
Discord (`com.discord`) como único app permitido, então tudo o que o Discord
abre — gateway, voz e vídeo — entra no túnel, e nada mais. É o equivalente do
namespace de rede no Linux e do filtro do WireSock no Windows.

```mermaid
flowchart LR
    subgraph CEL["📱 Celular"]
        APP["App Shade<br/>tela + VpnService"]
        GO["Código Go (mobile/)<br/>supervisor, acesso, wireguard-go"]
        DC["Discord"]
    end
    VPS["☁️ VPS<br/>provisiond + WireGuard"]

    APP <--> GO
    DC -- "só o Discord entra na VPN" --> GO
    GO -- "UDP cifrado e renovações<br/>pela rede normal" --> VPS
```

Por baixo roda o mesmo código Go do cliente desktop, empacotado com o
`gomobile`:

- **Conta:** dá para entrar com o e-mail e o código que chega nele, ou com o QR
  de entrada do PC. Um e-mail sem conta cria uma com a chave de acesso. O túnel
  pede o acesso com a conta.
- **Acesso temporário:** cada conexão gera um par de chaves novo e pede um
  endereço ao `provisiond`, renovado a cada 60 s e devolvido ao desconectar. No
  painel o celular aparece com o nome definido nas configurações do Android, ou
  com o modelo.
- **Supervisor:** o mesmo do desktop. Ele reconecta com intervalo crescente,
  de 3 s até 30 s, e depois de 3 falhas seguidas devolve o Discord à rede normal
  enquanto continua tentando.
- **`.conf`:** um arquivo `.conf` de qualquer servidor WireGuard substitui a conta. Só
  o app Android aceita um.

O código do app em si (`android/`) só desenha a tela e cuida da VPN do
Android; a lógica fica no Go.

## Instalando

1. Baixe o `shade.apk` da [release mais recente](https://github.com/bumaruf/shade/releases/latest),
   ou compile (abaixo).
2. Abra o arquivo no celular e permita a instalação de apps dessa origem quando
   o Android pedir.

O app precisa do Android 8 ou mais novo e do Discord instalado.

> Sem as variáveis de assinatura (abaixo), o APK sai assinado com a chave de
> depuração de quem compilou. Ele instala normalmente, mas não atualiza um APK
> assinado com outra chave: nesse caso, desinstale o anterior antes.

## Usando

1. **Entre na sua conta** com o e-mail e o código de 6 dígitos que chega nele, ou com o
   [QR do PC](#entrar-pelo-qr-do-pc), e toque em **Conectar**. Quem tem um servidor
   WireGuard próprio pode tocar em **Usar um arquivo .conf**.
2. Na primeira vez, o Android pede para **permitir a conexão VPN**, e no
   Android 13 ou mais novo também pede para mostrar notificações.
3. Quando a conexão sobe com o app na tela, **o Discord abre sozinho**.

| Estado | O que significa |
|---|---|
| **subindo** | pedindo o acesso e subindo o túnel |
| **conectado** | o Discord está dentro do túnel |
| **reconectando** | a conexão caiu e o app está tentando de novo; **Tentar agora** pula a espera |
| **sem túnel** | 3 falhas seguidas: o Discord voltou para a rede normal enquanto o app continua tentando |
| **parado** | desconectado; **Conectar** usa o `.conf` ou, sem ele, a conta |

### Entrar pelo QR do PC

Com o app do PC já logado, clique lá no avatar da conta e em *Entrar no celular*. No
celular, toque em **Ler QR do PC** na tela de entrada (com um `.conf` importado, antes em
**Entrar com a minha conta**); a câmera é pedida só nessa hora, e a leitura usa o modelo do ML Kit que
vem dentro do app, sem internet. A câmera do próprio Android também serve: o QR
é um link `shade://login`, que abre o app e pergunta *Entrar na conta de
<servidor>?* antes de entrar, porque qualquer página pode abrir um link desses;
por esse caminho, o servidor tem que usar HTTPS (um servidor próprio sem HTTPS
só entra pelo **Ler QR do PC**). A pergunta aparece na hora, por cima de
qualquer tela: com o túnel ligado sem conta, **Entrar** desliga o túnel e entra
na conta. Com uma conta já dentro, o link só avisa que o celular já está numa
conta. O QR vale 2 minutos e uma vez só; usado ou vencido, o app mostra o
motivo e o e-mail continua lá. A sessão do celular é
dele: sair no PC não tira o celular da conta.

### Notificação, bloco rápido e VPN sempre ativa

**Notificação:** enquanto o túnel roda, uma notificação fixa mostra o estado e
traz os botões **Tentar agora** e **Desconectar**.

**Bloco rápido:** o bloco **Shade**, que você adiciona nas configurações
rápidas, liga e desliga o túnel sem abrir o app. Quando o Android exige a tela
(permissão de VPN, nenhuma conta nem `.conf`), o bloco abre o app. Se o
servidor recusar a conta (sessão vencida, conta suspensa), o app para de tentar,
e o bloco o abre com o motivo: na hora, se a recusa vier logo depois do toque e
com as configurações rápidas abertas, ou no toque seguinte.

**VPN sempre ativa:** dá para ativar o app em *Configurações › Rede › VPN* como
VPN sempre ativa; o Android então sobe o túnel sozinho, também depois de
reiniciar e desbloquear o celular, com a mesma conta ou `.conf` do botão
**Conectar**. Sem isso ativado, nada sobe sozinho ao reiniciar.

## Compilando

Precisa de Go, do Android SDK com o NDK (`ANDROID_HOME` e `ANDROID_NDK_HOME`)
e do JDK 17 ou mais novo. Na raiz do repositório:

```sh
make android    # gera dist/shade.apk
```

O alvo compila o `gomobile` e o `gobind` nas versões fixadas no `go.mod`, gera
o `android/app/libs/mobile.aar` a partir de `mobile/` (arm64, arm e amd64, este
para o emulador) e roda o `./gradlew assembleRelease`.

Para assinar com uma chave própria, defina antes do build:

| Variável | O que é |
|---|---|
| `ANDROID_KEYSTORE` | caminho do keystore |
| `ANDROID_KEYSTORE_PASSWORD` | senha do keystore |
| `ANDROID_KEY_ALIAS` | alias da chave |
| `ANDROID_KEY_PASSWORD` | senha da chave |

Na release, o workflow lê as três senhas de secrets com esses mesmos nomes e o
keystore do secret `ANDROID_KEYSTORE_BASE64` (o arquivo em base64). Sem ele, o
APK da release sai com a chave de depuração do runner, que muda a cada build.

Para trabalhar no Android Studio, rode `make android` uma vez (gera o `.aar`) e
abra a pasta `android/`.

## Estrutura

```
android/app/src/main/java/io/github/bumaruf/discordgovpn/
  App.kt            inicializa o Go e o canal de notificação
  Account.kt        a conta: entrada por e-mail ou QR, sessão e saída
  MainActivity.kt   pede as permissões e liga a tela ao serviço
  TunnelService.kt  a VpnService: cria a interface, roda a sessão Go, mostra a notificação
  TunnelTile.kt     o bloco rápido
  ConnectActivity.kt
                    abre a tela já conectando, a pedido do bloco rápido
  Tunnel.kt         o estado que a tela, o bloco e a notificação leem
  Profiles.kt       o .conf importado e o nome do aparelho
  ui/               tema (os tokens do painel), componentes e telas
mobile/             a API Go que o gomobile empacota
internal/transport/vpnservice/  o wireguard-go sobre a interface da VpnService
```

A fonte é a Geist, a mesma do painel, sob a SIL Open Font License
(`third_party/geist/LICENSE.TXT`).

## Limites conhecidos

- **Sem salas no celular.** O app é só o túnel do Discord; as salas ficam no
  desktop. O Android deixa um app ter uma VPN só, e ela escolhe ou os apps que
  entram nela, ou os destinos, não os dois.

- **Um Discord já aberto pode continuar fora do túnel.** No desktop o cliente
  fecha e reabre o Discord; no Android nenhum app pode fechar outro. As
  conexões que o Discord já tinha podem ficar na rede normal até ele
  reconectar. Por isso, com o túnel de pé, o app avisa para fechar o Discord
  pela lista de apps recentes e abrir de novo.
- **Durante a reconexão o Discord usa a rede normal.** Sem a interface da VPN,
  o Android manda o tráfego dele pela rede normal, como acontece no Windows
  enquanto o filtro do WireSock está fora do ar.
- **Só Android.** No iPhone, a VPN por app só existe em aparelhos gerenciados
  por MDM.
