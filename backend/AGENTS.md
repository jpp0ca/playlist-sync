# backend AGENTS.md

## Stack & Layout
Go 1.25+, Gin, PostgreSQL (`jackc/pgx/v5`), `zmb3/spotify/v2`, `swaggo/gin-swagger`.

- `cmd/api/main.go` - Entry point: loads config, initializes AES cipher, runs DB migrations, starts Gin server.
- `internal/config/` - Env-based config (optional `.env` fallback).
- `internal/crypto/` - AES-256-GCM encryption/decryption for platform credentials.
- `internal/db/` - `pgxpool` setup, embedded SQL migrations (`migrations/*.sql`), and repository queries (`store.go`).
- `internal/models/` - Platform-agnostic domain models and HTTP DTOs.
- `internal/providers/` - `MusicProvider` interface plus `spotify.go` and `youtube.go` (`YouTubeOAuth` + `HybridYTMusicProvider` combining YouTube Data API v3 with unauthenticated `ytmusic-service` search).
- `internal/services/` - `matcher.go` (confidence scoring), `diff.go` (pure snapshot diffing), `sync.go` (preview/apply orchestration).
- `internal/routers/` - Gin route handlers with Swaggo annotations.
- `docs/` - Generated Swagger files (regenerate after route/DTO changes).

## Rules
- Every Gin handler error branch must `return` immediately after writing the response.
- All endpoints must carry Swaggo godoc comments. Regenerate docs with:
  ```sh
  swag init -g internal/routers/routers.go --parseDependency --parseInternal -o docs
  ```
- Keep `internal/services/diff.go` and `internal/services/matcher.go` pure (no DB/network calls) so they remain easy to unit test.
- Never bypass `internal/crypto` when persisting or reading `platform_credentials`.
- Add new music services by implementing `providers.MusicProvider`.

## Verification
```sh
go test ./... && go build ./cmd/api
```
