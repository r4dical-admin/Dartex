FROM docker.io/library/alpine:3.21
RUN apk add --no-cache openssl curl && case "$(uname -m)" in aarch64) arch=arm64;; x86_64) arch=amd64;; esac && \
    curl -fsSL "https://github.com/kubernetes-sigs/controller-tools/releases/download/envtest-v1.33.0/envtest-v1.33.0-linux-${arch}.tar.gz" | tar -xz -C /usr/local/bin --strip-components=2
COPY kube.sh /kube.sh
ENTRYPOINT ["sh","/kube.sh"]
