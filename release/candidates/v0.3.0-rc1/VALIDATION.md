# RC1 verification and regression guide

[Maintainer guide](MAINTAINERS.md) · [Synchronization](SYNC.md) · [Build and broader test suite](BUILD.md)

## Start with a claim you can disprove

Write down the intended user outcome, exact package digest, starting data, effective options, network conditions, one expected failure, one success and the stop or rollback condition. First ask whether the test could pass while a user still fails. If so, add the observation that separates those outcomes.

For example, a receiver can verify every byte and keep the previous pair selected. The decisive check is to reopen, read the **selected** stores and compare both commitments at the agreed order, then sample both heads again. A larger transfer counter cannot answer that question.

### Identify the build before testing it

| Object | SHA-256 |
| --- | --- |
| Linux AMD64 tarball | `d9f91aa602140743959479966c99f0793896cf0b68b4fda8fd30445c6a2eb06b` |
| Embedded `SOURCE.zip` | `dadf826ad0411e5560894c39347a164272dbf2c4eef84f66a5bef5360b24d7db` |
| `blockdag-node` | `56cef0475dc07b1006df9def62ca43e2548ad2e6f2531b3832e779de627b8517` |

Run the [Stack verification commands](README.md#compare-the-exact-candidate) from the repository root. The verifier reads the original tarball, checks the nested ZIP and executable digests and compares the 256 covered files. It checks the source inventory count of 6,212. Verify correspondence of any additional component files separately. A successful comparison cannot identify an unverified remote branch.

For a negative control, pass an unrelated short file as the archive. Expect a nonzero result at the archive digest check. Verify that no deployment changed. For a rebuild use [BUILD.md](BUILD.md), the exact toolchain and clean outputs. The tarball comparison excludes subsequent Docker base-image and package downloads.

### Run focused checks from the embedded source

Use the Linux AMD64 build prerequisites. Run as an unprivileged user in a disposable checkout with loopback networking available. No live peers, wallet or production database are required. Start in the extracted `source/` directory. The following groups were exercised against this candidate.

```bash
set -eu
export GOTOOLCHAIN=local GOWORK=off GOENV=off GOFLAGS=-mod=readonly
export GOPROXY="file://$PWD/go-module-proxy"
(
  cd node
  go test -v -count=1 -buildvcs=false -tags ordinary_asic_compat_release \
    ./p2p ./p2p/fastsync ./core/blockchain ./core/shutdown \
    -run '^Test(ReferralIndependence|PeerOnlyMainnetEvidence|MainnetRejectBackoffRequiresNewProof|FractalCatchupAtStartAndWhileRunning|FractalCatchupResumesAfterCrash|HistoryOfferArbitration|ShortRecoveryWindow|ProductionNeedsBothAdvancingHeads|PeerBaseRecoveryReadsOnce|MainnetHistoricalReferencePair|ServiceBinaryReadability)$'
)
(
  cd pool
  go test -v -count=1 -buildvcs=false ./internal/pool/server \
    -run '^TestAssigned(TargetExact|CreditAndRetarget)$'
)
```

Check for **11 node tests and two pool tests** by name. A successful command with zero selected tests is a failed test plan. Look for skips. A local socket permission error is a harness failure. Reproduce with isolated loopback before diagnosing the network code. Keep the failure, correction and rerun result.

| Risk | Test or fixture | What should be observable |
| --- | --- | --- |
| Several referrals inflate witness count | `TestReferralIndependence`, `TestPeerOnlyMainnetEvidence` | Reported peers do not become votes. Matching, duplicated, incomplete and conflicting records take distinct paths. |
| A rejected peer rejoins on a timer alone | `TestMainnetRejectBackoffRequiresNewProof` | Backoff expires and a new proof is still required. |
| Lag detection runs only at startup | `TestFractalCatchupAtStartAndWhileRunning`, `TestFractalCatchupResumesAfterCrash` | A running node can return to catch-up and unfinished work survives restart. |
| Fallback suppresses an active offer or starves short recovery | `TestHistoryOfferArbitration`, `TestShortRecoveryWindow` | Brief preference is bounded and a contradiction still blocks intake. |
| A refresh repeats expensive work or trusts changed files | `TestPeerBaseRecoveryReadsOnce` | Check unchanged, changed, cancelled, replaced and pre-existing inputs. A local receipt never counts as a witness. |
| A historical case becomes a general bypass | `TestMainnetHistoricalReferencePair` | The specific adjacent record is checked. Altered inputs must not gain a blanket exception. |
| Readiness follows a single moving counter | `TestProductionNeedsBothAdvancingHeads` | Both committed heads must progress. Exercise rollback and replacement. |
| Running executable cannot be read by its own service | `TestServiceBinaryReadability` and the packaged restart rehearsal | Verify service identity, permissions, clean close and disk state. |
| Share credit uses the wrong work | `TestAssignedTargetExact`, `TestAssignedCreditAndRetarget` | Check the assigned boundary and job identity across a retarget. Verify durable credit separately. |

For a fix, preserve the failing input and demonstrate failure on the old behavior, success on the correction and refusal of the nearest invalid case. Exercise the changed component boundary, race tests for concurrency, process restarts for persistence and the packaged path for an installer change. Check test registration as well as test code. A test omitted from CI cannot prevent a recurrence.

## What was demonstrated

The original package qualification recorded 135 Mainnet checks, 41 reliability checks and 90 launcher checks, a cold offline rebuild, packaged process reopen and a disposable pool and restore exercise. For SSZ and SSZ-Snappy, the controlled legacy fixture covered 4,001 bodies, short replies, a reset and reuse of previously retained bodies. Compose upgrade and rollback were simulated. The package test did not broadcast a payment.

These observations support the exact tested components. Earlier candidates reached Mainnet tips in the field. Avoid attributing their elapsed times or live outcomes to this digest. On the evidence accompanying this review, unattended live activation, a full legacy-only Mainnet run, live mining through payment and a complete live backup cycle remain separate claims.

## How to qualify an authorized field run

| Starting point | What to change or observe | Pass evidence |
| --- | --- | --- |
| Empty normal node | Fresh home and volumes, normal internet, automatic discovery, no supplied peers, preloaded data, special route or external logs | Identity and genesis, first session, source capabilities, independent evidence, accepted pair, actual reopened stores and ordinary sync under three minutes |
| Returning node | Record downtime and starting age. Include an interruption and a new provider offer. | Correct local reuse, only missing data requested where possible, changed data rejected, no premature activation, two heads advancing after restart |
| Older peers only | Controlled compatibility cohort, then reintroduce a paired provider | Successive corroborated windows, bounded requests, short-reply recovery and renewed selection of a faster route when eligible |
| Adverse conditions | Duplicate addresses, stale evidence, conflicting state, lost connection and inadequate scratch space in separate cases | No false votes or unsafe switch. Verified prior state survives. Retrying resumes when the failed prerequisite is restored. |
| Production features | Observe a node without miners first. Test a pool, wallet continuity and optional LiveSeal independently. | No premature mining or backup. Record actual accepted work, durable credit, baseline, increment and isolated restore as separate results. |

At each observation preserve UTC, build, user entry point, role, selected generation, network, native order and hash, EVM height and hash, both header ages and the comparison boundary. Record witness diversity, useful suppliers, unique bytes received, reused bytes, elapsed time by phase and available disk. Keep private operational data out of public reports.

**Stop repeating an unchanged experiment.** If recovery read the same file twice, measure file opens under a controlled refresh before another multi-hour run. If a connection never completed, inspect the effective network path before tuning piece sizes. A negative control or a new observation should change the next decision.

**Close the loop.** Report the last proven outcome, the first remaining discrepancy, the narrow correction and the independent recheck. Reuse results only when their inputs and dependencies are unchanged. Verify the actual public artifact and download instructions after authorized promotion.
