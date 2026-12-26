#!/bin/sh
# The collector can only confirm this disposable proxy's fixed hostname.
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
  -o 'ForceCommand=/bin/hostname'
