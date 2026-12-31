# Rebuild Linux AMD64

Use a Linux x86-64 host, Go 1.26.9, GCC, glibc development headers, Bash, GNU coreutils, Python 3.12 and zlib. The local Go module proxy and replaced modules ship with the source. Leave go.mod and go.sum unchanged. No Git working tree is required.

Extract SOURCE.zip with unzip, change into source and use a writable build directory outside this tree.

```sh
export BUILD_ROOT="$(mktemp -d)"
export GOMODCACHE="$BUILD_ROOT/modules"
bash rebuild.sh amd64
python3 -B assemble.py "$BUILD_ROOT/amd64" "$BUILD_ROOT/output"
```

The recipe builds eleven executables. Compare the SHA-256 values with BUILD.json in the original package. The node uses the ordinary ASIC compatibility release tag. Matching compiler, system libraries and archive tooling are necessary for byte comparisons. Docker builds use external base images and distribution packages. Their image IDs are outside the deterministic archive comparison.

## Offline regression checks

Run the tests as an unprivileged user. Use the bundled local proxy. The loopback tests need network namespace support. The pool database tests need an isolated PostgreSQL test instance and synthetic records.

```sh
export GOPROXY="file://$PWD/go-module-proxy" GOTOOLCHAIN=local GOWORK=off
(cd node && bash scripts/ci/check-mainnet-peer-sync.sh)
(cd node && bash scripts/ci/check-rc1-reliability.sh)
(cd node && python3 -B scripts/ci/qa.py check --plan qa/rc1-input-bounds.json --out "$BUILD_ROOT/qa")
(cd node && python3 -B scripts/ci/qa.py race --plan qa/rc1-legacy-wire-integration.json --out "$BUILD_ROOT/qa")
(cd node && python3 -B scripts/ci/qa.py control --out "$BUILD_ROOT/qa")
(cd node && go test -count=1 ./core/shutdown -run '^TestServiceBinaryReadability$')
(cd node && go test -count=1 -tags ordinary_asic_compat_release,liveseal_hash_fixture,liveseal_two_stage_fixture,liveseal_incremental_fixture ./core/liveseal ./cmd/bdag -run 'TestLiveHashPairRestoresRunningNormalFixture|TestFixtureOneBackup|TestCompactCurrent')
(cd stack/installer/bdagrig && go test -count=1 -buildvcs=false ./...)
```

The node test plan is in node/qa/rc1.json. The remaining directories contain the pool, the two dashboards, the command-line installer, the release runtime and dependency notices. The separately included contracts are reference source and are not activated by this package.

Public Mainnet headers and paired commitments for the two-block LiveSeal test are embedded in its Go test file. The release build excludes private, opt-in field experiments. Use the build flags above. The command line installer supports the packaged local release through portable. Its separate older remote installation channel is outside this package.
