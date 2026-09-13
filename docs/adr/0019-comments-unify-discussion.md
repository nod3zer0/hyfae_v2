# Comments unify all discussion; no third product tier

There is no separate "refinement" surface. What the original three-tier model called refinement is comments-on-any-object, and `pkg/comment` (NIP-22, kind 1111) already implements exactly that primitive, attachable to any event kind. Comments carry no required structure at write time (no stance tag, no source field) — structure lives in escalation, not the comment schema, since forcing structure on every reply would reintroduce the "courtroom" friction the product explicitly avoids for casual replies.

All reply/discussion mechanisms unify onto `pkg/comment`, including today's bespoke twitter NIP-10 reply path, which is superseded rather than ported. `post_tag`/`trust_evaluation` extend to address comments as well as posts, since a comment is now a first-class tag-credit target like any other content (ADR 0008).

Escalation — turning a comment thread into a wiki article — remains the always-manual, human-initiated act WoT never performs automatically; it hands the author a pre-filled draft from the source thread and does not attempt to structurally preserve which comments were for or against, since recovering that structure after the fact would require solving sentiment classification for something deliberately not captured at write time.
