# ADR 0003: Host ytmusic-service on Render Alongside Backend

- **Status:** Accepted (amends [ADR 0001](./0001-free-tier-hosting-and-owner-api-key.md))
- **Date:** 2026-12-29

## Context
During setup, Koyeb displayed a "Koyeb is joining Mistral!" holding screen with no dashboard actions available, blocking deployment of `ytmusic-service` there.

## Decision
Deploy `ytmusic-service` as a second free Docker web service on **Render** inside the same [render.yaml](../../render.yaml) Blueprint as `backend`, keeping `YTMUSIC_INTERNAL_KEY` (`X-Internal-Key`) protection enabled on the public `*.onrender.com` URL.

## Consequences
- One fewer hosting account and one-click Blueprint deploy for both services.
- Both services share Render's 750 active instance hours/month workspace pool. Because both spin down after 15 minutes of inactivity and sleeping services do not consume hours, occasional daily usage stays well below 750 hours/month.
- If usage grows enough to approach 750 active hours/month, move `ytmusic-service` to another free host (e.g., Back4App Containers or Railway free trial/credit) or upgrade.
