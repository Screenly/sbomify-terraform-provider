package provider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type componentResource struct {
	client *SbomifyClient
}

type componentModel struct {
	ID            types.String `tfsdk:"id"`
	WorkspaceID   types.String `tfsdk:"workspace_id"`
	Name          types.String `tfsdk:"name"`
	ComponentType types.String `tfsdk:"component_type"`
	Visibility    types.String `tfsdk:"visibility"`
	IsGlobal      types.Bool   `tfsdk:"is_global"`
}

type componentAPIResponse struct {
	ID            string `json:"id"`
	WorkspaceID   string `json:"workspace_id"`
	Name          string `json:"name"`
	ComponentType string `json:"component_type"`
	Visibility    string `json:"visibility"`
	IsGlobal      bool   `json:"is_global"`
}

func (componentResource *componentResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_component"
}

func (componentResource *componentResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "A component (an SBOM or document stream) in the token's sbomify workspace. Its id is the COMPONENT_ID sbomify-action uploads to.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"workspace_id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{Required: true},
			"component_type": schema.StringAttribute{
				Optional:   true,
				Computed:   true,
				Default:    stringdefault.StaticString("bom"),
				Validators: []validator.String{stringvalidator.OneOf("bom", "document")},
			},
			"visibility": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "public, private or gated. Unset keeps the workspace's default; a product's is_public change also sets it.",
				Validators:    []validator.String{stringvalidator.OneOf("public", "private", "gated")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"is_global": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Workspace-scoped component; it cannot be attached to a product.",
			},
		},
	}
}

func (componentResource *componentResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if request.ProviderData != nil {
		componentResource.client = request.ProviderData.(*SbomifyClient)
	}
}

func (componentResource *componentResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan componentModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	createBody := map[string]any{
		"name":           plan.Name.ValueString(),
		"component_type": plan.ComponentType.ValueString(),
		"is_global":      plan.IsGlobal.ValueBool(),
	}
	var created componentAPIResponse
	if err := componentResource.client.sendJSON(ctx, http.MethodPost, "/components", createBody, &created); err != nil {
		response.Diagnostics.AddError("Creating sbomify component failed", err.Error())
		return
	}
	plan.ID = types.StringValue(created.ID)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("id"), created.ID)...)
	componentResource.patchAndRead(ctx, &plan, &response.State, &response.Diagnostics)
}

func (componentResource *componentResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state componentModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	component, err := componentResource.fetchComponent(ctx, state.ID.ValueString())
	if isNotFound(err) {
		response.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		response.Diagnostics.AddError("Reading sbomify component failed", err.Error())
		return
	}
	copyComponentIntoModel(component, &state)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (componentResource *componentResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan componentModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	componentResource.patchAndRead(ctx, &plan, &response.State, &response.Diagnostics)
}

func (componentResource *componentResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state componentModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	err := componentResource.client.sendJSON(ctx, http.MethodDelete, "/components/"+state.ID.ValueString(), nil, nil)
	if err != nil && !isNotFound(err) {
		response.Diagnostics.AddError("Deleting sbomify component failed", err.Error())
	}
}

func (componentResource *componentResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	component, err := componentResource.fetchComponent(ctx, request.ID)
	if err != nil {
		response.Diagnostics.AddError(fmt.Sprintf("Importing sbomify component %s failed", request.ID), err.Error())
		return
	}
	var imported componentModel
	copyComponentIntoModel(component, &imported)
	response.Diagnostics.Append(response.State.Set(ctx, &imported)...)
}

func (componentResource *componentResource) fetchComponent(ctx context.Context, componentID string) (*componentAPIResponse, error) {
	var component componentAPIResponse
	err := componentResource.client.sendJSON(ctx, http.MethodGet, "/components/"+componentID, nil, &component)
	return &component, err
}

func (componentResource *componentResource) patchAndRead(ctx context.Context, plan *componentModel, state *tfsdk.State, diagnostics *diag.Diagnostics) {
	patchBody := map[string]any{
		"name":           plan.Name.ValueString(),
		"component_type": plan.ComponentType.ValueString(),
		"is_global":      plan.IsGlobal.ValueBool(),
	}
	if !plan.Visibility.IsUnknown() && !plan.Visibility.IsNull() {
		patchBody["visibility"] = plan.Visibility.ValueString()
	}
	componentPath := "/components/" + plan.ID.ValueString()
	if err := componentResource.client.sendJSON(ctx, http.MethodPatch, componentPath, patchBody, nil); err != nil {
		diagnostics.AddError("Updating sbomify component failed", err.Error())
		return
	}
	component, err := componentResource.fetchComponent(ctx, plan.ID.ValueString())
	if err != nil {
		diagnostics.AddError("Reading sbomify component failed", err.Error())
		return
	}
	copyComponentIntoModel(component, plan)
	diagnostics.Append(state.Set(ctx, plan)...)
}

func copyComponentIntoModel(component *componentAPIResponse, model *componentModel) {
	model.ID = types.StringValue(component.ID)
	model.WorkspaceID = types.StringValue(component.WorkspaceID)
	model.Name = types.StringValue(component.Name)
	model.ComponentType = types.StringValue(component.ComponentType)
	model.Visibility = types.StringValue(component.Visibility)
	model.IsGlobal = types.BoolValue(component.IsGlobal)
}
