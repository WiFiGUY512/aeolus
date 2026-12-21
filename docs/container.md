# Aeolus in a container

This is a way to run the manager for those who run everything as containers, or in Kubernetes. **It is not the way for a home or a small office:** use [the installer or the Proxmox script](install.md#1-the-manager). They keep the manager up to date by themselves, and give it multicast DNS and the DHCP relay's port, which a container does without.

Aeolus publishes no image. You build one from a release file you have checked, and push it to your own registry if you need one.

## Building the image

Fetch and check the release file as [Getting started](getting-started.md#1-fetch-the-manager) shows, for the architecture the image will run on. Then, with Docker 23 or later, or podman:

```sh
cd aeolus-<tag>-linux-amd64
docker build -f deploy/container/Containerfile -t aeolus:<tag> .
```

The manager in the release file goes in as it is. Nothing is built, and nothing is fetched but the base image, Alpine (`--build-arg BASE=<image>` names another).

What the image holds:

- the manager and its entrypoint, run as a user of its own, uid 10001;
- one volume, `/var/lib/aeolus`: the databases, and in `etc/` the secret key and the certificate APs pin (`/etc/aeolus` is a link to it);
- port 8443, for the APs and the pages; and 15002, the option 224 listener, which catches OpenWiFi APs that a DHCP scope points at the manager ([0068](decisions/0068-manager-dhcp-listeners.md)). Aeolus's own APs never use it, so publish it only where you point a scope at it.

## The first start

The first start makes the Org, from the environment:

| Variable | What it is |
|---|---|
| `AEOLUS_ORG` | The Org's ID, such as `home`. |
| `AEOLUS_ORG_NAME` | Its display name; else its ID. |
| `AEOLUS_ADMIN` | Your account, its first admin. |
| `AEOLUS_ADMIN_PASSWORD_FILE` | A file whose first line is your password, such as a mounted secret. Without one, an API token is written to `first-admin.token` in the volume, readable by the manager's user alone, and never to the log. |
| `AEOLUS_ADVERTISE` | **The address APs reach the manager at,** a name or an IP address, with a port where it is not 8443. See below. |
| `AEOLUS_HOSTS` | Other names and addresses for its certificate, commas between. |

Any other setting `aeolus serve` takes from serve.env, it takes here too.

After the first start these are read no more but `AEOLUS_ADVERTISE` and `AEOLUS_HOSTS`: the Org is in the volume.

## The address APs use

Every call between an AP and the manager is made by the AP, so the manager needs no way in to the APs. But each AP must reach one address of the manager, and keeps it. The certificate it pins must name that address too, for the agent checks it.

Set `AEOLUS_ADVERTISE` to that address before the first start, and the certificate made then names it. To set or change it later, see [the address APs use](install.md#behind-nat-a-load-balancer-or-kubernetes) in Installing.

## With Docker or podman

```sh
docker volume create aeolus
install -m 0600 /dev/null admin.pw && read -rs -p 'Password: ' pw && printf '%s\n' "$pw" >admin.pw; unset pw
docker run -d --name aeolus --restart unless-stopped \
  -p 8443:8443 \
  -v aeolus:/var/lib/aeolus \
  -v "$PWD/admin.pw:/run/secrets/admin.pw:ro" \
  -e AEOLUS_ORG=home -e AEOLUS_ADMIN=you \
  -e AEOLUS_ADMIN_PASSWORD_FILE=/run/secrets/admin.pw \
  -e AEOLUS_ADVERTISE=192.0.2.10 \
  aeolus:<tag>
docker logs aeolus 2>&1 | grep 'TLS certificate'
```

`AEOLUS_ADVERTISE` here is the host's own address, which the port is published on. The log's `sha256` is the fingerprint APs are joined with:

```sh
wget -qO- --no-check-certificate https://192.0.2.10:8443/install | sh -s -- -f <sha256>
```

Once the Org is made, the password file can go.

## In Kubernetes

- **One replica, one volume.** The manager keeps SQLite databases, so it runs as one pod with a `ReadWriteOnce` volume, and is replaced, not rolled: `strategy: Recreate`.
- **TLS straight through.** APs pin the manager's own certificate, so nothing may end TLS in front of it. Use a `LoadBalancer` or `NodePort` service, or an ingress that passes TLS through.
- **`externalTrafficPolicy: Local`** keeps each AP's own address in what the manager sees: it shows it, and its alerts name it.
- **`AEOLUS_ADVERTISE`** is the service's outside address, with its port where it is not 8443: the load balancer's address or name, or a node's address and the node port.
- **Probes** ask `GET /healthz` over HTTPS on 8443.

A sketch, to adapt:

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata: {name: aeolus}
spec:
  accessModes: [ReadWriteOnce]
  resources: {requests: {storage: 10Gi}}
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: aeolus}
spec:
  replicas: 1
  strategy: {type: Recreate}
  selector: {matchLabels: {app: aeolus}}
  template:
    metadata: {labels: {app: aeolus}}
    spec:
      securityContext: {runAsUser: 10001, runAsGroup: 10001, fsGroup: 10001}
      containers:
        - name: aeolus
          image: registry.example.com/aeolus:<tag>
          env:
            - {name: AEOLUS_ORG, value: home}
            - {name: AEOLUS_ADMIN, value: you}
            - {name: AEOLUS_ADMIN_PASSWORD_FILE, value: /run/secrets/aeolus/password}
            - {name: AEOLUS_ADVERTISE, value: wifi.example.com}
          ports:
            - {containerPort: 8443}
          readinessProbe: {httpGet: {path: /healthz, port: 8443, scheme: HTTPS}}
          livenessProbe: {httpGet: {path: /healthz, port: 8443, scheme: HTTPS}, initialDelaySeconds: 60}
          volumeMounts:
            - {name: state, mountPath: /var/lib/aeolus}
            - {name: admin, mountPath: /run/secrets/aeolus, readOnly: true}
      volumes:
        - {name: state, persistentVolumeClaim: {claimName: aeolus}}
        - {name: admin, secret: {secretName: aeolus-admin}}
---
apiVersion: v1
kind: Service
metadata: {name: aeolus}
spec:
  type: LoadBalancer
  externalTrafficPolicy: Local
  selector: {app: aeolus}
  ports:
    - {name: https, port: 8443, targetPort: 8443}
```

The secret `aeolus-admin` holds `password`, your password, made before: `kubectl create secret generic aeolus-admin --from-file=password=admin.pw`.

## Updating

There is no updater in the image, and a manager in a container does not say when a newer release is out. To update, build the newer release's image, then replace the container or the pod's image. The volume carries everything over.

## Commands with the manager stopped

`aeolus password`, `aeolus token` and `aeolus restore` run with the manager stopped, on its volume. A command in place of the manager's arguments runs instead of it:

```sh
docker stop aeolus
docker run --rm -it -v aeolus:/var/lib/aeolus aeolus:<tag> aeolus password -account you
docker start aeolus
```

## What a container leaves out

- **Multicast DNS** (`aeolus.local`, [0151](decisions/0151-an-ap-finds-its-manager.md)) is off: it needs the host's network. APs are joined by the line above, or found by DNS.
- **The DHCP relay listener** ([0068](decisions/0068-manager-dhcp-listeners.md)) is off: it needs UDP port 67. To have it, set `AEOLUS_RELAY_LISTEN=:1067` and publish UDP 67 to it.
- **TFTP,** for moving APs to OpenWrt, is not in the image.
