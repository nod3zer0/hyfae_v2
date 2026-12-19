# 04: Static blob export and manifest

Status: resolved

`hyfaed -export` writes signed raw events, sha256-verified blobs, and a versioned
manifest. Only independently verifiable events are exported. Media is filtered
to family-authored attachments for re-mirroring; export never treats cached
bytes as trusted merely because they are present. `media.outbox.enqueue` starts
or resumes held-blob mirroring without identity rewrites and deduplicates
pending/uploaded rows.
