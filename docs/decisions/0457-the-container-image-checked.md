# 0457. The container image, built and checked

- Status: Accepted (Griff, 2026-12-21: "Merge #590 and #591"). Released in v0.432.0, which was published on 2026-12-22
- Date: 2026-12-20
- Proposed by: Claude, from Griff's brief for Aeolus on Home Assistant ("make the first working milestone a repeatable container start, authenticated login, restart and proof that the manager retained its identity")
- Refines: 0456 (a container image, for clusters), 0374 (the manager's backups of itself)

## Context

0456 shipped a Containerfile and an entrypoint in the release files, and said plainly that no image had been built: the machine it was written on had no Docker or podman. The entrypoint had run outside a container only.

A Home Assistant app, and a Docker Compose path, both stand on that image. Before either, it had to be built, and taken through what an operator will put it through.

## Decision

- **A check that ships:** `deploy/container/check.sh <image> [<next image>]` takes an image through its life with Docker or podman. It is in the release files beside the Containerfile, so whoever builds an image can check the one they built.
  - It checks: both refusals of a first start; a first start; the user it runs as; signing in, and a wrong password; that the password is in neither the log nor the container's settings; the address APs are given; a clean stop; a restart; a new container on the volume told of another Org; a kill; a backup put back in place, and on a new volume with no Org named; and with a second image, moving to it and back.
  - After each step it checks the manager is who it was: the same secret key, the same certificate and key (hashed inside the container, never read out), the same change log, the same admin signing in.
  - Every request is made against the certificate the manager serves, checked by name. Nothing is asked with checking off.
  - It makes its own container and volumes, on a loopback port, and takes them away.
- **The guide is corrected** (docs/container.md). Its password file, made `0600` for the one who ran `docker run`, could not be read by the manager, which runs as uid 10001: the first start refused it. The file is now for all to read, in a directory that is the operator's alone, and only the file is mounted.
- **The guide says how to go back** to an older release: when the older image starts on the volume as it is, and when the backup made before the move must be put back.

## Checked

Built from release files made by `deploy/release.sh` from the tags, their SHA-256 checked, with podman 5.4.2, rootless, on Debian 13 (WSL 2, x86-64). The base was `alpine:3.22`.

| Image | How it ran | Result |
|---|---|---|
| v0.429.0, linux/amd64 | on the host's own processor | 17 checks passed |
| v0.429.0 moved to main at 333fbfbf and back, linux/amd64 | on the host's own processor | 19 checks passed |
| v0.429.0 moved to main at 333fbfbf and back, linux/arm64 | emulated (qemu-user 10, binfmt), not on arm64 hardware | 19 checks passed |
| v0.429.0 moved to main at 333fbfbf and back, linux/amd64, **built and run with Docker** 26.1.5 (rootless, on the same host) | on the host's own processor | 19 checks passed |
| `deploy/container/compose.yaml` with Docker Compose 2.26.1, as its own comment says | on the host's own processor | refused with no address named; built, came up, uid 10001, the admin signed in; down, its secret taken out, up again: the same manager |

The images are 44 MB (amd64) and 42 MB (arm64).

## Found

- **The guide's password file did not work** in a real container, as above. Fixed here.
- **v0.429.0 starts on what main at 333fbfbf left**, and the reverse: nothing the manager keeps changed between them. The check says so when it sees it, and puts the backup back when the older image does not start.
- **The public release had no container files when this was written.** v0.428.0, then the newest at GitHub, was from before 0456. v0.430.0 was the first public release with the image's files, and v0.432.0 the first with these checks (2026-12-21 and 2026-12-22).

## Not yet

- **Docker, rootful.** Docker's runs here were of a rootless daemon, 26.1.5. Docker 23 to 25, and the usual daemon run as root, are not shown.
- **arm64 hardware.** The arm64 run was emulated.
- **A release that changes what the manager keeps.** Going back from one is described in the guide and scripted in the check, but no such pair of releases was at hand to run it on.
- **A published image.** Where it is published, and by which workflow, is proposed in 0459.
