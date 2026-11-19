# Ticket 06 - Signature verification at the engine seam (security M6)

DeliverEvent trusts the transport to have verified.

Status: implemented - Engine.DeliverWireEvent (CheckID + CheckSignature)
adopted by all three production wire seams (event pump, backfill boot,
DispatchSink); DeliverEvent's doc comment states the contract for
engine-internal dispatch; test TestEngine_DeliverWireEventRejectsUnverified.
