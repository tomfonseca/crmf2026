# Build/scan OFF the VPS. POSTGRES_BASE must be an explicitly reviewed digest.
ARG POSTGRES_BASE
FROM ${POSTGRES_BASE}
ARG PAM_VERSION=1.5.2-6+deb12u3
# Native nonroot entrypoint never needs gosu or the upstream password-env helper.
# Patch the four linked PAM packages; retain signed repositories/version pins.
RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
    libpam0g=${PAM_VERSION} libpam-modules=${PAM_VERSION} \
    libpam-modules-bin=${PAM_VERSION} libpam-runtime=${PAM_VERSION} \
 && rm -rf /var/lib/apt/lists/* \
 && rm /usr/local/bin/gosu /usr/local/bin/docker-entrypoint.sh
COPY --chmod=0444 start.sh ready.sh postgresql.conf pg_hba.conf /opt/crmf/postgres/
# COPY --chmod also affects newly created parents: keep public code traversable.
RUN chmod 0555 /opt/crmf && chmod 0555 /opt/crmf/postgres
USER 999:999
ENTRYPOINT ["/bin/sh", "/opt/crmf/postgres/start.sh"]
