# wintun.dll

No Windows, a interface das salas usa o [Wintun](https://www.wintun.net), que o
wireguard-go carrega do `wintun.dll` ao lado do executável. Para o `.exe`
continuar sendo um arquivo só, `make wintun` baixa a versão fixada (conferindo o
SHA-256) e põe aqui `amd64.dll` e `arm64.dll`, que o build embute. Na primeira
vez que as salas ligam, o programa grava o `wintun.dll` da arquitetura ao lado
dele.

Os `.dll` não vão para o repositório (`.gitignore`). Um build sem eles funciona,
mas só liga as salas se já houver um `wintun.dll` na pasta do programa.
