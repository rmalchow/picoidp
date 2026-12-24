# Releasing

The shape is the same as ondaire's (`scripts/release/` is the same code, with picoidp's two images and its chart).
Everything runs on `main`: a push to `main` runs the checks, then builds the images and the release binaries and
stages them under its short SHA. A release is a tag that promotes one of those staged builds. Nothing is rebuilt
at tag time, and the version is the tag: there is no `VERSION` file.

The binary of a main build reports its commit (`picoidp <sha8>`). The version is in the image tags (`vX.Y.Z`,
`latest`), in the Helm chart, and in the release.

1. Make sure CI passes on the commit you want to release (on `main`).
2. Tag the commit and push the tag:

   ```bash
   git tag -a vX.Y.Z -m "vX.Y.Z"
   git push origin vX.Y.Z
   ```

3. The `release` workflow (`.forgejo/workflows/release.yml`, `scripts/release/promote.sh`):
   - checks that the tag is plain `vX.Y.Z`, that the commit is on `main`, that all its CI checks succeeded, and that
     the staged build (`picoidp/<sha8>/manifest.json` in the package registry) exists and matches its checksums and digests;
   - tags `picoidp` and `picoidp-rp` as `X.Y.Z` and `latest` with `crane` (no rebuild);
   - packages the Helm chart from the tagged checkout at `X.Y.Z` and pushes it to `oci://harbor.rand0m.me/public/charts`;
   - writes `SHA256SUMS` over the binary tarballs and the chart, and attaches everything to a Forgejo release.

A release is never overwritten: a tag whose release exists fails the run. A commit that was not built on `main`
(or whose staged build has expired) cannot be released: push a commit to `main` and tag that.

The offline tests of the release scripts: `sh scripts/release/test.sh`.
