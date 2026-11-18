# 06: Weighted fair serving queue

## Problem

Serving is not explicitly prioritized by observed contribution. Under
constrained uplink, heavy requesters can crowd out contributors.

## Scope

- Add a weighted fair queue for outbound serving.
- Scarcity signal: backlog + uplink utilization + active sessions.
- When capacity is free, serve anyone.
- When scarce, allocate:
  - 70% contributors, including a 10% trusted-peer floor,
  - 20% welcome allowance,
  - 10% best effort.
- Prioritize planes: control > events > blobs.
- Queue score is participation-primary with a trust floor.
- Use 70% 24h / 30% 7d score.
- Use contributor threshold ratio >= 1.25 plus minimum volume.
- Lower priority after repeated junk/unwanted traffic.
- Make the serving budget user-configurable with an adaptive default.
- Keep desktop/browser background behavior normal; reduce mobile background.

## Acceptance

- A synthetic load test shows contributors are served before leeches only when
  scarce.
- All classes still receive service when capacity is free.
- Blob traffic cannot starve control/events.
- User budget changes take effect without restart.
