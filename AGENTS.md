# Pool Stack Agent Notes

## Working on v0.3.0 RC1

Read the [maintainer guide](release/candidates/v0.3.0-rc1/MAINTAINERS.md), [sync decisions](release/candidates/v0.3.0-rc1/SYNC.md) and [regression guide](release/candidates/v0.3.0-rc1/VALIDATION.md) alongside the release procedure below. They describe the unsigned Linux AMD64 candidate identified by tarball digest `d9f91aa6…`. Confirm the complete digest, actual entry point and starting data before reusing evidence.

A code or documentation change should name the user-visible result, what must stay true, one plausible counterexample and the smallest test that distinguishes it. Check the recent decisions that produced the current state and the downstream consequences through restart. Keep a failed reproduction and a negative control for a defect. Verify the actual package separately. Preserve valid evidence and report the first unproven step. Maintain these candidate notes when the described behavior changes.

## First action for every agent

Before building or announcing a date, read [the release procedure](release/README.md).
Run `python3 release/check.py plan`, then `python3 release/check.py doctor --github`
and `python3 release/check.py check VERSION --github` for the proposed version.
Review both workflow routes, the current destination, exact Stack and workflow
revisions, the version manifest, every component's remote commit, Git tree and
entry points, the compiler, both architectures and the complete runtime inventory.
Verify the signing and publication route before spending time on a build.

Fix each discrepancy immediately at its source. Compare against the tested
inputs. Never resolve a missing commit by selecting a branch tip or by copying
an arbitrary new digest into the manifest. If a source needs promotion, use its
approved repository and review process. Keep the affected build on hold until
the missing source or approval is available. Rerun the failed check and any
checks affected by the correction. Record the previous result, change, proof
and owner of any external dependency. Add a regression test for every new
class of mismatch before closing it. Read the latest PR head again before
merging and never start a release from an older draft.

## Agent skills

### Issue tracker

Issues and PRDs are tracked in GitHub Issues for `bdag-community/stack` using the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Use the five canonical triage labels exactly as named. See `docs/agents/triage-labels.md`.

### Domain docs

Multi-context repo with shared context in sibling `../codex-memory`; read that memory repo before repo-local context docs when present. See `docs/agents/domain.md`.

## Release Candidate Dashboard Source

`bdag-community/stack` is now the authoritative stack repository for this
line. `stack-redis` is retired as a runtime target; use it
only as historical donor material when intentionally merging useful scripts,
defaults, or docs into this repo. Do not instruct humans or agents to build the
production stack from `stack-redis`.

Release and source installs for this line build from:

- `bdag-community/stack`
- `bdag-community/blockdag-corechain`
- `bdag-community/pool`
- `bdag-community/redis-dash`
- `bdag-community/node-dashboard` for the node-only dashboard binary

Do not add release workflow checkouts, compose services, build contexts,
installers, or docs that depend on collector, dashboard2, old dashboard repos,
CPU miner, or GPU miner.

The dashboard repository for the redis dashboard release line is
`bdag-community/redis-dash`. Release builds for this line must build from
the checked-out `redis-dash` source context, not an older `dashboard2` checkout
or a cached Docker image. During upgrades, verify the image provenance and the
running dashboard layout before reporting the dashboard redeployed.
Node-only installs use the separate `bdag-community/node-dashboard`
source for the `node-dashboard` binary when the user selects the standalone
node stack.

Do not reintroduce the retired standalone read-only dashboard, command-center
prototype, or Grafana/Prometheus/Loki observability dashboard as RC dashboard
sources. The stack repository still owns full-node, pool, Docker, installer,
and chain-sync packaging. The dashboard repository owns the dashboard/control
plane source, and any dashboard code imported into this RC must preserve the
release workflow and source tests.

## Stack Configuration Source Of Truth

