# Nomes antigos

O Shade já se chamou `discord-go-vpn` e `govpn`. Por decisão do dono, em
23/12/2026, com a v2.0.0 no ar, os nomes antigos e a v1 saíram do código de uma vez.

Daqui em diante, cada renomeação mantém o nome antigo funcionando e entra aqui, no
mesmo PR, até o dono decidir que todo mundo migrou:

| Antigo | Novo | Onde o antigo continua valendo |
|---|---|---|

## O que mantém o nome antigo de propósito

- o módulo Go (`github.com/bumaruf/discord-go-vpn`), a imagem
  `ghcr.io/bumaruf/discord-go-vpn/provisiond` e o Worker `discord-go-vpn-panel`;
- as coleções e os campos do Mongo, onde a chave de acesso é um `invite`;
- o `applicationId` do Android: outro seria outro app, que não atualiza o instalado;
- as variáveis `VPN_*` e os domínios;
- o `ProgramName`, a classe da janela e o id de instância única do app, todos `govpn`;
- o projeto `govpn-preview` do Compose.

O GitHub redireciona o repositório `bumaruf/discord-go-vpn` para `bumaruf/shade`.
**Nunca crie outro repositório com o nome antigo**: isso acaba com o
redirecionamento.

## Um PC que ainda tem a v1

A v1 não conecta mais. Quem a tem precisa instalar o Shade e entrar com a conta; sem
conta, precisa de uma chave de acesso.

- **Windows:** baixar e rodar o instalador. O `shade.exe service install` apaga antes
  o serviço `govpn`, a única coisa da v1 que o código ainda trata: parado ou não, ele
  ocuparia o pipe `\\.\pipe\shade`, e o serviço novo não responderia. O `govpn.exe` e
  o `govpn-app.exe` ficam onde a pessoa os deixou, e podem ser apagados.
- **Linux:** rodar o `install.sh`, que instala o `shade.service` ao lado. O que é da
  v1 fica, e sai à mão:

  ```sh
  sudo systemctl disable --now govpn.service
  sudo rm -rf /etc/systemd/system/govpn.service /etc/systemd/system/govpn.service.d /opt/govpn /var/lib/govpn
  sudo rm -f /usr/local/bin/govpn /usr/share/applications/govpn.desktop /etc/xdg/autostart/govpn-tray.desktop
  rm -f ~/.config/autostart/go-vpn.desktop
  sudo systemctl daemon-reload
  ```

## O que a v2.0.0 deixou

No Linux, uma v1 que se atualizou para a v2.0.0 só vira `shade.service` no boot
seguinte, e só a v2.0.0 faz essa troca. Se uma versão mais nova chegar antes desse
boot, a janela não acha o serviço: rode o `install.sh`, como num PC com a v1.

Uma instalação feita pela v2.0.0 continua funcionando e se atualizando. Sobram
nela, sem efeito: `govpn` na `RuntimeDirectory` da unidade, os links
`/usr/local/bin/govpn` e `/usr/local/bin/discord-go-vpn` e, no Windows, o registro dos
links `govpn://` (`Software\Classes\govpn`).
