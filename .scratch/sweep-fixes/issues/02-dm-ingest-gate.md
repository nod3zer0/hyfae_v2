# Ticket 02 - DM ingest emission gate (security M1)

Owner decision: social-signal gate - unknown-trust senders bounded by
EmissionBudgetSocialSignal (20/hour), re-cut for the dm module. Muted
senders stay blocked first (existing ErrMutedAuthor path).

- dm.go giftwrap Handle: gateIngest before dms.Save

Status: implemented - DM.gateIngest wired in the giftwrap Handle;
tests in dm_internal_test.go.