Stack-owned deployment defaults live in `ops/config/stack-defaults.env`.
Examples, compose fallback expressions, release installers, dashboard runtime
helpers, watchdogs, and validators are projections of those defaults and must
stay coherent through `scripts/validate-stack-defaults.py`. Do not reintroduce
hard-coded copies of values such as dashboard scan windows, status cache
durations, sidecar rsync bandwidth caps, catch-up thresholds, or pool template
pressure defaults in installer or validation code.

## No-Miner Sync-Only Invariant

When a deployment has no managed or connected miners, node services must run as
sync-only receivers. Do not enable `--miner`, `--allowminingwhennearlysynced`,
`modules=miner`, or mining-template probes by default on no-miner hosts.

Mining/template flags are opt-in only for deployments with actual managed
miners. If a node is behind tip and `miner_health.connected_count == 0` or
`miner_health.managed_count == 0`, preserve sync-only behavior and prioritize
chain catch-up over template generation.

When actual ASIC demand is present, the opposite invariant applies: the selected
node must be able to build templates and accept block candidates during brief
false `Client in initial download` windows. Runtime repairs must enable
`BDAG_ENABLE_NODE_MINING=1`, `BDAG_NODE_MODULES=Blockdag,miner`, and
`BDAG_NODE_MINING_ARGS` containing `--miner` and a non-zero
`--miningaddr=<wallet>`.
Keep both `Blockdag` and `miner` RPC modules exposed when miner demand is
present; this release image still enables mining work through the `--miner`
node argument.
Do not add `--allowminingwhennearlysynced` or `--allowsubmitwhennotsynced`.
Those bypass flags can make template health report ready while the node has
stale or absent P2P mining freshness; future runtime repair must remove them
and keep the pool stopped until direct readiness passes.
For constrained USB/router appliances, inbound peer limits are a tuning knob,
not a safety proof. Do not force `--maxinbound=1` on a live mining pool if it
prevents the node from maintaining at least the required fresh consensus peer
floor. Prefer enough inbound capacity to hold stable fresh peers, then bound IO
and background work separately.

Redis dashboard upgrades must follow `docs/redis-dash-fast-upgrade-runbook.md`
and `docs/authoritative-stack-clean-upgrade-playbook.md`. Those runbooks are the
current fast path for destructive rebuild/redeploy work: build from source
before freezing mining, preserve chain/Postgres/dashboard Redis data, never fall
back to `test:test` RPC auth, validate native `getTemplateHealth` and dashboard
live data before exposing the pool, and prune old images only after explicit
human verification.

Keep pool `getBlockTemplate` pressure below the node RPC client ceiling. Do not
override `POOL_GBT_MIN_INTERVAL_MS` below `1000`, do not override
`POOL_GBT_PRESSURE_INTERVAL_MS` below `250`, and keep node-health probes at
least `10` seconds apart unless a measured soak test proves the node can absorb
more frequent RPC traffic while importing and mining.

Any system with USB-backed blockchain data is a sync consumer, not a bulk data
source, by default. Do not add chain-data serving, pre-start FastSnap bootstrap,
or snapshot publication paths on low-IO USB hosts. These nodes must still do
normal outbound sync and block relay, but must not serve bulk range or snapshot
traffic from the USB chain path unless a human deliberately overrides the policy
for a proven high-IO source host.

When restoring local chain data, do not assume the filename tells the archive
type. Use content detection. A Downloads file named `.tar.gz` may be zstd. If an
archive contains `BdagChain/`, `bdageth/`, and `metaData`, treat it as chain/EVM
payload only. Preserve the existing `mainnet/peerstore`, `mainnet/network.key`,
and `mainnet/recent-peers.json` when present so the reinstall keeps useful peer
identity. Quarantine replaced chain directories instead of deleting them, restore
container ownership, and let node startup plus runtime provenance checks validate
the selected chain DB. Start pool only after node RPC, P2P freshness, and
mining-template readiness are sane.

Fresh installs assume zero miner sources. Do not hard-code one, four, five, or
any other miner count into release defaults, installers, ASIC repair (minerops),
dashboard success criteria, or tests. Miner sources are configured after initial
install and sync, and the runtime must handle 0..N ASIC or Stratum miners.

