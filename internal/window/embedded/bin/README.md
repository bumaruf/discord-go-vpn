# A janela do Linux

No Linux amd64, o `shade` leva dentro dele a janela do app (`cmd/shade-app`,
compilada com `-tags app,production` e CGO, que liga o WebKitGTK 6). `make window`, que o
`make` e o `make dist` rodam antes do `shade`, compila a janela e a põe aqui
como `window`; o build do `shade` a embute.

O `window` não vai para o repositório (`.gitignore`). Um `shade` compilado sem
ele roda o serviço e a instalação, mas não abre a janela.
