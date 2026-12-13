# Security policy

The library assumes a trusted, existing local parent directory and one owner
for each active path across aliases. It is not designed to coordinate
multiple processes or to defend against hostile concurrent directory
mutation. See [storage and recovery](docs/storage-recovery.md).

To report a suspected vulnerability, use GitHub's private vulnerability
reporting for this repository if it is enabled. If it is unavailable, contact
the repository owner through GitHub before sharing details. Do not post
credentials, real log files, or an unpublished reproduction in a public issue.

Security checks run in the canonical Nix gate using `govulncheck`. Report the
toolchain, reachable symbols and native error evidence; distinguish reachable
vulnerabilities from module-only advisories and database/network failures.
