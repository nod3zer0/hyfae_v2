# Core-flow onboarding — practical first-run guide

Status: revised and verified (2026-12-22).

Owner direction:

> Explain what the network is for, how to use its functions, and what is shared,
> without a flat or intrusive introduction. Broaden the default topics and demo
> beyond a narrow mycology/gardening focus.

## Current contract

- App startup always opens the real navigation shell after identity is ready.
  No carousel or preference read blocks the feed.
- A dismissible card appears inside Home on a device whose first-run flag is
  unanswered. It appears on empty and populated feeds, including the demo.
- The card gives concrete activities and topic examples, states the public /
  local / members-only boundary briefly, and offers three complete answers:
  **Choose topics**, **What is shared?**, or **Not now**.
- Choosing topics opens the existing `InterestPickerSheet`; dismissing the
  picker or saving its selection marks the first-run card answered. The card's
  close action uses the same persisted device-local flag. Existing seen flags
  are retained.
- The card and Settings open the same scrollable practical guide. It covers
  reading, posting, comments and two-axis ratings, events, circles and chat,
  viewer-local moderation, and four sharing boundaries: public activity,
  limited audiences, personal/local state, and cached resource serving.
- English and Czech use the existing ARB/generated-localization path. The
  rating sheet includes a concrete Quality/Agreement example and no longer
  implies that Agreement becomes trust evidence. The composer always states
  the selected audience's consequence. Sharing & availability explains that
  serving cached bytes does not change post visibility.
- The starter vocabulary has 33 broad topics, including news, science,
  technology, books, movies, sports, health, parenting, education and local
  interests alongside the existing hobbies. Topic chips scroll while the
  picker's question and Skip/Follow actions remain on screen.
- Demo seed version 4 contains 65 Home rows: 12 original narrative cards, 47
  ordinary social posts, and 6 object posts. New ordinary posts cover books,
  movies, science, parenting, health and local news. Discovery contains six
  stranger posts spanning photography, repair, books, movies, science and
  sports. Discovery-only posts remain excluded from Home. Native and browser
  artifacts are regenerated together.

## Verification

- `flutter test` over the guide, picker, rating, circles, sharing, feed and
  design-doctrine files: 74 tests passed.
- `flutter test` over the remaining affected app-entry and Home caller files:
  60 tests passed.
- `flutter analyze --no-pub`: no issues.
- `go test -tags sqlite_fts5 ./pkg/v3/demoseed/...`: demo and shipped-artifact
  packages passed.
- Filtered Linux renderer runs passed for the practical guide in English and
  Czech (including 280dp), first-run Home, expanded picker, rating education,
  circle/public composers, and Sharing & availability. The generated PNGs were
  inspected for hierarchy, clipping, audience copy and topic breadth.
