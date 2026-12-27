FROM docker.io/library/nginx:alpine
RUN apk add --no-cache openssh-server openssh-keygen && adduser -D inventory && passwd -d inventory
COPY --chmod=0755 ssh-inventory.sh /usr/local/bin/ssh-inventory
COPY edge.sh /docker-entrypoint.d/40-inventory.sh
RUN chmod 0755 /docker-entrypoint.d/40-inventory.sh
