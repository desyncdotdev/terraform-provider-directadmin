# OpenTofu provider for DirectAdmin

Manage a [DirectAdmin](https://www.directadmin.com) server with OpenTofu. It works with Terraform too.

For now it only installs the TLS certificate of a domain, such as a [Cloudflare origin certificate](https://developers.cloudflare.com/ssl/origin-configuration/origin-ca/). Need something else? [Open an issue](https://github.com/desyncdotdev/terraform-provider-directadmin/issues) or a pull request.

```hcl
terraform {
  required_providers {
    directadmin = {
      source = "desyncdotdev/directadmin"
    }
  }
}

# Or set DIRECTADMIN_URL, DIRECTADMIN_USERNAME and DIRECTADMIN_LOGIN_KEY.
provider "directadmin" {
  url      = "https://da.example.com:2222"
  username = "example"
}

resource "directadmin_domain_certificate" "example_com" {
  domain      = "example.com"
  certificate = cloudflare_origin_ca_certificate.example_com.certificate
  private_key = tls_private_key.example_com.private_key_pem
}
```

## Provider settings

| Setting | Environment variable | What it is |
|---|---|---|
| `url` | `DIRECTADMIN_URL` | Address of the DirectAdmin server, with the port, such as `https://da.example.com:2222`. |
| `username` | `DIRECTADMIN_USERNAME` | The DirectAdmin user that owns the domains. |
| `login_key` | `DIRECTADMIN_LOGIN_KEY` | A login key of that user (sensitive). |

Create the login key in DirectAdmin under **Login Keys**. Give it only the commands it needs.

## `directadmin_domain_certificate`

The certificate and private key of a domain.

| Attribute | What it is |
|---|---|
| `domain` | The domain, as it is in DirectAdmin. A new domain is a new resource. |
| `certificate` | The certificate, PEM-encoded. |
| `private_key` | Its private key, PEM-encoded (sensitive). |

- The certificate is installed even when DirectAdmin does not trust it, as with a Cloudflare origin certificate, which only Cloudflare trusts.
- The domain is taken off automatic (Let's Encrypt) renewal, so DirectAdmin does not replace the certificate.
- A certificate that is changed or deleted in DirectAdmin shows up in the plan, and the apply installs it again.
- Destroying the resource deletes the certificate and puts the domain back on automatic renewal.
- Import with the domain: `tofu import directadmin_domain_certificate.example_com example.com`.

## Development

You need [mise](https://mise.jdx.dev). It installs Go, OpenTofu and the other tools at the versions in [`mise.toml`](mise.toml).

| Command | What it does |
|---|---|
| `mise run test` | Runs the tests. They run real OpenTofu plans against a fake DirectAdmin API, so they need no server. |
| `mise run lint` | Lints and checks formatting. |

Use [Conventional Commits](https://www.conventionalcommits.org) for commit messages and pull request titles; release-please builds the changelog and the version from them.

## License

[MIT](LICENSE)
