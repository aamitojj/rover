# Rover production readiness

A successful CI workflow is a source/build gate, not production certification.
The current development line is a preview. Do not label it v1.0 Stable before
the following checks have recorded evidence.

| Gate | Required evidence |
| --- | --- |
| Source | Go formatting and vet, race tests, JS syntax, API/static asset/ID audit |
| Hosting | Real Oracle Linux, Ubuntu and Debian deployments on isolated test sites; SSH reconnect, failed upload, rollback, certificate renewal |
| Windows | Clean install, in-place update, settings migration, normal and offline installer checks |
| Jiv | Local inference, provider quota fallback, restart recovery, review gates and long task cancellation |
| Forms | Actual submission delivery, access controls, spam protection and retention |
| Security | Credential storage, archive and path handling, session isolation, update signature verification |
| Performance | Measured memory, CPU and deployment throughput on representative systems |

Record OS, app version, commit SHA, test steps, result and relevant logs for
each real-world check. Never use a live customer's website or create paid
cloud resources for validation without explicit approval.

Automated gates now include real Nginx HTTP smoke tests, native Windows regression tests,
workspace allocation/throughput measurements and clean install/replacement/uninstall smoke tests.
These runner tests do not prove migration from an existing installation or production performance.
The release public key is built into the app (`defaultUpdatePublicKey` in `update.go`). Every release, stable or beta, must be signed with the matching `UPDATE_SIGNING_KEY` secret, which the owner adds on GitHub; the publish job stops if it is missing.

One-time scheduled deployments and This PC contact collection are implemented,
but require real environment tests. Remote Nginx/Coolify forms, larger autonomous
code tasks, signed-release configuration and runtime verification remain outstanding. Static SEO findings
are recommendations, not search engine indexing or Core Web Vitals evidence.
