# The Aeolus manager as a Home Assistant app (0458): Alpine, the release's
# own static manager, and run.sh, which reads the app's options and starts
# it. Built in a directory deploy/homeassistant/make.sh made, which holds
# the manager for each architecture.
#
# It is not built on the image of deploy/container: that one declares a
# volume at /var/lib/aeolus, which Home Assistant would give a volume of
# its own beside /data, outside its backups.
ARG BASE=alpine:3.22
FROM ${BASE}

# aarch64 or amd64, and the version, as the Supervisor and the build give.
ARG BUILD_ARCH
ARG BUILD_VERSION=dev

# jq reads the options, and curl asks the Supervisor over its socket. The
# manager's own user, as in the container image;
# and where its commands look by default, linked into /data, which Home
# Assistant keeps and backs up.
RUN apk add --no-cache jq curl \
	&& addgroup -S -g 10001 aeolus \
	&& adduser -S -D -H -u 10001 -G aeolus -h /var/lib/aeolus -s /sbin/nologin aeolus \
	&& ln -s /data/aeolus /var/lib/aeolus \
	&& ln -s /data/aeolus/etc /etc/aeolus

COPY --chmod=0755 aeolus-${BUILD_ARCH} /usr/local/bin/aeolus
COPY --chmod=0755 run.sh /usr/local/bin/aeolus-homeassistant

# As the container image: no updater (the app is updated as apps are), no
# multicast DNS, no DHCP relay listener.
ENV AEOLUS_CONTAINER=1 \
	AEOLUS_MDNS=off \
	AEOLUS_RELAY_LISTEN=off

LABEL io.hass.type="app" \
	io.hass.arch="${BUILD_ARCH}" \
	io.hass.version="${BUILD_VERSION}" \
	org.opencontainers.image.title="Aeolus Wi-Fi Manager" \
	org.opencontainers.image.source="https://github.com/WiFiGUY512/aeolus"

EXPOSE 8443/tcp
ENTRYPOINT ["/usr/local/bin/aeolus-homeassistant"]
