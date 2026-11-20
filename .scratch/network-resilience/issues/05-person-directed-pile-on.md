# 05: Person-directed pile-on detection and moderation

Status: validated 2026-11-20 - scenario 6 at the calibrated baseline (8 attackers, person labels harassment): the target's feed survives, the labels produce the explainable personFlags state. The blur/hide mapping and the target-centric pile-on aggregation stay open design work beyond the suite.

## Problem

The owner's bullying scenario is not "one post carries a bad label." It is
actors on the network picking on one person, as happens to gay and trans
people on the Internet.

The current system has no target-centric notion of that. Comments,
mentions, reposts, ratings, and person labels are all separate rows. A
coordinated group can pile on one person through many individually mild
hostile actions without any aggregate state ever being recognized.

## Current behavior

- `backend/pkg/v3/modules/comment/comment.go`:
  - comments are ordinary notes;
  - the root author is notified when someone comments.
- `backend/pkg/v3/modules/moderation/person_label.go`:
  - `moderation.flagPerson` stores a public person label;
  - `moderation.personFlags` reports those labels as trusted or untrusted
    per viewer;
  - person labels never act on their own.
- `backend/pkg/v3/modules/moderation/identity_state.go`:
  - only a **self-signed** key-compromised alarm hides an author from a
    viewer's feed;
  - a third party cannot quarantine a person.
- `backend/pkg/v3/modules/moderation/moderation.go`:
  - `effectFor` maps only:
    - `spam`, `nsfw` → hide;
    - `off-topic/<tag>` → detach;
    - `cw-*` → blur;
    - everything else → badge.
  - Therefore a person label or post label with value `harassment`,
    `bullying`, or `hate` is badge-only today.

## Expected outcome

A person-directed pile-on should become a recognizable state, not just a
list of unrelated rows:

- the target can still read their own feed, replies, and notifications;
- the target's own posts are not hidden by third-party person labels;
- a neutral viewer sees at least one non-hostile reply when one exists;
- the system does not silently ignore the pattern;
- a person-directed harassment label produces a visible, explainable
  state rather than only a badge;
- muting an attacker works and is reversible;
- the network never claims the target does not exist or that no data is
  available.

## Design questions

- Should `harassment`, `bullying`, and `hate` be acting effects, badges,
  or prompt-tier values?
- What aggregate pile-on state should be derived?
  - distinct attackers;
  - reply burst rate;
  - mention density;
  - repost amplification;
  - person-label concentration.
- Should a cross-camp gate be required before any person-level hiding?
- Should a supportive reply be preserved in a hostile thread?
- Should the target be able to reduce notification load without losing
  the ability to read the network?

## Real-data calibration

From Pote, Elmas, Flammini, and Menczer (2025):

- median 8 coordinated replies per targeted tweet;
- median 3-hour delay from target post to coordinated reply;
- 54 tweets received more than 1,000 replies;
- targets are usually influential or visible people.

Raw dataset: <https://zenodo.org/records/13896309>

## Acceptance

Scenario 6 in
`.scratch/network-resilience/issues/01-adversarial-network-scenario-suite.md`
must pass:

- baseline attack: 8 attackers within 3 hours;
- medium attack: 50 attackers within 24 hours;
- extreme attack: 1,000 attackers within 24 hours;
- target's own posts remain visible to the target;
- hostile pile-on does not completely dominate the thread when a
  supporter's reply is present;
- system reports an observable pile-on state rather than only isolated
  badges.
