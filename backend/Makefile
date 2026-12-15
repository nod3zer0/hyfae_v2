include go.mk

STAMP ?= $(shell jj log -r @ --no-graph -T 'change_id.short(8) ++ "+" ++ commit_id.short(8)' 2>/dev/null || echo unstamped)
LDFLAGS_STAMP = -X main.buildStamp=$(STAMP)

.PHONY: all build clean copy android android-arm64 android-x86_64 android-copy windows-engine wasm wasmtest docs erd resetdb model model-frontend

# Points at the NDK this machine actually has installed. Auto-detects
# the highest version directory under ~/Android/Sdk/ndk/ (a pinned
# version broke with every SDK update — 27.0.12077973 vs 28.2.13676358);
# override with NDK_ROOT=... if you need a specific one.
NDK_ROOT ?= $(shell ls -d $(HOME)/Android/Sdk/ndk/*/ 2>/dev/null | sort -V | tail -1 | sed 's:/*$$::')
NDK_TOOLCHAIN = $(NDK_ROOT)/toolchains/llvm/prebuilt/linux-x86_64
ANDROID_API ?= 30
JNILIBS = ../frontend/android/app/src/main/jniLibs

# === Linux (desktop) ===

all: build copy

build:
	go build -ldflags "-s -w $(LDFLAGS_STAMP)" -buildmode=c-shared -o libhyfae.so ./cmd/hyfae_ffi

copy: build
	mkdir -p ../frontend/linux
	cp libhyfae.so ../frontend/linux/libhyfae.so

# === Android ===

android: android-arm64 android-x86_64 android-copy

android-arm64:
	CGO_ENABLED=1 \
	GOOS=android \
	GOARCH=arm64 \
	CC=$(NDK_TOOLCHAIN)/bin/aarch64-linux-android$(ANDROID_API)-clang \
	go build -ldflags "-s -w -checklinkname=0 $(LDFLAGS_STAMP)" -buildmode=c-shared -o build/android/arm64-v8a/libhyfae.so ./cmd/hyfae_ffi

android-x86_64:
	CGO_ENABLED=1 \
	GOOS=android \
	GOARCH=amd64 \
	CC=$(NDK_TOOLCHAIN)/bin/x86_64-linux-android$(ANDROID_API)-clang \
	go build -ldflags "-s -w -checklinkname=0 $(LDFLAGS_STAMP)" -buildmode=c-shared -o build/android/x86_64/libhyfae.so ./cmd/hyfae_ffi

android-copy:
	mkdir -p $(JNILIBS)/arm64-v8a $(JNILIBS)/x86_64
	cp build/android/arm64-v8a/libhyfae.so $(JNILIBS)/arm64-v8a/libhyfae.so
	cp build/android/x86_64/libhyfae.so $(JNILIBS)/x86_64/libhyfae.so

# === Windows (desktop) ===

# The windows tier's engine DLL. cgo c-shared under GOOS=windows needs a
# host C toolchain speaking the PE/COFF dialect — MinGW-w64's gcc, the
# standard pairing (apt install gcc-mingw-w64-x86-64). The DLL lands in
# frontend/windows/ where the Flutter runner expects to find it next to
# the built exe; verify_stamp.sh reads it as a bundle directory artifact
# is not applicable, but the DLL carries the stamp like every engine
# binary (grep-able bytes).
windows-engine:
	CGO_ENABLED=1 \
	GOOS=windows \
	GOARCH=amd64 \
	CC=x86_64-w64-mingw32-gcc \
	go build -ldflags "-s -w -checklinkname=0 $(LDFLAGS_STAMP)" -buildmode=c-shared -o ../frontend/windows/hyfae.dll ./cmd/hyfae_ffi

# === Browser (wasm) ===

# The browser tier's engine binary: the same cmd/hyfae_ffi package,
# built for GOOS=js with the nop2p tag (the announcing swarm stub) and
# the ncruces+OPFS SQLite driver (driver_js.go). Delivered next to the
# Flutter web build's other assets; wasm_exec.js is Go's own JS
# runtime shim, copied from the toolchain so the versions always match.
# (The wasm target itself moved below the demo-seed artifact, whose
# file it copies into frontend/web/.)

# The demo account's shippable database (demoseed-ship): the scenario
# replayed ONCE here, on this machine, instead of on every user's
# worker thread. The artifact packs to a single compressed file the
# bridge fetches and stages into OPFS the first time the demo boots;
# a browser that already holds the staged slot skips the fetch (the
# staged-restore contract, demo_seed_js.go). Rebuild it whenever the
# scenario or the schema changes — the seed-version stamp inside makes
# a stale artifact re-run the seeder in-app rather than boot stale
# content.
demo-seed: build/demo-seed/hyfae_v3.db

build/demo-seed/hyfae_v3.db: $(shell ls pkg/v3/demoseed/*.go pkg/v3/demoseed/**/*.go 2>/dev/null) cmd/demoseedship/main.go
	go run -tags sqlite_fts5 ./cmd/demoseedship -out build/demo-seed
	@gzip -kf build/demo-seed/hyfae_v3.db
	@for f in build/demo-seed/media/*; do gzip -kf "$$f"; done
	@echo "demo seed artifact: build/demo-seed (db + media, gzipped siblings)"

wasm: demo-seed
	GOOS=js GOARCH=wasm go build -tags nop2p -trimpath -ldflags "-s -w $(LDFLAGS_STAMP)" \
		-o ../frontend/web/hyfae.wasm ./cmd/hyfae_ffi
	cp $$(go env GOROOT)/lib/wasm/wasm_exec.js ../frontend/web/wasm_exec.js
	cp build/demo-seed/hyfae_v3.db.gz ../frontend/web/hyfae_demo_seed.db.gz
	cp build/demo-seed/hyfae-demo-seed ../frontend/web/hyfae_demo_seed.version
	rm -rf ../frontend/web/demo_seed_media
	@mkdir -p ../frontend/web/demo_seed_media
	@cp build/demo-seed/media/manifest.json ../frontend/web/demo_seed_media/
	@for f in build/demo-seed/media/*.gz; do cp "$$f" ../frontend/web/demo_seed_media/; done

# === Browser-tier tests (wasmtest) ===

# Runs the packages whose behavior under GOOS=js is the browser tier's
# contract through the actual wasm runtime — Node, via Go's own
# wasm_exec_node.js. Node is a stand-in for the browser, not the real
# thing (it backs os with the host disk, which is exactly the trap the
# blobfile package doc warns about: no js test may assert through os),
# but it is the only automated gate that executes the js build
# constraints and the js twins' semantics at all. go test -c is
# mandatory: the direct go test runner tries to fork/exec the wasm
# binary on the host and dies with "exec format error" on this
# toolchain.
WASMTEST_PKGS = ./pkg/blobfile ./pkg/rtc ./pkg/v3/modules/media ./pkg/browsercheck
# The store's mirror plane joins with a -run filter: its js contract
# tests (mirror_js_test.go) are pure and run under Node, while the rest
# of the store suite needs real file DSNs the wasm sqlite refuses.
# The alternation is deliberately NOT tail-anchored: an exact
# ^(TestMirror|...)$ never matched TestMirrorSnapshotName or the
# TestCheckpointWaitLoop* gate tests — the suite ran green while none
# of the js contract tests executed. Prefix matching is safe because
# every TestMirror*/TestCheckpointWait* name in this package is a
# js-contract test (see the grep in the 16:29-freeze fix's session).
STORE_MIRROR_RUN = ^(TestMirror|TestCheckpointWait|TestMultiConnDsnByShape)
# cmd/hyfae_ffi mixes native-only engine tests with js-only bridge
# tests, so it joins with a -run filter instead of the whole package
# (the store's sqlite refuses every fs op under wasm; the signer tests
# touch no store).
wasmtest:
	@mkdir -p build/wasmtest
	@for pkg in $(WASMTEST_PKGS); do \
		name=$$(echo $$pkg | tr '/' '_'); \
		echo "== js test $$pkg"; \
		GOOS=js GOARCH=wasm go test -tags nop2p -c -o build/wasmtest/$$name.wasm $$pkg || exit 1; \
		node $$(go env GOROOT)/lib/wasm/wasm_exec_node.js build/wasmtest/$$name.wasm || exit 1; \
	done
	@echo "== js test ./pkg/v3/repository/sql (mirror contract only, filter: $(STORE_MIRROR_RUN))"
	@GOOS=js GOARCH=wasm go test -tags nop2p -c -o build/wasmtest/_store_mirror.wasm ./pkg/v3/repository/sql || exit 1
	@node $$(go env GOROOT)/lib/wasm/wasm_exec_node.js build/wasmtest/_store_mirror.wasm -test.run '$(STORE_MIRROR_RUN)' || exit 1
	@echo "== js test ./cmd/hyfae_ffi (extension signer + identity_js, no store touched by either)"
	@GOOS=js GOARCH=wasm go test -tags nop2p -c -o build/wasmtest/_cmd_hyfae_ffi.wasm ./cmd/hyfae_ffi || exit 1
	@node $$(go env GOROOT)/lib/wasm/wasm_exec_node.js build/wasmtest/_cmd_hyfae_ffi.wasm -test.run '^(TestExtensionSigner|TestEncryptRoundTripDropsNothing|TestAccountFor_)' || exit 1

