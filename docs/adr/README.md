# Architecture Decision Records (ADRs)

This directory tracks significant architectural, security, and infrastructure decisions for `playlist-sync`.

## Rules
- Name files `NNNN-short-kebab-title.md` using the next sequential 4-digit number.
- Valid statuses: `Proposed`, `Accepted`, `Superseded by NNNN`, `Deprecated`.
- Do not silently rewrite accepted decisions; add a new ADR that supersedes the old one and update the old ADR's status line.
- Keep each ADR concise: Status, Date, Context, Decision, Consequences.
- Add every new ADR to the index below.

## Index

| ID | Title | Status | Date |
| --- | --- | --- | --- |
| [0001](./0001-free-tier-hosting-and-owner-api-key.md) | Free-Tier Hosting Stack and Temporary Owner API Key | Accepted | 2026-12-27 |
| [0002](./0002-multi-user-authentication.md) | Multi-User Authentication | Proposed | 2026-12-27 |
| [0003](./0003-ytmusic-service-on-render.md) | Host ytmusic-service on Render Alongside Backend | Accepted | 2026-12-29 |
| [0003](./0003-hybrid-ytmusic-integration.md) | Hybrid YouTube Music Integration | Accepted | 2026-12-27 |
