#!/usr/bin/env bash
# Exercise the same address loader used by nodeworker without starting a container.
set -euo pipefail
cd "$(dirname "$0")/runtime"
umask 077
dir=$(mktemp -d)
trap 'rm -f -- "$dir/address"; rmdir -- "$dir"' EXIT
addr=0x0000000000000000000000000000000000000001
other=0x0000000000000000000000000000000000000002
grep -Fq 'POOL_WALLET_PUBLIC_REQUIRED: ${POOL_WALLET_PUBLIC_REQUIRED:-0}' docker-compose.yml
grep -q '^  load_pool_wallet_address$' docker/entrypoint-nodeworker.sh
launch() {
 env -i PATH=/usr/bin:/bin POOL_WALLET_PUBLIC_REQUIRED="$1" POOL_WALLET_PUBLIC_FILE="$dir/address" MINING_ADDRESS="$2" bash --noprofile --norc -euc '
 source docker/pool-wallet-address.sh
 load_pool_wallet_address
 if [[ $POOL_WALLET_PUBLIC_REQUIRED == 1 ]];then
  [[ $MINING_POOL_ADDRESS == "$MINING_ADDRESS" && $POOL_COINBASE_ADDRESS == "$MINING_ADDRESS" &&
     $BDAG_POOL_REWARD_IPC_PATH == /var/lib/bdagStack/pool-reward/reward.sock ]]
 else
  [[ -z ${BDAG_POOL_REWARD_IPC_PATH:-} ]]
 fi'
}
deny() {
 local expected=$1 result
 shift
 if result=$(launch "$@" 2>&1);then echo 'Unsafe pool startup' >&2;exit 1;fi
 [[ "$result" == "$expected" ]]
}
launch 0 ''
deny 'Pool public wallet address is unavailable' 1 "$addr"
printf '%s\n' "$addr" > "$dir/address"
launch 1 "$addr"
deny 'Configured address differs from the pool wallet' 1 "$other"
echo 'PASS node-only, missing public address, matching reward IPC and inconsistent beneficiary'
