#   make           the Linux client (cmd/shade); on amd64 it carries the window, built first
#   make app       the window alone (shade-app) for this system (needs Node, and GTK 4 + WebKitGTK 6 on Linux)
#   make window    the Linux window (as make app) where shade embeds it
#   make dist      the release's executables (update.ReleaseFiles: Linux amd64, Windows amd64 and arm64), Windows installers and Linux packages, with SHA256SUMS; VERSION=v1.2.3 for a release
#   make packages  the .deb, .rpm and Arch packages of dist/shade-linux-amd64 (dist runs it)
#   make check-packages check their files, dependencies and scripts (needs dpkg-deb, rpm and bsdtar)
#   make wintun    download wintun.dll (pinned) for the Windows build to embed; dist runs it
#   make sign      update.json and its signature for dist/ (needs VERSION and UPDATE_SIGNING_KEY)
#   make icon      regenerate build/icon.ico and the login email's icon (panel/public/mail) from build/brand/shade-icon.svg
#   make syso      regenerate shade.exe's Windows resources (manifest, version info, icon)
#   make test      gofmt, go vet (Linux, Windows, Android), the gobind check and the test suites
#   make e2e       the real client against a real provisiond (root, ip, iptables, wg, curl and a MongoDB)
#   make lint      golangci-lint on Linux and Windows
#   make check-names refuse "Go VPN" outside docs/legacy.md and tests (in lint)
#   make release-files the names of the files a release publishes (RELEASE and the APK)
#   make android   Android APK (needs the Android SDK and NDK)
#
# DEVTOOLS=1 on app or window builds one with the web view's developer tools (right click, Inspect).
# SERVER=host, PAGES=url and SITE=url build clients for another server than the official one;
# test-build.yml builds the beta clients in CI. SENTRY_DSN=url is where a release reports its errors.

BIN     := shade
PKG     := ./cmd/shade
APP     := shade-app
APP_PKG := ./cmd/shade-app
APP_WEB := cmd/shade-app/frontend
WINDOW  := internal/window/embedded/bin/window
DIST    := dist

# Reproducible build: unsigned binaries are verified by hash (README.md). A build
# without a release VERSION never updates itself.
VERSION ?= dev
GOFLAGS := -trimpath
# production is Wails': without it the window has the developer tools and the browser's menu.
APP_TAGS := app$(if $(filter 1,$(DEVTOOLS)),,,production)
LDFLAGS := -buildid= -X github.com/bumaruf/discord-go-vpn/internal/update.Version=$(VERSION)
ifneq ($(SERVER),)
LDFLAGS += -X github.com/bumaruf/discord-go-vpn/internal/apiclient.DefaultServer=$(SERVER)
endif
ifneq ($(PAGES),)
LDFLAGS += -X github.com/bumaruf/discord-go-vpn/internal/apiclient.DefaultPages=$(PAGES)
endif
ifneq ($(SITE),)
LDFLAGS += -X github.com/bumaruf/discord-go-vpn/internal/apiclient.DefaultSite=$(SITE)
endif

# The Sentry project the error reports go to; without it, or without a release VERSION, none leave.
ifneq ($(SENTRY_DSN),)
LDFLAGS += -X github.com/bumaruf/discord-go-vpn/internal/errorreport.DSN=$(SENTRY_DSN)
endif

.PHONY: all app app-web window dist packages check-packages release-files wintun sign icon syso lint check-names test e2e clean provisiond android

ifeq ($(shell go env GOOS)/$(shell go env GOARCH),linux/amd64)
all: window
endif
all:
	@echo "· $(BIN) (this system)"
	@go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN) $(PKG)

# The app embeds its built frontend.
app-web:
	@cd $(APP_WEB) && npm ci --silent && npm run build --silent

app: app-web
	@echo "· $(APP) (this system)"
	@go build -tags $(APP_TAGS) $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(APP) $(APP_PKG)

# The Linux window links WebKitGTK through CGO; shade carries it and runs it only
# where the library exists (internal/window), so shade itself stays CGO-free.
window: app-web
	@echo "· window linux/amd64"
	@GOOS=linux GOARCH=amd64 CGO_ENABLED=1 go build -tags $(APP_TAGS) $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(WINDOW) $(APP_PKG)

# Wintun's prebuilt DLLs, signed by WireGuard LLC and free to ship with an app.
WINTUN_VERSION := 0.14.1
WINTUN_SHA256  := 07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51
WINTUN_ZIP     := build/wintun-$(WINTUN_VERSION).zip
WINTUN_DIR     := internal/rooms/wintun

wintun: $(WINTUN_DIR)/amd64.dll $(WINTUN_DIR)/arm64.dll

$(WINTUN_ZIP):
	@curl -fsSL -o $@.part https://www.wintun.net/builds/wintun-$(WINTUN_VERSION).zip
	@echo "$(WINTUN_SHA256)  $@.part" | sha256sum -c --quiet
	@mv $@.part $@

