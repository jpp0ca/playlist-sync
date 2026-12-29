# frontend AGENTS.md

## Stack & Layout
React 18, Vite, TypeScript, Tailwind CSS, `react-router-dom`.

- `src/api/client.ts` - Typed REST client reading `VITE_API_URL` (default `http://localhost:8080`).
- `src/api/types.ts` - Shared TypeScript types mirroring backend Swagger DTOs.
- `src/pages/DashboardPage.tsx` - Browse Spotify & YT Music playlists, link pairs, mirror public playlists, toggle link settings (`direction`, `deletion_mode`, `keep_updating`), trigger preview sync.
- `src/pages/SyncPreviewPage.tsx` - Review additions, removals, conflicts (only flagged on true conflicts), unmatched/low-confidence tracks, pick manual matches, apply sync.
- `src/pages/HistoryPage.tsx` - Inspect past sync runs and summaries.
- `src/pages/SettingsPage.tsx` - Connect Spotify OAuth2 and YouTube Music (Google OAuth2).

## Rules
- Keep API calls centralized in `src/api/client.ts`.
- Keep TypeScript types in sync with `backend/docs/swagger.yaml`.
- Do not use emojis in UI copy.
- Keep UI copy minimal and self-evident: avoid eyebrow labels, instructional helper text, redundant counts beside lists, or wordy navigation copy (prefer icon actions like a back arrow, compact status indicators, and clear visual hierarchy over prose).
- Respect both Light and Dark themes using the CSS variables in `src/index.css` (default theme: `system`).

## Verification
```sh
npm run build
```
