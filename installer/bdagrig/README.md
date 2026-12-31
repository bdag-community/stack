# bdagrig

The Community Stack CLI manages nodes, pools, dashboards and their datasets.
[Community Stack](https://github.com/bdag-community/stack) maintains the installer
and deployment files. [Community Releases](https://github.com/bdag-community/bdag-stack-releases/releases)
hosts published releases.

For the v0.3.0 RC1 Linux AMD64 candidate, follow the
[RC1 verification guide](../../release/candidates/v0.3.0-rc1/README.md).
The signed release commands below apply to published versions. The RC1
review archive uses its own portable launcher and remains unsigned.

This Community build uses the Community distribution by default. An explicit
`BDAGRIG_STACK_RELEASE_REPO` setting takes precedence for listing and fetching
remote releases. Check this setting before upgrading. Use `release fetch
--channel stable` for stable builds or `release fetch --tag <tag>` for an
exact version. Without either selector, fetch also considers prereleases.
Anyone can download and install the public Community release. The pinned
stack-v0.2.0 installer uses HTTPS without a GitHub account, token, GitHub
CLI, allowlist or approval. Use the verified public bootstrap for your
release with curl, tar, OpenSSL 3, Docker and Compose v2. The bootstrap
selects the matching CLI and provides the public version, fingerprint and
sequence. These identify software and are identical for every user.
Legacy release lookup commands can still use the GitHub CLI.

The installer checks the selected archive and bootstrap against the signed
manifest before staging. It also checks the archive checksum. A repeated
fetch authenticates the release again and compares the staged release files.
If a check fails, keep both release directories, the existing settings and
stores intact. An existing checkout must have its dataset selection.

Use `bdagrig release install --tag stack-v0.2.0` to authenticate, stage and
apply the approved version. Fresh installation uses the full pool profile and
ordinary sync. Upgrade reuses the selected profile and store. Review the
running services after a failed transition before making further changes.
A successful fetch alone does not activate a release. Legacy tags retain
their original checksum-based download format.

## Commands

```
bdagrig release fetch [--tag <t>] [--channel stable|rc]
                                   # download a release from GitHub, verify checksums
bdagrig release list               # list downloaded versions
bdagrig release check [-y]         # is the latest stable release downloaded? prompt to fetch if not

bdagrig dataset fetch --url <url> [--name <n>] [--sha256 <hash>]
                                   # download + unpack a chain-data snapshot (.zip / .tar.gz)
bdagrig dataset list               # list downloaded datasets

bdagrig config                     # interactive wizard: select version, dataset, deployment, mining, archive
bdagrig config show                # print current config
bdagrig config set <key> <value>   # non-interactive, for scripts/agents — see `config set --help`
bdagrig config get <key>

bdagrig up                         # verify, prepare settings, start services and record the applied release
bdagrig down                       # docker compose stop (not down — keeps containers/logs)
bdagrig rollback                   # point config at the previous release and apply it
bdagrig watch [--interval 60s]     # "always up" loop: reconcile + run chain-state-self-heal.sh if shipped

bdagrig status                     # active vs. running, config vs. active, dataset mount cross-check
```

`version fetch`/`dataset fetch` only ever **stage** something on disk —
nothing changes for the running stack. `config` records **intent** (which
staged version/dataset to run, mining/archive settings) but doesn't apply
it either. `up` is the one command that actually cuts over and starts
containers; it's safe to re-run any time you're not sure the running
stack matches config.

`version check` only ever compares against the **stable** channel (the
newest non-prerelease release). If the active version is itself a release
candidate, it skips entirely rather than prompting an RC deployment to
jump to stable — RCs are expected to be pinned explicitly via `--tag`, not
nudged forward by `check`.

### Config keys (`config set` / `config get`)

| Key | Renders to (stack's `.env`) |
|---|---|
| `deployment.kind` | — (bdagrig-only: `pool` or `node`) |
| `version` | — (bdagrig-only: which `releases/<version>` to run) |
| `dataset` | — (bdagrig-only: which `datasets/<name>` to mount) |
| `mining.enabled` | `BDAG_ENABLE_NODE_MINING` |
| `mining.address` | `MINING_POOL_ADDRESS` |
| `mining.lan-interface` | `BDAG_ASIC_LAN_INTERFACE` |
| `mining.payout-address` | `POOL_COINBASE_ADDRESS` (optional; blank falls back to `mining.address`) |
| `archive` | `BDAG_NODE_ARCHIVAL` |

### Pool wallet continuity

The default pool installer creates a wallet only on a fresh installation without a configured address. It delegates this to the verified wallet initializer. The payer checks the public address offline. The CLI never reads the private wallet contents. A configured pool address requires its matching wallet.

New installations use the private directories `wallet` and `pool-runtime` under the installer home. When upgrading a published v0.1.3 installation, keep its original release directory. The installer resolves `POOL_WALLET_DIR` and `POOL_REWARD_RUNTIME_DIR` against the active release before switching. Their defaults there are `./pool-wallet` and `./pool-runtime`. The wallet filename is `.env`. Both directories stay in place across upgrades and compatible rollbacks.

If the original directories or wallet are missing, the public address differs, or a separate rehearsal wallet named `pool-payer.env` is present, the installer stops for reconciliation. Preserve both releases and all wallet and reward files. Do not generate a replacement to clear the error.

## Design: disk state as config

The operator chooses settings in `config.env`. The installer tracks the
applied release and its previous version with links. It checks the running
deployment through Docker.

| Question | Answer comes from |
|---|---|
| What version is active? | `readlink current` |
| What versions are downloaded and available? | `releases/*` on disk, ordered by mtime |
| What dataset is active? | `readlink current/node-data` |
| What datasets are downloaded? | `datasets/*` on disk |
| What's actually running? | `docker compose ps` |
| Does the running container match the active dataset? | `docker inspect` on the container's live bind mount, resolved through symlinks and compared |

The last row is the important one: the symlink says what's *intended*, but
only Docker knows what's *actually mounted* into a container that may have
been started before a symlink was last changed. `bdagrig status` reports
both and flags a mismatch rather than trusting either one alone.

## Layout

```
$BDAGRIG_HOME/                       (default /opt/bdagrig)
  config.env                         # operator intent: version, dataset, mining, archive
  releases/
    v1.0.0/                          # full stack release payload
      docker-compose.yml
      version.txt
      release-payload.env
      checksums.txt
      bin/
      .env                           # mining/archive settings rendered here by `up`
      node-data -> ../../datasets/mainnet-pruned
    v1.1.0-rc1/
      ...
  current -> releases/v1.1.0-rc1     # atomic symlink, what's live
  datasets/
    mainnet-pruned/
    mainnet-archive/
    testnet/
```

## Ordinary sync and rollback

A fresh configuration defaults to `genesis`, even with downloaded datasets.
Select a named dataset only for a deliberate local data choice. An upgrade
reuses the active store, its Compose project and runtime directory. Keep the
original release directory while anything references its data or runtime.
The installer prepares `node.conf` from the example for a fresh deployment.
It carries existing operator settings into a new release. A new local pool
with no database configuration gets a random database password in its private
`.env`. Existing database credentials stay unchanged.

Leave mining intent unset to inherit the release configuration. The Ordinary-Sync
Stack defaults to `auto` and requires a valid payout and a ready node.
Set `mining.enabled` to `false` to opt out. Use `bdagrig status` after startup
and verify the active store, node identity and pool balances independently.

Use `bdagrig rollback` only with a verified, store-compatible previous release.
It follows `current/.bdagrig-previous`. Staging another payload cannot change
this link. If an earlier installer left no link, verify the intended version,
run `bdagrig config set version <tag>`, then run `bdagrig up`. Rollback
changes executables and keeps the same data. It cannot undo schema changes.
If a mount, setting or checksum conflicts, reconcile it before retrying.
A failed Compose operation can leave a partial service transition. Inspect
running services and mounts before resuming.

## Always up: `bdagrig watch`

`watch` is a loop, not a daemon bdagrig manages itself — run it under a
process supervisor:

```ini
# /etc/systemd/system/bdagrig-watch.service
[Unit]
Description=bdagrig always-up loop
After=docker.service
Requires=docker.service

[Service]
ExecStart=/usr/local/bin/bdagrig watch
Restart=always
RestartSec=5
Environment=BDAGRIG_HOME=/opt/bdagrig

[Install]
WantedBy=multi-user.target
```

Each tick does two things, both by calling into existing tooling rather
than reimplementing it:

1. `docker compose up -d` against the active release — idempotent, so this
   is simultaneously the no-op steady state and the "a container got
   killed, recreate it" repair path.
2. If the release payload ships `ops/chain-state-self-heal.sh` (release
   zips do — confirmed against a real `stack-v1.1.0` download), invoke it
   with `--from-systemd`. That script owns its own gating
   (`BDAG_CHAIN_STATE_SELF_HEAL_ENABLED`), cooldown
   (`BDAG_CHAIN_STATE_SELF_HEAL_COOLDOWN_SECONDS`, default 6h) and lock
   file, so calling it every tick is safe — it no-ops almost always. Actual
   mutations (stopping services, quarantining/restoring chain data) still
   require `ops/automation_control.py` to explicitly permit them; `watch`
   only triggers the check, it isn't the authorization boundary.

`--skip-self-heal` disables step 2 if you're already triggering that
script from your own cron/timer and don't want it invoked twice.

## Status

Early scaffold. Exercised end to end against fixture releases/datasets and
a real Docker daemon, including killing a container under `watch` and
confirming it gets recreated on the next tick. `version fetch`/`check`'s
tag resolution and download path have been run against the real
the stack release payload format (correctly distinguishes
`stack-v1.1.0` as stable from the `-rc.N` tags; a full ~186MB
`stack-v1.1.0` download+verify+extract from the original stack release flow
caught and fixed a real bug — release zips extract into a single wrapping
directory, e.g. `pool-stack-docker-stack-v1.1.0-linux-amd64/`, which
`version fetch` now flattens so `releases/<version>/` matches what `up`
expects). `watch`'s self-heal invocation has been verified for correct
wiring (args, env, cwd) against a stand-in script, not yet against the
real `chain-state-self-heal.sh` end to end (that script can quarantine and
restore live chain data, so it hasn't been run outside a real deployment).
Not yet covered:

- Multi-service status (currently only cross-checks the `node` service's
  data mount)
- `version fetch`/`check`'s GitHub path assumes `gh` is installed. Stack
  payloads are read from the public release repository, so private repo
  authentication is not part of the operator fetch path.
