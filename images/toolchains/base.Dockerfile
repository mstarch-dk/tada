# What every toolchain has: the tools of tada, and the user of the sandboxes.
# env-builder adds the parts and the system libraries (images/README.md).
FROM debian:trixie-20261218-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
# The packages of the parts and the system libraries of the repository.
ARG PACKAGES=""
# Packages come from the archive of Debian as it was on the day of this image,
# whose address the image has in a comment. So every build gets the same
# versions, and a newer image brings newer ones. apt checks the signature, also
# without HTTPS; only the end of its validity does not count.
# libfaketime is for the fixed date of a specification.
RUN sed -i -E '/^# http:\/\/snapshot\.debian\.org\//{s/^# /URIs: /;n;d}' /etc/apt/sources.list.d/debian.sources \
  && ! grep '^URIs:' /etc/apt/sources.list.d/debian.sources | grep -v '^URIs: http://snapshot\.debian\.org/' \
  && apt-get -o Acquire::Check-Valid-Until=false -o Acquire::Retries=5 update \
  && apt-get install --yes --no-install-recommends ca-certificates curl git libfaketime make procps tini $PACKAGES \
  && rm -rf /var/lib/apt/lists/* \
  && useradd --uid 10001 --no-create-home --home-dir /workspace/home tada
# The gates look for secrets with it.
COPY --from=ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f /usr/bin/gitleaks /usr/local/bin/gitleaks
