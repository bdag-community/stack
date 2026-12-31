# BlockDAG v0.3.0 RC1 · Maintainer guide

**Linux AMD64 · Mainnet 1404 · Unsigned review package**  
[How synchronization works](SYNC.md) · [Tests and evidence](VALIDATION.md) · [Upgrade and rollback](UPGRADE.md) · [Build instructions](BUILD.md)

RC1 is designed to bring an empty or returning node to the live Mainnet tips without an operator supplying peers, a backup or a checkpoint file. It also changes how the stack survives restarts, backs up a running chain and accounts for pool work. A fast download is useful only if the node can open **both** databases, follow new blocks and keep its progress across a clean restart.

This guide describes the portable candidate whose tarball SHA-256 starts with `d9f91aa6`. [Exact identities and verification](README.md) distinguish it from other trials using the same version string. The [Community operator guide](https://github.com/bdag-community/bdag-stack-releases/blob/0f5d79629a385ba0370e03fe13b63c6348dc7156/candidates/v0.3.0-rc1/README.md) and [changes since RC3](https://github.com/bdag-community/bdag-stack-releases/blob/0f5d79629a385ba0370e03fe13b63c6348dc7156/candidates/v0.3.0-rc1/CHANGELOG.md) accompany it.

## Where the code lives

There are three views of this build. Use the right one when diagnosing a discrepancy.

| View | What it contains | What to check |
| --- | --- | --- |
| This Stack PR | [Installer source](../../../installer/bdagrig), [portable launcher](portable), [Compose deployment](runtime/docker-compose.yml), runtime scripts, packaging and review checks | These candidate files are staged separately. The default production workflow and the older remote installer do not select them automatically. |
| Extracted portable tarball | Launcher, installer, executable runtime, checksums, operating instructions and `SOURCE.zip` | Check the tarball against a digest from a trusted channel, then use `./portable verify`. An unsigned digest identifies bytes. It cannot authenticate a publisher alone. |
| `source/` inside the nested ZIP | Node, pool, dashboards, Stack inputs, dependency cache, notices and build recipes | Paths beginning with `node/`, `pool/`, `stack/` or a dashboard directory in these guides are relative to this source root. Use those exact files when tracing code. A current branch tip may differ. |

[rebuild.sh](rebuild.sh) names all eleven programs. [assemble.py](assemble.py) lays out the deliverable. Use [programs.sha256](programs.sha256) to identify binaries independently of their names. Reference contracts shipped in the sources are not activated by installing the stack.

| Program | Source entry | Responsibility and reason for separation |
| --- | --- | --- |
| `bdagrig` | `stack/installer/bdagrig/cmd/bdagrig` | Applies the chosen profile and managed deployment settings. The launcher handles archive identity and staging first. |
| `blockdag-node` | `node/cmd/bdag` | Owns the native DAG and EVM databases, peer verification, sync, mining readiness and live capture. |
| `nodeworker` | `node/cmd/nodeworker` | Supervises the node and exposes service health. A running worker alone cannot establish chain readiness. |
| `mining-pool` | `pool/cmd/pool` | Serves mining jobs, checks submissions and records accepted work. |
| `poolworker` | `pool/cmd/poolworker` | Supervises pool operation separately from node progress. |
| `pool-wallet-init` | `pool/cmd/pool-wallet-init` | Prepares or verifies the wallet and public beneficiary before mining starts. |
| `pool-schema-init` | `pool/cmd/pool-schema-init` | Prepares the database schema before the pool consumes it. |
| `pool-payer` | `pool/cmd/pool-payer` | Handles the payment path and its checks separately from receiving shares. |
| `dashboard-api` | `pool/cmd/dashboard-api` | Supplies pool data to the dashboard. |
| `dashboard` | `redis-dash/` | Provides the pool dashboard backed by Redis. |
| `node-dashboard` | `node-dashboard/` | Provides a standalone node view without requiring a pool. |

## Installation and restart

**Select the profile explicitly.** On a new home the launcher defaults to a pool. For an ordinary node use `--node`. A node-only installation requires no miner or payout address. Fresh profiles use genesis and automatic mining readiness. Existing profiles retain their settings.

For a new test installation, use an unprivileged Linux account, local Docker Engine and Compose, a new absolute home and adequate space. Run from the extracted, trusted package, not this source directory. Initial image builds may need network access.

```bash
set -eu
export BDAGRIG_HOME="$HOME/.local/share/bdagrig-rc1-review"
test ! -e "$BDAGRIG_HOME" && test ! -L "$BDAGRIG_HOME" || exit 1
./portable verify
./portable stage --node
./portable up
./portable status
```

For a fresh pool use `./portable stage --pool` in place of the node stage. To enable backup at first installation, use e.g. `./portable stage --node --liveseal /mnt/backup/blockdag --every 15m` instead. Select **one** stage command. The backup directory must already exist, be writable and canonical, and be separate from the home. Start with an empty directory. Staging writes installation files and can initialize a backup identity. It leaves services stopped on a fresh installation.

- **Why the launcher verifies twice.** It checks the archive inventory and executable permissions, copies to private staging, compares bytes, applies runtime modes and checks the final release slot. Silent replacement of a different trial with the same version can mix incompatible assets. A failure here calls for a separate clean home or an explicit migration.
- **Why a healthy screen can mislead.** Earlier installations could run even when the service user could not read the node executable on a persistence path. Verify a recent durable write or a recoverable backup **before stopping RC3**. On a disposable test installation record the heads, stop cleanly, confirm all writers exited, reopen the same stores and compare the retained history. Check `node/core/shutdown/tracker.go` and [node entrypoint](runtime/docker/entrypoint-nodeworker.sh).
- **Why identity and chain files are separate.** A P2P identity, peer cache or pending operation can exist before a valid database does. Treat an incomplete native/EVM pair as a recovery problem. Never discard identity or choose a fresh database just because the UI says genesis.
- **Why an upgrade is different.** Select the existing `BDAGRIG_HOME` and use [the upgrade procedure](UPGRADE.md) without fresh profile flags. Check actual Compose project, container images, bind mounts, volumes and effective configuration. A release selector can change while old containers continue running. A selector rollback cannot undo a database migration.

The node service mounts temporary space at `/tmp`, `/var/tmp` and `/run/bdag-ephemeral`. Each has a default 512 MiB limit through `BDAG_NODE_TMPFS_SIZE`. Plan memory for simultaneous use. Chain storage, wallet, identity, transfer cache and accounting must survive restarts. The temporary mounts do not put the entire chain in RAM. Budget separately for incoming data, a writable generation, the previous healthy pair and growth. Guest free space and the underlying storage pool can differ.

## LiveSeal and live state serving

Both features need a consistent view of a moving chain. They have different consumers. A **live provider** answers network requests for verified pieces. **LiveSeal** maintains a local, restorable backup chosen by the operator. A fresh peer does not need a LiveSeal destination or access to somebody else's backup. The Compose default enables the live source setting. The service still checks readiness and witness evidence before publishing.

### How a normal-node backup is made

1. The scheduler checks EVM startup verification, selected store, sync state, production readiness, fresh consensus peers and whether a peer leads the node. Existing-node and automatic recovery paths have explicit eligibility conditions. A retained directory alone is insufficient.
2. Prepare the Pebble write-ahead log receipts outside the short critical section. Capture the paired read views and in-memory changes and pin the two store boundaries. If intervening writes invalidate a receipt, retry. The node keeps running. This is a bounded coordination step, not a guarantee of zero lock time.
3. Materialize the hot database work on detached files and read the stable frozen-history prefixes under leases. Apply the overlays to the detached copy. This local work does not execute the chain from genesis. A backup may legitimately trail the live heads.
4. Reuse unchanged data and append the required changes to `blockchain.liveseal`. Check that the selected pair is still canonical at commit. `CURRENT` identifies the committed result. A failed job must retain the prior seal. An interrupted first baseline has no usable predecessor.
5. The default interval is 15 minutes. The launcher accepts positive whole minutes or hours. A tick during an active job is skipped. Look for increasing sequence numbers, both recorded chain positions, added and reused bytes and duration. A **single logical backup** can still grow through changed chunks, staging or filesystem snapshots. Optional reclamation requires suitable locks and storage support.

Trace `node/cmd/bdag/liveseal_runtime_linux.go` → `node/cmd/bdag/liveseal_normal_worker_fixture.go` → `node/core/blockchain/liveseal_two_stage_hash_fixture.go` → `node/core/liveseal/single_backup_fixture.go`. Check build tags and callers before inferring behavior from a filename. The normal Linux worker uses code whose name still contains `fixture`. See also `scheduler_fixture.go`, `initial_backup_linux.go` and `compact_generation_linux.go` in `node/core/liveseal/`.

Prove a baseline, a later increment and [a restore to an isolated empty destination](UPGRADE.md#testing-a-liveseal-restore). Reopen both stores and check the saved commitments and continued catch-up. Protect wallets, keys, configuration and pool accounting separately.

## Pool, accounting and administration

| Change | Why it matters | Where to look under `pool/internal/pool/` |
| --- | --- | --- |
| Per-client job delivery and replacement of obsolete notifications | A slow miner should not make every other client mine stale work. Distinguish delivery timing from share validation. | `server/client_delivery.go`, `server/job_invalidation.go` |
| Validate against the target assigned to the job | Retargeting after issue and the observed luck of a submission must not change the work credited to that job. Exercise exact boundary and retarget tests. | `server/share_target.go`, `server/handler.go`, `server/share_target_test.go` |
| Durable share handling and deterministic allocation | A retry after restart must not double-credit a submission. Check the durable record and resulting credit independently. | `server/durable_share.go`, `sharejournal/journal.go`, `sharejournal/allocation.go` |
| Separate eligibility and payment | Check the canonical native block, EVM linkage, maturity and uncertain or reverted payment history. Keep unresolved payments on hold. New pools default to automatic payments off. Inspect inherited settings on upgrades. | `payments/native_gate.go`, `payments/engine.go`, `payments/reverted_v1.go` |
| Public beneficiary and restricted administration | Verify wallet identity before issuing work. Limit private wallet access to the required services. Keep fresh RPC and profiling local and configure maintenance deliberately. | `server/coinbase_guard.go`, `server/runtime_admin.go`, [wallet bootstrap](runtime/docker/pool-wallet-bootstrap.sh), [administration](UPGRADE.md#optional-local-pool-administration) |

A ready template, a miner receiving a job, an accepted share, a durable credit, an eligible reward and a payment are six different observations. Report the furthest verified step. Use disposable accounting fixtures for regression tests. Never use a live payment to test documentation.

## What this candidate does not decide

These files document one unsigned AMD64 build. They do not promote component branches, switch the default installer, authorize payments or announce a release date. For official promotion follow the [Stack release procedure](../../README.md), verify the exact source manifest and signatures, and test the anonymous download and upgrade routes separately. Software distribution checks do not make a signer an authority over Mainnet state.