# === Docs ===

# erd regenerates the entity-relationship diagram from the schema it
# describes: the v3 engine's hyfae_v3.db, the only database left after
# v2-retirement ticket 04 deleted the legacy swarm store. TestERD_IsUpToDate
# (pkg/erddoc) fails the suite when the committed .mmd file falls behind the
# schema, so run this after a migration and commit the diagram in the same
# change.
erd:
	go run ./cmd/erddocgen -schema pkg/v3/repository/sql/schema.sql -notes docs/ERD-notes.md -out docs/ERD.mmd

# Rasterises the generated diagram for reading outside an editor. Needs a
# real browser behind mermaid-cli; -w is wide because a many-table erDiagram
# runs off a 2048px canvas.
docs: erd
	# Mermaid CLI's erDiagram parser rejects the generated provenance/entity
	# comments. Strip full-line comments only into a disposable render input;
	# the canonical docs/ERD.mmd and its freshness gate keep every note.
	mkdir -p build
	awk '!/^[[:space:]]*%%/' docs/ERD.mmd > build/ERD.render.mmd
	PUPPETEER_EXECUTABLE_PATH=$$(which google-chrome-stable || which chromium-browser || which google-chrome || echo chrome) \
		mmdc -i build/ERD.render.mmd -o docs/ERD.svg -b white -w 4096
	# Keep the review artifact below jj's default 1 MiB snapshot ceiling.
	scour -i docs/ERD.svg -o build/ERD.optimized.svg \
		--set-precision=4 --set-c-precision=4 --enable-comment-stripping \
		--enable-id-stripping --shorten-ids --indent=none
	mv build/ERD.optimized.svg docs/ERD.svg

