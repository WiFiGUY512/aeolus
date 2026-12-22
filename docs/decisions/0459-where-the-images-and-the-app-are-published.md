# 0459. Where the images and the Home Assistant app are published

- Status: Accepted (Griff, 2026-12-22: "Yes, go ahead with 0459 as proposed", the repository's name `WiFiGUY512/aeolus-homeassistant` with it). Not carried out yet: no image is in a registry, no repository is made, and the workflow has never run. See "Carrying it out"
- Date: 2026-12-20
- Proposed by: Griff ("as easy to install and use as Uptime Kuma or ESPHome"; "GHCR workflow prepared but disabled"). Written up by Claude
- Refines: 0456 (which published no image, and left it "a separate call"), 0457, 0458, 0326 (the public export), 0316 (release files)

## Context

Today a Home Assistant user cannot install Aeolus. The app of 0458 runs on Home Assistant OS, built on the device from a folder copied there by hand. Home Assistant's own way is shorter: add a repository's address, select **Install**. Two things have to exist for that, and neither does:

- **An image in a registry.** Home Assistant can build an app on the device, and that needs the manager's program in the repository: 12 MB for each architecture, each release, in git for good. Home Assistant clones the whole repository onto every device that adds it. And a backup of an app built on the device carries its image: 20 MB a backup, where the manager's own data was under 2 MB (0458).
- **A repository Home Assistant users add.** Home Assistant's developer pages (read 2026-12-20) say: `repository.yaml` is at the repository's root; the Supervisor clones the repository with git and finds apps "at any depth" in it; the version in the app's `config.yaml` on the default branch is what users are offered, and the image of that version has to be in the registry before the version is named ("otherwise, users get an update they cannot download"); the address users added is the repository's identity, and changing it makes the apps other apps.

The same image question was left open for the plain container (0456): each user builds their own from a release file. That is two commands more than `docker run`, or a Compose file.

## Decision

Proposed, each piece Griff's to approve apart, and accepted as a whole on 2026-12-22:

- **Two images, in GitHub's registry, beside the public repository:**
  - `ghcr.io/wifiguy512/aeolus`: the manager's image of 0456. Tags `X.Y.Z` and `latest`.
  - `ghcr.io/wifiguy512/aeolus-homeassistant`: the app's image of 0458. Tag `X.Y.Z` only: Home Assistant pulls the version and nothing else.
  - Each name is one image for amd64 and arm64: Home Assistant's pages call that "the better choice for new apps", and `docker run` takes the right one by itself.
  - **A tag is never pushed twice.** A mended image is a new release.
- **Built from the release's own files, never from source.** The manager in an image is the file of the GitHub release, checked against the release's SHA256SUMS: the image holds the same bytes a user can download and check. The image says where it came from (a signed provenance record in the registry).
- **Built by `.github/workflows/images.yml`,** started by hand for one tag. Before anything is pushed it builds the amd64 images and runs `deploy/container/check.sh` and `deploy/homeassistant/check.sh` on them. It is in the lab's tree and does nothing there: the lab's forge reads `.forgejo/workflows`, and the public export leaves `.github/` out. To use it, the export takes that one file: a `keep` line in `cmd/publish/rules.txt`, a rule made for it. `exclude .github/**` stays, so a file put beside the workflow later is not public unless a line says so.
- **The app's repository is a small one of its own,** not the source repository. `deploy/homeassistant/make.sh --from <release files> --image ghcr.io/wifiguy512/aeolus-homeassistant` makes all of it: `repository.yaml`, and the app's manifest, pages, icon and adapter, 68 KB, with no program in it.
  - Not the source repository: Home Assistant would clone all of the source onto every device, would read any `config.yaml` at any depth in it as an app, and would offer users whatever version the default branch names on the day of an export, image or no image.
  - Its name is Griff's: `WiFiGUY512/aeolus-homeassistant`, as the examples assumed (2026-12-22). The name is kept for good once users have added it: changing it orphans their installs.
- **The order of a release,** each step on Griff's word as publishing is today (0326):
  1. The release is published to GitHub, with its files.
  2. The images are built and pushed for that tag.
  3. The images are tried: pulled, started, checked.
  4. Only then the app's repository is made again for that tag and pushed. Until that push no Home Assistant is offered anything.
- **A release Home Assistant users should not take by itself** (a schema change with no way back) is named in the manifest's `breaking_versions`, which holds back automatic updates.

## Carrying it out

In this order, and nothing is offered to a Home Assistant before the last step:

1. A release whose export has the workflow is published. v0.432.0, the first public release with the app's files, has no workflow: the export left all of `.github/` out.
2. The workflow's first run is for **v0.432.0**, in place of a tag made to be thrown away: a tag pushed to the public repository by hand is what publishing never does (0326). It is as good a trial. The packages are private when first pushed, no repository names them, and v0.432.0 carries every script the workflow runs. If the run fails with a tag pushed, that version is left unused.
3. It is run for the release of step 1, and Griff makes the two packages public, once, in GitHub's pages.
4. The images are pulled signed out, started and checked: `deploy/container/check.sh` and `deploy/homeassistant/check.sh`, and the app installed from the registry on the test machine of 0458.
5. The repository is made with `make.sh --image` for that release, and pushed.

## Shown

- `make.sh --image` makes the repository: 68 KB, the manifest naming the image, no program in it. It refuses a tag that is not a release, and a name with a tag or capitals.
- The app's image built on Home Assistant itself from the same Dockerfile, and run there (0458). The manager's image built with podman and checked (0457).
- The workflow file is well-formed YAML.
- **Its check and push steps, by hand, against a registry on the test machine** (2026-12-22; rootless Docker 26.1.5, buildx 0.13.1, a `registry:2` on localhost; the published v0.432.0 tree and release files). Both check scripts passed on the image built as the workflow builds it. Each image was pushed by digest twice, the two joined under one name with `imagetools create`, and the name's digest read back as the workflow reads it. The manager's image, pulled back by its tag, passed its check. Asked a second time, the step that refuses a tag that is there refused. Not arm64: nothing was emulated there, so the second image of each pair was amd64 again with one more label. Not GitHub's registry, not its sign-in, and not the provenance record.

## Not shown, and to settle

- **The workflow has never run.** The push by digest and the joining of two images under one name were tried by hand (see "Shown"); on GitHub's runner, with its registry, two architectures and the provenance record, nothing has. Its first run is to be watched: for v0.432.0, as "Carrying it out" says.
- **Docker itself.** Both check scripts have run with Docker (0457, and the trial above), rootless. The workflow's check step is their first run on GitHub's runner.
- **An app pulled, not built.** No Home Assistant has installed the app from a registry: it needs an image there. The test machine of 0458 is the place, once one is.
- **The versions of the actions it uses** were named by major version. Each is now named by the commit of its newest release, read on 2026-12-22, with the release beside it: `actions/checkout` v7.0.1, `docker/setup-qemu-action` v4.4.0, `docker/setup-buildx-action` v4.4.1, `docker/login-action` v4.8.0 and `actions/attest-build-provenance` v4.2.2. Each still takes the inputs the workflow gives it. They are as untried as the rest of it.
- **The packages are private when first pushed.** Each is made public by hand, once, in GitHub's pages.
- **A release must carry these files.** The workflow checks out the tag and runs that tag's own scripts: the first release it can build is the first with 0457, 0458 and this in it.
- **Home Assistant's own build actions** (`home-assistant/builder/actions/...`) do the same for apps, with their signing. Plain Docker commands were chosen: they build both images the same way, and are fewer things that change under us. To weigh again if Home Assistant comes to expect its own signatures.
- **A custom AppArmor profile** would raise the app's rating from 5 to 6. Not written.
- **Where Home Assistant users hear of it** is the launch's question, not this one: there is no official list of repositories, and Home Assistant's pages point to the community forum's "Share your Projects".
