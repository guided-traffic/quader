# One RPM client of the RPM e2e set (formats/rpm.md R-RPM-023, R-RPM-032, Q-RPM-28, docs/developer/e2e.md#the-rpm-clients): the official
# image of AlmaLinux 10, Fedora or openSUSE Leap 16 at its pinned digest, unchanged but for what a test pod needs and the client under test
# does not provide: a `sudo` that runs its arguments (the snippets write below /etc with sudo, and the pod runs as root) and the forwarder
# that lets the client use the repository's base URL unchanged. dnf, zypper, rpm and curl are the image's own: nothing is installed. It
# is a test image, never pushed, built by test/e2e/rpmclients/build.sh and loaded into kind by deploy/dev/e2e.sh. Not baked in: the dev
# CA (the pod mounts it; entrypoint.sh adds it to the system's trust) and any credential.
#
#   BASE_IMAGE   one of the three E2E_RPMCLIENTS_*_IMAGE pins of tools/versions.env
#   --build-context fwd=<dir>   a directory with the static forwarder fwd-linux-<arch> (build.sh builds it)
ARG BASE_IMAGE
FROM ${BASE_IMAGE}
ARG TARGETARCH
COPY --from=fwd fwd-linux-${TARGETARCH} /usr/local/bin/fwd
COPY sudo.sh /usr/local/bin/sudo
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
