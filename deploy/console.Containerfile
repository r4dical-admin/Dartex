FROM docker.io/library/alpine:3.21
# Git is used only to import wiki history from older console volumes.
RUN apk add --no-cache git
COPY LICENSE /LICENSE
COPY --chmod=0755 bin/dartex /usr/local/bin/dartex
ENTRYPOINT ["/usr/local/bin/dartex"]
