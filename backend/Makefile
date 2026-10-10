.PHONY: all build clean copy android android-arm64 android-x86_64 android-copy wasm testbench docs resetdb model model-frontend

# Points at the NDK this machine actually has installed (see
# ~/Android/Sdk/ndk/); override with NDK_ROOT=... if yours differs.
NDK_ROOT ?= $(HOME)/Android/Sdk/ndk/27.0.12077973
NDK_TOOLCHAIN = $(NDK_ROOT)/toolchains/llvm/prebuilt/linux-x86_64
ANDROID_API ?= 30
JNILIBS = ../frontend/android/app/src/main/jniLibs

# === Linux (desktop) ===

all: build copy

build:
	go build -buildmode=c-shared -o libhyfae.so ./cmd/hyfae_ffi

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
	go build -ldflags "-checklinkname=0" -buildmode=c-shared -o build/android/arm64-v8a/libhyfae.so ./cmd/hyfae_ffi

android-x86_64:
	CGO_ENABLED=1 \
	GOOS=android \
	GOARCH=amd64 \
	CC=$(NDK_TOOLCHAIN)/bin/x86_64-linux-android$(ANDROID_API)-clang \
	go build -ldflags "-checklinkname=0" -buildmode=c-shared -o build/android/x86_64/libhyfae.so ./cmd/hyfae_ffi

android-copy:
	mkdir -p $(JNILIBS)/arm64-v8a $(JNILIBS)/x86_64
	cp build/android/arm64-v8a/libhyfae.so $(JNILIBS)/arm64-v8a/libhyfae.so
	cp build/android/x86_64/libhyfae.so $(JNILIBS)/x86_64/libhyfae.so

# === Browser (wasm) ===

# The browser tier's engine binary: the same cmd/hyfae_ffi package,
# built for GOOS=js with the nop2p tag (the announcing swarm stub) and
# the ncruces+OPFS SQLite driver (driver_js.go). Delivered next to the
# Flutter web build's other assets; wasm_exec.js is Go's own JS
# runtime shim, copied from the toolchain so the versions always match.
wasm:
	GOOS=js GOARCH=wasm go build -tags nop2p -trimpath -ldflags "-s -w" \
		-o ../frontend/web/hyfae.wasm ./cmd/hyfae_ffi
	cp $$(go env GOROOT)/lib/wasm/wasm_exec.js ../frontend/web/wasm_exec.js

# === Testbench ===

testbench:
	go build -o testbench-cli ./cmd/testbench

# === Docs ===

docs:
	PUPPETEER_EXECUTABLE_PATH=$$(which google-chrome-stable || which chromium-browser || echo chrome) \
		mmdc -i docs/schema-erd.mmd -o docs/schema-erd.png -b white -w 2048

# Deletes the v3 engine's database (what FfiHyfaeEngine opens under the
# platform documents dir -- ~/Documents on Linux desktop). The identity
# mnemonic is kept, so a reset keeps the same pubkey.
resetdb:
	rm -f $(HOME)/Documents/hyfae_v3.db $(HOME)/Documents/hyfae_v3.db-wal $(HOME)/Documents/hyfae_v3.db-shm
	@echo "Database deleted (~/Documents/hyfae_v3.db). It will be recreated on next run."

clean:
	rm -f libhyfae.so libhyfae.h testbench-cli
	rm -rf build/android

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
