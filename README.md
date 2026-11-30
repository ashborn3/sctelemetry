# sctelemetry

Go library and CLI (`sctel`) for Star Citizen's local game telemetry gRPC API
(`sc.game.telemetry.v1`). Unofficial; not affiliated with Cloud Imperium Games.

## Schema

The game's protobuf schema is bundled in [`schema/snapshots/`](schema/snapshots/),
one directory per game build, so the library works straight after cloning.
To extract a fresh schema from your own install instead:

    go run ./cmd/sctel schema dump          # finds installs, writes schema-out/<channel>/
    go run ./cmd/sctel schema list          # bundled snapshots
    go run ./cmd/sctel schema decode FILE.binpb

## Branches

`main` tracks LIVE. Each other channel has its own branch (`ptu`, later `eptu`,
`hotfix`, ...). When a channel's build goes live, merge its branch into `main`.
