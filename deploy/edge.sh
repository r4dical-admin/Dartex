#!/bin/sh
# The collector can only confirm this disposable proxy's fixed hostname.
set -eu
ssh-keygen -A
if [ ! -s /ssh/id ]; then
  ssh-keygen -q -t ed25519 -N '' -f /ssh/id
fi
cp /etc/ssh/ssh_host_ed25519_key.pub /ssh/host.pub
cp /ssh/id.pub /etc/ssh/authorized
mkdir -p /ssh/activity
chown inventory /ssh/activity
chmod 0700 /ssh/activity
set -- -o PasswordAuthentication=no -o KbdInteractiveAuthentication=no \
  -o AllowUsers=inventory -o DisableForwarding=yes -o PermitTTY=no \
  -o AuthorizedKeysFile=/etc/ssh/authorized -o HostKey=/etc/ssh/ssh_host_ed25519_key \
  -o 'ForceCommand=/usr/local/bin/ssh-inventory edge'
if effective=$(/usr/sbin/sshd -T "$@"); then
  printf '%s\n' "$effective" | awk '$1 ~ /^(ciphers|kexalgorithms|hostkeyalgorithms|macs)$/' > /ssh/pqc-sshd
fi
/usr/sbin/sshd "$@"
