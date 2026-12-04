# Terraform provider for sbomify

Manages [sbomify](https://sbomify.com) products, components and releases as code, over the sbomify v2 API
([sbomify/sbomify#2140](https://github.com/sbomify/sbomify/issues/2140)). Uploading SBOMs stays in CI with
[sbomify-action](https://github.com/sbomify/sbomify-action); this provider creates the component it uploads to.

```hcl
provider "sbomify" {
  # host  = "https://app.sbomify.com"  # or $SBOMIFY_HOST
  # token = "..."                      # or $SBOMIFY_TOKEN; the token's workspace is the one managed
}

resource "sbomify_component" "api" {
  name       = "api"
  visibility = "private" # public | private | gated; unset keeps the workspace default
}

resource "sbomify_product" "app" {
  name          = "App"
  description   = "Customer-facing app"
  component_ids = [sbomify_component.api.id] # unset leaves attachments unmanaged
}

resource "sbomify_release" "v1" {
  product_id = sbomify_product.app.id
  name       = "v1"
  version    = "1.0.0"
}

output "api_component_id" {
  value = sbomify_component.api.id # COMPONENT_ID for sbomify-action
}
```

| Resource | Arguments | Import |
| --- | --- | --- |
| `sbomify_component` | `name`, `component_type` (`bom`/`document`), `visibility`, `is_global` | `terraform import sbomify_component.x <id>` |
| `sbomify_product` | `name`, `description`, `is_public`, `component_ids` | `terraform import sbomify_product.x <id>` |
| `sbomify_release` | `product_id`, `name`, `version`, `description`, `is_prerelease` | `terraform import sbomify_release.x <id>` |

Changing a product's `is_public` makes sbomify set the visibility of its components too, so don't pin a
component's `visibility` to a value that disagrees with its product.

## Development

`go build ./...` builds the provider. The acceptance tests need a real sbomify;
`scripts/run-acceptance-tests.sh <sbomify checkout>` builds one from source with Docker Compose (project
`sbomify-tf-acc`, loopback ports 55432/56379/58000/59000), seeds a workspace and token, and runs `go test` with `TF_ACC=1`.
To use a local build from Terraform, point a `dev_overrides` entry for `registry.terraform.io/screenly/sbomify`
at the directory holding the `terraform-provider-sbomify` binary (`go build -o terraform-provider-sbomify`).
