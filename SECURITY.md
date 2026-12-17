# Security policy

## Reporting a vulnerability

Do not open a public issue for an unpatched vulnerability. Use GitHub private vulnerability reporting for this repository. Include the affected version, deployment shape, reproduction steps, and impact.

## Deployment guidance

- Run `seigo` as an unprivileged user.
- Put the UI behind HTTPS before exposing it outside a trusted network.
- Set `SEIGO_COOKIE_SECURE=true` when clients use HTTPS.
- Restrict the secret key file to the service user. Back it up with the database.
- Treat provider tokens and full webhook URLs as secrets.
- Do not expose the SQLite file, key file, or PostgreSQL port through the web server.
- Keep the media servers and `seigo` on authenticated network paths.

Sessions are stored server-side. Provider and webhook credentials use AES-256-GCM with a local 32-byte key. Administrator passwords use Argon2id. The application does not return stored provider tokens through its API.

## Supported versions

Security fixes target the latest released minor version. Upgrade to the latest available release before reporting behavior that is already fixed.
