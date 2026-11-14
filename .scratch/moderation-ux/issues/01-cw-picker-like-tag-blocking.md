# 01: CW picker shaped like tag blocking

Type: task

Status: open — needs the grilling round's answers.

## Problem

The CW affordance in the moderation sheet reuses the generic
custom-value / reason fields — the owner rejected that. The desired
shape is the tag-blocking sheet's: a picker that lists the CW
categories this node has already loaded (labels seen on held content),
plus an "add new one" input for a custom category.

## Rules

- **No reason-field reuse**: the category comes from the picker or the
  add-new input, never from the prose reason.
- **No spaces in the category**: the add-new input normalizes to the
  wire's `cw-<category>` shape (trim, lowercase, spaces → dashes —
  the same normalization cwSettings.set applies, so the viewer's
  blur-selection category always matches).
- The starter set (violence, gore, sexual) renders when nothing has
  been seen yet — the honest cold state, never an empty picker.
- Selection state: one category per CW flag (a second warning is a
  second flag submission, the existing one-value-per-flag rule).
