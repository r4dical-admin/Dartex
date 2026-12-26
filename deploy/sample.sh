#!/bin/sh
set -eu
ssh-keygen -A
if [ ! -s /ssh/id ]; then
  ssh-keygen -q -t ed25519 -N '' -f /ssh/id
fi
cp /etc/ssh/ssh_host_ed25519_key.pub /ssh/host.pub
cp /ssh/id.pub /etc/ssh/authorized
/usr/sbin/sshd -o PasswordAuthentication=no -o KbdInteractiveAuthentication=no \
  -o AllowUsers=inventory -o DisableForwarding=yes -o PermitTTY=no \
  -o AuthorizedKeysFile=/etc/ssh/authorized -o HostKey=/etc/ssh/ssh_host_ed25519_key \
  -o 'ForceCommand=wget -qO- http://127.0.0.1:8080/binding'
exec /usr/local/bin/sample