$(WINTUN_DIR)/%.dll: $(WINTUN_ZIP)
	@unzip -p $< wintun/bin/$*/wintun.dll > $@
	@echo "· wintun $(WINTUN_VERSION) ($*)"

# The Linux window links WebKitGTK through CGO, so dist builds it only for the
# machine it runs on (amd64 in release.yml). Windows' shade.exe is the app's
# package, without CGO. RELEASE is what release.yml publishes through SHA256SUMS:
# update.ReleaseFiles' names, the Windows installers and the Linux packages.
WINDOWS_APP := GOOS=windows CGO_ENABLED=0 go build -tags $(APP_TAGS) $(GOFLAGS) -ldflags "$(LDFLAGS) -H windowsgui"
PACKAGES    := $(BIN)-linux-amd64.deb $(BIN)-linux-amd64.rpm $(BIN)-linux-amd64.pkg.tar.zst
RELEASE     := $(BIN)-linux-amd64 $(BIN)-windows-amd64.exe $(BIN)-windows-arm64.exe \
               $(BIN)-setup-windows-amd64.exe $(BIN)-setup-windows-arm64.exe $(PACKAGES)
APK         := $(BIN).apk

release-files:
	@echo $(RELEASE) $(APK)

# makensis (the nsis package) wraps each Windows shade.exe in its installer.
define installer
	@echo "· installer windows/$(1)"
	@makensis -V2 -INPUTCHARSET UTF8 -DARCH=$(1) -DEXE=$(CURDIR)/$(DIST)/$(BIN)-windows-$(1).exe \
	  -DOUTFILE=$(CURDIR)/$(DIST)/$(BIN)-setup-windows-$(1).exe build/installer.nsi
	@sh build/check-installer.sh $(DIST)/$(BIN)-setup-windows-$(1).exe $(DIST)/$(BIN)-windows-$(1).exe
endef

dist: wintun window
	@mkdir -p $(DIST)
	@echo "· linux/amd64"
	@GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(DIST)/$(BIN)-linux-amd64 $(PKG)
	@echo "· windows/amd64"
	@GOARCH=amd64 $(WINDOWS_APP) -o $(DIST)/$(BIN)-windows-amd64.exe $(APP_PKG)
	@echo "· windows/arm64"
	@GOARCH=arm64 $(WINDOWS_APP) -o $(DIST)/$(BIN)-windows-arm64.exe $(APP_PKG)
	$(call installer,amd64)
	$(call installer,arm64)
	@$(MAKE) --no-print-directory packages
	@cd $(DIST) && sha256sum $(RELEASE) > SHA256SUMS
	@ls -lh $(DIST)
	@echo
	@echo "publish SHA256SUMS with the binaries -- it is how anyone"
	@echo "checks they got what you built:"
	@cat $(DIST)/SHA256SUMS

# nfpm wants a semver: a build without a release VERSION is 0.0.0-dev. The
# suffix after the colon is the packager's file extension.
NFPM            := github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.46.3
PACKAGE_VERSION := $(if $(filter v%,$(VERSION)),$(VERSION),v0.0.0-dev)

