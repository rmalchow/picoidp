## Why

The owner: "add a cross compile job so make it available as arm64 as well (in the docker image)". Until now
the images were built for the runner's architecture only (amd64), so PicoIDP would not run on a Raspberry Pi,
an Ampere/Graviton VM or an Apple-silicon machine without emulation.

## What Changes

- `deployment/build.sh` takes `PLATFORMS` (comma-separated). With more than one it builds in a temporary
  BuildKit builder (`docker buildx create --driver docker-container`, removed when the script ends) and
  pushes one manifest list per tag: `picoidp:<sha>` then names both an amd64 and an arm64 image, and the
  runtime picks its own. Without `PLATFORMS` nothing changes: one image for this machine, loaded into the
  local docker, as `development/dev` and local builds expect.
- CI's `images` job sets `PLATFORMS: linux/amd64,linux/arm64` for both images (picoidp, picoidp-rp). Merge
  request pipelines build both platforms without pushing, so a change that breaks the arm64 build fails the
  MR.
- The release job is unchanged: `docker buildx imagetools create -t …:v0.6.1 …:<sha>` copies the whole
  manifest list, so the release tag names both platforms.

No emulation (QEMU) is needed: deployment/Dockerfile already builds every stage that runs commands on the
build platform (`FROM --platform=$BUILDPLATFORM`), and Go cross-compiles the static binary with
`GOOS=$TARGETOS GOARCH=$TARGETARCH` (no cgo, SQLite is pure Go). The final stages are distroless
`static-debian12:nonroot`, which exists for both architectures, and only copy files. The web apps and the
documentation are built once (they are architecture-free) and shared by both platforms.

Rejected:
- **A separate arm64 job, then `imagetools create` to join the two.** Two jobs, two pushes of half-images
  under temporary tags, and a third step to merge them; the single buildx call does the same in one place,
  and BuildKit reuses the node stages for both platforms.
- **Emulated builds** (`--platform` with QEMU binfmt on the runner): slower by an order of magnitude for
  the npm and Go steps and needs privileged setup on the shared runner host; nothing here needs it.
- **arm/v7 (32-bit).** No request for it; distroless supports it, but every platform adds build time.
  Easy to add to `PLATFORMS` later.

## Capabilities

### Modified Capabilities

- `platform`: Static build (the published images are multi-platform).

## Impact

`deployment/build.sh`, `.gitlab-ci.yml`, docs (installation, deployment README), CHANGELOG. The `images`
job takes longer (two Go builds; the BuildKit cache starts empty in the per-job builder).
