FROM docker.io/library/alpine:3.21
RUN apk add --no-cache git
COPY LICENSE /LICENSE
COPY --chmod=0755 bin/dartex /usr/local/bin/dartex
ENTRYPOINT ["/usr/local/bin/dartex"]
