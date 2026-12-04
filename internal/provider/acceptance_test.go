package provider

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Acceptance tests run against a real sbomify: TF_ACC=1 SBOMIFY_HOST=... SBOMIFY_TOKEN=... go test ./...
var testProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"sbomify": providerserver.NewProtocol6WithError(New("test")()),
}

func checkAcceptancePrerequisites(t *testing.T) {
	if os.Getenv("SBOMIFY_TOKEN") == "" {
		t.Fatal("SBOMIFY_TOKEN must be set for acceptance tests")
	}
}

func buildWorkspaceConfig(productName, componentVisibility, releaseVersion string, isPrerelease bool) string {
	return fmt.Sprintf(`
resource "sbomify_component" "api" {
  name       = "tf-acc api"
  visibility = %q
}

resource "sbomify_component" "docs" {
  name           = "tf-acc docs"
  component_type = "document"
}

resource "sbomify_product" "app" {
  name          = %q
  description   = "managed by terraform acceptance tests"
  component_ids = [sbomify_component.api.id, sbomify_component.docs.id]
}

resource "sbomify_release" "v1" {
  product_id    = sbomify_product.app.id
  name          = "v1"
  version       = %q
  is_prerelease = %t
}
`, componentVisibility, productName, releaseVersion, isPrerelease)
}

func TestWorkspaceResources__when_created_updated_and_imported__should_match_config_without_drift(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { checkAcceptancePrerequisites(t) },
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildWorkspaceConfig("tf-acc product", "private", "1.0.0", true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("sbomify_component.api", "visibility", "private"),
					resource.TestCheckResourceAttr("sbomify_component.api", "component_type", "bom"),
					resource.TestCheckResourceAttr("sbomify_component.docs", "component_type", "document"),
					resource.TestCheckResourceAttr("sbomify_product.app", "name", "tf-acc product"),
					resource.TestCheckResourceAttr("sbomify_product.app", "component_ids.#", "2"),
					resource.TestCheckResourceAttrPair("sbomify_product.app", "workspace_id", "sbomify_component.api", "workspace_id"),
					resource.TestCheckResourceAttr("sbomify_release.v1", "version", "1.0.0"),
					resource.TestCheckResourceAttr("sbomify_release.v1", "is_prerelease", "true"),
					resource.TestCheckResourceAttrPair("sbomify_release.v1", "product_id", "sbomify_product.app", "id"),
				),
			},
			{
				Config: buildWorkspaceConfig("tf-acc product renamed", "public", "1.0.1", false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("sbomify_component.api", "visibility", "public"),
					resource.TestCheckResourceAttr("sbomify_product.app", "name", "tf-acc product renamed"),
					resource.TestCheckResourceAttr("sbomify_release.v1", "version", "1.0.1"),
					resource.TestCheckResourceAttr("sbomify_release.v1", "is_prerelease", "false"),
				),
			},
			{ResourceName: "sbomify_component.api", ImportState: true, ImportStateVerify: true},
			{ResourceName: "sbomify_product.app", ImportState: true, ImportStateVerify: true},
			{ResourceName: "sbomify_release.v1", ImportState: true, ImportStateVerify: true},
		},
	})
}
