# One image for both Compose services: provisiond runs "wg set" on the interface wireguard brings up.

# The panel's database setup in one file, which server/deploy.sh runs on the VPS with plain node,
# at the versions the panel's lockfile pins.
FROM node:24-alpine AS db-setup

WORKDIR /src

COPY panel/package-lock.json panel/
RUN version() { node -p "require('./panel/package-lock.json').packages['node_modules/$1'].version"; } \
    && npm install --no-save --no-package-lock --no-audit --no-fund \
        "mongodb@$(version mongodb)" "esbuild@$(version esbuild)"
COPY panel/scripts/setup.ts panel/scripts/
COPY panel/lib/env.ts panel/lib/mongo-names.ts panel/lib/indexes.ts panel/lib/
RUN npx esbuild panel/scripts/setup.ts --bundle --platform=node --target=node24 --log-level=warning \
    --outfile=/out/db-setup.cjs

FROM golang:1.26-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ cmd/
COPY internal/ internal/

# Same reproducible-build flags as the Makefile.
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-buildid=" -o /out/provisiond ./cmd/provisiond

FROM alpine:3.22

# wireguard-go is the fallback wg-quick uses when the host kernel has no WireGuard module.
RUN apk add --no-cache wireguard-tools wireguard-go iptables ip6tables

COPY --from=build /out/provisiond /usr/local/bin/provisiond
COPY server/wg-up.sh server/provisiond-up.sh server/rooms-firewall.sh /usr/local/bin/
RUN chmod +x /usr/local/bin/wg-up.sh /usr/local/bin/provisiond-up.sh /usr/local/bin/rooms-firewall.sh

# server/deploy.sh installs these on the VPS from the image it deploys.
COPY server/deploy.sh server/deploy-preview.sh server/docker-compose.host.yml \
    server/docker-compose.preview.yml server/Caddyfile /usr/local/share/govpn/server/
COPY --from=db-setup /out/db-setup.cjs /usr/local/share/govpn/server/

# Server keys, tokens and certificate (server/README.md, Arquivos no volume).
VOLUME /etc/wireguard
