FROM docker.io/library/alpine:3.21
RUN apk add --no-cache openssh-server openssh-keygen && adduser -D inventory && passwd -d inventory
COPY --chmod=0755 bin/sample /usr/local/bin/sample
COPY --chmod=0755 deploy/ssh-inventory.sh /usr/local/bin/ssh-inventory
COPY deploy/sample.sh /entrypoint.sh
CMD ["sh","/entrypoint.sh"]
