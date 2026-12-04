package provider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type releaseResource struct {
	client *SbomifyClient
}

type releaseModel struct {
	ID           types.String `tfsdk:"id"`
	ProductID    types.String `tfsdk:"product_id"`
	Name         types.String `tfsdk:"name"`
	Version      types.String `tfsdk:"version"`
	Description  types.String `tfsdk:"description"`
	IsPrerelease types.Bool   `tfsdk:"is_prerelease"`
}

type releaseAPIResponse struct {
	ID           string  `json:"id"`
	ProductID    string  `json:"product_id"`
	Name         string  `json:"name"`
	Version      *string `json:"version"`
	Description  string  `json:"description"`
	IsPrerelease bool    `json:"is_prerelease"`
}

func (releaseResource *releaseResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_release"
}

func (releaseResource *releaseResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "A named release of a product. The auto-managed \"latest\" release cannot be created or deleted.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"product_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name":    schema.StringAttribute{Required: true},
			"version": schema.StringAttribute{Optional: true},
			"description": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(""),
			},
			"is_prerelease": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
			},
		},
	}
}

func (releaseResource *releaseResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if request.ProviderData != nil {
		releaseResource.client = request.ProviderData.(*SbomifyClient)
	}
}

func (releaseResource *releaseResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan releaseModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	createBody := buildReleaseBody(&plan)
	createBody["product_id"] = plan.ProductID.ValueString()
	var created releaseAPIResponse
	if err := releaseResource.client.sendJSON(ctx, http.MethodPost, "/releases", createBody, &created); err != nil {
		response.Diagnostics.AddError("Creating sbomify release failed", err.Error())
		return
	}
	copyReleaseIntoModel(&created, &plan)
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (releaseResource *releaseResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state releaseModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	var release releaseAPIResponse
	err := releaseResource.client.sendJSON(ctx, http.MethodGet, "/releases/"+state.ID.ValueString(), nil, &release)
	if isNotFound(err) {
		response.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		response.Diagnostics.AddError("Reading sbomify release failed", err.Error())
		return
	}
	copyReleaseIntoModel(&release, &state)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (releaseResource *releaseResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan releaseModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	var updated releaseAPIResponse
	releasePath := "/releases/" + plan.ID.ValueString()
	if err := releaseResource.client.sendJSON(ctx, http.MethodPut, releasePath, buildReleaseBody(&plan), &updated); err != nil {
		response.Diagnostics.AddError("Updating sbomify release failed", err.Error())
		return
	}
	copyReleaseIntoModel(&updated, &plan)
	response.Diagnostics.Append(response.State.Set(ctx, &plan)...)
}

func (releaseResource *releaseResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state releaseModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	err := releaseResource.client.sendJSON(ctx, http.MethodDelete, "/releases/"+state.ID.ValueString(), nil, nil)
	if err != nil && !isNotFound(err) {
		response.Diagnostics.AddError("Deleting sbomify release failed", err.Error())
	}
}

func (releaseResource *releaseResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	var release releaseAPIResponse
	if err := releaseResource.client.sendJSON(ctx, http.MethodGet, "/releases/"+request.ID, nil, &release); err != nil {
		response.Diagnostics.AddError(fmt.Sprintf("Importing sbomify release %s failed", request.ID), err.Error())
		return
	}
	var imported releaseModel
	copyReleaseIntoModel(&release, &imported)
	response.Diagnostics.Append(response.State.Set(ctx, &imported)...)
}

func buildReleaseBody(plan *releaseModel) map[string]any {
	return map[string]any{
		"name":          plan.Name.ValueString(),
		"version":       plan.Version.ValueStringPointer(),
		"description":   plan.Description.ValueString(),
		"is_prerelease": plan.IsPrerelease.ValueBool(),
	}
}

func copyReleaseIntoModel(release *releaseAPIResponse, model *releaseModel) {
	model.ID = types.StringValue(release.ID)
	model.ProductID = types.StringValue(release.ProductID)
	model.Name = types.StringValue(release.Name)
	model.Version = types.StringPointerValue(release.Version)
	model.Description = types.StringValue(release.Description)
	model.IsPrerelease = types.BoolValue(release.IsPrerelease)
}
