# Enviar arquivos por link (experimental)

Na aba **Arquivos** do app, arraste arquivos e pastas, ou clique em **Escolher
arquivos**, e mande o link que aparece. Quem recebe, com ou sem o Shade, abre no
navegador, vê o nome e o tamanho, clica em **Baixar** e o arquivo vai direto do
seu PC para ele. O servidor só apresenta os dois lados; ele não recebe o arquivo,
nem o nome, nem o segredo do link, que fica depois do `#`.

Um arquivo vai como está. Uma pasta, ou vários arquivos, vão em um `.zip` montado
enquanto é enviado, sem cópia no disco e sem compressão, o que deixa o tamanho
exato conhecido antes. A página diz que é um `.zip` e quantos arquivos ele tem.
Atalhos dentro das pastas e pastas vazias ficam de fora. Um nome que o Windows não
aceita troca o que não vale por `_`, e dois nomes iguais na mesma pasta viram
`nome (2).ext`. Se um arquivo mudar ou sumir antes de ir, o download para, e o
app diz qual foi.

É um recurso em teste, e o app e a página dizem isso. O que saber antes:

- O app precisa ficar aberto até o download acabar. Fechar o app encerra o link,
  que vale por até 24 horas. É um link e um download por vez. Quem só abriu a
  página e ainda não clicou em **Baixar** dá o lugar a quem abrir depois.
- Um download que passa 3 minutos quase sem avançar para, e os dois lados leem
  isso. O link continua valendo para outra tentativa.
- Os dois lados veem o IP um do outro, e o servidor STUN da Cloudflare vê o de
  ambos.
- Sem caminho direto, não funciona, e os dois lados leem isso em até 30
  segundos. As salas e o túnel do Discord nunca servem de caminho.
- Acima de 500 MB, só no Chrome ou no Edge de PC, que gravam direto no disco;
  os outros navegadores guardam o arquivo na memória.
- A página confere o tamanho e mostra o SHA-256 que o app calculou, para quem
  quiser comparar.

**Copiar detalhes**, dos dois lados, junta o resultado, a velocidade, o navegador
e o tipo de conexão, sem nomes, IPs nem o link, para quem testa contar o que
aconteceu. Nada é enviado sozinho.
