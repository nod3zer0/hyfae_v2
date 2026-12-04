# 02 — Settings ops + FFI propagation

`net.dataSaver.get/set`, `net.hostState` condition push, usage checkpointing, and the composition root's `applyResourcePolicy` re-pacing the live components. Includes the diagnostic exposure in the snapshot.

Acceptance: a mid-run policy change re-paces within one sweep interval; usage survives a restart.
