# Post-quantum cryptography evidence

Open **Collection → Plugins**, expand a plugin and open **Post-quantum cryptography (PQC)** for the relevant instance. Each result is scoped to a listener or collector route. **Raw evidence** shows values as reported by configuration and values observed on a connection. Dartex retains the evidence and verdicts in local PocketBase and includes them on the corresponding source in published wiki snapshots.

Configuration fields can include protocol versions, cipher strings and suite names, key establishment groups, SSH host key algorithms, and public certificate metadata. Certificate metadata includes the subject, issuer, fingerprint, validity dates, public-key algorithm and signature algorithm. Connection observations come from the ordinary approved collection request.

## Verdicts

| Verdict | Evidence required |
| --- | --- |
| **PQC compliant** | The surface meets the `dartex-pqc-v1` TLS profile. Effective configuration requires ML-KEM key establishment. Complete certificate authentication evidence identifies post-quantum public keys and signatures throughout the configured chain. Any collected negotiation and certificate metadata must agree with that configuration. |
| **PQC enforced** | Complete effective configuration requires encrypted transport and allows only recognized PQ key establishment on the scoped surface. Any observed negotiation must agree. |
| **PQC capable** | A configured, supported or negotiated algorithm identifies recognized PQ key establishment. A requirement across the surface has yet to be established. |
| **PQC unsupported** | The surface is configured for plaintext only, or complete capability evidence lists only known classical options or an explicitly empty supported list. |
| **Unknown** | Evidence is missing or inconclusive. A single classical negotiation, a TCP health check and an unavailable configuration each leave capability unknown. |

The profile treats TLS record ciphers, key establishment, and certificate authentication as separate fields. For example, `TLS_AES_256_GCM_SHA384` identifies a record cipher. An ML-KEM hybrid group supplies the PQ key establishment evidence. SSH hybrid algorithms can support the capable or enforced verdicts. The compliant verdict applies to Dartex's versioned TLS profile. See [NIST's ML-KEM standard](https://csrc.nist.gov/pubs/fips/203/final), [NIST's ML-DSA standard](https://csrc.nist.gov/pubs/fips/204/final), [NIST's SLH-DSA standard](https://csrc.nist.gov/pubs/fips/205/final), and [TLS hybrid group definitions](https://www.ietf.org/ietf-ftp/rfc/rfc10024.html).

## Native collection

| Plugin | Evidence available from its ordinary collection |
| --- | --- |
| Linux / SSH | Negotiated key exchange, ciphers and the pinned host key algorithm and fingerprint. Current lab images also capture the effective `sshd` cipher, KEX, host-key and MAC settings at startup. |
| PostgreSQL | Allowlisted TLS settings from `pg_settings` and the transport of the existing inventory connection. |
| MariaDB | Allowlisted server and session TLS metadata. A TLS-enabled collector also records the verified peer certificate chain and negotiated algorithms. |
| NGINX and Apache | The monitored proxy route. Provide listener-specific effective configuration for inbound TLS and separate records for upstream TLS. |
| AWS | Transport observed during the approved S3 inventory call. Provide separate entries for load balancer listeners or other service policies. |
| Kubernetes | TLS negotiation and peer certificates from the API connection. Provide separate entries for ingress, meshes and workload listeners. |
| Cloudflare and Okta | The management connection or emulator route. Provide configuration separately for the specific edge, origin or tenant-facing surface. |
| Service health | Negotiation and peer certificates from successful HTTPS checks. HTTP and TCP checks record only that route's transport evidence. |
| Report-based sources | The per-instance configuration import can accompany the next accepted report. |

## Import effective configuration

Mount a dedicated, read-only JSON export and set `DARTEX_PQC_EVIDENCE_FILE` to its path inside the console. The lab launcher accepts the host file path when creating the console. To refresh an export replaced atomically during a deployment, mount its dedicated directory read-only and point the setting at the file inside that directory. Dartex reads the current export at each collection or accepted report. Use the source ID shown in the collector evidence dialog or `Sources` in the authenticated `GET /api/state` response.

```json
[
  {
    "Environment": "lab",
    "Instance": "nginx",
    "Surfaces": [
      {
        "ID": "public-listener",
        "Protocol": "TLS",
        "Location": "reports.example.test:443",
        "Configuration": {
          "Source": "Approved effective NGINX listener configuration",
          "Settings": {"ssl_protocols": "TLSv1.3", "ssl_ciphers": "HIGH", "ssl_certificate": "/etc/nginx/tls/reports.pem"},
          "EnabledGroups": ["X25519MLKEM768", "X25519"],
          "GroupsComplete": true,
          "TransportRequired": true
        }
      }
    ]
  }
]
```

Use a different surface ID for each listener or upstream route. Use `transport` to supplement the plugin's native connection record when both describe the same scope and protocol. **GroupsComplete** means the export covers all effective groups and protocol fallbacks for that listener. **SupportComplete** means **SupportedGroups** covers supported key establishment for the relevant runtime. **AuthComplete** means the export covers all required certificate-authentication paths. Supply public certificate metadata using `Subject`, `Issuer`, `SHA256`, `PublicKey`, `PublicKeyOID`, `Signature`, `SignatureOID`, `NotBefore`, and `NotAfter`; use the chain order starting with the leaf. Export only the approved settings and public certificate metadata.

An export is bound to the environment and instance. The console keeps native and supplied evidence separate. Run publication continues to follow the existing environment inference settings. Workspace-wide PQC reporting is deferred.