packages:
	@for p in deb:deb rpm:rpm archlinux:pkg.tar.zst; do \
	  PACKAGE_VERSION=$(PACKAGE_VERSION) PACKAGE_BINARY=$(DIST)/$(BIN)-linux-amd64 GOOS= GOARCH= \
	    go run $(NFPM) package -f build/package/nfpm.yaml -p $${p%%:*} -t $(DIST)/$(BIN)-linux-amd64.$${p#*:} || exit 1; \
	done

check-packages:
	@sh build/package/check.sh $(DIST)

sign:
	@go run ./cmd/updatesign sign -version $(VERSION) -dir $(DIST)
	@echo "· $(DIST)/update.json, $(DIST)/update.json.sig"

# Needs ImageMagick; build/icon.ico and MAIL_ICON are committed. The source is the
# brand icon in build/brand, rendered once at 1024px and scaled down to each size.
# The email shows MAIL_ICON at 28px, so it is 56px for 2x screens.
ICON_SVG  := build/brand/shade-icon.svg
MAIL_ICON := panel/public/mail/shade-icon.png

icon:
	@convert -background none -density 2304 $(ICON_SVG) -resize 1024x1024 -write mpr:icon +delete \
	  \( mpr:icon -filter Lanczos -resize 16x16 \) \
	  \( mpr:icon -filter Lanczos -resize 24x24 \) \
	  \( mpr:icon -filter Lanczos -resize 32x32 \) \
	  \( mpr:icon -filter Lanczos -resize 48x48 \) \
	  \( mpr:icon -filter Lanczos -resize 64x64 \) \
	  \( mpr:icon -filter Lanczos -resize 128x128 \) \
	  \( mpr:icon -filter Lanczos -resize 256x256 \) \
	  build/icon.ico
	@echo "· build/icon.ico"
	@convert -background none -density 2304 $(ICON_SVG) -resize 1024x1024 -filter Lanczos -resize 56x56 -strip PNG32:$(MAIL_ICON)
	@echo "· $(MAIL_ICON)"

# The .syso files are committed: without them shade.exe would lack its manifest (common
# controls and DPI for the window, asInvoker), the version info antivirus heuristics look
# for, and the icon.
syso:
	@go run github.com/josephspurrier/goversioninfo/cmd/goversioninfo@v1.7.0 \
	  -64 -manifest build/app.manifest -icon build/icon.ico \
	  -o cmd/$(APP)/rsrc_windows_amd64.syso build/versioninfo.json
	@go run github.com/josephspurrier/goversioninfo/cmd/goversioninfo@v1.7.0 \
	  -64 -arm -manifest build/app.manifest -icon build/icon.ico \
	  -o cmd/$(APP)/rsrc_windows_arm64.syso build/versioninfo.json

GOLANGCI_LINT := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.13.2

# go run builds the tool for $GOOS, so the Windows target reaches only the linter, through -exec.
lint: check-names
	GOOS= GOARCH= go run $(GOLANGCI_LINT) run --build-tags e2e ./...
	GOOS= GOARCH= go run -exec 'env GOOS=windows GOARCH=amd64' $(GOLANGCI_LINT) run ./...

# The old product name may only appear in docs/legacy.md, in tests, and on a
# line of code whose comment points at docs/legacy.md. A git grep error fails.
check-names:
	@out=$$(git grep -n -I "Go VPN" -- . ':!docs/legacy.md' ':!*_test.go' ':!e2e/' ':!Makefile'); \
	rc=$$?; [ $$rc -le 1 ] || exit $$rc; \
	out=$$(printf '%s\n' "$$out" | grep -v '// old .*docs/legacy\.md$$'); \
	[ -z "$$out" ] || { printf '%s\n' "$$out"; echo '"Go VPN" outside docs/legacy.md and tests: use "Shade"'; exit 1; }

provisiond:
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o $(DIST)/provisiond ./cmd/provisiond

# gomobile bind runs gobind from PATH, so both are built from the versions go.mod pins
# instead of `go tool`. Needs ANDROID_HOME and ANDROID_NDK_HOME; amd64 is for the emulator.
MOBILE_BIN := $(CURDIR)/android/build/gomobile

android:
	@mkdir -p $(MOBILE_BIN) android/app/libs $(DIST)
	@go build -o $(MOBILE_BIN)/ golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
	@echo "· mobile.aar"
	@PATH="$(MOBILE_BIN):$$PATH" gomobile bind -target=android/arm64,android/arm,android/amd64 -androidapi 26 \
	  -javapkg=io.github.bumaruf.discordgovpn $(GOFLAGS) -ldflags "$(LDFLAGS)" -o android/app/libs/mobile.aar ./mobile
	@echo "· apk"
	@cd android && ./gradlew --no-daemon --quiet assembleRelease
	@cp android/app/build/outputs/apk/release/app-release.apk $(DIST)/$(APK)
	@ls -lh $(DIST)/$(APK)

# ./panel is skipped like in go.mod: its node_modules ships third-party .go files.
test:
	@unformatted="$$(find . -name '*.go' -not -path './.claude/worktrees/*' -not -path './panel/*' -exec gofmt -l {} +)" || exit 1; \
	if [ -n "$$unformatted" ]; then echo "gofmt: unformatted files:"; echo "$$unformatted"; exit 1; fi
	go vet ./...
	go vet -tags e2e ./e2e/
	GOOS=windows GOARCH=amd64 go vet ./...
	GOOS=android GOARCH=arm64 go vet ./mobile/...
	@# What gomobile binds for the Android app; a signature it can't bind fails here, without the NDK.
	go tool gobind -lang=java -outdir "$$(mktemp -d)" ./mobile
	go test ./... -count=1
	sh server/provisiond-up_test.sh
	sh server/wg-up_test.sh
	sh server/compose_test.sh
	sh install_test.sh
	sh build/release_test.sh
	sh server/rooms-firewall_test.sh
	sh server/deploy_test.sh
	sh server/deploy-preview_test.sh

# Rewrites the machine's network: run it only on a throwaway machine or CI. E2E_MONGODB_URI
# defaults to mongodb://127.0.0.1:27017; each run uses and drops a database of its own.
e2e:
	go test -tags e2e -count=1 -v ./e2e/

clean:
	rm -f $(BIN) $(BIN).exe $(APP) $(WINDOW)
	rm -rf $(DIST) android/build android/app/build android/app/libs
