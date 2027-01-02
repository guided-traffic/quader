# Client certificates

Store the client certificates your upstreams ask for (mutual TLS) and choose one per remote repository.

## The settings page

**Who:** holders of `settings:read` see the page; `settings:write` stores and deletes certificates
**Where:** **Admin area › Settings › Client certificates**

The list shows each certificate's name, the end of its validity, marked **expires in N days** from 14 days before and **expired**
after, and how many remote repositories name it.

![The list of client certificates: legacy-partner expired, build-cache-mtls expires in 9 days, partner-mtls is valid and named by two repositories](../shots/client-certificates.light.webp)

**New client certificate** opens the form:

| Field | What it takes |
|---|---|
| **Name** | Lower-case letters, digits, dots, hyphens and underscores, at most 64 |
| **Hosts** | The hosts the certificate is for, one per line, at least one, at most 20: a host name such as `registry.partner.example` or a pattern with `*` and `?` such as `*.partner.example`, without port |
| **Certificate and private key** | PEM text, pasted or read from one or more files: the certificate first, then its intermediate certificates, and its private key without a password (PKCS #8, PKCS #1 or SEC 1); at most 64 KiB |

Quader encrypts the key when it stores it and never shows it again. A refused upload names why:

| Refusal | What to do |
|---|---|
| `encrypted_key_unsupported` | Remove the key's password first, such as `openssl pkey -in key.pem -out plain.pem` |
| `key_mismatch` | Put the certificate that belongs to the key first |
| `invalid_certificate` | Give PEM blocks of certificates and one private key, nothing else |
| `validation_failed` at **Hosts** | Give host names without port or path |

A certificate's name opens its page: subject, issuer, the hosts it is presented to, validity and the remote repositories that name it.
The SHA-256 fingerprint is behind the button beside the subject, with a copy action. There is no edit, of the hosts neither: store a
renewed certificate, or one for another host, under a new name, choose it in the repositories, then delete the old one. A certificate a
remote repository names cannot be deleted: the refusal names the repositories. Every change is recorded in the audit log as
`client_certificate.created` (with the fingerprint and the hosts) or `client_certificate.deleted`.

## A remote repository's certificate and headers

**Who:** holders of `repositories:write-config` choose the certificate, a project's Owner keeps the one an administrator chose; whoever changes the repository's settings sets its headers
**Where:** the repository's settings, **Upstream › Upstream details**

| Field | Default | What it does |
|---|---|---|
| **Client certificate** | **None** | Presented when the upstream asks for one, to the upstream and the hosts that receive its credential, and only to the certificate's hosts; on a redirect to another origin only with the repository's `forwardAuthOnRedirect`. The field offers the certificates whose hosts match the upstream URL's host, each with its hosts; a stored one that matches none stays chosen, marked *not for* the host, with a warning, and the save refuses it |
| **Custom headers** | none | Up to 32 headers sent with every request where the credential goes. **Sensitive** stores the value encrypted and never shows it again |

![Upstream details of a remote repository: the client certificate partner-mtls with its three hosts and two custom headers, X-Tenant and the sensitive, stored X-Api-Key](../shots/remote-client-certificate.light.webp)

Quader refuses headers it sets itself or that would change the request's framing: `Host`, `Content-Length`, `Transfer-Encoding`,
`Connection`, `Upgrade`, `TE`, `Trailer`, `Keep-Alive`, `Proxy-Authorization`, `Proxy-Connection` and `Cookie`. `Authorization` is
allowed only with **Authentication** at **None** and **Sensitive** on.

A repository whose upstream is not among the certificate's hosts is not saved (`certificate_host_refused`), and **Test connection**
refuses it the same way. **Test connection** presents the chosen certificate and names its subject in the result. An upstream that
refuses the handshake, such as for a missing or unknown certificate, answers `upstream_tls_failed`.

## Watch the expiry

Every replica exports `quader_client_certificate_expiry_timestamp_seconds{name}`, the end of each certificate's validity. The Helm chart's
PrometheusRule (`metrics.prometheusRule.enabled`) alerts with `QuaderClientCertificateExpiring` from 14 days before the end, and after it:

```promql
min by (name) (quader_client_certificate_expiry_timestamp_seconds) - time() < 14 * 86400
```

See also: [Remote repositories](remote-repositories.md), [Outbound proxies](outbound-proxies.md).
