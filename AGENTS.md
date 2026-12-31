# Repository Guidelines

## General Principles

- Choose the simplest design that meets current requirements. Reuse existing mechanisms before introducing new abstractions.
- Fix a problem in the smallest part of the application that can fully address it. Move logic into shared infrastructure only when it serves a concrete shared responsibility.
- Account for JavBoss's primarily local, single-user usage when evaluating concurrency and caching. Weigh likelihood, impact, and maintenance cost. Protect user files and data against loss, accidental deletion, and incorrect writes.
- Prefer invalidation and refetching when inexpensive. Before adding version tracking or general synchronization mechanisms, explain which concrete problem the existing mechanisms cannot solve.
- Do not modify README files unless the user explicitly requests it.
- Keep generated files and runtime data out of commits unless a release workflow explicitly requires them. Examples include `data/`, `web/dist/`, `scripts/cli/build/`, `release/`, `screenshot/`, `temp/`, and `.gocache/`.

## Project Structure

- **Backend** — `cmd/server` starts the Go server and background jobs. `cmd/javprovider` exercises provider lookups. Keep application logic in the relevant domain under `internal/`, HTTP handlers in `internal/api`, persistence in `internal/db`, and models in `internal/models`.
- **Frontend** — `web/` contains the React application built with Vite, Tailwind, and Zustand.
- **Browser extension** — `browser-extension/` contains the unpacked extension and its tests.
- **Tooling** — `scripts/cli.sh` wraps the Node CLI in `scripts/cli/`. The directories `bin/`, `internal/bin/`, and `modernz/` contain bundled runtime assets.

## Backend Guidelines

### Go and API Design

- Use short, descriptive names for variables, parameters, and receivers in production code and tests. Avoid ambiguous single-letter names such as `m` or `j`.
- Keep package names lowercase and files focused on their package's responsibilities. Run `gofmt -w` on changed Go files and keep imports and module dependencies tidy.
- Pass context as the first argument. Wrap errors with lowercase messages and log through `internal/common/logging`.
- Follow existing REST resource conventions such as `/videos`, `/tags`, and `/directories`. Document query parameters for new endpoints.

### Database Migrations

- Never modify existing migration files. Add a new file under `internal/db/migrations/` for every schema or data migration, including corrections to column order.
- After each migration, verify the actual database schema against the structs and GORM tags in `internal/models`. Check tables, columns, types, nullability, defaults, indexes, unique constraints, foreign keys, and join tables.
- Treat any drift as a migration bug. Correct the new migration or model definitions and verify an exact match before considering the change complete.

## Frontend Guidelines

### Module Boundaries

Paths in this section are relative to `web/`.

- Place business code in `src/features/<domain>/` under its owning domain, even when other domains reuse it. Use `components/`, `hooks/`, and `api.js` for components, hooks, and API helpers. Keep `src/api.js` as a compatibility barrel.
- Reserve `src/shared/ui` and `src/shared/hooks` for domain-independent code. They must not import feature modules, application state, or API clients. Pass business data and callbacks through props or hook arguments.
- Place application layout in `src/app/layout` and route composition in `src/routes`. Do not recreate top-level `src/components` or `src/hooks` directories.
- Keep navigation, history, scroll restoration, and page shortcuts in `src/navigation`. Colocate navigation contexts with their hooks.
- Coordinate data loading in `src/query`. Compose shared state in `src/store.js` and `src/state`.

### Components and Interactions

- Use functional React components in PascalCase and camelCase for hooks and helpers. Prefer colocated Tailwind styles and use `src/index.css` for shared styles.
- Check React, existing component libraries such as MUI, native HTML, and CSS before implementing custom behavior. Prefer configuration and composition over custom event tracking, focus management, timers, or state machines.
- When custom behavior is necessary, explain the gap it fills and preserve built-in accessibility and interactions.
- Keep drafts local to the editing session. Preserve user input across unrelated data refreshes. Close or reset the editor when its target or relevant navigation context changes. Prefer React component identity and lifecycle for local state.

### UI Design and Visual Density

- Use a compact desktop layout.
- Use 16px semibold dialog titles, 13px body and form text, 12px button and secondary text, and 16–18px icons.
- Target 34–36px inputs, 30–32px options and 28–32px buttons for single-line content. Use 8–12px gaps and 16–20px dialog padding.
- Reuse MUI theme defaults and shared controls. Preserve explicit component sizes and match native controls to the theme.
- Check dropdowns and narrow layouts in the browser. Allow text to wrap and preserve keyboard focus and touch targets.

### Server Data and State Ownership

- Normalize only entity fields that require consistency across views. Keep collection membership, ordering, pagination, aggregates, and scope-dependent associations with the queries that own them.
- Propagate shared field changes through the entity layer. Refresh or invalidate affected lists and details when a mutation changes results that field updates alone cannot capture.
- Update only fields for which a response is authoritative. Interpret omissions according to the endpoint's contract and respect the request's query and directory scope.
- Use stable IDs and existing request lifecycle mechanisms to prevent stale responses from overwriting current state.
- Invalidated snapshots may remain visible during a refresh, but must not satisfy a fresh read. Bound cache retention to the useful lifetime of the data.

### Query State and Navigation

- Keep one source of truth for committed queries, separate from drafts and server data. Derive URLs, requests, and filter counts consistently from the committed query.
- User commands atomically commit query state and update history. History navigation restores state without write-back loops.
- Verify navigation consistency and browser API compatibility on plain HTTP LAN deployments.

## Testing and Validation

- Test observable behavior and business rules. Add regression coverage for reproducible bugs and important workflows. Avoid coupling tests to implementation details or building elaborate test infrastructure for speculative edge cases.
- Place table-driven Go tests in nearby `_test.go` files. Prefer integration tests for `internal/db` and `httptest` for handlers.
- Keep frontend tests under `web/tests/`, mirroring source paths and names where practical.
- Run focused checks during development. Before a PR, run the checks for each affected area. For Go commands, set `export GOCACHE="$(pwd)/.gocache"` from the repository root.

| Area | Working directory | Checks |
| --- | --- | --- |
| Backend | Repository root | `go vet ./...`, `go test ./...`, `go build ./cmd/...` |
| Frontend | `web/` | `npm test`, `npm run lint`, `npm run format:check`, `npm run build` |
| CLI | `scripts/cli/` | `npm test`, `npm run build` |
| Browser extension | Repository root | `node --test browser-extension/tests/*.test.js` |

Use `npm run format` in `web/` to apply frontend formatting. For browser tests, check for skipped cases and set `CHROME_BIN` to Chrome for Testing when needed.

See [DEVELOPMENT.md](DEVELOPMENT.md) for setup, local development, and release commands. See [PR checks](.github/workflows/pr-checks.yml) for CI prerequisites and platform-specific checks.