`ops/pool_ops.py` must skip live `getBlockTemplate` probe RPCs entirely when
both managed and connected miner counts are zero. Suppressing warnings after
probing is not enough; no-miner mode should not spend node CPU, pool RPC, or USB
I/O on mining-template readiness work.

## Catch-Up Priority Invariant

When dashboard status or `sync_progress.status` is `syncing`, chain import is
the priority. Nodes should receive the strongest CPU and IO priority until they
are caught up. Hosts with active miners may keep the pool path alive, but
node catch-up still wins scheduling priority. Hosts with no miners must idle or
stop pool/database work and stay in sync-only mode.

When any managed node is more than 1000 blocks behind the observed network tip,
do not let multiple nodes compete for catch-up IO. The sync coordinator must
pause the laggiest running node and let exactly one selected leader sync alone
until the leader is within 1000 blocks. During that one-node catch-up window,
the selected leader must receive the highest Docker CPU shares and block IO
weight available on the host. Do not weaken this behavior or reintroduce a
productive-mining exception without a measured release-candidate test.

Startup seed freshness must have operational slack. If a remote seed is within
`BDAG_SYNC_ACCEPTABLE_STARTUP_LAG_BLOCKS` (default 4000 blocks), start the node
and let P2P catch the tail. Use the recorded copy duration allowance to avoid
repeated full copies; do not recopy just to close an already-acceptable lag.

## Five ASIC Template Conversion Invariant

For five-X100 local mining hosts and other multi-miner deployments, connected
miner count and raw hash activity are not enough. The release success metric is
accepted block conversion per miner-hour. The pool must keep one canonical
mining-template epoch at a time. During one-node catch-up, the dashboard must
keep mining unavailable until the active node is safe for templates and submits.

Keep the RC guard in `docs/five-asic-template-conversion-guard.html` current.
The guard is conditional on observed/configured miner sources; it must not make
five miners the default install assumption. Future fixes must use
MAC-address-based ASIC attribution for diagnostics; IP addresses, worker
labels, ports, and display names remain ephemeral.

For physical ASIC identity, MAC address is the primary key. The dashboard miner
column must default to the full MAC address. If an operator assigns a human name,
render it with the last three hex characters of the MAC as the suffix
(`Name-abc`), never an IP suffix. Release defaults must not auto-generate or ship
site-specific miner names; fresh installs start with no custom miner names and
only display configured names after an operator explicitly adds them.

Goldshell miners using the `cloud-box` web UI and `/mcb/*` controller API can
fail by repeatedly opening TCP to Stratum and closing before any
`mining.subscribe` or `mining.authorize` payload. The observed local hardware
reports `/mcb/status` as `hardware=20.10.SA`, `mcbversion=MCB_V6_3_5`, and
`firmware=2.2.2`; treat this as a Goldshell controller/API-family protocol mode,
not an X100-only label, wallet, payout, or pool accounting issue. Future installs
must preserve the pool telemetry `pool_stratum_no_request_disconnects_total`,
keep MAC overrides/allowlists in sync with the miner registry, and keep
`POOL_STRATUM_SERVER_FIRST_DIFFICULTY_PROBE=false` for Goldshell cloud-box/MCB
miners. On 2026-06-22 this probe made both local miners send
`mining.subscribe` and then disconnect before `mining.authorize`; disabling it
restored active, authorized, ready miners. A packet capture with zero payload
bytes means the pool cannot infer a submitted worker and repair should
focus on miner configuration, firmware/API health, and physical power-cycle
state. `/mcb/status` may remain healthy while `/mcb/pools` or
`/mcb/cgminer?cgminercmd=devs` time out or return HTTP 500; treat that as
`asic_api_stall` evidence (see `asic_api_stall_evidence()` in `ops/minerops.py`).
`ops/minerops.py` only reboots a miner when the pool itself is healthy and
fewer than `--max-affected-fraction` of managed ASICs are stalled at once; the
former watchdog's staged escalation for the all-managed-miners-down case
(reboot via `/mcb/restart` even though the fleet-wide-fault guard would
otherwise suppress it) is not currently reimplemented. If that all-down
Goldshell scenario recurs, this is the gap to close first. Do not enable
server-first difficulty as a production default; use it only as an explicit
lab diagnostic with a soak test.

