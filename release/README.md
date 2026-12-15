# Community release procedure

Anyone may build, download, install and run the software. The public install command
must work without an account, access token, allowlist or private service. Signatures
let users check the official files locally. Publish the source and build instructions
so anyone can choose an independent build.

## Start every version here

Use Python 3.11 or later with PyYAML. Maintainers need an authenticated GitHub CLI
for the optional repository checks. Users never need that tool to install.
Run these commands in the Stack checkout. Replace v3.4.5 with the intended version.

```sh
python3 release/check.py plan
python3 release/check.py doctor --github
python3 -m unittest discover -s release
```

The plan prints the ordered schedule, owner and expected evidence for each stage
from [policy.json](policy.json). Start with access, including public access.
Before announcing a date, prove the anonymous path on the previous public assets
and exercise a disposable valid fixture through the proposed bootstrap on each CPU.
Use a clean environment with no GitHub CLI, saved login, token or maintainer
account. Confirm that a changed file stops before staging. Record the exact
boundary reached. A staged fixture cannot establish a running installation.

Doctor checks the workflow destinations, checkout refs, CPU matrix, toolchain,
GitHub identity, write capabilities and workflow states. Resolve each HOLD with
its owner before dispatch. Never switch on an old workflow just to remove a HOLD.
Check signing readiness separately using the approved public fingerprint and a
non-release test message. Confirm the producer can actually fetch the locked
sources, including the installer. Decide the recovery route before scheduling.

For a stable version, run the version check before starting either build.
The doctor command alone checks the build configuration. It cannot establish
that the publisher accepts the producer's output. The version check also
reports known routing and inventory mismatches in the publication workflow.
Source runs and tags belong to Stack. Public releases and uploads belong to
the distribution repository. A qualification prerelease and its eight files
cannot serve as a stable release with the public source ZIP and separate CLI.
Keep the legacy publisher disabled. Do not change an asset count or redirect
an upload in isolation. Verify the actual signed producer, both release tags
and complete public inventory together before publishing.

## Resolve drift before compiling

The stable workflow uses stack-vX.Y.Z and the development workflow uses
stack-dev-vX.Y.Z-rc.N. Both obtain component revisions from the corresponding
release/versions/vX.Y.Z.json or release/versions/vX.Y.Z-rc.N.json. The Stack
commit is the exact run and workflow commit. Check it separately from its
own manifest to avoid a self-reference. A draft with missing fields stays on hold.

| Observation | Correction and required proof |
| --- | --- |
| Older PR or moved branch | Compare the current PR head to the tested inputs. Replace the stale reference, then rerun the checks against that head. |
| Missing remote revision | Promote the reviewed source through its owning repository. Verify the commit, tree and build paths with the identity used by the producer. Preserve private history. |
| Wrong repository, compiler, workflow or target | Correct the selecting workflow and review the new digest. Rerun the program and regression suite. Never refresh hashes just to silence a failure. |
| Locally different checkout | Preserve unrelated changes. Use a clean checkout and recheck HEAD, tree, origin and working files. |
| Missing installer, runtime role or build entry | Repair the source mapping or build recipe first. Confirm all roles are built, architecture checked and hashed. |
| Disabled workflow, missing approval or signer | Resolve the dependency with the maintainer. No fallback to a former repository or an unsigned release. |

Record the first discrepancy, correction, evidence and remaining dependency.
Add a regression control for the new case. A partial result never authorizes
publication. A passing local doctor verifies workflow structure only. Use the
version-specific online check too. In CI the resolver independently checks the
remote identities before exporting any revision and verifies actual checkout
identities again before compilation. No private build access is needed to install.

## Freeze the reviewed inputs

```sh
python3 release/check.py init v3.4.5
python3 release/check.py check v3.4.5 --github
```

Init creates release/versions/v3.4.5.json once. Fill the missing values. The installer is a separate versioned Go module at installer/bdagrig in
Community Stack. Its source commit can precede the packaging commit. Verify the
installer entry point against its own recorded commit, not the checkout default. A snapshot repository may lack the required commit
or build entry point. Use exact commits and trees, the Go patch version and
SHA-256 references to the access, scope, recovery and signer decisions.
Keep private evidence in the restricted release record. Commit the reviewed
manifest before cutting a tag. Record the resulting Stack commit separately
to avoid a circular dependency. A changed policy or workflow invalidates the
manifest. Recheck the affected steps on any change and preserve old receipts.

## Component review and merge

Use the component review heads for source comparison while reviews are open.
For v0.2.0 these are [Core](https://github.com/bdag-community/blockdag-corechain/pull/3),
[pool](https://github.com/bdag-community/pool/pull/2),
[dashboard](https://github.com/bdag-community/redis-dash/pull/1),
[node dashboard](https://github.com/bdag-community/node-dashboard/pull/1)
and [installer](https://github.com/bdag-community/stack/pull/5).
A private Core read requires the producer to have access. Users never need it.
Check the actual merge commit and tree after review. If a merge changes source
identity, update the lock and repeat affected checks before building.
A matching file list or a clean PR check alone cannot establish approval.

## Build and qualify

Keep a record per stage with the version, owner, UTC time, immutable input IDs,
expected and observed result, status, evidence digest and next action. Same
inputs and same failure means investigate that first failure before retrying.
Missing evidence stays pending. Keep approved exceptions separate from passes.

Compare the actual producer and workflow revisions, run and attempt, artifact IDs,
release sequence, verification key and signed manifest against the reviewed
record. Verify signatures independently. Supply an independently authenticated
JSON mapping of platform names to the two approved runtime ZIP SHA-256 values.

```sh
python3 release/check.py files v3.4.5 --folder /path/to/assets --approved-digests /path/to/runtime.json
```

This tests ZIP identity, integrity, version, required files, runtime inventory and
ELF architecture. Run the application tests and the planned installed canaries
separately. Compare the running binaries, configuration, preserved data and
network observations to the signed release. Recheck the remaining time before
any scheduled rule change. Keep the final approval separate from build success.

## Public readback

```sh
python3 release/anonymous.py v3.4.5 - > public-inventory.json
# Populate every digest from the independently verified release record.
python3 release/anonymous.py v3.4.5 public-inventory.json
```

Use curl without credentials. The inventory lists exact release tags and files
for both architectures, including the separate CLI distribution. If the asset
layout changes, review and test the contract before scheduling. Check the public
signature against the approved fingerprint again. Test the published one-command
install on clean supported hosts. Only then share the verified public links.
A failure here stops the announcement and requires a recorded disposition.

These tools never sign, publish, change permissions or grant release approval.
The status of the checks covers only the properties each command inspects.
