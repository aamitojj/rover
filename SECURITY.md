# Security Policy

## Supported versions

Rover is currently in beta. Only the latest release gets security fixes. Please update to the newest release before reporting a problem.

| Version | Supported |
| --- | --- |
| Latest release (currently 0.10.0-beta.7) | Yes |
| Older releases | No |

## Reporting a vulnerability

Please **do not** open a public GitHub issue for a security problem.

Report it privately through GitHub:

1. Open the [Security tab of aamitojj/rover](https://github.com/aamitojj/rover/security).
2. Choose **Report a vulnerability** (GitHub private vulnerability reporting).

If private reporting is not available, open a public issue that only asks for a private contact, without any details of the problem.

Please include:

- the Rover version and Windows version;
- what the problem is and why it matters;
- steps to reproduce, or a proof of concept;
- any logs, with passwords, tokens and private keys removed.

You should get a first reply within a reasonable time. Please give the maintainer time to fix the problem before sharing it publicly.

## Security design

Rover is a desktop app. Its local interface and stored data are protected in these ways:

- **Loopback-only interface.** The local web UI listens only on `127.0.0.1`. Requests with a foreign `Host` header are rejected to stop DNS rebinding.
- **Session cookie and custom header.** API requests need the per-run session key, stored as an HttpOnly, SameSite=Strict cookie. State-changing requests also need the `X-Rover` header. Cross-site requests are rejected using `Sec-Fetch-Site` and `Origin` checks. A strict Content Security Policy is sent, and the UI cannot be framed.
- **Separate preview server.** The App Testing preview listens only on loopback, accepts only `GET`/`HEAD`, and has no route to the Rover API.
- **Encrypted secrets.** API tokens, OAuth tokens and Rover's own SSH key are encrypted with Windows DPAPI, which ties them to your Windows user account. SSH login passwords and key passphrases stay in memory only.
- **SSH host keys.** The server's host key is pinned on first connect. If it changes, Rover refuses to connect.
- **Signed updates.** Updates are downloaded only over HTTPS from GitHub. The file's SHA-256 must match `SHA256SUMS.txt`, and builds with the built-in public key also require a valid ed25519 signature (`SHA256SUMS.txt.sig`). A release without `SHA256SUMS.txt` is never installed.
- **AI privacy.** Secrets are removed from messages sent to cloud AI providers, and actions suggested by Jiv run only after you confirm them.

Rover is not code-signed yet, so Windows SmartScreen may warn when you install it. Download Rover only from the official [GitHub Releases](https://github.com/aamitojj/rover/releases).
