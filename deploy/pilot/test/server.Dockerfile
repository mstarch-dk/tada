# Stands in for a new server at Hetzner: Debian with systemd and SSH. The
# software is installed already, so that a test does not download it each time;
# setup.sh runs the same script again.
FROM debian:13@sha256:a6a49c76a9f57125e5351d1fabd20e68b6ee5a0d4a2346dc95e793f240f081c9
ARG ROLE
RUN apt-get update -q=2 && apt-get install -q=2 -y --no-install-recommends \
  systemd systemd-sysv dbus openssh-server iproute2 iputils-ping procps kmod ca-certificates curl openssl >/dev/null
COPY common /common
RUN /common/packages.sh "$ROLE" && rm -f /etc/ssh/ssh_host_* /etc/machine-id && touch /etc/machine-id
# The image of the platform server is the laptop of the test too.
RUN [ "$ROLE" = sandbox ] || apt-get install -q=2 -y --no-install-recommends nmap >/dev/null
RUN systemctl mask systemd-networkd systemd-resolved systemd-udevd getty.target console-getty.service
STOPSIGNAL SIGRTMIN+3
CMD ["sh", "-c", "ssh-keygen -A && exec /sbin/init"]
