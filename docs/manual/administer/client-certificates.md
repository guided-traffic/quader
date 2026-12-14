# Client certificates

Store the client certificates your upstreams ask for (mutual TLS) and choose one per remote repository.

## The settings page

**Who:** holders of `settings:read` see the page; `settings:write` stores and deletes certificates
**Where:** **Admin area › Settings › Client certificates**

The list shows each certificate's name, the end of its validity, marked **expires in N days** from 14 days before and **expired**
after, and how many remote repositories name it.

![The list of client certificates: legacy-partner expired, build-cache-mtls expires in 9 days, partner-mtls is valid and named by two repositories](../shots/client-certificates.light.png)

**New client certificate** opens the form:

| Field | What it takes |
|---|---|
| **Name** | Lower-case letters, digits, dots, hyphens and underscores, at most 64 |
| **Certificate and private key** | PEM text, pasted or read from one or more files: the certificate first, then its intermediate certificates, and its private key without a password (PKCS #8, PKCS #1 or SEC 1); at most 64 KiB |

Quader encrypts the key when it stores it and never shows it again. A refused upload names why:

| Refusal | What to do |
|---|---|
| `encrypted_key_unsupported` | Remove the key's password first, such as `openssl pkey -in key.pem -out plain.pem` |
| `key_mismatch` | Put the certificate that belongs to the key first |
| `invalid_certificate` | Give PEM blocks of certificates and one private key, nothing else |

A certificate's name opens its page: subject, issuer, validity and the remote repositories that name it. The SHA-256 fingerprint is
behind the button beside the subject, with a copy action. There is no edit: store a renewed certificate under a new name, choose it in
the repositories, then delete the old one. A certificate a remote repository names cannot be deleted: the refusal names the
repositories. Every change is recorded in the audit log as `client_certificate.created` (with the fingerprint) or
`client_certificate.deleted`.

## A remote repository's certificate and headers

**Who:** holders of `repositories:write-config` choose the certificate, a project's Owner keeps the one an administrator chose; whoever changes the repository's settings sets its headers
**Where:** the repository's settings, **Upstream › Upstream details**

| Field | Default | What it does |
|---|---|---|
| **Client certificate** | **None** | Presented when the upstream asks for one, to the upstream and the hosts that receive its credential; on a redirect to another origin only with the repository's `forwardAuthOnRedirect` |
| **Custom headers** | none | Up to 32 headers sent with every request where the credential goes. **Sensitive** stores the value encrypted and never shows it again |

![Upstream details of a remote repository: the client certificate partner-mtls and two custom headers, X-Tenant and the sensitive, stored X-Api-Key](../shots/remote-client-certificate.light.png)

Quader refuses headers it sets itself or that would change the request's framing: `Host`, `Content-Length`, `Transfer-Encoding`,
`Connection`, `Upgrade`, `TE`, `Trailer`, `Keep-Alive`, `Proxy-Authorization`, `Proxy-Connection` and `Cookie`. `Authorization` is
allowed only with **Authentication** at **None** and **Sensitive** on.

**Test connection** presents the chosen certificate and names its subject in the result. An upstream that refuses the handshake, such
as for a missing or unknown certificate, answers `upstream_tls_failed`.

## Watch the expiry

Every replica exports `quader_client_certificate_expiry_timestamp_seconds{name}`, the end of each certificate's validity. Alert on it
before an upstream refuses an expired one, for example:

```promql
quader_client_certificate_expiry_timestamp_seconds - time() < 14 * 86400
```

See also: [Remote repositories](remote-repositories.md), [Outbound proxies](outbound-proxies.md).
