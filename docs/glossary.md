# Glossário

Cada termo do domínio tem **uma** tradução em inglês, e ela vale igual em Go, TypeScript, MongoDB, rotas HTTP e env vars. Para nomear algo novo, procure o termo aqui primeiro. Um nome novo é combinado com o dono. Um conceito que não está na tabela entra como uma linha nova.

O texto que o usuário final lê continua em pt-BR (app de PC, app Android, painel). O glossário vale só para os nomes no código e nos dados.

| pt-BR | English | O que é neste projeto |
|---|---|---|
| token v1, convite | invite | O acesso da v1: um código que viaja dentro do token de conexão. O servidor guarda só o hash SHA-256. Tem um tipo (`kind`): individual ou de grupo. O painel não cria nem mostra mais nenhum; quem usa a v2 entra com uma conta. No código e no banco, a chave de acesso também é um `invite`. |
| individual | individual invite | Token v1 ou chave de acesso de uma pessoa. Tipo `individual`, o padrão de um convite sem tipo gravado. |
| grupo | global invite | Token v1 ou chave de acesso compartilhada por várias pessoas. Tipo `global`; o painel diz "Grupo". A diferença para o individual é só de organização. |
| chave de acesso | access key | O que o admin cria em *Convites* no painel e manda para alguém criar uma conta: `SHADE-XXXX-XXXX-XXXX`, com um caractere que confere os outros. Individual ou de grupo, com número de pessoas e validade, revogável; excluir a chave não afeta as contas já criadas. No banco é um `invite` com `code`. O convite de um token v1 ativo vale no lugar dela, trocado no servidor dele por um **passe** (*invite pass*), que serve só para um e-mail por 10 minutos. |
| token de conexão | connection token | O que quem usa a v1 recebe e cola no cliente (na v2 de PC ele não liga mais o túnel, só vale no lugar da chave de acesso; no Android, vale para os dois até o corte da v1, o `LEGACY_CUTOFF`): `dgv1_` + base64url de `{server, fingerprint, invite}`. Leva o endereço do `provisiond`, a impressão digital do certificado e o convite. |
| corte da v1 | v1 cutoff | O momento, em `LEGACY_CUTOFF`, a partir do qual um token de conexão não liga mais o túnel e só vale no lugar da chave de acesso. No código, `legacyCutoff`. |
| dispositivo | device | Uma máquina e quem a usa (o painel diz "dispositivo", nunca "PC"): o nome do computador que o cliente envia mais o usuário do sistema, sem diferenciar maiúsculas. Fica dentro do último token v1 ou conta pela qual a máquina entrou. |
| usuário do sistema | os user | A conta do sistema operacional que roda o Discord: `SUDO_USER` no Linux, o usuário da sessão da área de trabalho no Windows. |
| aluguel, acesso | lease | Peer WireGuard temporário que o `provisiond` concede a uma execução do cliente. Tem prazo de validade e é renovado enquanto o cliente roda. |
| sessão | session | Registro, no banco, de um lease em uso: tráfego, origem, último handshake. |
| limite de conexões | max leases | Quantos leases um token v1 pode ter ao mesmo tempo. Campo `maxLeases`; sem o campo, não há limite. O de uma conta fica nas configurações do servidor. |
| peer | peer | Peer WireGuard: uma chave pública com um endereço. |
| peer órfão | orphan peer | Peer que ficou na `wg0` sem lease, porque o `provisiond` reiniciou com o cliente conectado. |
| rótulo | label | Nome legível: o do dispositivo, enviado pelo cliente, ou o que o admin dá a um convite. |
| origem | origin | IP de onde o cliente se conecta (mascarado no painel até o admin pedir para ver). |
| consumo | usage | Bytes e tempo online somados por dia. |
| cota | quota | Limite mensal de tráfego. |
| amostra | sample | Ponto da série temporal de vazão (download/upload por segundo). |
| vazão | throughput | Taxa de transferência em bits por segundo. |
| coletor | collector | Laço do `provisiond` que lê `wg show dump` a cada segundo e alimenta o SSE e o banco. |
| painel | panel | A aplicação Next.js de administração. Na URL é `/dashboard`. |
| tíquete | ticket | Passe assinado e de vida curta que o painel emite para o navegador abrir o SSE do `provisiond`. |
| papel | role | Nível de acesso de uma conta: `user` ou `admin` (no painel, "administrador"). Só o `admin` entra no painel. |
| auditoria | audit log | Registro das ações do admin. |
| revogar, reativar | revoke, reactivate | Invalidar uma chave de acesso (ou, na v1, um convite) e desfazer isso. |
| desconectar | disconnect | Derrubar um lease ativo. O cliente pede outro em seguida; para manter fora, bloquear. |
| servidor | server | A VPS com WireGuard e `provisiond`. Em amostras e consumo, é o escopo agregado. |
| usuário | user | Quem usa o Shade. Em amostras e consumo, é o escopo por identidade. |
| identidade | identity | Chave de agregação do consumo: o id do dispositivo, `peer:<chave>` quando não há banco para registrá-lo, ou o servidor. |
| sem nome | unnamed | Dispositivo cujo cliente não enviou rótulo. |
| adotar | adopt | Trazer para a chave atual um dispositivo da mesma máquina gravado sob uma chave antiga (sem usuário do sistema, ou sob outro convite, inclusive o nulo que o token global deixou), preenchendo o que falta nela. O consumo continua no mesmo id. |
| inativo | inactive | Dispositivo sem lease que não conecta há mais de 15 dias. As listas de dispositivos o mostram só no status "Inativos". Nada é apagado. |
| bloquear, desbloquear | block, unblock | Derrubar os leases e a conexão de sala de um dispositivo e recusar os próximos (`423`) até o admin desfazer. Campo `blockedAt` no dispositivo. A conta e os outros dispositivos dela não mudam. |
| período | period | O intervalo de consumo escolhido no painel: hoje, 7 dias, 30 dias ou desde o início. Vai na URL como `?period=`. |
| túnel | tunnel | O túnel WireGuard por onde passa o Discord, levantado pelo transporte do cliente. |
| perfil | profile | Configuração WireGuard que o cliente usa: a que vem de um lease ou, no app Android, um `.conf`. |
| app | desktop app | O Shade de PC, um programa só: o `shade` no Linux e o `shade.exe` no Windows. Aberto, mostra a janela (túnel do Discord, salas, arquivos e conta) e só fala com o serviço, que o mesmo arquivo roda. Fica na bandeja ao fechar a janela. |
| janela | window | O app aberto na tela. No Linux, o `shade` leva a janela dentro e a carrega da memória só quando o WebKitGTK 6 existe (`internal/window`). |
| bandeja | tray | O ícone do app na área de notificação, onde ele fica ao fechar a janela. |
| serviço | service | O processo com privilégio que segura o túnel do Discord e a rede das salas e atende o app: no Linux, root sob o systemd, pelo socket de controle; no Windows, o serviço `shade` como SYSTEM, pelo pipe `\\.\pipe\shade`. |
| instalador | installer | O `shade-setup-windows-<arquitetura>.exe` da release, que instala o Shade no Windows; feito com NSIS (`build/installer.nsi`). O `install.sh` do Linux é o script de instalação, não o instalador. |
| pacote | package | O Shade de Linux amd64 no formato de uma distro: `.deb`, `.rpm` e Arch (`.pkg.tar.zst`), gerados com o nfpm (`build/package`). Traz só o `/opt/shade/shade`, depende do WebKitGTK 6 e, depois de instalado, roda a mesma instalação do `install.sh`. |
| atualização automática | update | O cliente de Linux e Windows trocando o próprio executável pela versão mais nova das Releases do GitHub, sem ninguém pedir e quando isso não interrompe ninguém. Pacote `internal/update`. |
| manifesto de atualização | update manifest | O `update.json` de cada release: versão e SHA-256 de cada binário, assinado com ed25519 no `update.json.sig`. |
| canal de atualização | update channel | Quais versões chegam a um PC: Estável (`stable`), o padrão, só as prontas; Beta (`beta`), a mais nova entre as beta (`v2.1.0-beta.1`) e as estáveis. É do PC, e quem guarda é o serviço (`update-channel`, na pasta de configuração dele). |
| bloco rápido | tile | Botão do app Android nas configurações rápidas, que liga e desliga o túnel. |
| entrada de menu | desktop entry | O `.desktop` que abre o Discord no Linux. O cliente usa o que o usuário tem em `~/.local/share/applications` para abrir o Discord no túnel do mesmo jeito que o menu abriria. |
| conta | account | Quem usa o Shade a partir da v2: um e-mail com apelido (depois de escolhido), papel (`user` ou `admin`) e estado (ativa ou suspensa). Nasce de uma chave de acesso, de um token v1 ativo, ou sem nada disso para um e-mail listado em `ADMIN_EMAILS`. |
| apelido | nickname | Como a conta aparece para os outros nas salas e no painel: de 2 a 24 caracteres, com pelo menos uma letra de A a Z ou um número. Quem escolhe é a pessoa, no primeiro login, e muda depois no app; ele nunca sai do e-mail. Uma conta pode estar sem apelido: o painel mostra o e-mail dela, e ela não cria nem entra em sala. |
| pedido de login | login request | Uma entrada por e-mail em andamento: o código do e-mail e o segredo que só o app que pediu tem. Vale 10 minutos e uma vez só. |
| QR de entrada | login QR | O QR que o app do PC, já logado, mostra para o celular entrar na mesma conta sem e-mail. Leva o link `shade://login?server=<servidor>&code=<código>`; o código tem alta entropia, vale 2 minutos e uma vez só, e o servidor guarda só o hash. A troca dá ao celular uma sessão de conta nova, independente da do PC. |
| código de entrada | login code | Os 6 dígitos que chegam no e-mail e a pessoa digita no app ou no painel. Um app da v1 mostra 4 dígitos, que só conferem com os do e-mail, e espera o botão Autorizar. |
| sessão de conta | account session | O token `gvs_` que o app e o painel guardam depois do login; o servidor guarda só o hash. Diferente de *sessão*, que é o uso de um lease. |
| página pública | public page | Uma página do painel que qualquer um abre por link, sem login: link de sala (`/s`) e o botão do e-mail de login de um app da v1 (`/auth`). |
| sala | room | Rede privada de um grupo, como uma LAN: a sala *n* é a `/24` `10.20.n.0/24` na `wg1`, e os membros só alcançam quem está na mesma sala. |
| membro | member | Uma conta dentro de uma sala, com um endereço fixo nela (`host` de 1 a 253). |
| dono | owner | O membro que criou a sala, ou para quem ela foi passada: expulsa (o que também troca o código), troca o código, muda o limite e apaga. |
| código da sala | room code | Seis letras e números sem os que se confundem (`K7Q-4MX`) para entrar na sala; trocar o código invalida o anterior. |
| link de sala | room link | O link `/s/<código>` que o app copia no convite: uma página pública que mostra o código e abre a sala no app. |
| conexão de sala | room connection | O peer de um dispositivo na `wg1`, com os endereços da conta só nas salas ligadas; existe mesmo com todas desligadas. Uma por conta: conectar em outro PC derruba a anterior. |
| ligar, desligar (a sala) | turn a room on, turn a room off | Entrar e sair da rede de uma sala neste PC sem deixar de ser membro: o endereço na sala continua reservado. Uma sala nova começa ligada. |
| desligado | switched off | O membro que está conectado, mas com aquela sala desligada neste momento. Campo `switched_off`. Diferente de *offline*, que é sem conexão. |
| conexão direta | direct connection | O caminho entre dois PCs da mesma sala sem passar pelo servidor. O app chama de **rede local** quando os dois se alcançam por uma rede em que ambos estão, e de **direto (P2P)** quando vai pela internet. |
| sonda | probe | A pergunta que o cliente manda pelo peer direto para saber se o caminho funciona nos dois sentidos; só o cliente do outro membro responde. |
| caminho | path | Como o tráfego chega a um membro (`PathKind`): `lan` (rede local), `internet` (direto, P2P), `server` (pelo servidor, o relay) ou `trying` (pelo servidor enquanto o app procura o direto, nos primeiros 30 s sem ele). |
| atividade | activity | O registro do que aconteceu nas salas da conta: entradas, saídas, expulsões, nome e limite novos, código trocado, sala passada. O servidor grava e serve em `/v2/activity`; o app não mostra. |
| configurações | settings | Os limites que o painel muda sem reiniciar o servidor: quem cria salas, salas por conta, pessoas por sala e túneis do Discord por conta. |
| relatório de erro | error report | O aviso de uma falha crítica que o app ou o `provisiond` manda ao Sentry: código, etapa, tipo da causa e, no app, o id da conta; nunca o texto do erro. A pessoa escolhe se envia (`Choice`: `not_told` até responder ao aviso, `on`, `off`). Pacote `internal/errorreport`. |
| configurações do app | app settings | As preferências locais da tela Configurações do app, aberta pelo menu da conta, como iniciar com o sistema. O mesmo arquivo (`app.json`) guarda como cada conta deixou o túnel e as salas. Não confundir com as configurações do servidor. |
| suspender (conta) | suspend | Bloquear uma conta: sessões, túneis e conexão de sala caem na hora, e ela não entra de novo até ser reativada. |
| rede das salas, interface das salas | room interface | A interface `shade0` que o serviço cria com wireguard-go: um endereço por sala e o servidor como peer de todas. O app a liga com `OpRoomsUp`, desliga com `OpRoomsDown` e, com ela de pé, troca as salas desligadas com `OpRoomsSelect`. |
| nome na sala | room name | `apelido.shade`: o nome DNS de um membro, respondido pelo próprio cliente em `10.20.255.53`. É de uma conta só no servidor inteiro: quem escolhe um apelido que dá o mesmo nome precisa escolher outro. `name_taken` marca, numa sala, quem ainda tem um nome repetido de antes dessa regra. |
| envio por link | share link | O jeito de o app de PC mandar arquivos: para um navegador, sem conta nem instalação do outro lado, direto por WebRTC. Um arquivo vai como está; uma pasta ou vários arquivos, em um `.zip` montado durante o envio. Experimental. O link é `https://shade.bumaruf.dev/share#<id>.<segredo>`; o segredo fica depois do `#` e nunca chega ao servidor. |
| visita | visit | Um navegador que abriu um envio por link, da oferta WebRTC até a conexão acabar. O link atende um download por vez. |
