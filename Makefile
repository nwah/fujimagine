# make           build the Atari frontend and bin/fujimagine for this computer
# make release   build the downloads for all systems in dist/
# make test      run the Go tests
#
# The frontend needs cc65, dir2atr and atr. Without them, build it once in the
# defoogi container with `make client-in-defoogi`; the rest then needs only Go:
# add CLIENT= to the make command.

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
DEFOOGI ?= docker.io/fozztexx/defoogi:1.4.8
ENGINE  ?= docker
CLIENT  ?= client

GO_BUILD = go build -trimpath -ldflags "-s -w -X fujimagine/internal/app.Version=$(VERSION)"
RELEASES = macos-amd64 macos-arm64 linux-amd64 linux-arm64 windows-amd64 windows-arm64

.PHONY: all client client-in-defoogi release test clean dist-clean notices $(RELEASES)

all: $(CLIENT)
	$(GO_BUILD) -o bin/fujimagine ./cmd/fujimagine

# The frontend's disk and the libraries it downloads are embedded in the server.
client:
	$(MAKE) -C client atari

client-in-defoogi:
	$(ENGINE) run --rm --entrypoint sh -v "$(CURDIR):/work" -w /work $(DEFOOGI) \
	  -c 'make client && chown -R $(shell id -u):$(shell id -g) client'

release: $(RELEASES)
	cd dist && shasum -a 256 *.tar.gz *.zip > SHA256SUMS
	@cat dist/SHA256SUMS

dist-clean:
	rm -rf dist
	mkdir -p dist

notices: dist-clean
	tools/notices.sh > dist/THIRD-PARTY.txt

# Files belong to root in the archives, whoever builds them.
TAR = COPYFILE_DISABLE=1 tar $(if $(findstring bsdtar,$(shell tar --version)),\
  --uid 0 --gid 0 --uname root --gname root,--owner=root:0 --group=root:0)

word-of = $(word $(1),$(subst -, ,$@))
folder  = fujimagine-$(VERSION)-$@

$(RELEASES): $(CLIENT) notices
	mkdir -p dist/$(folder)
	cp README.md LICENSE dist/THIRD-PARTY.txt dist/$(folder)
	GOOS=$(subst macos,darwin,$(call word-of,1)) GOARCH=$(call word-of,2) CGO_ENABLED=0 \
	  $(GO_BUILD) -o dist/$(folder)/ ./cmd/fujimagine
	cd dist && $(if $(findstring windows,$@),zip -qrX $(folder).zip,$(TAR) -czf $(folder).tar.gz) $(folder)

test: $(CLIENT)
	go vet ./...
	go test -race ./...

clean:
	rm -rf bin dist
	$(MAKE) -C client clean
