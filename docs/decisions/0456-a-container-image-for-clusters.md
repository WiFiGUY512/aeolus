# 0456. A container image, for clusters

- Status: Accepted (Griff, 2026-12-17: "a container image as an install path, though not the one home users should be advised to take", an exception to the stabilization of 0446)
- Date: 2026-12-17
- Proposed by: Griff. Written up by Claude
- Refines: 0316 (release files), 0183 (the manager's own releases), 0455 (the address APs are told to use)

## Context

The manager is one static program, with SQLite inside it and no C. Everything it keeps is in /var/lib/aeolus and /etc/aeolus.

The installer (0170, 0316) stands it up on Debian with systemd and an updater. proxmox.sh does the same in a Proxmox container. Someone who runs everything in Kubernetes, or as OCI containers on a host that runs nothing else, has neither.

## Decision

- **What ships:** release files carry `deploy/container/Containerfile` and its entrypoint, `deploy/container/entrypoint.sh`.
- **How it is built:** from an unpacked release file, with the manager already in it: `docker build -f deploy/container/Containerfile .`, or podman. No Go, and nothing fetched but the base image: Alpine, or another named with `--build-arg BASE=`.
- **The image:**
  - the manager and its entrypoint;
  - a user of its own, uid 10001;
  - one volume, /var/lib/aeolus, with /etc/aeolus a link into it;
  - ports 8443 and 15002.
- **The first start** makes the Org from the environment: `AEOLUS_ORG` and `AEOLUS_ADMIN`.
  - The admin's password comes from `AEOLUS_ADMIN_PASSWORD_FILE`, such as a mounted secret.
  - Without one, an API token is written to `first-admin.token` in the volume, mode 0600, and never to the log.
  - A first start with no address for the certificate (`AEOLUS_ADVERTISE` or `AEOLUS_HOSTS`) is refused.
- **Then it serves.** Arguments go to `aeolus serve`. A command in their place runs instead, such as `aeolus password`, with the manager stopped.
- **Off by default in the image:**
  - multicast DNS and the DHCP relay listener, which need the host's network and port 67;
  - the updater: `AEOLUS_CONTAINER` says there is none, and the Updates card says a newer release comes as a newer image.
- **The path** is docs/container.md. install.md points to it as one for clusters, not for a home.
- **No registry:** Aeolus publishes no image. Each builds their own, from a release file they checked. Publishing one is a separate call.

## Consequences

- A cluster runs the manager as one pod with one volume: the release file it came from is the whole of what it is.
- A home is still pointed at the installer or proxmox.sh, which update the manager and give it multicast DNS and the relay's port.
- Updating means building the next release's image and replacing the container, with the volume kept.

## Not yet

- A manager in a container does not say when a newer release is out.
- No image in a public registry, and no image for several architectures under one name.
- No TFTP server (`--tftp`) in the image.

## Checked

- **The entrypoint, outside a container.** This machine has no Docker or podman, so it ran in WSL Ubuntu: a linux/amd64 build, its state in /tmp, every port on loopback.
  - Both refusals: no Org, and no address.
  - A first start with a password file: the Org made, `/install` naming the advertised URL, the certificate covering it.
  - Stopped by SIGTERM, exit 0.
  - A second start, which made no Org.
  - A command run in place of serve.
  - A first start with a token: the file 0600, the token not in the log.
- **Not built as an image** here: there is no container runtime on this machine.
