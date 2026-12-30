#!/usr/bin/env bash
# Fix ownership of persisted paths on every container start. Docker volumes are
# often populated as root, which prevents bdagStack from opening chain data.
set -euo pipefail

timestamp_iso() {
  date -Is 2>/dev/null || date '+%Y-%m-%dT%H:%M:%S%z'
}

log() {
  printf '[%s] node-entrypoint: %s\n' "$(timestamp_iso)" "$*" >&2
}

if [[ -n ${POOL_WALLET_PUBLIC_FILE:-} || ${POOL_WALLET_PUBLIC_REQUIRED:-0} == 1 ]]; then
  source "$(dirname -- "$0")/pool-wallet-address.sh"
  load_pool_wallet_address
fi

json_string_value() {
  local key="$1"
  local file="$2"
  sed -n "s/.*\"$key\"[[:space:]]*:[[:space:]]*\"\\([^\"]*\\)\".*/\\1/p" "$file" | head -n 1
}

# node_start_guard is an operator maintenance switch, not a readiness gate.
#
# It used to refuse to start when the automation-control file was missing, on the
# assumption that a controller was always there to write it. Nothing writes it
# now, and a safety interlock that takes down the thing it protects is worse than
# no interlock. An absent file means no operator has paused anything, so start.
# Only an explicit non-normal state holds the node back.
node_start_guard() {
  [ "${BDAG_NODE_START_GUARD_ENABLED:-1}" = "1" ] || return 0
  local control_file state
  control_file="${BDAG_AUTOMATION_CONTROL_FILE:-/var/lib/bdagStack/runtime/automation-control.json}"
  if [ ! -r "$control_file" ]; then
    return 0
  fi
  state="$(json_string_value state "$control_file")"
  if [ -n "$state" ] && [ "$state" != "normal" ]; then
    log "refusing to start node: operator set automation control state to ${state}"
    exit 78
  fi
}

lower_ascii() {
  printf '%s' "${1:-}" | tr '[:upper:]' '[:lower:]'
}

remap_runtime_user() {
  local want_uid="${PUID:-}" want_gid="${PGID:-}"
  local cur_uid cur_gid
  [ -n "$want_uid" ] || [ -n "$want_gid" ] || return 0
  cur_uid="$(id -u bdagStack)"
  cur_gid="$(id -g bdagStack)"
  if [ -n "$want_gid" ] && [ "$want_gid" != "$cur_gid" ]; then
    groupmod -o -g "$want_gid" bdagStack
    log "remapped bdagStack group to gid=$want_gid (was $cur_gid)"
  fi
  if [ -n "$want_uid" ] && [ "$want_uid" != "$cur_uid" ]; then
    usermod -o -u "$want_uid" bdagStack
    log "remapped bdagStack user to uid=$want_uid (was $cur_uid)"
  fi
}

ensure_owned_runtime_dirs() {
  mkdir -p /var/lib/bdagStack/node /var/lib/bdagStack/nodeworker /var/log/bdagStack
  chown bdagStack:bdagStack /var/lib/bdagStack/node /var/lib/bdagStack/nodeworker /var/log/bdagStack || true
}

fix_ownership_if_needed() {
  local mode="${BDAG_ENTRYPOINT_CHOWN_MODE:-needed}"
  local uid gid path mismatched
  case "$mode" in
    never|off|0|false)
      log "recursive ownership repair disabled by BDAG_ENTRYPOINT_CHOWN_MODE=$mode"
      return 0
      ;;
  esac

  uid="$(id -u bdagStack)"
  gid="$(id -g bdagStack)"
  for path in /var/lib/bdagStack/node /var/lib/bdagStack/nodeworker /var/log/bdagStack; do
    [ -e "$path" ] || continue
    mismatched=""
    if [ "$(stat -c '%u:%g' "$path" 2>/dev/null || printf '')" != "$uid:$gid" ]; then
      mismatched="$path"
    elif [ "$mode" = "always" ]; then
      mismatched="$path"
    else
      mismatched="$(find "$path" \( ! -uid "$uid" -o ! -gid "$gid" \) -print -quit 2>/dev/null || true)"
    fi
    [ -n "$mismatched" ] || continue
    log "repairing ownership below $path due to ${mismatched#$path/}"
    chown -R bdagStack:bdagStack "$path" || true
  done
}

