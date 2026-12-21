# Root build entry (user-testing ticket 09): one command per tier, one
# stamp per tree. The point is the question that was unanswerable during
# a test session - "which build are you on?" - and the failure mode it
# was standing in for: artifacts days older than the code they supposedly
# contain, carrying the fix nobody shipped.
#
#   make testbuild   all three tiers into dist/testbuild-<stamp>/, then
#                    verifies each artifact carries the stamp it claims
#   make ci          the local CI gate (owner's call whether this also
#                    becomes a hosted workflow - see docs/building.md)
#
# The stamp is jj's change id + commit id. Change id names the unit of
# work (it survives jj rewrites and matches `jj log` output); commit id
# changes with every snapshot, which is what makes a stale artifact
# wearing a fresh stamp impossible - rebuild the same change after new
# edits and the stamp moves.

include backend/go.mk

STAMP := $(shell jj log -r @ --no-graph -T 'change_id.short(8) ++ "+" ++ commit_id.short(8)' 2>/dev/null || echo unstamped)
OUT := dist/testbuild-$(STAMP)
DEFINE := --dart-define=BUILD_STAMP=$(STAMP)
PUBLIC_CLIENT_URL ?= https://app.hyfae.network
DEFINE += --dart-define=HYFAE_CLIENT_URL=$(PUBLIC_CLIENT_URL)
# Study artifacts carry the collector only when explicitly configured. With no
# TELEMETRY_URL the resulting app remains endpointless and sends nothing.
ifneq ($(TELEMETRY_URL),)
DEFINE += --dart-define=TELEMETRY_URL=$(TELEMETRY_URL)
endif
ifneq ($(INGEST_TOKEN),)
DEFINE += --dart-define=INGEST_TOKEN=$(INGEST_TOKEN)
endif

.PHONY: testbuild ci engines

# The engine binaries first: every tier loads one (jniLibs for Android,
# frontend/linux for the desktop bundle, frontend/web for the browser),
# and the ticket's core complaint was artifacts older than engine.go.
engines:
	# Recursive and CMake-driven engine builds must not re-read jj's moving
	# working-copy commit ID: an unrelated edit during a long build would
	# otherwise mix engine and Flutter stamps. The backend's STAMP ?=
	# deliberately accepts this pin; HYFAE_BUILD_STAMP forwards it through
	# the Linux Flutter/CMake build as well.
	$(MAKE) -C backend all STAMP=$(STAMP)
	$(MAKE) -C backend android STAMP=$(STAMP)
	$(MAKE) -C backend wasm STAMP=$(STAMP)

testbuild: engines
	@echo "==> building all tiers as $(STAMP)"
	# --split-per-abi with an explicit target list: one APK per ABI for the
	# two native libraries backend/Makefile cross-compiles. Selecting the
	# targets here, rather than through ndk.abiFilters, avoids Gradle's
	# conflicting-filter error and excludes the unsupported armeabi-v7a APK.
	cd frontend && flutter build apk --release --split-per-abi --target-platform android-arm64,android-x64 $(DEFINE)
	cd frontend && HYFAE_BUILD_STAMP=$(STAMP) flutter build linux --release $(DEFINE)
	cd frontend && flutter build web --wasm $(DEFINE)
	mkdir -p $(OUT)
	cp frontend/build/app/outputs/flutter-apk/app-arm64-v8a-release.apk \
	   $(OUT)/hyfae-$(STAMP)-android-arm64-v8a.apk
	cp frontend/build/app/outputs/flutter-apk/app-x86_64-release.apk \
	   $(OUT)/hyfae-$(STAMP)-android-x86_64.apk
	cp -r frontend/build/linux/x64/release/bundle \
	   $(OUT)/hyfae-$(STAMP)-linux
	# The web bundle: everything the browser loads, including the freshly
	# built hyfae.wasm + wasm_exec.js that `make -C backend wasm` copied
	# into web/ and flutter build then carried into build/web.
	cp -r frontend/build/web $(OUT)/hyfae-$(STAMP)-web
	sh tool/write_assetlinks.sh \
	   $(OUT)/hyfae-$(STAMP)-android-arm64-v8a.apk \
	   $(OUT)/hyfae-$(STAMP)-web
	echo $(STAMP) > $(OUT)/STAMP.txt
	sh tool/verify_stamp.sh $(STAMP) \
	   $(OUT)/hyfae-$(STAMP)-android-arm64-v8a.apk \
	   $(OUT)/hyfae-$(STAMP)-android-x86_64.apk \
	   $(OUT)/hyfae-$(STAMP)-linux \
	   $(OUT)/hyfae-$(STAMP)-web/main.dart.wasm
	@echo "==> artifacts in $(OUT)"

# The local gate: everything a hosted CI job would run, as one command,
# runnable before `make testbuild`. Whether this ALSO becomes a hosted
# workflow file is the owner's open call (flagged, not guessed, in the
# ticket); the checks below are the agreed content either way.
ci:
	# -tags sqlite_fts5: the repository store requires the FTS5 module,
	# which modernc's pure-Go driver builds only under that build tag —
	# the very flag the store's own failure message points at. -p 1:
	# the sqlite suites share temp-state and race under parallel package
	# execution. -timeout 30m is per package: hyfsim's serial real-engine
	# scenarios exceed go test's default 10m even when they make progress.
	cd backend && go build ./... && go vet ./... && go test -tags sqlite_fts5 -p 1 -timeout 30m ./...
	# Browser-tier gates: the js build constraints must keep compiling
	# (vet catches dead code the linker would drop), and the packages
	# whose js twins ARE the browser contract run under the wasm
	# runtime itself (Node via wasm_exec_node.js - see backend
	# Makefile's wasmtest comment for why -c + node, not go test).
	cd backend && GOOS=js GOARCH=wasm go vet -tags nop2p ./pkg/blobfile ./pkg/rtc ./pkg/v3/modules/media ./cmd/hyfae_ffi
	cd backend && GOOS=js GOARCH=wasm go build -tags nop2p ./cmd/hyfae_ffi
	$(MAKE) -C backend wasmtest
	# --no-fatal-infos: analyzer INFO findings are non-fatal. Errors and
	# warnings stay fatal without the flag.
	cd frontend && flutter analyze lib test integration_test --no-fatal-infos && flutter test
