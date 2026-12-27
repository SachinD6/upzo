# Security policy

## Supported versions

Only the latest release on the `main` branch receives security fixes.

## Reporting a vulnerability

Do not open a public issue for security problems. Use GitHub's private vulnerability reporting on this repository (Security -> Report a vulnerability) with:

- affected version or commit
- reproduction steps or proof of concept
- impact and any known mitigations

You can expect an acknowledgement within a few days. Please allow time for a fix and release before publishing details.

## Deployment notes

- Change `POSTGRES_PASSWORD` before exposing any instance outside localhost.
- Terminate TLS with the included Caddy profile or your own reverse proxy. Set `UPZO_DOMAIN` so secure cookies and public links are enabled automatically.
- Subscriber webhooks reject private, loopback, link-local, and carrier-grade NAT targets unless `UPZO_ALLOW_PRIVATE_SUBSCRIBERS=true`. Keep that override disabled in production.
- API keys and probe tokens are stored as SHA-256 hashes and shown once. Revoke unused credentials in Settings.
