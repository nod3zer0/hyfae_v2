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

.PHONY: testbuild ci engines

# The engine binaries first: every tier loads one (jniLibs for Android,
# frontend/linux for the desktop bundle, frontend/web for the browser),
# and the ticket's core complaint was artifacts older than engine.go.
engines:
	$(MAKE) -C backend all
	$(MAKE) -C backend android
	$(MAKE) -C backend wasm

testbuild: engines
	@echo "==> building all tiers as $(STAMP)"
	# --split-per-abi: one APK per ABI instead of one APK carrying both
	# native libs (build.gradle.kts's abiFilters caps this at the two
	# ABIs backend/Makefile actually cross-compiles for, arm64-v8a and
	# x86_64 — no armeabi-v7a split is produced, since one would ship
	# with no native library inside it).
	cd frontend && flutter build apk --release --split-per-abi $(DEFINE)
	cd frontend && flutter build linux --release $(DEFINE)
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
	# execution.
	cd backend && go build ./... && go vet ./... && go test -tags sqlite_fts5 -p 1 ./...
	# Browser-tier gates: the js build constraints must keep compiling
	# (vet catches dead code the linker would drop), and the packages
	# whose js twins ARE the browser contract run under the wasm
	# runtime itself (Node via wasm_exec_node.js - see backend
	# Makefile's wasmtest comment for why -c + node, not go test).
	cd backend && GOOS=js GOARCH=wasm go vet -tags nop2p ./pkg/blobfile ./pkg/rtc ./pkg/v3/modules/media ./cmd/hyfae_ffi
	cd backend && GOOS=js GOARCH=wasm go build -tags nop2p ./cmd/hyfae_ffi
	$(MAKE) -C backend wasmtest
	# --no-fatal-infos: the tree carries one pre-existing analyzer INFO
	# (library_private_types_in_public_api in hyfae_bindings.dart, the
	# FFI callback typedef - correct FFI shape, not worth breaking the
	# public API over). Errors and warnings stay fatal without the flag.
	cd frontend && flutter analyze lib test integration_test --no-fatal-infos && flutter test
