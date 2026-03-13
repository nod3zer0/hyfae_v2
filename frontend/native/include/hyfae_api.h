#ifndef HYFAE_API_H
#define HYFAE_API_H

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

// ABI versioning to prevent Flutter/Go mismatch.
#define HYFAE_ABI_VERSION 1

// Initializes the Go runtime and modules.
// Returns 0 on success, non-zero on failure.
int32_t hy_init(const char* app_name);

// Sends one JSON request envelope.
// Envelope shape (example):
// {
//   "requestId": 1,
//   "module": "stories",
//   "operation": "feed.refresh",
//   "type": "command",
//   "payload": {...}
// }
// Returns 0 on accepted, non-zero on error.
int32_t hy_send_json(const char* request_json);

// Polls next event JSON from internal queue.
// Returns NULL when queue is empty.
// Caller must release returned memory with hy_free_string.
char* hy_poll_event_json(void);

// Releases memory returned by hy_poll_event_json.
void hy_free_string(char* value);

// Graceful shutdown.
void hy_shutdown(void);

#ifdef __cplusplus
}
#endif

#endif
