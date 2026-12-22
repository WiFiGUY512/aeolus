# 0459. Where the images and the Home Assistant app are published

- Status: Proposed. The files are merged (Griff, 2026-12-21: "Merge #590 and #591"); where they are published is still his to say. Nothing here is published, and nothing is to be until Griff says so, piece by piece: no image is in a registry, no repository is made, and the workflow has never run
- Date: 2026-12-20
- Proposed by: Griff ("as easy to install and use as Uptime Kuma or ESPHome"; "GHCR workflow prepared but disabled"). Written up by Claude
- Refines: 0456 (which published no image, and left it "a separate call"), 0457, 0458, 0326 (the public export), 0316 (release files)

## Context

Today a Home Assistant user cannot install Aeolus. The app of 0458 runs on Home Assistant OS, built on the device from a folder copied there by hand. Home Assistant's own way is shorter: add a repository's address, select **Install**. Two things have to exist for that, and neither does:

- **An image in a registry.** Home Assistant can build an app on the device, and that needs the manager's program in the repository: 12 MB for each architecture, each release, in git for good. Home Assistant clones the whole repository onto every device that adds it. And a backup of an app built on the device carries its image: 20 MB a backup, where the manager's own data was under 2 MB (0458).
- **A repository Home Assistant users add.** Home Assistant's developer pages (read 2026-12-20) say: `repository.yaml` is at the repository's root; the Supervisor clones the repository with git and finds apps "at any depth" in it; the version in the app's `config.yaml` on the default branch is what users are offered, and the image of that version has to be in the registry before the version is named ("otherwise, users get an update they cannot download"); the address users added is the repository's identity, and changing it makes the apps other apps.

The same image question was left open for the plain container (0456): each user builds their own from a release file. That is two commands more than `docker run`, or a Compose file.

## Decision

Proposed, each piece Griff's to approve apart:

- **Two images, in GitHub's registry, beside the public repository:**
  - `ghcr.io/wifiguy512/aeolus`: the manager's image of 0456. Tags `X.Y.Z` and `latest`.
  - `ghcr.io/wifiguy512/aeolus-homeassistant`: the app's image of 0458. Tag `X.Y.Z` only: Home Assistant pulls the version and nothing else.
  - Each name is one image for amd64 and arm64: Home Assistant's pages call that "the better choice for new apps", and `docker run` takes the right one by itself.
  - **A tag is never pushed twice.** A mended image is a new release.
- **Built from the release's own files, never from source.** The manager in an image is the file of the GitHub release, checked against the release's SHA256SUMS: the image holds the same bytes a user can download and check. The image says where it came from (a signed provenance record in the registry).
- **Built by `.github/workflows/images.yml`,** started by hand for one tag. Before anything is pushed it builds the amd64 images and runs `deploy/container/check.sh` and `deploy/homeassistant/check.sh` on them. It is in the lab's tree and does nothing there: the lab's forge reads `.forgejo/workflows`, and the public export leaves `.github/` out. To use it, the export takes that one file (one line in `cmd/publish/rules.txt`).
- **The app's repository is a small one of its own,** not the source repository. `deploy/homeassistant/make.sh --from <release files> --image ghcr.io/wifiguy512/aeolus-homeassistant` makes all of it: `repository.yaml`, and the app's manifest, pages, icon and adapter, 68 KB, with no program in it.
  - Not the source repository: Home Assistant would clone all of the source onto every device, would read any `config.yaml` at any depth in it as an app, and would offer users whatever version the default branch names on the day of an export, image or no image.
  - Its name is Griff's. `WiFiGUY512/aeolus-homeassistant` is assumed in the examples. The name is kept for good once users have added it: changing it orphans their installs.
- **The order of a release,** each step on Griff's word as publishing is today (0326):
  1. The release is published to GitHub, with its files.
  2. The images are built and pushed for that tag.
  3. The images are tried: pulled, started, checked.
  4. Only then the app's repository is made again for that tag and pushed. Until that push no Home Assistant is offered anything.
- **A release Home Assistant users should not take by itself** (a schema change with no way back) is named in the manifest's `breaking_versions`, which holds back automatic updates.

## Shown

- `make.sh --image` makes the repository: 68 KB, the manifest naming the image, no program in it. It refuses a tag that is not a release, and a name with a tag or capitals.
- The app's image built on Home Assistant itself from the same Dockerfile, and run there (0458). The manager's image built with podman and checked (0457).
- The workflow file is well-formed YAML. No more than that.

## Not shown, and to settle

- **The workflow has never run.** Its steps are written from the registry's and Docker's documented commands, and are untried: the push by digest, the joining of two architectures under one name, the provenance record. Its first run is to be watched, on a tag made to be thrown away.
- **Docker itself.** Every check so far ran under podman. The workflow's check step is the first Docker run of both scripts.
- **An app pulled, not built.** No Home Assistant has installed the app from a registry: it needs an image there. The test machine of 0458 is the place, once one is.
- **The versions of the actions it uses** are named by major version. Before use: pin each to a commit.
- **The packages are private when first pushed.** Each is made public by hand, once, in GitHub's pages.
- **A release must carry these files.** The workflow checks out the tag and runs that tag's own scripts: the first release it can build is the first with 0457, 0458 and this in it.
- **Home Assistant's own build actions** (`home-assistant/builder/actions/...`) do the same for apps, with their signing. Plain Docker commands were chosen: they build both images the same way, and are fewer things that change under us. To weigh again if Home Assistant comes to expect its own signatures.
- **A custom AppArmor profile** would raise the app's rating from 5 to 6. Not written.
- **Where Home Assistant users hear of it** is the launch's question, not this one: there is no official list of repositories, and Home Assistant's pages point to the community forum's "Share your Projects".