nodeworker_arg_present() {
  local key="$1"
  shift
  local arg
  for arg in "$@"; do
    case "$arg" in
      --"$key"|--"$key"=*)
        return 0
        ;;
    esac
  done
  return 1
}

node_arg_value() {
  local key="$1"
  local node_args="$2"
  local next=0
  local word
  for word in $node_args; do
    if [ "$next" = "1" ]; then
      printf '%s\n' "$word"
      return 0
    fi
    case "$word" in
      --"$key"=*)
        printf '%s\n' "${word#*=}"
        return 0
        ;;
      --"$key")
        next=1
        ;;
    esac
  done
  return 1
}

read_config_value() {
  local config_file="$1"
  local key="$2"
  [ -f "$config_file" ] || return 1
  awk -F= -v key="$key" '
    {
      name = $1
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", name)
    }
    name == key {
      value = $0
      sub("^[^=]*=", "", value)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", value)
      print value
      exit
    }
  ' "$config_file"
}

network_datadir() {
  local data_parent="$1"
  local network="$2"
  case "$data_parent" in
    */"$network") printf '%s\n' "$data_parent" ;;
    *) printf '%s/%s\n' "$data_parent" "$network" ;;
  esac
}

node_args_from_argv() {
  local arg
  for arg in "$@"; do
    case "$arg" in
      --node-args=*)
        printf '%s\n' "${arg#*=}"
        return 0
        ;;
    esac
  done
  return 1
}

node_args_contains_word() {
  local node_args="$1"
  local needle="$2"
  local word
  for word in $node_args; do
    [ "$word" = "$needle" ] && return 0
  done
  return 1
}

append_node_arg_once() {
  local flag="$1"
  local node_args="$2"
  if node_args_contains_word "$node_args" "$flag"; then
    return 0
  fi
  NODE_ARGS_APPEND="${NODE_ARGS_APPEND:+$NODE_ARGS_APPEND }$flag"
  export NODE_ARGS_APPEND
}

node_args_contains_prefix() {
  local node_args="$1"
  local prefix="$2"
  local word
  for word in $node_args; do
    case "$word" in
      "$prefix"|"$prefix"=*) return 0 ;;
    esac
  done
  return 1
}

append_node_arg_prefix_once() {
  local flag="$1"
  local node_args="$2"
  local prefix="${flag%%=*}"
  if node_args_contains_prefix "$node_args" "$prefix"; then
    return 0
  fi
  NODE_ARGS_APPEND="${NODE_ARGS_APPEND:+$NODE_ARGS_APPEND }$flag"
  export NODE_ARGS_APPEND
}

apply_node_metrics_runtime_args() {
  local node_args
  node_args="$(node_args_from_argv "$@" || true)"
  append_node_arg_prefix_once "--metrics" "$node_args ${NODE_ARGS_APPEND:-}"
}

rewrite_node_args_configfile() {
  local node_args="$1"
  local config_file="$2"
  local rewritten="" word skip_next=0 saw_configfile=0
  for word in $node_args; do
    if [ "$skip_next" = "1" ]; then
      skip_next=0
      continue
    fi
    case "$word" in
      --configfile=*)
        rewritten="${rewritten:+$rewritten }--configfile=$config_file"
        saw_configfile=1
        ;;
      --configfile)
        rewritten="${rewritten:+$rewritten }--configfile=$config_file"
        skip_next=1
        saw_configfile=1
        ;;
      *)
        rewritten="${rewritten:+$rewritten }$word"
        ;;
    esac
  done
  if [ "$saw_configfile" != "1" ]; then
    rewritten="${rewritten:+$rewritten }--configfile=$config_file"
  fi
  printf '%s\n' "$rewritten"
}

