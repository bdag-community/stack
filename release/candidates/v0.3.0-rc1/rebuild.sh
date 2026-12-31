#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
export GOTOOLCHAIN=local GOWORK=off GOENV=off GOFLAGS=-mod=readonly GOOS=linux GOARCH=amd64 GOAMD64=v1 CC=gcc
[[ "${1:-amd64}" == amd64 && "$(go env GOVERSION)" == go1.26.9 && "$(uname -m)" == x86_64 ]] || { echo 'Requires Linux AMD64 and Go 1.26.9' >&2;exit 1; }
export GOPROXY="file://$PWD/go-module-proxy"
o="${BUILD_ROOT:-$PWD/rebuilt}/$GOARCH"
mkdir -p "$o"
o=$(realpath "$o")
build() {
 local d=$1 cgo=$2 name=$3 pkg=$4
 shift 4
 echo "$GOARCH $name"
 (cd "$d"; CGO_ENABLED="$cgo" go build -mod=readonly -trimpath -buildvcs=false "$@" -o "$o/$name" "$pkg")
}
for n in bdag nodeworker;do
 p=$n; if [ "$n" = bdag ];then p=blockdag-node;fi
 build node 1 "$p" "./cmd/$n" -tags ordinary_asic_compat_release -ldflags '-s -w -X github.com/BlockdagNetworkLabs/bdag/version.ReleaseTag=v0.3.0-rc1'
done
build pool 1 mining-pool ./cmd/pool
for n in dashboard-api pool-wallet-init pool-payer pool-schema-init;do build pool 1 "$n" "./cmd/$n"; done
build pool 0 poolworker ./cmd/poolworker
build redis-dash 0 dashboard .
build node-dashboard 0 node-dashboard .
build stack/installer/bdagrig 0 bdagrig ./cmd/bdagrig
(cd "$o";sha256sum *)
