# Instalação

O passo a passo curto está no [README](../README.md#instalar). Aqui ficam os detalhes de cada sistema. No Android, veja [`android/README.md`](../android/README.md).

- [Linux](#instalando-no-linux): [por pacote](#por-pacote), [de um nome antigo](#de-um-nome-antigo)
- [Windows](#particularidades-do-windows)
- [Quando o Windows acusa o executável](#quando-o-windows-acusa-o-executável)

## Instalando no Linux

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
- **uma entrada no menu de aplicativos**, que abre o [app](app.md#o-app) e também os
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

### Por pacote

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

### De um nome antigo

Quem instalou com um nome antigo (`govpn` ou `discord-go-vpn`) não precisa
fazer nada: quando o update automático traz a versão do Shade, o serviço
passa a instalação para `shade.service` sozinho, com o token, e só remove o
antigo quando o novo responde; se algo falhar, o antigo segue rodando. Rodar o
`install.sh` de novo faz a mesma troca ([nomes antigos](legacy.md)).

## Particularidades do Windows

Baixe o instalador (`shade-setup-windows-amd64.exe` ou `-arm64.exe`) e aceite o
aviso de administrador. O `shade.exe` avulso faz o mesmo: aberto com duplo
clique, ele se instala e abre já instalado. Para remover, use a lista de apps do
Windows; a sua conta e as configurações ficam para uma reinstalação.

<details>
<summary><b>Um programa só</b></summary>

O `shade.exe` é um programa de janela: aberto, mostra o
app; o Windows roda o mesmo arquivo como o serviço `shade`. Sem console, o
resultado de `shade.exe service install` e `uninstall` aparece numa caixa de
mensagem (com `-quiet`, só se falhar, para o instalador).

</details>

<details>
<summary><b>O que a instalação faz</b></summary>

O instalador (`shade-setup-windows-<arquitetura>.exe`, feito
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

</details>

<details>
<summary><b>O serviço do Windows</b></summary>

O serviço do Windows tira o UAC do dia a dia: ele roda como SYSTEM de
`C:\Program Files\Shade`, onde só um administrador escreve: numa pasta sua,
qualquer programa seu poderia trocar o `.exe` e rodar como SYSTEM. O serviço segura o túnel do Discord e a rede
das salas e abre o Discord na sua sessão. O app não pede elevação e fala com
ele pelo pipe `\\.\pipe\shade`, que só aceita quem está logado no computador.
Quem tem o serviço `govpn` não precisa fazer nada: a versão do Shade, ao
subir, registra e sobe o serviço `shade` e só remove o `govpn` quando o
novo responde; se algo falhar, o `govpn` segue rodando
([nomes antigos](legacy.md)). Depois só sobra a instalação: o
`govpn.exe` que a pessoa baixou sai, e o `govpn-app.exe` ao lado sai no
login seguinte, já abrindo o Shade. O serviço da `v1.1.3` fica parado
depois dessa atualização até o próximo boot; o app mostra "Reiniciar
serviço" (pede o UAC) para a troca acontecer na hora, e `shade service
start` faz o mesmo pelo terminal.

</details>

<details>
<summary><b>A rede das salas</b></summary>

A rede das salas usa o Wintun: o `.exe` oficial traz o `wintun.dll`
embutido e o grava ao lado dele na primeira vez. A interface entra como rede
Privada, com regras de firewall que liberam só a faixa das salas, menos o
compartilhamento de arquivos, a área de trabalho remota e a administração remota
(RPC e WinRM) do Windows.

</details>

<details>
<summary><b>Bandeja e Discord</b></summary>

- **Ícone na bandeja:** o do app mostra se o túnel do Discord está de pé.
- O Discord é aberto direto pelo `Discord.exe` da versão mais recente, sem
  passar pelo `Update.exe` — essa execução não busca atualização.

</details>

## Quando o Windows acusa o executável

O SmartScreen avisa na primeira execução e o Defender pode marcar o arquivo como
`Trojan:Win32/Wacatac.B!ml`. O sufixo `!ml` indica um **classificador
estatístico**, não uma assinatura de vírus conhecido.

O que ele vê é um executável **sem assinatura digital** que pede administrador,
encerra processos (`taskkill /F`), instala software pelo `winget`, levanta um
filtro de rede no kernel e grava uma chave privada num arquivo temporário. Cada
item tem um motivo nesta documentação; juntos, num binário que pouca gente baixou,
disparam a heurística.

**Não desligue o antivírus nem crie uma exclusão às cegas.** Confira o arquivo:

```powershell
Get-FileHash .\shade-setup-windows-amd64.exe -Algorithm SHA256
```

O resultado tem de bater com a linha do `SHA256SUMS` publicado junto do binário.
Batendo, é falso positivo — vale reportar pelo formulário *Submit a file for
analysis* da Microsoft. A solução definitiva é assinar o executável com um
certificado de code signing; até lá, hash publicado e build reproduzível são a
alternativa honesta.
