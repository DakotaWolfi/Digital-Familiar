# Digital Familiar Travel Hub — deployment scaffold

Target: https://df-travel-hub.famosindustries.ch
Git branch: feature/travel-portal-v047
Implementation specification: https://github.com/DakotaWolfi/Digital-Familiar/issues/2

This is a standalone portal deployment tree, separate from the desktop/mobile runtime. No travel API, authentication, database schema or storage is implemented yet.

## Shared hosting setup

1. Configure the subdomain and HTTPS certificate.
2. Configure Git deployment from https://github.com/DakotaWolfi/Digital-Familiar.git and branch feature/travel-portal-v047.
3. Set the website document root to the checkout's public/ directory (or deploy only public/ to the web root). Never expose the whole Git checkout, .git, private configuration or future storage.
4. Select a supported PHP version; PHP 8.2+ is recommended for future portal work. Enable PDO MySQL and sodium for future implementation if available.
5. Open / and /health.php over HTTPS. Health reports scaffold status, not DB connectivity or travel readiness.
6. Create a dedicated MySQL database/user if desired, with privileges limited to that database. Do not enter secrets into Git. The scaffold does not need a database.
7. For future development, copy config/config.example.php to a server-local private path outside the checkout and document root. Replace placeholders with actual credentials and unique cryptographic secrets; do not use example defaults. Keep backups of keys separately. Exact config loading contract will be implemented with the full portal.

Local preview: php -S 127.0.0.1:8080 -t public

No live deployment or server-side configuration has been performed by this commit. Never enable travel until the complete implementation and recovery tests pass.
