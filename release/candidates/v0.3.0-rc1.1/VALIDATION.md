# Testing mining continuity on RC1.1

Use a controlled test group. Preserve an existing working reference and a verified rollback. Keep real payouts disabled on the test installation. Never pause a production network to reproduce a lab scenario.

1. Record the package digest, node version, start mode, network ID and both genesis identities. Compare the native hash and root plus the EVM number, hash and root at a common verified order. Exclude a node with a conflicting or incomplete store.
2. With other miners operating, restart one test node. Confirm the same stores reopen. Sample template health, an actual template request, both heads and the accepted-share counter for the same worker every two seconds over at least two minutes. Retain failures and missing samples.
3. In a controlled, isolated setup, test three upgraded nodes with direct sessions and distinct addresses. Exercise steady production, a same-height replacement, a 120-second quiet interval, an interval of at least 200 seconds, and a simultaneous restart. A successful restart must produce its own successor without an outside miner. Confirm continued progress beyond the first few blocks. Check both heads and the next accepted work.
4. Repeat with older peers while an honest source continues to advance. Check that no historical transfer is granted unchecked approval. A stationary group with fewer than two supporting peers should wait safely. A divergent native root, divergent EVM root, missing local state, peer lead, expired evidence or unfinished transfer must not authorize stationary mining.
5. Compare an archive under load with its own prior baseline. Report the full time series, refusal durations and causes. One successful RPC, two visible peers, a template preflight or a higher order alone is insufficient evidence of sustained mining.

## Optional offline summary

`check-mining-window.py` reads a local JSON object with a `samples` array. Each sample needs a UTC timestamp `utc`, integer `native` and `evm` heights, the health booleans `get_block_template_ready`, `mineable_now` and `submit_ready`, and a cumulative integer `accepted_shares` for the same worker. The health fields may be nested under `health`. Add `get_block_template_reason_code` to identify refusals. Keep each file limited to a single build, worker and uninterrupted measurement period. Use a fresh window after a planned restart.

```sh
python3 -IB check-mining-window.py --self-test
python3 -IB check-mining-window.py samples.json
```

The strict diagnostic reports a continuous window only if every sample is ready for templates and submission, both heads advance without a regression, the same worker gains an accepted share, and the series spans at least 120 seconds without gaps over five seconds. This diagnostic is deliberately sensitive. A missed sample, a reorganization or a slow worker can also make it fail. Investigate the reason before attributing a failed window to the node. It has no network access and does not establish consensus, block production or payment.
