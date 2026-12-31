# Upgrade, recovery and rollback

An experimental package with archive digest starting `0387843a` stopped during legacy sync at order 18,200. Do not install it or roll back to it. For a stopped installation preserve the node identity, configuration, last verified data, existing transfer cache and the separate backup repository. Use the corrected package to open the same data. Leave automatic discovery enabled. Confirm both recorded heads and that mining and LiveSeal stay off during catch-up.

The test package beginning `42224528` fixed the native crash but could stay on slower legacy catch-up with older providers. This build also fixes the choice of the historical admission question. Reuse the same data and cache after a verified clean stop. Never force a shutdown to switch versions.

## Before switching

Keep the current version and the keys, configuration and database that belong to it. Confirm the selected installation with `BDAGRIG_HOME` and record its current release, dataset and service status. Keep the old archive and its checksum. Confirm adequate space for the new release, ongoing chain growth, the temporary incoming data and a recovery copy on a separate drive.

For an older installation, check that its effective service user can read and execute the running node file. Check the latest successful durable write or verified backup against live Mainnet before stopping. If either check fails or the durable head is unknown, keep the service running and arrange verified recovery first. Never assume an in-memory head is on disk. Preserve existing keys and avoid a second writer to the same database.

Use the new archive in its own directory. Select the existing home explicitly. Run `./portable verify` and `./portable stage` without fresh installation options. Check the staged folder using `python3 -B check-install.py "$BDAGRIG_HOME/releases/stack-v0.3.0-rc1"`. Review inherited settings, especially network, RPC bindings and authentication, data and wallet mounts, journal and backup destination. Existing installations keep their settings. Correct inherited unsafe or incompatible settings before activation. Never run two stacks against one store.

## Local execution

Use the same local Docker context and the same installation account for startup and shutdown. Leave remote Docker, Compose project, network, mining and backup overrides out of the shell. Review changes to the saved settings directly. A stopped deployment retains its data. Check the command exit code. If ownership or shutdown cannot be confirmed, inspect the project and its mounts before retrying.

The portable installer stops if an existing release directory has the same version identifier with different bytes. For a different private RC1 trial use a separate, empty testing host or preserve and explicitly migrate the prior installation. Do not replace files underneath a running node.

## Switch and acceptance

Use `./portable up` in the extracted RC1 directory. Run `./portable status` and inspect the node and pool logs. Allow the node to discover valid peers and complete catch-up. Check network 1404, both genesis identities, matched native and EVM commitments at a common stable order, then at least two successive observations of both advancing heads. A process start alone cannot prove chain readiness. Check the actual beneficiary, accepted share journal and selected payout configuration before enabling paid use.

The launcher retains the old release and a copy of the previous selector during upgrade. An interrupted upgrade can already have started containers. Reconcile the active link, Docker project, mounts and configuration before retrying. Never treat a selector change as database rollback.

## Reverting

On failed acceptance stop the new services with their own launcher after verifying persistence. Confirm exit status and that all writers have released their files. Retain diagnostics privately. Restore the saved config and the previous release selector together only after checking the old version can open the data. When compatibility is uncertain, restore a pre-upgrade backup into a new empty directory, validate both stores on an isolated node and point the previous deployment to that verified directory. Preserve wallet and pool accounting state independently. Never overwrite an active database or silently switch to genesis.

## Testing a LiveSeal restore

Use the extracted executable on Linux AMD64. Choose an existing empty destination on a recovery volume, outside the running node and the backup repository.

```sh
./runtime/bin/blockdag-node liveseal restore --source /mnt/backup/blockdag --destination /mnt/recovery/empty
```

A successful file restore is the first check. Before switching, open the restored pair with an isolated node, confirm the saved order and both roots, and verify continued catch-up on Mainnet. LiveSeal holds the chain databases. Protect wallets, keys, installer settings and the pool's PostgreSQL journal separately.

## Optional local pool administration

Pool administration is off by default. Existing private network callers need to run locally. To enable maintenance, set POOL_RUNTIME_ADMIN_ENABLED=true for the pool and mount a read-only secret at /run/secrets/pool-runtime-admin in the pool container with Compose. Use a random 32-byte token encoded as 64 hexadecimal characters. Keep its file accessible only to the service user. Supply it in a single Authorization header using the Bearer scheme on a direct loopback connection. Do not put credentials in a URL, dashboard or shell history. Disable the option when maintenance ends. Share submission and public health checks do not require this secret.
