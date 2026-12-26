# Dartex local lab

The [quickstart](../README.md#quickstart) launches the current lab with an original Go reporting app, PostgreSQL, SSH, two web proxies and a Dartex console. It uses AWS Emulator, a Kubernetes API server with etcd, a local Cloudflare MCP fixture and the Okta emulator. The app runs as a standalone container. Kubernetes holds declarations only.

The [instance registry](../internal/lab/instances.go) defines nine checks in the reporting lab. Both `app-01` and `edge-01` have a Linux / SSH instance with an independent pinned key and a restricted command. The proxy host also has an NGINX instance. Only the application’s binding and the database privilege establish the reporting grant.

Run `./scripts/lab start preview` to add a second local environment. Refresh the console and run mapping. The separate website container also uses the hostname `edge-01`. Its NGINX check, controls and wiki have a distinct scope. The local fixtures share a container network, so this exercises logical separation within a trusted lab. Run `./scripts/lab stop preview` to remove the extra container and return to the single-environment view.

Dartex keeps its PocketBase data and Git wiki on the local `dartex-data` volume. The reporting app saves output on `dartex-reports`. AWS Emulator receives only a read-only bucket listing and can be stopped without affecting report generation. No fixtures create buckets or store application data in AWS.

The comparisons and expanded profiles below are the [test plan](TESTING.md) for future coverage.

## Candidates

| AWS emulator | Where it fits | What to verify |
| --- | --- | --- |
| [AWS Emulator](https://docs.aws.amazon.com/emulator/latest/userguide/what-is-service.html) | First choice for the demo and CI. AWS provides a local HTTP endpoint and a documented Docker build for macOS and Windows. It requires no AWS account. | Pin a release and verify the exact discovery endpoints. Use separate instances per fixture account. AWS documents limits for account and region isolation, policy enforcement and persistence. |
| [LocalStack](https://docs.localstack.cloud/aws/licensing/) | Alternate provider for the same fixtures, especially if its supported APIs cover a gap in AWS Emulator. | Check read and list operations for the selected tier and release. Current images require an [auth token](https://docs.localstack.cloud/aws/getting-started/auth-token/). Keep the token in local or CI secrets. |
| [Moto server](https://docs.getmoto.org/en/latest/docs/server_mode.html) | Lightweight option for selected AWS SDK contract tests if a full emulator takes too long in CI. | Check [per-operation coverage](https://docs.getmoto.org/en/latest/docs/services/index.html) before using it. Keep the full app journey on the primary emulator. |

Start with STS caller identity, EC2 instance and security-group metadata, IAM role and policy inventory, and S3 bucket inventory. Use read-only discovery against the running emulator. An empty inventory is valid. Store all application data locally in PocketBase or files on the container volumes. Add RDS inventory once the smallest set is working. Compare results with a hand-authored manifest. Report unsupported operations as coverage gaps. Mark all emulator observations synthetic. A successful emulator request establishes API compatibility for that test. Effective AWS permissions require authoritative policy evidence, and production AWS security validation has its own requirements. See [AWS Emulator security limits](https://docs.aws.amazon.com/emulator/latest/userguide/security.html).

| Sample app | Where it fits |
| --- | --- |
| [Docker Awesome Compose Go, NGINX and PostgreSQL](https://github.com/docker/awesome-compose/tree/master/nginx-golang-postgres) | First demo candidate. Adapt the three-container example with a reporting account, a small reports page backed by PostgreSQL and a local report file on a container volume. Add Apache HTTP Server on a separate route to the same backend. |
| [AWS Retail Store Sample App](https://github.com/aws-containers/retail-store-sample-app) | Larger second candidate for realistic service dependencies. Its project supplies Compose and Kubernetes deployments. Add the controlled PostgreSQL reporting fixture where needed and validate endpoint overrides before wiring any AWS-backed components. |

Use the small app for repeatable acceptance tests because the fixture can specify which account may read which data and which frontends depend on it. Pin the chosen sample revision, images and package versions. Verify the app on the local runtime and Linux CI before adopting the profile.

## Lab profiles

| Profile | Services |
| --- | --- |
| Demo | Dartex, the sample app, PostgreSQL, NGINX, Apache HTTP Server, two Linux/SSH targets and one AWS emulator instance. Show the app and the mapped results in a browser. |
| Full E2E | Add an isolated dev fixture and a second AWS emulator instance, a real local Kubernetes API via [kind](https://kind.sigs.k8s.io/docs/user/quick-start/), the containerized Okta emulator and a local Cloudflare MCP fixture. Deploy the sample app image to kind and use a restricted collector identity. |
| Provider compatibility | Run targeted tests with LocalStack and, when explicitly configured, a dedicated Cloudflare test zone through the real MCP endpoint. Label the active provider and record unavailable runs. |

Expose a lab launcher with named demo, full and provider profiles and controls to start or stop each optional fixture service separately. Show which fixture dependencies each profile needs. Stopping a fixture simulates an outage. The separate Dartex plugin switches let the app and its fixture dependencies stay up while collection is paused.

Use separate fixture scopes and credentials for provisioning, application traffic and Dartex mapping. Route lab clients to explicit local endpoints and use credentials issued for the selected emulator. Verify which SDK endpoints the emulator advertises back to clients. Preserve fixture manifests and independent controller call logs through a Dartex restart. Reload the emulator credentials on the next inventory read after restart.

## Initial plugin coverage

| Plugin ID | Fixture and expected result |
| --- | --- |
| `aws` | Begin with a read-only list of buckets, then expand to the other supported inventory reads. Scope IDs by fixture account, region when applicable and emulator instance. An unsupported or denied read leaves a visible gap. |
| `postgresql` | Use a real PostgreSQL container. Verify login roles, inherited grants and an independently checked read from host A to the reporting service on host B. Include a role without the grant and a later revocation. |
| `linux` | Use restricted SSH accounts on separate Linux targets. Collect stable host IDs, service listeners and durable runtime accounts. Treat container names and IPs as aliases. |
| `kubernetes` | Read Deployments, Services, workload service accounts and scoped RBAC via the API. Replace a pod and show stable Deployment and Service identities, with no durable access edge for the retired pod itself. |
| `nginx` | Map server names, listeners and the configured upstream to the sample app. Check a request through the proxy and verify a controlled route change. |
| `apache` | Map Apache HTTP Server virtual hosts, listeners and proxy routes independently of NGINX. Verify the Apache route remains functional when its Dartex plugin is off. |
| `cloudflare` | Exercise real MCP requests against a local server serving fixture zone, DNS and routing responses. Check pagination, authorization errors and scope. In the opt-in compatibility profile, use Cloudflare's official MCP server with selected direct read tools and a scoped read-only credential. Verify a record name against a controlled test zone. See [Cloudflare's MCP server](https://github.com/cloudflare/mcp#disable-code-mode). |
| `okta` | Containerize [`@pompeii-labs/emulate-okta`](https://www.npmjs.com/package/@pompeii-labs/emulate-okta). Registry metadata for the candidate version 0.9.0 documents users, groups, user-to-app assignments and OIDC. Package the library with an HTTP runner and pin both. Seed a test user, group and explicit app assignment. Remove the assignment and verify the access edge ends. Evaluate app session behavior independently if testing OIDC. |

The Cloudflare MCP fixture establishes client and collector behavior. Live compatibility needs the real MCP server and test-zone scope. A DNS or proxy route is a topology relationship. Link an account to a destination only when access evidence supports that claim.

## What to show in the demo

1. Open the sample app through NGINX and Apache. Load the seeded report from PostgreSQL and verify the saved file in the local reports volume. Repeat with AWS Emulator stopped.
2. Start an authorized Dartex mapping run. In the UI, open the reporting account on host A and follow its access link to PostgreSQL on host B. Check direction, permission, source binding, destination and evidence. From PostgreSQL, open the reverse access view to see the same relationship.
3. Compare a denied account, a route with no grant evidence and a short-lived worker. Show no durable access link for those cases. Recreate the worker and verify stable workload-level links survive when the entitlement applies at that level.
4. Remove the reporting grant without shutting down the proxy or database. Verify the reporting request fails through its normal app path, remap, and show the link ended in the current graph and remains visible in authorized history.
5. Turn PostgreSQL collection off, then switch off all plugins. Verify enabled plugins still ran after the first change and zero plugin calls start under the global switch. Restore the global switch and verify PostgreSQL stays off until turned back on individually. Restart Dartex and verify the settings persist.

The first runnable milestone ends with an app health check, a real mapped access edge and visible toggle behavior. The full profile adds each remaining plugin check through Dartex's normal collection and graph paths. [Testing strategy](TESTING.md).
