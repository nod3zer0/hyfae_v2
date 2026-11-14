# 02: Flag vocabulary cleanup — the "weird" author options

Type: task

Status: open

## Problem

The report sheet's starter vocabulary mixes per-post quality judgments
(missing-source, outdated, well-sourced, good-faith) into the flag
list. The owner reads them as weird: they are rating-axis vocabulary
(the compass: quality/agreement; the wiki's well-sourced axis), not
report reasons, and their presence makes the report flow read like a
rating form.

## Direction

- Remove missing-source, outdated, well-sourced, good-faith from the
  moderation sheet's starter list. They remain valid values on the
  wire (the vocabulary is open) and remain available through the
  wiki/check surfaces where they have real semantics — this is a UI
  grouping fix, not a vocabulary ban.
- The starter list becomes the actual report taxonomy: spam, illegal,
  harassment (person), nsfw, the CW set, off-topic. Where each lands
  is [01-cw-picker]'s and the person/post target splits' business.
- Verify nothing (frontend tests, l10n) depends on the removed
  options appearing in the sheet.
