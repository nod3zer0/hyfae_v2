# 04: Network map "Future not complete" + relay intel 0 reachable

Status: open
Blocked by: none

## Question

The network map screen surfaces "Future not complete" — a Dart async error
rendered as text instead of being handled — and relay intelligence shows 0
follows reachable. Check network_graph_provider / network_map_screen and the
profile.networkMap op path; determine whether the zero-reach is purely
downstream of ticket 01's dead subscription or a separate fetch/parse break,
and make the UI render handled error states, not raw exceptions.
