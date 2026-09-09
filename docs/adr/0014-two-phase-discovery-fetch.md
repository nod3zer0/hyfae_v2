# Two-phase discovery/fetch split (NIP-HR)

Content backfill is split into a cheap, uncapped "discovery" phase (which ids does anyone have, answered additively so contributions converge without a responder cap) and a capped "fetch" phase (send me these specific ids; jitter + marker backoff bounds duplicate delivery to ~2 responders). Discovery and fetch have opposite scaling needs — completeness via many small answers vs. bounded transfer via few large ones — conflating them into one request/response would force choosing one goal at the other's expense.
