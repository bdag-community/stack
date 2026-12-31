# BlockDAG v0.3.0 RC1 · Linux AMD64

[Maintainer guide and component map](MAINTAINERS.md) · [FractalSync and legacy behavior](SYNC.md) · [Tests, troubleshooting and evidence](VALIDATION.md)

This review covers the portable Mainnet 1404 candidate. The [operator guide and changelog](https://github.com/bdag-community/bdag-stack-releases/pull/7) describe the changes since v0.2.0 RC3. The current public installer and publication workflows remain unchanged.

## What to review

- [Installer](../../../installer/bdagrig) and [portable launcher](portable) handle profile selection, executable permissions, fresh RPC credentials, data preservation and rollback. Review [the upgrade procedure](UPGRADE.md) before stopping an older installation.
- [Runtime](runtime/docker-compose.yml) includes node, pool and dashboard integration. New pools start with automatic payments off. Check the public beneficiary and journal before directing miners to an installation.
- [Startup checks](runtime/docker/entrypoint-nodeworker.sh) guard incomplete paired data. A normal node seeks FractalSync providers and can use successive legacy requests of up to 2,000 block hashes. It needs independent evidence to accept state. A peer-constrained connection can still stall.
- The [build instructions](BUILD.md), [rebuild script](rebuild.sh) and [assembler](assemble.py) run from the complete `source/` directory in the candidate's `SOURCE.zip`. That archive also contains the node and pool code, historical inputs, module proxy and notices. This directory alone cannot rebuild those components.

## Compare the exact candidate

From the repository root on Linux with Python 3.12, pass the original archive to the verifier. It reads the tarball without running it, checks all 11 [program digests](programs.sha256), checks the nested source archive and compares the reviewed files with the source. Allow temporary disk space for the nested ZIP.

```sh
rc=release/candidates/v0.3.0-rc1
python3 -IB "$rc/verify_candidate.py" /path/to/bdag-community-v0.3.0-rc1-linux-amd64.tar.gz
python3 -IB "$rc/test-pair-launcher.py"
bash "$rc/test-wallet-startup.sh"
(cd installer/bdagrig && go test -mod=readonly -buildvcs=false ./...)
```

| Input | SHA-256 |
| --- | --- |
| Linux AMD64 archive | `d9f91aa602140743959479966c99f0793896cf0b68b4fda8fd30445c6a2eb06b` |
| Embedded SOURCE.zip | `dadf826ad0411e5560894c39347a164272dbf2c4eef84f66a5bef5360b24d7db` |

The installer README in this PR clarifies the Community repositories and availability of the unsigned trial. The verifier excludes that documentation file from the checkout comparison. The original is covered by the pinned source ZIP digest.

## Scope of this review

The tested installer, runtime and build scripts are staged alongside the current release process. The archive was reproduced from a clean offline build. A passing comparison establishes file identity. It does not sign the package, guarantee that reachable peers will stay connected or establish live mining.

No tag, automatic payment, deployment or publishing job is started by these changes. Review the complete source with the supplied candidate before promotion. Use the Community signing and release process for public distribution.
