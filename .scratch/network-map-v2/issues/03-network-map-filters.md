# 03: Network map filters — agreement, trust, tags

Status: open

Blocked by: 02

## Problem

The user's ask, verbatim: "I would like to add some filter options
(aggredment, trust, tags, etc...) when you open it whole." The
unfiltered graph (ticket 02) shows everything at once; with a real
network the hairball needs slicing — Obsidian's graph filters are
the reference.

## What exists (verified 2026-10-11)

- Ticket 02's model: `NetworkGraphPerson.trust` (overall 0..1 or
  absent), `.trustTags` (per-tag map), `.agreement` (avg of self's
  own agreement ratings, absent when never rated),
  `.followed`/`.follower`/`.friend`.
- The filter-sheet precedent: `FeedFilterSheet` (bottom sheet,
  controller-owned state, live-apply through providers) and the
  i18n ticket 09 `LanguagePickerSection` promotion (one widget,
  two hosts). Filter state shape: a dedicated controller/notifier,
  not ad-hoc setState.
- ICU plurals + the l10n guard for any new copy.

## Approach

1. **Filter state**: `networkMapFilterProvider` (Notifier holding
   a `NetworkMapFilter` value object): min trust slider (0..1,
   absent-trust people included/excluded toggle — an absent trust
   is not a zero trust; the toggle decides, default excluded),
   min/max agreement slider (-1..+1, same absent-toggle), tag
   multi-select (chips from the union of trustTags across loaded
   people — the tag set comes from the data itself, the
   friendTrustOf precedent), relationship toggles (followed only /
   follower only / friends only). All optional, all default-off:
   the unfiltered view is the zero state.
2. **Filtering is view-level, not refetch**: the provider filters
   the loaded graph in a derived provider
   (`filteredGraphProvider` = graph x filter), no engine call.
   Relay nodes whose user set empties under the filter drop out
   (a relay nobody shown uses is noise); relays stay when the
   filter is a person-only axis. Relay-kind toggles (show inbox /
   outbox / both) live in the same sheet.
3. **The sheet**: filter icon button in the map's AppBar opens a
   bottom sheet (the FeedFilterSheet interaction shape):
   - Trust: slider + absent-toggle;
   - Agreement: range slider + absent-toggle;
   - Tags: wrap of chips (multi-select, the LanguagePickerSection
     chip visual), plus an "any/all" match toggle if the tag-set
     intersection semantics matter — decide at implementation;
     any-of is the Obsidian default and probably enough;
   - Relationship: three switches;
   - Relay kinds: three switches;
   - Live count ("showing X of Y people", ICU plural) — a filter
     that hides everything must say so.
4. **Strings** (EN+CS, `@` metadata): networkMapFilterTooltip,
   networkMapFilterTrust (label + slider semantics),
   networkMapFilterAgreement, networkMapFilterTags,
   networkMapFilterRelationship* (followed/follower/friends),
   networkMapFilterRelayKinds*, networkMapFilterUntrusted
   (the absent-trust toggle), networkMapFilterUnrated,
   networkMapShowingCount (ICU plural, {shown} {total} — no
   apostrophes), networkMapTagAny/All if the any/all toggle lands.
5. **Tests**:
   - filter provider: each axis filters the model correctly
     (trust threshold, agreement range, absent toggles, tag
     any-of, relationship switches, relay-kind pass-through, relay
     dropout when its users empty out);
   - the sheet on the localized harness: state round-trips
     (open -> change -> apply -> the visible node set changes);
   - the showing-count plural renders for 0/1/5 (cs one/few/other
     forms, the plural-categories test precedent);
   - empty-result state: honest copy, not a blank canvas.

## Acceptance

- Filter sheet opens from the map; agreement / trust / tag /
  relationship / relay-kind filters all slice the live graph with
  a visible count; unfiltered is the default zero state.
- Full frontend suite green; analyze at the 10-info baseline.

## Comments

(none yet)
