# Site

A landing page e a página do envio por link (`/share`), em
[shade.bumaruf.dev](https://shade.bumaruf.dev). Para ver no computador:

```sh
cd site && npm ci && npm run dev
```

## Publicando o site

A landing page é um Worker só de arquivos estáticos, na mesma conta Cloudflare
do painel, configurado em [`site/wrangler.jsonc`](wrangler.jsonc). O que está
em `site/public/` vai ao ar como está; os cabeçalhos de segurança e de cache
ficam em [`_headers`](public/_headers). Ela sai por dois workflows:

- **Pull request** que muda `site/`
  ([`preview.yml`](../.github/workflows/preview.yml)): um Worker só dele, `shade-site-pr-<n>`, num
  endereço `workers.dev` comentado no PR. Ele é público, não conhece o domínio
  nem o Worker de produção, e some quando o PR fecha.
- **Produção** ([`deploy.yml`](../.github/workflows/deploy.yml)): o Worker `shade-site`, em **`shade.bumaruf.dev`**. Um merge na
  `main` não publica nada: o site sai por último no bloco, em *Actions → Deploy →
  Run workflow* ([`docs/process.md`](../docs/process.md)).

Os secrets são os do painel (`CLOUDFLARE_API_TOKEN` e `CLOUDFLARE_ACCOUNT_ID`,
em [`panel/README.md`](../panel/README.md#montando-do-zero)). O primeiro deploy cria o
Worker e o domínio, com o DNS e o certificado: o token precisa de *Workers
Scripts: Edit* na conta e *Workers Routes: Edit* na zona `bumaruf.dev`. Antes dele,
confira que `shade` não tem um registro de DNS: no CI, o wrangler tenta
substituí-lo sem perguntar.

A página do envio por link (`/share`) escolhe o servidor pelo próprio endereço: em
`shade.bumaruf.dev` fala com o de produção, e em qualquer outro, com o de preview.
Para testar um pull request, gere o app com `make app SERVER=<PREVIEW_DOMAIN>
SITE=<endereço do preview do site>`. `npm run e2e` abre a página num Chromium de
verdade contra o envio em Go.

Os botões de download apontam para a última release, pelos
[nomes fixos dos arquivos](../docs/releases.md#arquivos-da-release).
