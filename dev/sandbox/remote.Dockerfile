# Stands in for the sandbox server in dev/sandbox/test.sh --ssh: a Docker daemon
# of its own, reached over SSH.
FROM docker:29-dind@sha256:13e787938caa6db4659ffe840640dddf1c406e2cff139d315df75c3407345ca5
RUN apk add --no-cache openssh-server && ln -s /usr/local/bin/docker /usr/bin/docker
CMD ["sh", "-c", "ssh-keygen -A && /usr/sbin/sshd -o PasswordAuthentication=no && exec dockerd-entrypoint.sh dockerd ${RUNSC:+--add-runtime=runsc=$RUNSC}"]
