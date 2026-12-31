# From genesis or downtime to both Mainnet tips

[Maintainer guide](MAINTAINERS.md) · [Tests and evidence](VALIDATION.md)

All paths below start at `source/node/` in the release's `SOURCE.zip`. The ordinary Linux path is the subject. Experimental commands, build-tagged fixtures and proposed future sync schedules are separate.

## Follow the running process

1. **Open and inspect the local pair.** Mainnet 1404 goes through `cmd/bdag/ordinary_fractal.go`. Its Mainnet branch bypasses private authority and publication setup. An operator does not supply a signer, an authority file, a list of approved peers or a backup to join. Preserve transaction, block, transport and software-integrity checks.
2. **Discover and ask.** Use ordinary P2P, remembered contacts and referrals. Directly check the new connection. A referral can accelerate a dial. It cannot cast a vote. Reconnect and backoff logic must let a previously refused peer prove itself again. Keep the first verification exchange reachable before admission.
3. **Choose useful work.** `cmd/bdag/ordinary_peer.go` calls `PeerReceiver.ReceiveMainnetPair` in `p2p/fractal_peer_receive.go`. A fresh node, a returning one and a running node that falls behind must all revisit catch-up. Keep seeking a newer paired offer while verified legacy history is available. Watch the committed local order and both block times, not just a remote head advertisement.
4. **Prepare and verify.** Ask providers and witnesses about one boundary. Transfer verified pieces or process corroborated history. Keep an incomplete or stale copy detached. Refresh the evidence with time left to reopen.
5. **Switch and observe.** Verify the actual databases, commit only under the instance lock and reopen. Ordinary sync closes a short gap. Confirm the two committed heads advance before declaring production readiness.

A graph height, valid block body, cached file, open socket and ready template each answer a different question. Follow the earliest missing observation through the code.

## What makes a pair acceptable

A native order selects a native block and its recorded state commitment. The EVM side has its own block number, canonical hash and state root. Native order and EVM height need not be equal. Compare the following together at the **same** boundary.

| Check | What it rules out |
| --- | --- |
| Network ID 1404, native genesis and EVM genesis | An unrelated network with a familiar name or ID |
| Native order, selected block hash, validity and native root | A different selection or state even when some block bytes agree |
| Corresponding EVM number, block hash and state root | Pairing a valid native record with a different execution state |
| Applicable historical records, live source replies and an independent store read | Mistaking an advertisement, a stored label or a local reconstruction for the canonical pair |

The native root commits to native state history. The EVM root commits to EVM state. Two peers may return the same block yet disagree on a stored accumulator, execution inputs or the selected order. That observation alone cannot identify a fork or tell which copy to delete. Compare the complete records and find the last agreeing boundary. Never patch the root field to make a comparison pass.

`core/blockchain/mainnet_reference.go` includes paired reference orders 1, 2,000, 111,150, 31,984,450, 37,051,912, 37,689,116 and 37,777,626. The records can veto a conflict. They neither ship the first 2,000 blocks nor approve a live offer by themselves. Different paths check different subsets. `p2p/fractal_mainnet_sources.go` selects historical questions. `cmd/bdag/ordinary_peer.go` checks offline recovery anchors against the actual stores.

Early history is especially sensitive. See `core/blockchain/mainnet_launch.go`, `core/blockchain/rc1_mainnet_history.go` and `core/blockchain/mainnet_historical_pair.go`. Today's accumulator inputs cannot be assumed to reproduce every historical record. The specific 111,149 → 111,150 comparison checks the known adjacent records under narrow conditions. Do not generalize it to arbitrary heights, permit arbitrary alternate roots, or use a reference comparison to write state.

### Which peers count

| Role | Usable evidence | Limit |
| --- | --- | --- |
| Known or referred peer | Candidate address and identity | Must complete a real connection and the relevant direct check |
| Eligible legacy body reader | Requested bodies matching a corroborated ordered locator | An announcement or matching body cannot approve downloaded state |
| Compatible checkpoint responder | Required body, native root and exact checkpoint on an eligible live session | A V2 responder must also supply its paired result. An eligible V1 responder must satisfy the historical checks and required fields. |
| Paired provider | Confirmed offer, boundary, manifest and served pieces | Cannot count itself as an additional independent witness |
| Additional piece supplier | Matching paired evidence and piece and availability protocols | May supply matching content even with a different layout. Cannot choose a different state. |

For this package's **downloaded-pair** path, `matchPeerEvidence` in `p2p/fractal_peer_evidence.go` requires provider confirmation and at least **two additional** qualifying responses. The provider's ID and direct IP are already occupied. Repeated IDs and normalized IPs cannot supply extra votes. Distinct addresses increase observable diversity but cannot prove distinct ownership. A valid conflicting response vetoes the round. Incomplete evidence calls for fresh observations. Raw peer count cannot override either result.

`p2p/fractal_preference.go` can prefer a file layout for the same state. It cannot resolve a same-order state conflict by popularity. `p2p/mainnet_recheck.go` handles renewed proof after backoff. Connection changes, expiry and refusal invalidate evidence. See also `p2p/mainnet_referral_service.go` and `p2p/recent_peers.go`.

## The two fast routes

### Paired native and EVM transfer

A live provider takes a consistent cut of both stores while normal service continues. The provider pins the selected files and frozen-history prefixes, builds an index outside the short capture guards and advertises a bounded lifetime. This is distinct from scheduling a local backup. In `cmd/bdag/fractal_live_capture_linux.go` the normal live store uses **16 MiB pieces** with shorter tails. That construction passes a 64 GiB total bound and one to four indexing readers. These are implementation limits for that store, not the connection limit or the size of every protocol message.

