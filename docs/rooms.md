# Salas

Depois do login, o app pede a rede das salas ao serviço, que cria a interface
`shade0` com wireguard-go dentro do próprio programa, com o endereço da pessoa
em cada sala e o servidor como peer de todas elas. O serviço a segura depois
que o app fecha. Entrar ou sair de uma sala, aqui ou em outro PC, atualiza a
interface sozinho: o servidor avisa pelo stream de eventos e o cliente renova a
conexão na hora.

Dá para desligar uma sala sem sair dela e sem mexer nas outras. O pedido ao
serviço (`rooms_up` ou, com a rede de pé, `rooms_select`) leva os ids das salas
desligadas. O serviço tira da interface o endereço daquela sala e os dos membros
nela antes de avisar o servidor; se o aviso falha, tenta de novo em 3 segundos.
A escolha vale nas reconexões e também contra um servidor que ainda não a
conhece.

A conta tem uma conexão de sala por vez: o PC que a perde para outro espera um
minuto antes de tomá-la de volta, a não ser que a pessoa mexa nas salas nele.

Para cada membro online, o cliente cria também um peer direto e tenta os
endereços dele, de 6 a 8 s cada, começando com um handshake novo: primeiro os da rede local, depois o IP:porta público
que o servidor vê. Os dois lados tentam ao mesmo tempo, o que abre o NAT. Depois
do handshake, o cliente manda uma sonda por esse peer (29 bytes, por dentro do
WireGuard), e a resposta do outro cliente prova que o caminho vai e volta: só
então o tráfego passa por ele. As sondas seguem, uma por segundo com tráfego e
uma a cada 5 s sem, e só para quem tem ou já teve um caminho direto. Com 2 s sem resposta,
repetindo a sonda a cada meio segundo, o tráfego vai pelo servidor: um jogo fica
parado uns 3 a 4 segundos. Quem nunca responde mas continua mandando tráfego
não é dado como perdido. Um PC com a v1, que não conhece as sondas, é reconhecido
por isso e segue como antes: direto depois do handshake, com até 3 minutos para
notar uma queda.

Para voltar ao direto, o caminho tem de responder por 5 s seguidos; a espera
dobra a cada queda, até 5 minutos, e recomeça depois que o direto dura 5
minutos. Cada lado escolhe por onde manda e recebe pelos dois: o WireGuard só
aceita um endereço de cada peer, então no peer direto os pacotes levam outros
endereços (`10.21.x.y` na origem e `10.19.x.y` no destino), que nunca chegam ao
sistema. Assim nada se perde enquanto os dois lados estão em caminhos
diferentes.

Ao lado de cada membro o app mostra o caminho: **rede local**, **direto (P2P)**
pela internet ou **pelo servidor** (nos primeiros 30 segundos sem o direto,
**tentando direto…**), com a explicação do que isso faz com o ping. O que decide é o
endereço que respondeu, não a cara dele: só é rede local o endereço que o outro
PC anunciou como seu e que está numa rede em que este PC também está. Uma VPN
(menos as que imitam uma placa de rede, com adaptador TAP), o CGNAT da operadora ou dois PCs da mesma casa que se encontram pelo endereço
público do roteador aparecem como direto (P2P).

Jogos que procuram partidas na rede local também funcionam: um broadcast que o
PC manda para a sala (`10.20.n.255`), para `255.255.255.255` ou para um grupo
multicast vira uma cópia por membro, que chega a ele como pacote comum no
endereço dele (o socket do jogo, ouvindo em `0.0.0.0`, recebe igual). E cada
membro tem nome: `apelido.shade` (minúsculo, sem acento, espaço vira hífen)
responde com o IP dele em cada sala em comum, por um DNS que roda dentro do
próprio cliente em `10.20.255.53`. O apelido muda na própria sala ou em
**Configurações**, que mostram o endereço antes de salvar. Cada nome é
de uma pessoa só no servidor: quem escolhe um apelido que dá um nome já usado é
avisado e precisa escolher outro. No Linux o domínio é configurado no
systemd-resolved; no Windows, por uma regra NRPT que sai quando a rede das
salas desliga.

## Uma sala ligada fica com os broadcasts

Com pelo menos uma sala ligada, o
que vai para `255.255.255.255` vai para as salas e não para a rede física da
casa: a descoberta entre dois PCs da mesma casa (Steam In-Home Streaming, por
exemplo) para. Ela volta quando a pessoa desliga todas as salas, e não é
afetada numa conta sem salas.