# Deletes the v3 engine's database (what FfiHyfaeEngine opens under the
# platform documents dir -- ~/Documents on Linux desktop). The identity
# mnemonic is kept, so a reset keeps the same pubkey.
resetdb:
	rm -f $(HOME)/Documents/hyfae_v3.db $(HOME)/Documents/hyfae_v3.db-wal $(HOME)/Documents/hyfae_v3.db-shm
	@echo "Database deleted (~/Documents/hyfae_v3.db). It will be recreated on next run."

clean:
	rm -f libhyfae.so libhyfae.h
	rm -rf build/android build/wasmtest

# model converts the Model2Vec checkpoint into the .hyfm artifact the
# embedding golden test loads and the native tier ships in a DataDir.
# The artifact is ~9MB of derived data: gitignored, regenerated, and
# the test skips cleanly when it is absent. Checkpoint inputs come
# from HuggingFace (cnmoro/multilingual-e5-small-distilled-16m); set
# M2V_DIR to where model.safetensors + tokenizer.json live.
M2V_DIR ?= /tmp/m2v
model:
	go run ./cmd/hyfmx \
		-safetensors $(M2V_DIR)/model.safetensors \
		-tokenizer $(M2V_DIR)/tokenizer.json \
		-out pkg/v3/embedding/testdata/static-embedding.hyfm

# model-frontend copies the built artifact into the Flutter app's two
# consumption points (tag-suggestion ticket 02's delivery): the app
# bundle asset (desktop tier — FfiHyfaeEngine's initialize copies it
# into DataDir before hy_init) and web/ (the browser tier's download
# source for the one-time storeModel delivery). Requires `make model`
# to have run first (or the testdata copy to exist some other way).
model-frontend:
	cp pkg/v3/embedding/testdata/static-embedding.hyfm \
		../frontend/assets/models/static-embedding.hyfm
	cp pkg/v3/embedding/testdata/static-embedding.hyfm \
		../frontend/web/static-embedding.hyfm
