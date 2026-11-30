# Security Policy

## Supported Versions

This repository is the console of the [`aursu/minio`](https://github.com/aursu/minio) fork. It has no releases of its
own: the server embeds the commit its `go.mod` names (`replace github.com/minio/console => github.com/aursu/console`),
and security updates reach users in [`aursu/minio` releases](https://github.com/aursu/minio/releases)
(`RELEASE.*.aursu.*` tags). When a security update is published, upgrade to the latest release or rebuild from
`master`.

## Reporting a Vulnerability

Please report security issues privately rather than in a public GitHub issue:

- By email: **alexander.ursu@gmail.com**
- Or via [GitHub Security Advisories](https://github.com/aursu/console/security)

The reporting details and the handling process are those of the server:
[`aursu/minio` SECURITY.md](https://github.com/aursu/minio/blob/master/SECURITY.md), which covers this repository.