prepare_runtime_configfile() {
  RUNTIME_CONFIGFILE_NODE_ARGS=
  [ "$(id -u)" = 0 ] || return 0

  local node_args config_file runtime_config runtime_dir
  node_args="$(node_args_from_argv "$@" || true)"
  config_file="$(node_arg_value configfile "$node_args" || true)"
  [ -n "$config_file" ] || return 0

  if runuser -u bdagStack -g bdagStack -- test -r "$config_file" 2>/dev/null; then
    return 0
  fi

  if [ ! -r "$config_file" ]; then
    log "node config file is not readable: $config_file"
    exit 1
  fi

  runtime_config="${BDAG_RUNTIME_CONFIGFILE:-${BDAG_EPHEMERAL_DIR:-/run/bdag-ephemeral}/node.conf}"
  runtime_dir="$(dirname "$runtime_config")"
  mkdir -p "$runtime_dir"
  cp "$config_file" "$runtime_config"
  chown bdagStack:bdagStack "$runtime_config"
  chmod 0600 "$runtime_config"
  RUNTIME_CONFIGFILE_NODE_ARGS="$(rewrite_node_args_configfile "$node_args" "$runtime_config")"
  log "prepared bdagStack-readable node config copy: $runtime_config"
}

apply_node_mining_runtime_args() {
  case "${BDAG_ENABLE_NODE_MINING:-auto}" in
    auto|AUTO)
      # A fresh install without a usable payout stays available for sync.
      select_node_mining_address >/dev/null || return 0
      ;;
    1|true|TRUE|yes|YES|on|ON) ;;
    *) return 0 ;;
  esac

  local node_args modules word mining_args
  node_args="$(node_args_from_argv "$@" || true)"
  modules="${BDAG_NODE_MODULES:-}"
  if [ -n "$modules" ]; then
    modules="$(printf '%s' "$modules" | tr ',' ' ')"
    for word in $modules; do
      [ -n "$word" ] || continue
      append_node_arg_once "--modules=${word}" "$node_args ${NODE_ARGS_APPEND:-}"
    done
  fi
  mining_args="${BDAG_NODE_MINING_ARGS:-}"
  if [ -z "$mining_args" ]; then
    local mining_addr
    if ! mining_addr="$(select_node_mining_address)"; then
      log "BDAG_ENABLE_NODE_MINING=1 but no valid non-zero mining address is configured; refusing to start mining template support"
      exit 1
    fi
    mining_args="--miner --miningaddr=${mining_addr}"
  fi
  for word in $mining_args; do
    case "$word" in
      --miningaddr=*) append_node_arg_prefix_once "$word" "$node_args ${NODE_ARGS_APPEND:-}" ;;
      --*) append_node_arg_once "$word" "$node_args ${NODE_ARGS_APPEND:-}" ;;
    esac
  done
}

is_nonzero_eth_address() {
  local value lower zero
  value="${1:-}"
  [[ "$value" =~ ^0[xX][0-9a-fA-F]{40}$ ]] || return 1
  lower="$(lower_ascii "$value")"
  zero="0x0000000000000000000000000000000000000000"
  [[ "$lower" != "$zero" ]]
}

select_node_mining_address() {
  local key value
  for key in POOL_COINBASE_ADDRESS MINING_POOL_ADDRESS MINING_ADDRESS; do
    value="${!key-}"
    if is_nonzero_eth_address "$value"; then
      printf '%s\n' "$value"
      return 0
    fi
  done
  return 1
}

env_value_true() {
  case "${1:-}" in
    1|true|TRUE|yes|YES|on|ON|enabled|ENABLED) return 0 ;;
  esac
  return 1
}

