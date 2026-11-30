# Bundled schema snapshots

One directory per game build, named by the exe FileVersion (e.g. `4.10.201.48085`).
Each holds `descriptors.binpb` (source of truth), `descriptors.json` (lossless JSON),
`schema.json` (condensed), `schema.proto.txt` and `meta.json` (build, branch, channel,
schema hash, extraction date). Files are embedded into the `schema` package.

Extracted from CIG's `StarCitizen.exe`; sctelemetry is unofficial and not affiliated
with Cloud Imperium Games.

Each repo branch carries the snapshots for its channel: `main` = LIVE, `ptu` = PTU.
When a PTU build goes live, merge `ptu` into `main`; the new snapshot comes with it.

Add or refresh a snapshot (maintainers):

    go run ./cmd/sctel schema dump -exe /path/to/StarCitizen.exe -snapshot
