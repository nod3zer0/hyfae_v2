# 03: The ingestion subscription must survive connection churn

Type: task
Status: open

The standing event pump (`cmd/hyfae_ffi/engine.go`, `startEventPump`) stands
three raw subscriptions — `conn.Subscribe` at `:815` (kind:1, author-scoped),
`:826` (posts REQ) and `:846` (the ADR 0036 control REQ). A raw
`conn.Subscribe` is bound to that connection: when the socket drops — laptop
lid, network handoff, relay restart — the subscription dies with it and nothing
re-stands it. The only churn-tolerant path in the file is the want-list
subscriber (`network.NewSubscriber`, `:1490`).

Compounding it, `:796` computes `since := time.Now().Add(-time.Minute)`. So on
reconnect the app asks for the last sixty seconds, and everything that landed
during the gap — including DMs — is gone from that node's view until some other
path pulls it. There is no such path yet: the pull side is
`relay-topology/issues/06`, and this ticket deliberately does not pre-empt it.

On the browser tier this is the normal case rather than the exception: a tab
backgrounded for ten minutes, or a mobile browser evicting a socket, currently
means a silently stale feed for the rest of the session.

## Do

- Move the pump's three subs onto the churn-tolerant subscriber (the same
  `network.NewSubscriber` the want-list uses), so a dropped socket re-stands
  the subscription on the replacement connection instead of going quiet.
- Persist a per-stream watermark (last event time actually delivered, per
  subscription) and use it as `Since` on the next stand, so the reconnect
  window is "since I last saw something" rather than "since one minute ago".
  Cap the catch-up (a tab closed for a week must not replay a month on the next
  open) and say where the cap lands.
- State the residual in the pump's `Known limitations` comment (`:750-757`):
  a gap wider than the cap is a pull-path problem, and name ticket 06.

## Tests

- A scripted two-hub test: stand the pump, kill the connection, publish,
  reconnect, and assert the event arrives (it does not today).
- A watermark test: an event delivered at T moves the next stand's `Since` to
  T, and the catch-up cap is honoured.
