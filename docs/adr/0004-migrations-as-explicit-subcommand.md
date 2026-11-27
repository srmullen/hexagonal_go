# Migrations run as an explicit subcommand, never at startup

The single binary exposes `serve` and `migrate` subcommands, with `goose` migrations embedded via `embed.FS`. `serve` never migrates. Auto-migrating on startup is convenient but races when multiple replicas boot concurrently and couples deploys to schema changes; running `migrate` as a distinct step (init container, CI job, or by hand) keeps schema changes deliberate.