## Self-Healing Release Invariants

Node and pool supervision (start/restart/repair) runs in-process via
`nodeworker` and `poolworker`, which run as PID 1 in their respective
containers. The host-level guards the Pi5 release candidate must still install
by default are the dashboard, status sampler, P2P guard, peer discovery,
incident reporter, mining-30min guard, and node child guard (see
`ops/install-dashboard.sh`). A stopped `postgres`, `node`, or `pool` container
is a stack failure even when there are no miners. No-miner mode means no
mining work is sent; it does not mean services are allowed to stay down.

Dashboard block height must come from the node chain RPC `getBlockCount` only.
`getMainChainHeight`, template height, log imports, and peer
lead values are diagnostics and must not be displayed as the node block count.
Keep source and release validation enforcing this so future drift cannot
reintroduce mixed height sources.

Pool block-candidate submission must use the single configured backend endpoint.
Normal shares must not fan out, and valid block candidates should return to the
miner as soon as the active endpoint accepts them. Keep release defaults pinned
to one endpoint.

Installers and dashboards must publish the host-facing ASIC LAN endpoint, not a
Docker bridge address. `BDAG_POOL_HOST`, `BDAG_POOL_URL`,
`BDAG_MINER_SCAN_TARGET`, and `BDAG_ASIC_LAN_CIDRS` must be written during
install/upgrade and passed into the dashboard container. Docker bridge CIDRs
default to `172.16.0.0/12`; those addresses are infrastructure and must not be
used as ASIC identities, miner scan targets, unmanaged miner rows, or the
displayed Stratum endpoint unless an operator explicitly overrides the bridge
filter for a nonstandard real ASIC LAN.

Keep Issue #26 final release mitigations in
`docs/final-release-issue-26-checklist.md` current when changing source repo
pins, installer reset behavior, V2 sync defaults, or release packaging.

## Low-I/O Monitoring And Repair Invariants

Recurring guards and dashboards must prefer the shared status sampler and
`collect_status_cached` path unless they explicitly need an uncached one-shot
diagnostic. This prevents dashboard refreshes, sync coordination, P2P guard,
and startup checks from stampeding Docker logs and node RPC at the same time.
Hard diagnostic paths can force a direct sample with `max_age_seconds=0`;
routine loops should not.

The node entrypoint must not recursively `chown` the full chain datadir on every
start. Keep ownership repair conditional through `BDAG_ENTRYPOINT_CHOWN_MODE`
and only run the second repair pass after snapshot import has actually mutated
the datadir.

Any host-level guard that recreates containers as part of automatic repair
must be single-flight and must never build or pull images. Recreate repairs
must use Compose with `--no-build --pull never` so a constrained Pi cannot
start compiling, fetching, or changing provenance during a liveness repair.

Live runtime update tooling must validate post-restart health before declaring
success. Keep `ops/deploy-live-runtime-update.sh` waiting for dashboard API
recovery and running critical containers. If that post-deploy health gate
fails, copied files must be rolled back from the backup manifest.

After any full rebuild plus redeploy, always restart every affected stack
container before declaring the work complete. For this mining stack that means
`node`, `pool`, `postgres`, and `dashboard`; then verify container uptime, node
RPC height, pool miner readiness, and accepted block-submit activity. Do not
report a full rebuild/redeploy as complete before this restart and evidence
exist.

JSONL histories used by the dashboard should append each sample and compact only
at a bounded threshold. Do not reintroduce full-history rewrite loops for every
sample on the Pi USB data path.

