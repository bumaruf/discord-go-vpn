# Atualização automática

Quem atualiza o Shade instalado no Linux e no Windows é o serviço, sozinho: sem
conta, sem janela aberta e sem pedir nada a ninguém. Ele procura a versão mais
nova nas [Releases](https://github.com/bumaruf/shade/releases) deste
repositório, baixa o executável da sua plataforma e, quando isso não atrapalha
ninguém, troca o arquivo que ele mesmo roda e se reabre nele. Como o serviço já
tem o privilégio, não há pergunta, botão nem UAC, também para quem não é
administrador do PC.

**Quando ele procura:** ao subir (no boot), quando uma janela se conecta e a
última procura tem mais de 10 minutos, a cada 50 a 70 minutos enquanto roda, e
antes de ligar o túnel do Discord. Uma falha não aparece para ninguém: ele tenta
de novo em 1 minuto, depois em 2, 4 e assim até 1 hora.

**Quando ele troca:** o download pode vir antes, mas a troca espera.

| O que está ligado | A troca espera |
|---|---|
| nada | nada: acontece assim que o download termina |
| salas | 5 minutos sem jogo, com uma janela aberta (ou na bandeja), que religa as salas. Há jogo quando passam 2 pacotes por segundo ou mais entre este PC e os outros, na média de um minuto; menos que isso é o que PCs parados trocam sozinhos |
| túnel com o Discord aberto | a pessoa desligar o túnel ou sair do Discord, ou o túnel cair |
| túnel com o Discord fechado há 5 minutos | nada além disso: o túnel volta, e o Discord continua fechado |
| túnel que não consegue conectar, com o Discord na rede normal | nada: o Discord não é tocado, e uma versão nova pode ser o conserto |

Com o Discord aberto no túnel não existe um momento seguro: atualizar fecha e
reabre o Discord, e nada diz ao serviço se a pessoa está lendo ou se o deixou
aberto. No Windows, o WireSock nem conta o tráfego, então uma chamada também não
aparece. Quando o túnel cai (o PC que dormiu mais de 3 minutos perde o acesso,
por exemplo), a chamada já acabou e o Discord vai ser reaberto de qualquer jeito,
então a troca aproveita. Um PC que nunca dorme, com o túnel ligado e o Discord
aberto, espera sem prazo.

Quem liga o túnel enquanto a procura ou o download está em andamento vê o que
está acontecendo no cartão do Discord e espera no máximo 30 segundos: depois
disso, ou assim que o GitHub não responder (10 segundos), o túnel sobe na versão
atual e o download segue. As salas nunca esperam. O que estava ligado volta
sozinho, porque a janela pede de novo ao serviço.

É um arquivo só por plataforma, o mesmo que o serviço roda: `/opt/shade/shade` no
Linux e `%ProgramFiles%\Shade\shade.exe` no Windows. Por isso o Shade se atualiza
venha de onde vier a instalação (instalador, `install.sh`, pacote ou
autoinstalação), desde que ela deixe o serviço rodando esse arquivo. A janela
nunca se atualiza sozinha: ela é desse mesmo arquivo e, quando o serviço volta
numa versão diferente da dela, se reabre dele na versão nova, escondida se
estava na bandeja e aberta na mesma tela se estava aberta. Ela espera se houver
um link de envio aberto, um texto digitado e não enviado, uma caixa de diálogo
aberta, o código de entrada por digitar, ou outra janela na frente dela.

<details>
<summary><b>Quando uma versão sai com defeito</b></summary>

Se o serviço cai antes de completar 1
minuto, ele procura uma atualização no começo do próximo início, antes de tudo o
que poderia falhar (no máximo uma vez por minuto), então uma versão que não sobe
ainda recebe o conserto. Isso segura o serviço por até 30 segundos, e mais a cada
queda seguida, para dar tempo a uma conexão lenta. Só não se salva a que nem chega a rodar esse começo. E
uma versão que se instala mas continua dizendo que é a antiga não entra em laço:
o serviço reconhece o próprio arquivo pelo hash e guarda, em `update-installed`,
o que instalou nas últimas 24 horas.

</details>

**Por que dá para confiar.** Cada release traz um `update.json`, com a versão e
o SHA-256 de cada binário, e o `update.json.sig`, a assinatura ed25519 dele. O
cliente só aceita um manifesto assinado pela chave pública que ele mesmo traz
embutida (`publicKey` em `internal/update/update.go`), só instala um binário cujo
tamanho e hash batem com o manifesto, e só sobe de versão, nunca desce. Então
quem tomar a conta do GitHub ou a release não consegue mandar um binário para os
clientes: para isso precisaria da chave privada, que existe só como secret do CI.

<details>
<summary><b>Como o arquivo é trocado em cada sistema</b></summary>

- **Linux:** o arquivo novo substitui o antigo com um `rename`, fica com o mesmo
  dono do antigo, e o serviço se troca pelo novo via `exec`. A janela, que o
  `shade` carrega da memória, vem junto no arquivo novo.
- **Windows:** um `.exe` em execução não pode ser sobrescrito, mas pode ser
  renomeado: o antigo vira `shade.exe.old`, que uma próxima verificação apaga,
  quando nenhuma janela roda mais dele. O serviço sai com erro, e o Windows o
  reinicia em 2 s, já no arquivo novo.
- **Android:** fica de fora por enquanto; o APK sai em cada release, mas se
  instala à mão.

</details>

Um binário compilado sem `VERSION` (o `make` comum, ou `go build`) nunca se
atualiza. Uma release publicada sem `update.json`, como todas as anteriores ao
auto-update, é tratada como "nada a fazer", sem aviso.

## Canais Estável e Beta

Todo PC começa no **Estável**. Em *Configurações → Este PC*, a pessoa pode mudar
para o **Beta** e passa a receber também as versões de teste, como a
`v2.1.0-beta.1`: vale a mais nova entre a beta e a estável. A escolha é do PC,
para todos que o usam, e quem a guarda é o serviço: em
`/var/lib/shade/shade/update-channel` no Linux e na pasta de configuração do
SYSTEM no Windows. Ela continua depois de atualizar, reiniciar e reinstalar; só o
`--uninstall --purge` do Linux a apaga.

Trocar de canal não atualiza nada na hora: a versão chega na próxima procura,
como qualquer outra. Quem volta ao Estável fica na
versão que tem até sair uma estável maior.

<details>
<summary><b>Como os canais funcionam por dentro</b></summary>

- **Onde cada canal olha.** O Estável lê o `update.json` de
  `releases/latest`, e o GitHub nunca aponta `latest` para uma *prerelease*, o que
  toda beta tem de ser. O Beta lê também uma prerelease fixa, de tag `beta`, só com
  o `update.json` e a assinatura da beta mais nova; o executável vem da release da
  própria beta. Nenhum dos dois usa a API do GitHub, que limita as consultas.
- **O que é conferido.** A beta é assinada com a mesma chave. No Estável, o
  cliente recusa uma versão de teste mesmo que ela apareça em `latest` com
  assinatura válida. Um manifesto antigo servido de novo não rebaixa ninguém, mas
  pode esconder a versão nova enquanto estiver no lugar.
- **Publicar uma beta** é criar uma tag como `v1.2.4-beta.1`
  ([releases](releases.md#publicando-uma-versão)): o `release.yml` publica a
  prerelease e, com ela completa, a oferece no canal (`build/release.sh`).
- **Se um dos dois falhar**, ou a publicação parar no meio e a assinatura não
  bater, vale o que o outro oferecer.
- **Builds `v2.0.0-rc.N`**, feitos à mão para teste, ficam entre a
  `v2.0.0-beta.N` e a `v2.0.0`: nos dois canais recebem a `v2.0.0`; no Beta, também uma beta de versão maior, como a `v2.0.1-beta.1`, mas
  nunca uma `v2.0.0-beta.N`.

</details>
