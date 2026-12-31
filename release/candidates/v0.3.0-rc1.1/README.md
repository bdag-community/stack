# Review the v0.3.0 RC1.1 mining patch

This directory contains the exact change from the Linux AMD64 RC1 `SOURCE.zip` to RC1.1, including the modified node, its regression tests and the packaging version change. The source of the original review is the portable archive described in [Stack #6](https://github.com/bdag-community/stack/pull/6). This patch is independent of the merge order of that PR. It does not switch an installation, publish a GitHub Release, edit the signing workflow or change the default deployed version.

The complete original node is outside the Stack checkout. Apply the patch under the `source` directory of the verified RC1 archive. The resulting source is also included directly in the RC1.1 package. Keep the original and use an empty temporary working directory. Never apply this patch to a running installation.

## Verify the source

| Input | SHA-256 |
| --- | --- |
| Original RC1 tarball | `d9f91aa602140743959479966c99f0793896cf0b68b4fda8fd30445c6a2eb06b` |
| Original RC1 `SOURCE.zip` | `dadf826ad0411e5560894c39347a164272dbf2c4eef84f66a5bef5360b24d7db` |
| RC1.1 tarball | `3c8913f42074f0a347b37501ba799db49bfe28f0abaad99d9377fc8fd5c1df4f` |
| RC1.1 `SOURCE.zip` | `0f03e36a8d9085c23c6281964d88a8d3d39f2deeff836dbcb6c227dc48a9e7c3` |
| RC1.1 node | `a8f2418ab3df16ab71ce259d1f7033da14d565ec19f1777b8424fdc752c7f3c5` |
| `RC1-to-RC1.1.patch` | `183fbf745db39f9d2bcda789625981fc6993b3bb02971e206f552805c43d5177` |

With Python 3.11 or later and GNU patch, run this from the directory containing this guide.

```sh
python3 -IB verify-patch.py /path/to/RC1/SOURCE.zip /path/to/RC1.1/SOURCE.zip
```

The verifier pins both ZIPs and the exact patch, applies it with zero fuzz in an empty temporary directory and compares every file. It does not run a node. A changed input must fail. For a rebuild, extract RC1.1, then follow `source/BUILD.md`. The release uses Go 1.26.9, Linux AMD64 and the ordinary ASIC compatibility build. Run the following from `source` as an unprivileged user in an isolated test environment with loopback available.

```sh
export GOPROXY="file://$PWD/go-module-proxy" GOTOOLCHAIN=local GOWORK=off
cd node
bash scripts/ci/check-stationary-mining.sh
bash scripts/ci/check-mainnet-peer-sync.sh
bash scripts/ci/check-rc1-reliability.sh
go test -p 1 -count=3 -race -tags ordinary_asic_compat_release -run '^Test(Stationary.*|RC1ReportedTransitions|FractalCatchupResumesAfterCrash|ProductionNeedsBothAdvancingHeads|MainnetColdComparison)$' ./p2p ./services/miner
```

## What to challenge

Review the changed watch, pending clock and miner readiness call together. A changed snapshot gets a fresh sample. Invalid or unavailable state still fails. Time alone cannot approve an old pair. Two independent checks must match the exact local native and EVM selection on current admitted sessions. An explicit discrepancy cancels a round. A corroborated predecessor permits only validated intake. Verify that the hard hold, first successor, backed-off peer, stale evidence, failed stage and advancing-head requirements remain covered.

The [change log](CHANGELOG.md) and [test protocol](VALIDATION.md) distinguish the measured evidence from remaining field work. These are review materials for an unsigned candidate. The formal signed production workflow needs its own version manifest and component revision review.
