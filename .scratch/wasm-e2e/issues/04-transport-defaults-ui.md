# 04 — Flow: transport settings show resolved defaults; off round-trips

Status: resolved (resolved — defaults/off round-trip asserted through the ops the screen drives)
Blocked by: 01

## The ticket

The e2e pin for the transport-defaults change (2026-12-06). The
settings screen must show what the engine actually applies, and the
off sentinel must round-trip through the real UI and OPFS:

1. open media transport settings on a FRESH account (empty settings
   table): the Blossom field shows `https://cdn.hzrd149.com`, the TURN
   field shows the four metered.ca URLs — the resolved defaults, not
   blanks;
2. set Blossom to `off`, save; the red "Mirror is off" line appears;
3. reload, reopen the screen: still `off` (persisted);
4. clear the field, save; the field shows the default again.

## Acceptance

All four steps green; the field values asserted through the page
(text fields' value, the off line's presence), never through app
state.

## Notes

- Step 1's fresh-account shape is what transportConfigured's
  default-resolve serves; the wasmtest covers the op half, this
  covers the screen half.
- If the screen's field ids need stable keys for the driver, add
  `Key('media_transport_blossom_field')` etc. — screen-local,
  doctrine-clean (not a redesign).
