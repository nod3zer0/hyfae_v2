1. Rating and Reaction are redundant with trust_evaluation and post_like.

  Rating IS trust_evaluation (tag-scoped, weight, source). Reaction IS post_like (emoji/+). They're already separate tables. But the ERD draws them both hanging off Post, which obscures the actual flow: trust evaluations target a node
  (subject_pub), not a post. The fact that they're also published as Kind 7 reactions on a post is a Nostr transport detail, not a data model relationship.

Acutally the evaluation is per post, its just then also agregated to the authore (per tag)




  2. Relationship }o--|| Tag : "scoped" doesn't exist and probably shouldn't.

  Relationships (follow/friend/blocked/know) are structural graph edges. They're not tag-scoped -- you don't "follow someone for the topic of science." Tag-scoping belongs on trust evaluations (Rating/NodeNodeTag), not on the follow
  graph.

This is users opinion of node per tag. Should it be in diagram shown in some other way?

3. ContextNote and QuotePost are converging but the ERD treats them as unrelated.

  In reality, quote posts are displayed as context notes in the UI. The context_note table exists but isn't feeding into feeds -- only quotes populate AggregatedContext. The ERD should show this convergence, or you need to decide: are
  these two inputs to the same UI concept, or is one replacing the other?

ContextNotes are quote posts here. Basickally I have decided that they are basickally same concept so why dont do it this way. Opinion?

  4. Intent on Post/QuotePost doesn't exist and may not make sense.

  Posts don't have compass coordinates. Only ContextNote has x,y. A post's "intent" is implicit in its content and tags. Adding x,y to every post would require users to position every post on a compass before publishing -- that's UX
  friction for unclear value. It makes sense on ContextNote (deliberate trust signal) but not on regular posts.

Thought it would be usefull to allow users specify how they intended the post (joke, serious, etc...) Compas for this may need to be reworked tho....

  6. NodeNode vs Relationship overlap.

  The ERD has both, but in the DB, relationship already stores node-to-node edges (not just user-to-node). The extended and relay kinds in the actual DB represent discovered graph edges between other nodes. So the ERD's clean
  "Relationship = User-to-Node, NodeNode = Node-to-Node" split doesn't match reality.

  Fix: Either commit to the split (restrict relationship to user-only edges and move discovered graph edges to NodeNode) or merge them. The conceptual split is cleaner -- keep it but acknowledge the migration needed.

The split makes more sense in my opinion