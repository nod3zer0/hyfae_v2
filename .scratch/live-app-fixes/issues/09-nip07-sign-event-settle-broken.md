# 09: NIP-07 extension signing broken end-to-end (post create + rating)

Status: landed 2026-11-02 (closeout below)
Blocked by: none
Reported: 2026-11-01 live wasm session:
`rating: sign: extension identity: unmarshal signed event: invalid
character '<' looking for beginning of value`; the user also reports
post create failing the same way (same Sign path).

## Root cause (read from code, 2026-11-01; signing can never have worked)

Three defects in the worker<->Go settle protocol, all in
`extension_signer_js.go` + `hyfae_bridge.js`:

1. **The bridge resolves with the wrong shape.** The Go far-end
   (`nip07Request`) expects the Promise to resolve with a two-element
   `[ok, value]` array:

   ```js
   // settleRequest currently does:
   resolveFn.Invoke(args[1], args[2]); // resolve(ok, value)
   ```

   A native JS Promise resolver keeps ONLY its first argument, so the
   Promise settles with the bare boolean `ok` and the extension's answer
   (the signed event JSON) is DROPPED. The Go side then builds
   `[true, argString(resolved)]` where the second element is `"true"`/
   `"false"` — never the event. Any production signEvent therefore ends
   in the Unmarshal branch, which is the error the user saw (the first
   byte of the string the Go side actually received decided which
   misery it named — this time it read '<', another run may read
   't'-for-true differently). Observed-message hypothesis verified
   against the JS spec, but the cable deserves the better error below
   either way.
2. **`postNip07Error` is undefined.** The missing-`window.nostr`
   branch calls a helper that never got written — the rejection then
   throws inside the handler, the round trip never settles, and the
   signing goroutine hangs past every op timeout instead of failing
   loud (the bridge comment promises "rejects loudly"; the code does
   not deliver).
3. **The error string names nothing.** On unmarshal failure the Go side
   carries zero bytes of what it received. One prefix in the message
   turns the next report from "invalid character '<'" into the actual
   answer.

## Fix

- `settleRequest`: resolve with one array `[ok, value]` (constructed
  JS-side from the two args); keep Go's `[ok,value]` contract as the
  named protocol in both files' bridge comments.
- Also settle the REJECT side honestly: reject must fail the Go ask
  (ok=false + message), never resolve-as-false.
- Define `postNip07Error` (it is the missing-window.nostr branch: reply
  `{ok:false, value: message}`).
- Upstream protocol guard: drop the "bridge resolves [ok,value]" pair
  comment duplication — ONE shape, stated once per side.
- The unmarshal error in `Sign` carries a bounded prefix (~120 bytes)
  of the received string — it is an operator diagnostic, not a secret
  (a signed event carries no secret material; the private key never
  leaves the extension either way).

## Tests

- Unit (Go, js build tag): a fake `hyfaeNip07Bridge` whose request
  resolves with `[true, eventJSON]` unmarshal-round-trips into the
  event; `[false, reason]` returns an error naming the reason; a
  malformed resolve (bare boolean, the old shape) surfaces in the
  error string with its prefix, so THIS bug's name is itself guarded.
- JS-side: the bridge's `settleRequest` resolves with exactly one
  argument (array of two) — covered where bridge JS has any coverage;
  at minimum a shape assertion in the ticket's test file for the reply
  construction.

## Closeout (landed 2026-11-02)

All three defects fixed, plus the open test-bed question answered:

- **settleRequest** (`extension_signer_js.go`) now assembles the
  `[ok, value]` array in JS before invoking the Promise resolver (the
  multi-arg Invoke silently dropped the value — a Promise resolver
  keeps its first argument, always). A settle arriving short (id but
  no ok/value) fails its own ask loudly with the arity in the message,
  so the worker's half of the contract breaks into an error string,
  never back into a hang.
- **nip07Request** got a real onResolve/onReject pair: resolve passes
  the pair through, reject fails the ask with the rejection's text
  (`errorPair` helper; a stray double-settle is a no-op, defensive).
  `argString` is gone.
- **postNip07Error** (`hyfae_bridge.js`) is defined as the missing-
  window.nostr branch's named reply, `{ok:false, value}` — that
  handler threw on an undefined identifier before, parking every ask.
- **The error names its payload**: unmarshal failure now carries a
  120-byte prefix of what actually crossed. The next "invalid
  character" report explains itself.
- **Comments de-duplicated**: the pair rule is stated once per side —
  the Go file header owns the Promise-resolver semantics, the worker's
  comment states its own message shape and defers the rest.
- **The test bed DID exist after all**: `make wasmtest` (node +
  wasm_exec_node.js, the blobfile/rtc/media enrollment). `./cmd/
  hyfae_ffi` is enrolled with a `-run '^TestExtensionSigner'` filter
  because the rest of that main package's tests are native-only
  (sqlite refuses fs ops under wasm — recorded in the Makefile, not
  discovered per run). Five tests in `extension_signer_js_test.go`:
  round trip through the REAL bridge's settleRequest proving the value
  crosses, reject naming the reason, malformed value naming its
  prefix, malformed arity failing loudly, Encrypt round trip. All
  green; `node --check` on both JS files green; the native package
  suite green.
- **Honest residue**: the observed `invalid character '<'` is still
  not fully explained by the dropped-value reading (that one pins the
  string to "true", whose first byte is 't'). The pair-protocol bug is
  fixed-proof; whatever produced '<' will now self-report via the
  payload-prefix error on the next repro. That gap stands recorded
  here rather than smoothed over.

## Out of scope

- Whether ANY wasm bridge unit test infrastructure exists (likely none,
  per ticket 02's verified-against-README note) — if the wasm test bed
  costs more than the fix, the protocol-shape guard lives in code
  review plus the better error message, and that trade stands recorded
  here so the next session knows it consciously shipped untested JS glue.
