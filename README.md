# loom-sync

One-way publisher for explicitly approved Obsidian Markdown documents. Loom is downstream; only frontmatter `loom: true` documents are sent.

## Runtime configuration

loom-sync reads configuration from process environment. It does **not** load `.env` files automatically. Copy `.env.example` to `.env`, fill it in, then export its entries into the shell before running:

```sh
cp .env.example .env
# Edit .env, then:
set -a; . ./.env; set +a
```

| Variable | Required for | Meaning |
| --- | --- | --- |
| `OBSIDIAN_VAULT_PATH` | All commands | Absolute path to the local vault. |
| `LOOM_URL` | `push` (including `--dry-run`), `prune --apply`, and remote-aware `status` | Base URL of the Loom instance. |
| `LOOM_ORG` | Same Loom operations | Loom organization/tenant. Use `org` from `GET $LOOM_URL/v1/whoami` when authenticated. |
| `LOOM_NAMESPACE` | Same Loom operations | Target Loom namespace. This is distinct from the organization. |
| `LOOM_API_KEY` | Only when Loom requires authentication | Bearer token. Leave unset for auth-off deployments. |
| `LOOM_VAULT_ID` | Optional | Stable ID embedded in source URIs to distinguish vaults sharing a namespace. Unset preserves legacy URIs. Set before first publish; changing it later changes document identity. |
| `LOOM_SYNC_STATE_DIR` | Optional | Override root directory for state; loom-sync creates a fixed-length hashed scope directory inside it. |

`scan` and `diff` only need `OBSIDIAN_VAULT_PATH`. `status` needs Loom settings when local sync state contains published documents. When multiple vaults publish into one namespace, assign each a distinct, stable `LOOM_VAULT_ID` (for example `work` and `personal`). The ID is optional to preserve existing `obsidian://vault/<path>` URIs when unset. Configure an ID before publishing; changing it later creates new document identities and leaves the previous URI to clean up separately. `LOOM_COLLECTION` is currently unused because Loom's verified knowledge operations do not accept collection assignment. `LOG_LEVEL` is not currently consumed.

Example:

```sh
export OBSIDIAN_VAULT_PATH="$HOME/Documents/Obsidian"
export LOOM_URL="https://loom.example.com"
export LOOM_ORG="your-org"             # org field from /v1/whoami
export LOOM_NAMESPACE="your-namespace" # e.g. local
export LOOM_VAULT_ID="work"            # optional; required to distinguish same-path docs across vaults
export LOOM_API_KEY="..."              # only if auth is enabled
```

## Verified Loom API

Inspected official ClickHouse/loom repository and `docs/reference/http-api.md`, `docs/reference/operations/knowledge.md`. Loom exposes registry operations as `POST /v1/<operation>` with JSON input and bearer token. `knowledge.upsert` accepts `org`, `namespace`, stable `source_uri`, title and content; same URI identifies document and later writes revisions. `knowledge.get` looks up by URI. `knowledge.delete` writes a tombstone (soft delete), keyed by URI. Authentication is bearer when enabled; org/namespace are operation inputs. No collection argument documented for knowledge operations; `LOOM_COLLECTION` is accepted as config placeholder but currently unused. API key can be omitted for auth-off deployments. Upsert remains idempotent on source URI even if local state is absent.

## Build / use

```sh
go build -o loom-sync ./cmd/loom-sync
export OBSIDIAN_VAULT_PATH="$HOME/Documents/Obsidian"
export LOOM_URL=https://loom.example.com
export LOOM_ORG=my-org LOOM_NAMESPACE=my-namespace
loom-sync scan
loom-sync diff
loom-sync push --dry-run
loom-sync push
loom-sync status
loom-sync prune                 # preview
loom-sync prune --apply         # soft-delete, explicit
```

See `.env.example`. State lives under the OS user config directory, scoped by vault and Loom destination with a fixed-length SHA256 directory name; `LOOM_SYNC_STATE_DIR` overrides the root. State writes are atomic and push/prune writers acquire a cross-process lock before reading and updating state. Credentials/content are never stored in state. `status` and `push` check locally tracked documents with `knowledge.get`, so remotely deleted documents show as missing and push restores them by upserting the same source URI. `push --dry-run` may make read-only remote checks but performs no writes. Scan parse errors skip those documents; incomplete filesystem traversal blocks push/prune.

## Limitations

Path-based `obsidian://vault/...` identity; no rename matching or remote listing/orphan discovery. Remote checks cover only URIs recorded in local state; they cannot discover documents added outside loom-sync. Loom API responses are reported without logging request content; retries cover transient HTTP errors and rate limits. TLS uses Go defaults. Collection assignment is not implemented because current Loom knowledge API has no collection parameter. Integration tests do not require Loom.
