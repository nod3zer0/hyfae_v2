# 08: Content rating and person-trust

**What to build:** Rating a post on two independent axes — agreement (do I agree with this) and quality (how well-made is this, independent of agreement) — and deriving a person's per-tag trust from the ratings their content receives. A person's trust in a tag is not set only by aggregation: a user can also directly override their trust in someone for a given tag (needed so a new, unrated person isn't invisible). Rating a post that carries multiple tags credits the author in every one of those tags — there's no mechanical splitting of credit across tags, and no relay-level enforcement against tag-spam; correction of a wrongly-applied tag happens socially (a trusted member of a tag can dispute the tag, and wrongly disputing one costs the disputer trust in that tag).

Trust is strictly per-tag. There is no single global reputation number for a person.

**Blocked by:** 07

**Status:** ready-for-agent

- [ ] A post can be rated on agreement (signed: agree/disagree) and quality (unsigned: how well-made) independently.
- [ ] Rating a post updates the author's derived per-tag trust for every tag the post carries.
- [ ] A user can directly set their trust in another person for a specific tag, overriding whatever the derived aggregate would otherwise be.
- [ ] A person's trust value differs by tag — there is no single number representing their trust "overall."
- [ ] A trusted member of a tag can dispute an irrelevant tag on a post; if the dispute is later shown to be wrong, the disputer's own trust in that tag decreases.
