# Community release verification keys

These keys identify software releases. They grant no authority over the chain and impose no membership requirement. Anyone can download the public release files and check them locally. The signing host is never needed at installation time.

## First key for maintainer review

The Ed25519 public key in [community-01.pem](community-01.pem) has SHA-256 fingerprint `53568cd49bc942500956855e6940c6d549854220899f50cb13f90137605c7630` over the DER-encoded SubjectPublicKeyInfo. Verify from the repository root with

```sh
openssl pkey -pubin -in release/keys/community-01.pem -outform DER | sha256sum
```

Maintainers should compare this with the independently recorded fingerprint. An open pull request does not approve a signer. Record the approved commit, release sequence, key fingerprint and signed manifest digest in each release review. A public key distributed next to a download cannot establish its own approval.

## Changing the signer

Keep keys versioned. For a planned change, publish a transition record linking the old and new fingerprints to the first affected release sequence. Verify signatures by both keys over the same record and review the change before shipping. Test an upgrade from the last supported version and a clean public download. Keep earlier public keys and manifests available to verify past artifacts.

If a key is compromised or lost, suspend new signatures with it, publish the affected range and have the maintainers independently establish a replacement. Explain how operators can confirm the new fingerprint. Preserve the historical records and flag any affected downloads. Never silently accept a replacement supplied only by a download server.
