import {execFileSync} from 'node:child_process'
import {writeFileSync} from 'node:fs'
import {join} from 'node:path'

export function fixtureCertificate(directory, hostname) {
  writeFileSync(join(directory, 'openssl.cnf'), `[req]
distinguished_name = dn
[dn]
[ca]
default_ca = fixture
[fixture]
database = index
new_certs_dir = .
serial = serial
default_md = sha256
policy = identity
x509_extensions = tls
[identity]
commonName = supplied
[tls]
subjectAltName = DNS:${hostname}
basicConstraints = critical, CA:TRUE
`)
  writeFileSync(join(directory, 'index'), '')
  writeFileSync(join(directory, 'serial'), '01\n')
  const openssl = (...args) => execFileSync('openssl', args, {cwd:directory, stdio:'ignore'})
  openssl('req', '-new', '-newkey', 'rsa:2048', '-nodes', '-config', 'openssl.cnf',
    '-subj', '/CN=' + hostname, '-keyout', 'key.pem', '-out', 'fixture.csr')
  // The browser and the container VM can have different clocks.
  const stamp = offset => new Date(Date.now() + offset).toISOString().slice(0,19).replace(/[-:T]/g,'') + 'Z'
  const day = 24 * 60 * 60 * 1000
  openssl('ca', '-selfsign', '-batch', '-notext', '-config', 'openssl.cnf', '-keyfile', 'key.pem',
    '-startdate', stamp(-day), '-enddate', stamp(day), '-in', 'fixture.csr', '-out', 'cert.pem')
}