The receiver checks the provider, obtains the first witness round, checks the manifest and budgets space. It can use retained partial files, matching read-only local history and eligible remote donors for different ranges. It checks content against the selected inventory. Availability hints from an index save redundant reads. They never substitute for checking bytes. A new cut can reuse unchanged material and must recheck changed tails. Distinguish `verified`, `received` and `reused` in transfer logs. Local reuse is neither inbound bandwidth nor another peer.

The recovery optimization in this build avoids rereading unchanged files twice after a lost survey. Its evidence is tied to successful recovery, the local directory and file identity under the expected lock. A pre-existing directory, changed file, cancelled operation or new process does not inherit unrestricted trust. Recheck the new manifest and survey. Trace `p2p/fastsync/live_recovery.go`, `p2p/fastsync/live_index_hints.go`, `p2p/fastsync/live_capture_store.go` and `p2p/fractal_peer_draft.go`.

### Corroborated history and legacy interoperability

`p2p/fractal_hybrid.go` checks recent surveys, conflicts, available history sources and receiver state. Active paired work and disagreements take precedence. Missing, stale or unanswered offers can allow history after the relevant checks and waiting budget. A short remaining range may justify `short_history` before another large transfer. Its preference expires without local progress. An archive retains its history responsibilities. A normal pair proves no guarantee that all historical EVM states are retained.

| Path | Unit and limit | Consequence |
| --- | --- | --- |
| Legacy `GetBlockDatas` | Up to 2,000 requested block hashes per locator | Split across suppliers. A reply can be short. Request missing bodies again. |
| Framed native history | Up to 256 blocks per request | Use each reader's wire limit within the same planned window. |
| Live paired transfer | Content-addressed file ranges | One verified boundary can cover a large amount of history without replaying that history. |
| Paged block-hash and chain-statistics RPCs | Up to 10,000 orders per page | Administrative queries do not change the peer protocol. |

A block hash, an order and a DAG layer are different units. The earlier calendar of progressively smaller time windows expresses the goal of closing the gap. RC1 chooses work from available boundaries, missing data and current evidence. Do not expect a fixed sequence of time buckets on the wire.

For legacy work, independently corroborate the ordering, validate the bodies, retain good ranges and retry gaps. Several nodes behind one address can supply bytes once the required direct diversity exists. If no viable state transfer covers the gap, the node must validate and execute missing history locally. Keep looking for faster usable offers during this work. A legacy safe EVM announcement can corroborate an already executed tail under specific conditions. It cannot certify an imported pair. See `p2p/fastsync/history_stripes.go`, `p2p/fastsync/history.go`, `p2p/short_recovery.go`, `p2p/fractal_executed.go` and `p2p/mainnet_legacy_tail.go`.

### Throughput and resilience

RC1 removes the old fixed application defaults of 26 total and six inbound connections. Check inherited operator settings, NAT, dialing, protocol support and resource limits. The number of potential sources, live sessions, independent witnesses and simultaneous readers may differ greatly.

History scheduling uses memory headroom, stream quotas, effective CPUs and remaining work. `p2p/fractal_resources.go` and `p2p/fractal_capacity.go` bound readers and read-ahead. Pressure or failures reduce work. Successful samples can expand it. Measure unique verified peer bytes per elapsed second alongside application time, disk throughput, queue depth and retries. A faster reader cannot solve a slow writer or an expired witness round.

## Acceptance, restart and production

A completed transfer still needs renewed witnesses, detached materialization and an independent read of both databases. `p2p/fractal_final_survey.go` gives a survey up to 16 seconds and budgets 45 seconds for reopening when calculating fresh eligibility. A sample at 150 seconds old can be too late for that budget even though it is still under three minutes. Prepare a fresher successor using compatible work. Never reset the clock to download completion.

`p2p/fractal_peer_generation.go` rechecks the selection under the exclusive lock after the prior stores close. `cmd/bdag/ordinary_peer.go` opens the result. The executed-history path checks the current pair in place under its own rules. A crash marker in `p2p/fractal_catchup.go` can hold back use of an unfinished store. Removing a marker by hand bypasses recovery checks.

At **180 seconds or more**, continue catch-up. At **less than 180 seconds**, freshness alone is insufficient. Both committed headers, the live comparison, the selected store and the relevant proof must be valid. A restart or a running node falling behind must re-evaluate the same condition. Ordinary sync should close the remaining gap. `p2p/production_ready.go` checks that both committed heads have advanced. A rollback or a changed hash at the same position resets the observation. Mining, LiveSeal and state publication have additional requirements.

## Read the receiver before changing it

| Receiver observation | First discriminating check |
| --- | --- |
| `checking_mainnet` or `no_checked_publisher` | Separate known IDs, connected sessions, current proof and advertised capability. Check effective bind, routes and ports before assuming a peer cap. |
| `no_valid_offer` or `waiting_for_fresher_pair` | Compare offered order, capture age, both header ages, expiry and available successor work. |
| `waiting_for_paired_witnesses` | Count eligible replies excluding the provider and duplicate addresses. Check whether a reply disappeared or contradicted the boundary. |
| `conflicting_checkpoints` | Stop acceptance. Align order, identities, roots and timestamps. Preserve the previous good pair and locate the first disagreement. |
| `receiving` or `rechecking_witnesses` | Compare bytes received with reuse, then check the second round and remaining time. |
| `waiting_for_draft_space` | Inspect staging, the writable copy, retained data and shared backing storage. Preserve resumable work. |
| `preparing_detached_copy` or `checking_stores` | Check the cold read, generation identity and selected root. A verified file total alone does not imply activation. |
| `ordinary_sync` | Sample both committed heads and lag again. Check production readiness separately. |
