# Local/CI mail capture only. The pinned upstream image lags behind Alpine
# security fixes (busybox, openssl), so apply them here without moving the
# upstream digest. compose.mail.yaml runs it as 10001:10001 regardless of USER.
FROM axllent/mailpit:v1.34.0@sha256:23a2ef85bc50853ab3093645d1d64679afd8887e89da5e48a88940c172591a4e
USER 0:0
RUN apk upgrade --no-cache
USER 10001:10001