Recurring timers must include modest `RandomizedDelaySec` jitter so node-child
guard, sync coordinator, incident reporter, runtime priority, snapshot, and
peer-discovery work do not wake together and stampede Docker/RPC on constrained
hosts.

Optional background work must respect `background_maintenance_decision()`.
Hourly snapshot staging and global dashboard blockchain scans must defer while
the node is catching up or host IO/CPU pressure is above the configured release
thresholds. Chain import and live mining are the primary jobs; background
freshness work is allowed to lag until the host is healthy.

Runtime limits must be platform-adaptive. Do not hard-code Pi-only worker
counts as universal behavior: the stack must support Linux AMD64 and ARM64.
Use `host_runtime_profile()`, `adaptive_worker_count()`, and explicit env caps
so Pi5/USB hosts stay conservative while larger AMD64 or ARM64 hosts can expand
safely when pressure is low.

Release packages must prove executable architecture before building or
deploying images. Keep `scripts/verify-release-architecture.py` in the RC path
and run it before image assembly so an AMD64 binary cannot be copied into an
ARM64 Pi package or container by accident. Prefer header-based verification
over host-specific `file` output so the same gate works from Linux build hosts.

Normal pool GitHub releases use pinned bootstrap scripts plus Runtime Payload
Zips, not one universal zip. Use the glossary terms in `docs/glossary.md`:
Bootstrap Script, Runtime Payload Zip, and Linux ARM64 Runtime. The normal
payload zips are split by Linux Docker runtime architecture (`linux-amd64` and
`linux-arm64`); do not reintroduce a separate appliance package path.

Source-checkout validation must never delete an active local runtime. If a live
machine runs the RC directly from the source checkout, `ops/runtime` can hold
the dashboard environment and sampler state currently used by systemd. Keep
`scripts/validate-rc-local.sh` validating a temporary source copy with a
temporary runtime directory instead of cleaning the checkout in place.

Status code must avoid host-only command dependencies for normal status. Use
Python's standard HTTP client for local pool metrics and public
enrichment calls so Linux AMD64 and Linux ARM64/Pi5 behave consistently once
Docker and Python are present.

When operating from source, keep surfaces explicit: redis-dash exposes the UI
and status API on host port `8088` by default and must be configured with the
real container names and Docker access for the stack being watched.

## P2P Peer Configuration

Peer candidates must be complete P2P multiaddrs with peer IDs. Address class is
not a sync mode, priority class, or eligibility signal.

Old installations may still contain legacy address-bucket variable names. Treat
them only as migration input and clear the bucket values. Do not add new LAN,
VPN, or public sync options, and do not reintroduce LAN-first, VPN-second,
public-last ordering.

## Permissionless installation is a standing requirement

Anyone may obtain the source, build, download, install and run this software.
Do not ask whether users should need permission. Keep the public path free of
registration, GitHub login, tokens, allowlists, membership, payment, per-user
approval and contact with a signing service. Never require a private checkout
or a maintainer account on the user's machine.

Release signatures identify official builds. Verify public files locally with
the same public data for everyone. Keep build-from-source instructions public.
A user may choose a different build. No release key or website determines
chain validity, peer eligibility or permission to run a node.

For every release, test each supported target from a clean environment without
GitHub CLI, tokens or saved credentials. Check that the documented public
command obtains the correct files, verifies them and reaches normal installation.
Check that an incorrect file is refused before changing an existing deployment.
Record public download and installer results separately. Report a missing
anonymous path as a release defect and fix it without adding user approval.


## Release procedure

Read [the release standard](release/README.md) and run the plan and preflight
before setting a date. Use bdag-community/stack and publish only to
bdag-community/bdag-stack-releases. Treat references to earlier organizations
as historical. Hold if any build step still uses one. Follow the reviewed
component pins in the version manifest. Preserve the Redis dashboard and
standalone node dashboard profiles. Check running image and file identities
after upgrades. Keep collectors, obsolete dashboards and standalone miners
out of the stack.
