package provider

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const defaultHost = "https://app.sbomify.com"

type SbomifyProvider struct {
	version string
}

type sbomifyProviderModel struct {
	Host  types.String `tfsdk:"host"`
	Token types.String `tfsdk:"token"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &SbomifyProvider{version: version}
	}
}

func (sbomifyProvider *SbomifyProvider) Metadata(_ context.Context, _ provider.MetadataRequest, response *provider.MetadataResponse) {
	response.TypeName = "sbomify"
	response.Version = sbomifyProvider.version
}

func (sbomifyProvider *SbomifyProvider) Schema(_ context.Context, _ provider.SchemaRequest, response *provider.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Manages sbomify products, components and releases. The token's workspace is the one managed.",
		Attributes: map[string]schema.Attribute{
			"host": schema.StringAttribute{
				Optional:    true,
				Description: "sbomify base URL. Defaults to $SBOMIFY_HOST, then " + defaultHost + ".",
			},
			"token": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "Personal access token (Settings > Access tokens). Defaults to $SBOMIFY_TOKEN.",
			},
		},
	}
}

func (sbomifyProvider *SbomifyProvider) Configure(ctx context.Context, request provider.ConfigureRequest, response *provider.ConfigureResponse) {
	var config sbomifyProviderModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}
	host := firstNonEmpty(config.Host.ValueString(), os.Getenv("SBOMIFY_HOST"), defaultHost)
	token := firstNonEmpty(config.Token.ValueString(), os.Getenv("SBOMIFY_TOKEN"))
	if token == "" {
		response.Diagnostics.AddAttributeError(path.Root("token"), "Missing sbomify token",
			"Set the provider's token attribute or the SBOMIFY_TOKEN environment variable.")
		return
	}
	client := &SbomifyClient{
		baseURL:    host,
		token:      token,
		httpClient: &http.Client{Timeout: 60 * time.Second},
		userAgent:  "terraform-provider-sbomify/" + sbomifyProvider.version,
	}
	response.ResourceData = client
	response.DataSourceData = client
}

func (sbomifyProvider *SbomifyProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		func() resource.Resource { return &productResource{} },
		func() resource.Resource { return &componentResource{} },
		func() resource.Resource { return &releaseResource{} },
	}
}

func (sbomifyProvider *SbomifyProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return nil
}

func firstNonEmpty(candidates ...string) string {
	for _, candidate := range candidates {
		if candidate != "" {
			return candidate
		}
	}
	return ""
}
