from __future__ import annotations

import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[2]
ENTRYPOINT = ROOT / "docker" / "entrypoint-nodeworker.sh"


class NodeworkerEntrypointTest(unittest.TestCase):
    def run_entrypoint(
        self,
        extra_env: dict[str, str],
    ) -> subprocess.CompletedProcess[str]:
        env = {
            "PATH": os.environ.get("PATH", ""),
            "BDAG_ENTRYPOINT_PRINT_NODE_FLAGS": "1",
            "BDAG_NODE_START_GUARD_ENABLED": "0",
        }
        env.update(extra_env)
        with tempfile.TemporaryDirectory() as tmp:
            fake_node = Path(tmp) / "fake-node"
            fake_node.write_text(
                "\n".join(
                    [
                        "#!/usr/bin/env bash",
                        'if [ "${1:-}" = "--help" ]; then',
                        "  exit 0",
                        "fi",
                        "exit 0",
                        "",
                    ]
                ),
                encoding="utf-8",
            )
            fake_node.chmod(0o755)
            return subprocess.run(
                [
                    "bash",
                    str(ENTRYPOINT),
                    "nodeworker",
                    f"--node-binary={fake_node}",
                    f"--node-args=--datadir={tmp}",
                ],
                env=env,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )

    def assert_stdout_contains(self, result: subprocess.CompletedProcess[str], needle: str) -> None:
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(needle, result.stdout)

    def test_node_start_guard_blocks_chain_incident_state(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            control = Path(tmp) / "automation-control.json"
            control.write_text(
                '{"schema_version":1,"state":"chain_incident","owner":"unit","owner_unit":"unit"}\n',
                encoding="utf-8",
            )
            result = self.run_entrypoint(
                {
                    "BDAG_NODE_START_GUARD_ENABLED": "1",
                    "BDAG_AUTOMATION_CONTROL_FILE": str(control),
                }
            )

        self.assertEqual(78, result.returncode)
        self.assertIn(
            "refusing to start node: operator set automation control state to chain_incident", result.stderr
        )

    def test_node_start_guard_allows_normal_state(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            control = Path(tmp) / "automation-control.json"
            control.write_text(
                '{"schema_version":1,"state":"normal","owner":"unit","owner_unit":"unit"}\n',
                encoding="utf-8",
            )
            result = self.run_entrypoint(
                {
                    "BDAG_NODE_START_GUARD_ENABLED": "1",
                    "BDAG_AUTOMATION_CONTROL_FILE": str(control),
                }
            )

        self.assert_stdout_contains(result, "NODE_ARGS_APPEND=")

    def test_print_mode_reports_node_args_append(self) -> None:
        result = self.run_entrypoint({"NODE_ARGS_APPEND": "--miner --maxpeers=160"})

        self.assert_stdout_contains(result, "NODE_ARGS_APPEND=--miner --maxpeers=160")

    def test_print_mode_reports_empty_node_args_append(self) -> None:
        result = self.run_entrypoint({})

        self.assert_stdout_contains(result, "NODE_ARGS_APPEND=")

    def test_print_mode_enables_native_metrics_collection_by_default(self) -> None:
        result = self.run_entrypoint({})

        self.assert_stdout_contains(result, "--metrics")

    def test_print_mode_preserves_explicit_metrics_flag(self) -> None:
        result = self.run_entrypoint({"NODE_ARGS_APPEND": "--metrics=false"})

        self.assert_stdout_contains(result, "NODE_ARGS_APPEND=--metrics=false")

    def test_print_mode_does_not_emit_removed_sync_flags(self) -> None:
        result = self.run_entrypoint(
            {
                "NODE_ARGS_APPEND": "--cache=1024",
            }
        )

        self.assert_stdout_contains(result, "NODE_ARGS_APPEND=--cache=1024")
        combined = result.stdout + result.stderr
        self.assertNotIn("FAST", combined.upper())
        self.assertEqual("", result.stderr)

    def test_bootstrap_peer_env_does_not_mutate_node_args(self) -> None:
        peer_a = "/ip4/10.0.0.2/tcp/8150/p2p/16Uiu2HAm11111111111111111111111111111111111111111"
        peer_b = "/ip4/10.0.0.3/tcp/8150/p2p/16Uiu2HAm22222222222222222222222222222222222222222"
        result = self.run_entrypoint({"BOOTSTRAP_PEER_ADDRESSES": f"{peer_a},{peer_b}"})

        self.assert_stdout_contains(result, "NODE_ARGS_APPEND=--metrics")
        self.assertNotIn(f"--addpeer={peer_a}", result.stdout)
        self.assertNotIn(f"--addpeer={peer_b}", result.stdout)
        self.assertNotIn(f"--bootstrapnode={peer_a}", result.stdout)

    def test_explicit_bootstrapnode_arg_is_preserved(self) -> None:
        peer = "/ip4/10.0.0.2/tcp/8150/p2p/16Uiu2HAm11111111111111111111111111111111111111111"
        explicit = "/ip4/10.0.0.9/tcp/8150/p2p/16Uiu2HAm99999999999999999999999999999999999999999"
        result = self.run_entrypoint(
            {
                "BOOTSTRAP_PEER_ADDRESSES": peer,
                "NODE_ARGS_APPEND": f"--bootstrapnode={explicit}",
            }
        )

        self.assert_stdout_contains(result, f"--bootstrapnode={explicit}")
        self.assertNotIn(f"--addpeer={peer}", result.stdout)
        self.assertNotIn(f"--bootstrapnode={peer}", result.stdout)

    def test_node_mining_env_appends_guard_args_without_forcing_rpc_module(self) -> None:
        result = self.run_entrypoint(
            {
                "BDAG_ENABLE_NODE_MINING": "1",
                "BDAG_NODE_MINING_ARGS": (
                    "--miner --miningaddr=0xA1Ee1005c4Ff181e93e717D2C624554b66AB7DFc"
                ),
            }
        )

        self.assert_stdout_contains(result, "--miner")
        self.assert_stdout_contains(result, "--miningaddr=0xA1Ee1005c4Ff181e93e717D2C624554b66AB7DFc")
        self.assertNotIn("--allowminingwhennearlysynced", result.stdout)
        self.assertNotIn("--allowsubmitwhennotsynced", result.stdout)

    def test_node_mining_env_derives_args_from_pool_address_when_blank(self) -> None:
        address = "0xA1Ee1005c4Ff181e93e717D2C624554b66AB7DFc"
        result = self.run_entrypoint(
            {
                "BDAG_ENABLE_NODE_MINING": "1",
                "BDAG_NODE_MINING_ARGS": "",
                "MINING_POOL_ADDRESS": address,
            }
        )

        self.assert_stdout_contains(result, "--miner")
        self.assert_stdout_contains(result, f"--miningaddr={address}")
        self.assertNotIn("--allowminingwhennearlysynced", result.stdout)
        self.assertNotIn("--allowsubmitwhennotsynced", result.stdout)

    def test_wallet_address_is_used_when_node_templates_are_enabled(self) -> None:
        address = "0xA1Ee1005c4Ff181e93e717D2C624554b66AB7DFc"
        with tempfile.TemporaryDirectory() as tmp:
            public = Path(tmp) / "wallet-address"
            public.write_text(address + "\n", encoding="utf-8")
            result = self.run_entrypoint({"POOL_WALLET_PUBLIC_FILE": str(public), "BDAG_ENABLE_NODE_MINING": "1"})
            self.assert_stdout_contains(result, f"--miningaddr={address}")
            self.assert_stdout_contains(result, "--miner")
            disabled = self.run_entrypoint({"POOL_WALLET_PUBLIC_FILE": str(public), "BDAG_ENABLE_NODE_MINING": "0"})
            self.assertEqual(disabled.returncode, 0, disabled.stderr)
            self.assertNotIn("--miner", disabled.stdout)

    def test_nodeworker_enables_mining_readiness_recovery_by_default(self) -> None:
        result = self.run_entrypoint({})

        self.assert_stdout_contains(result, "--health.mining-readiness-timeout=30m")
        self.assert_stdout_contains(result, "--health.mining-readiness-grace=20m")

    def test_node_mining_env_rejects_zero_derived_address(self) -> None:
        result = self.run_entrypoint(
            {
                "BDAG_ENABLE_NODE_MINING": "1",
                "BDAG_NODE_MINING_ARGS": "",
                "MINING_POOL_ADDRESS": "0x0000000000000000000000000000000000000000",
                "MINING_ADDRESS": "",
                "POOL_COINBASE_ADDRESS": "",
            }
        )

        self.assertNotEqual(result.returncode, 0)
        self.assertIn("no valid non-zero mining address", result.stderr)

    def test_node_mining_env_allows_blockdag_and_miner_rpc_modules(self) -> None:
        result = self.run_entrypoint(
            {
                "BDAG_ENABLE_NODE_MINING": "1",
                "BDAG_NODE_MODULES": "Blockdag,miner",
                "BDAG_NODE_MINING_ARGS": (
                    "--miner --miningaddr=0xA1Ee1005c4Ff181e93e717D2C624554b66AB7DFc"
                ),
            }
        )

        self.assert_stdout_contains(result, "--modules=Blockdag")
        self.assert_stdout_contains(result, "--modules=miner")

    def test_entrypoint_prepares_runtime_config_before_privilege_drop(self) -> None:
        entrypoint = ENTRYPOINT.read_text(encoding="utf-8")
        prepare_index = entrypoint.index("prepare_runtime_configfile \"$@\"")
        exec_index = entrypoint.index("exec setpriv --reuid bdagStack --regid bdagStack --clear-groups -- \"$@\"")

        self.assertIn("rewrite_node_args_configfile", entrypoint)
        self.assertIn("runuser -u bdagStack -g bdagStack -- test -r \"$config_file\"", entrypoint)
        self.assertIn("chown bdagStack:bdagStack \"$runtime_config\"", entrypoint)
        self.assertIn("chmod 0600 \"$runtime_config\"", entrypoint)
        self.assertLess(prepare_index, exec_index)

    def test_default_shutdown_timeout(self) -> None:
        self.assert_stdout_contains(self.run_entrypoint({}), "--shutdown-timeout=15m")

    def test_snapshot_bootstrap_preserves_partial_pairs(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            data = root / "mainnet"
            data.mkdir()
            marker = root / "imported"
            node = root / "node"
            node.write_text(f"#!/bin/sh\ntouch '{marker}'\n", encoding="utf-8")
            node.chmod(0o755)
            (data / "snapshot.bdsnap").write_text("snapshot", encoding="utf-8")
            script = 'source <(sed "/^node_start_guard$/,$ d" "$1"); maybe_http_snapshot_bootstrap nodeworker "--node-binary=$2" "--node-args=--datadir=$3"'
            env = {"PATH": os.environ.get("PATH", ""), "BDAG_SNAPSHOT_NODE_BINARY": str(node)}
            for part in ("BdagChain", "bdageth", "metaData"):
                path = data / part
                path.write_text("preserve", encoding="utf-8")
                result = subprocess.run(["bash", "-c", script, "test", str(ENTRYPOINT), str(node), str(root)], env=env, capture_output=True, text=True)
                self.assertNotEqual(result.returncode, 0, part)
                self.assertEqual(path.read_text(), "preserve")
                self.assertFalse(marker.exists())
                path.unlink()
            (data / "BdagChain").mkdir()
            (data / "bdageth").mkdir()
            result = subprocess.run(["bash", "-c", script, "test", str(ENTRYPOINT), str(node), str(root)], env=env, capture_output=True, text=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertFalse(marker.exists())


if __name__ == "__main__":
    raise SystemExit(unittest.main())
