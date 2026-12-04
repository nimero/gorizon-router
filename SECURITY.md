# Security policy

## Supported versions

There is no release yet: fixes land on `main`. After the first release, the
latest released minor version receives security fixes and older minors are not
supported.

## Reporting a vulnerability

Use GitHub private vulnerability reporting on
`https://github.com/nimero/gorizon-router/security/advisories/new`.

Do not open a public issue for a vulnerability.

We acknowledge reports within 3 business days and aim to give a first
assessment within 7 business days. A fix and a coordinated disclosure date are
agreed with the reporter.

## Scope

In scope:

- authentication or authorization bypass in the admin UI or client API;
- secret disclosure from logs, responses, backups or metrics;
- remote code execution, path traversal or injection;
- a proxy, SSRF or redirect that reaches an unintended host;
- denial of service caused by unbounded memory, goroutines or database rows.

Out of scope:

- an administrator can point a provider at any host they control; the admin is
  trusted by design;
- the soft client-key budget can be exceeded by concurrent requests; that is
  documented behaviour;
- reports that require the `GORIZON_MASTER_KEY` or an admin session to be
  already compromised;
- vulnerabilities in upstream providers or in third-party SDKs.
