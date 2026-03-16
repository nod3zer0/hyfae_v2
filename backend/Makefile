.PHONY: build clean

build:
	go build -buildmode=c-shared -o libhyfae.so ./cmd/hyfae_ffi

clean:
	rm -f libhyfae.so libhyfae.h
