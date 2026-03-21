.PHONY: all build clean copy

all: build copy

build:
	go build -buildmode=c-shared -o libhyfae.so ./cmd/hyfae_ffi

copy: build
	mkdir -p ../frontend/linux
	cp libhyfae.so ../frontend/linux/libhyfae.so

clean:
	rm -f libhyfae.so libhyfae.h