# Startup never imports archives. Protect one-sided stores before ownership
# changes or nodeworker can create the missing database in place.
check_node_store_pair() {
  [ "$(basename "${1:-}")" = "nodeworker" ] || return 0
  local args config parent dir
  args="$(node_args_from_argv "$@" || true)"
  parent="$(node_arg_value datadir "$args" || true)"
  if [ -z "$parent" ]; then
    config="$(node_arg_value configfile "$args" || true)"
    if [ -n "$config" ]; then
      if [ ! -r "$config" ]; then
        log "cannot inspect the configured node data path"
        exit 78
      fi
      parent="$(read_config_value "$config" datadir)"
    fi
  fi
  parent="${parent:-/var/lib/bdagStack/node}"
  dir="$(network_datadir "${parent%/}" mainnet)"
  # metaData belongs to P2P. The EVM node key, peer cache and pending
  # transactions can also survive a verified reset of both chain stores.
  # Count actual store paths, including the node's two crash-recovery names.
  # Only the node can re-prove a detached pair under its database lock.
  local path native='' evm=''
  for path in "$dir" "$dir/bdageth" "$dir/BdagChain" "$dir/bdageth/chaindata" \
              "$dir/.rc1-rejected-native" "$dir/.rc1-rejected-evm"; do
    if [[ -L "$path" || ( -e "$path" && ( ! -d "$path" || ! -x "$path" || ! -r "$path" ) ) ]]; then
      log "chain location is indirect or inaccessible, preserve stores for inspection"
      exit 78
    fi
  done
  for path in "$dir/BdagChain" "$dir/.rc1-rejected-native"; do
    [[ -d "$path" ]] || continue
    if [[ -n "$native" ]]; then log "ambiguous native recovery directories"; exit 78; fi
    native="$path"
  done
  for path in "$dir/bdageth/chaindata" "$dir/.rc1-rejected-evm"; do
    [[ -d "$path" ]] || continue
    if [[ -n "$evm" ]]; then log "ambiguous EVM recovery directories"; exit 78; fi
    evm="$path"
  done
  if [[ -z "$native" && -z "$evm" ]]; then
    for path in "$dir/DATASET-MANIFEST.json" "$dir/DATASET-VERIFICATION-RECEIPT.json"; do
      if [[ -e "$path" || -L "$path" ]]; then
        log "managed dataset records without stores, verify the intended data path"
        exit 78
      fi
    done
    return 0
  fi
  if [[ -z "$native" || -z "$evm" ]]; then
    log "incomplete native/EVM store pair, preserve both stores for offline inspection"
    exit 78
  fi
  for path in "$native/CURRENT" "$evm/CURRENT"; do
    if [[ -L "$path" || ( -e "$path" && ( ! -f "$path" || ! -s "$path" ) ) ]]; then
      log "invalid chain store pointer, preserve both stores for offline inspection"
      exit 78
    fi
  done
  if [[ ! -f "$native/CURRENT" && ! -f "$evm/CURRENT" ]]; then
    # An empty directory pair is safe only on a genuinely empty install.
    if [[ "$native" != "$dir/BdagChain" || "$evm" != "$dir/bdageth/chaindata" ]] ||
       ( shopt -s nullglob dotglob; files=("$native"/* "$evm"/*); (( ${#files[@]} != 0 )) ); then
      log "chain store contents without pointers, preserve both stores for offline inspection"
      exit 78
    fi
  fi
  if [[ ( -f "$native/CURRENT" && ! -f "$evm/CURRENT" ) ||
        ( -f "$evm/CURRENT" && ! -f "$native/CURRENT" ) ]]; then
    log "incomplete native/EVM store pair, preserve both stores for offline inspection"
    exit 78
  fi
}

node_start_guard
apply_node_metrics_runtime_args "$@"
apply_node_mining_runtime_args "$@"

if [ -n "${NODE_ARGS_APPEND:-}" ]; then
  args=("$@")
  appended=0
  for i in "${!args[@]}"; do
    if [[ "${args[$i]}" == --node-args=* ]]; then
      args[$i]="${args[$i]} ${NODE_ARGS_APPEND}"
      appended=1
      break
    fi
  done
  if [ "${appended}" -eq 0 ]; then
    args+=("--node-args=${NODE_ARGS_APPEND}")
  fi
  set -- "${args[@]}"
fi

if [ "$(basename "${1:-}")" = "nodeworker" ] && ! nodeworker_arg_present "health.liveness-timeout" "$@"; then
  args=("$@")
  args+=("--health.liveness-timeout=${BDAG_NODEWORKER_LIVENESS_TIMEOUT:-5m}")
  set -- "${args[@]}"
fi

if [ "$(basename "${1:-}")" = "nodeworker" ] && ! nodeworker_arg_present "health.probe-interval" "$@"; then
  args=("$@")
  args+=("--health.probe-interval=${BDAG_NODEWORKER_HEALTH_PROBE_INTERVAL:-2s}")
  set -- "${args[@]}"
fi

if [ "$(basename "${1:-}")" = "nodeworker" ] && ! nodeworker_arg_present "health.mining-readiness-timeout" "$@"; then
  args=("$@")
  args+=("--health.mining-readiness-timeout=${BDAG_NODEWORKER_MINING_READINESS_TIMEOUT:-30m}")
  set -- "${args[@]}"
fi

if [ "$(basename "${1:-}")" = "nodeworker" ] && ! nodeworker_arg_present "health.mining-readiness-grace" "$@"; then
  args=("$@")
  args+=("--health.mining-readiness-grace=${BDAG_NODEWORKER_MINING_READINESS_GRACE:-20m}")
  set -- "${args[@]}"
fi

if [ "${BDAG_ENTRYPOINT_PRINT_NODE_FLAGS:-0}" = "1" ]; then
  printf 'NODE_ARGS_APPEND=%s\n' "${NODE_ARGS_APPEND:-}"
  printf 'NODEWORKER_ARGS=%s\n' "$*"
  exit 0
fi

check_node_store_pair "$@"

if [ "$(id -u)" = 0 ]; then
  remap_runtime_user
  ensure_owned_runtime_dirs
  fix_ownership_if_needed
  prepare_runtime_configfile "$@"
  if [ -n "${RUNTIME_CONFIGFILE_NODE_ARGS:-}" ]; then
    args=("$@")
    for i in "${!args[@]}"; do
      if [[ "${args[$i]}" == --node-args=* ]]; then
        args[$i]="--node-args=${RUNTIME_CONFIGFILE_NODE_ARGS}"
        set -- "${args[@]}"
        break
      fi
    done
  fi
  # nodeworker must receive TERM directly and wait for both databases to close.
  # A runuser parent can kill the worker while the child is still flushing.
  if [ "$(basename "${1:-}")" = nodeworker ]; then
    worker_uid="$(id -u bdagStack)"
    worker_gid="$(id -g bdagStack)"
    worker_home="$(getent passwd bdagStack | cut -d: -f6)"
    if [ "$worker_uid" = 0 ] || [ "$worker_gid" = 0 ] || [ -z "$worker_home" ]; then
      log "refusing invalid nodeworker runtime identity"
      exit 1
    fi
    export HOME="$worker_home" USER=bdagStack LOGNAME=bdagStack
    if ! setpriv --reuid="$worker_uid" --regid="$worker_gid" --groups="$worker_gid" -- /bin/sh -ec 'test -r /usr/local/bin/blockdag-node && test -x /usr/local/bin/blockdag-node'; then
      log "node executable is unreadable or cannot run as the service user"
      exit 1
    fi
    exec setpriv --reuid="$worker_uid" --regid="$worker_gid" --groups="$worker_gid" -- "$@"
  fi
  exec runuser -u bdagStack -g bdagStack -- "$@"
fi
exec "$@"
