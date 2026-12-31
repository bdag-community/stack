# BlockDAG v0.3.0 RC1.1 — Mining Readiness Patch

Linux AMD64 · Mainnet 1404 · unsigned candidate for controlled testing

## What changed since RC1

- The node retries a changing native or EVM snapshot once. It reports an invalid committed state separately from a missing or changing head.
- On a quiet network, an established node can recheck the exact native and EVM tip with at least two upgraded peers on distinct direct connections and addresses. The node also verifies those peers against the established Mainnet references. It can then offer work to the normal mining checks without waiting for a block that every miner is waiting to produce.
- An old timestamp alone no longer creates a durable unfinished-history marker on an established automatic node. The node checks for missing history. Actual unfinished work and existing markers still require verified recovery.
- If the first successor arrives late, a separate comparison can reopen ordinary intake across a short gap. An ahead peer cannot approve mining on the older tip. A competing state on an admitted connection blocks a previously ready decision pending clean verification or a change of tip.
- The installer uses a separate version directory, recognizes the earlier RC1 installation location and retains the previous release for rollback.

## Compatibility

Only `blockdag-node` changed among the eleven executables. The other ten match the original RC1 binaries. No database migration, consensus rule, reward rule, share accounting or payout setting changed. The automatic sync policy retains paired FractalSync and legacy requests for up to 2,000 block hashes. Older peers continue to support their existing protocols. They cannot supply the new exact-tip response.

LiveSeal still waits for advancing heads. The mining check cannot approve a downloaded checkpoint, clear a durable recovery marker or override a missing or invalid store. Use ordinary automatic mode when testing the new recovery path. Its two supporting peers must be other upgraded nodes.

## What remains to test

The directed tests cover the readiness rules, simulated pauses and restarts, direct loopback messages, conflicting replies and miner preflight. Sustained block production, accepted ASIC shares after recovery, and the frequency of intermittent holds on a busy mixed-version Mainnet archive require field confirmation. Please report the exact version, upgrade path, pause duration, head ages, peer capabilities and readiness codes. Keep keys, credentials, private network details and unredacted logs out of public issues.
