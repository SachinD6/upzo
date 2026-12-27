# Contributing to Upzo

Thanks for helping improve Upzo. Issues and pull requests are welcome.

## Development setup

Requirements:

- Go 1.26 or newer
- Node.js 24 and pnpm
- Docker with Compose for the full stack

Start the local stack:

```bash
docker compose up --build -d
```

Run backend checks:

```bash
go vet ./...
go test -race ./...
```

Run web checks:

```bash
pnpm --dir apps/web install
pnpm --dir apps/web exec tsc --noEmit
pnpm --dir apps/web lint
pnpm --dir apps/web build
```

## Making changes

- Keep changes focused. One bug fix or feature per pull request.
- Add or update tests when behavior changes.
- Update `README.md`, `docs/API_CONTRACT.md`, or `docs/ARCHITECTURE.md` when commands, endpoints, schemas, or architecture change.
- Run `docker compose config -q` and `docker compose -f docker-compose.scale.yml config -q` after editing Compose files.
- Do not commit secrets, `.env` files, database dumps, or personal domains and tokens.

## Pull requests

Describe what changed, why it changed, and how you tested it. Include screenshots for visible UI changes and note any migrations or breaking API changes.

By contributing, you agree that your contributions are licensed under the Apache License 2.0.
