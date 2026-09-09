# FFI-only integration, no network sockets

The Go backend is compiled as a native library (C-shared) and linked directly into the Flutter frontend via FFI, communicating over an in-process JSON message bus — no HTTP/gRPC sockets between frontend and backend. This avoids exposing a local network port on-device and the serialization/process overhead of socket-based IPC for something that's always co-located; the trade-off is that backend and frontend must ship together rather than run as independently deployable services.
