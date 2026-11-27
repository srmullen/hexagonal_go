# Taskfile is the menu, Dagger owns the pipeline

The Taskfile lists every action available in the repo. Inner-loop targets (`generate`, `run`, `db:up`/`db:down`, `migrate`, `test:unit`) run commands directly; CI-shaped targets (`lint`, `generate:check`, `test`, `build`, `publish`) are one-line delegations to `dagger call`, and CI itself runs `task ci`. Pipeline logic lives only in the Dagger (Go SDK) module so nothing can drift between local and CI, while the Taskfile gives one discoverable entry point. Don't move pipeline logic into the Taskfile or bypass it from the GitHub Actions workflow.

Because the example domain's central concept is a Task, runner entries are always called "Taskfile targets" in docs.
