package provider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type productResource struct {
	client *SbomifyClient
}

type productModel struct {
	ID           types.String `tfsdk:"id"`
	WorkspaceID  types.String `tfsdk:"workspace_id"`
	Name         types.String `tfsdk:"name"`
	Description  types.String `tfsdk:"description"`
	IsPublic     types.Bool   `tfsdk:"is_public"`
	ComponentIDs types.Set    `tfsdk:"component_ids"`
}

type productComponentSummary struct {
	ID string `json:"id"`
}

type productAPIResponse struct {
	ID          string                    `json:"id"`
	WorkspaceID string                    `json:"workspace_id"`
	Name        string                    `json:"name"`
	Description string                    `json:"description"`
	IsPublic    bool                      `json:"is_public"`
	Components  []productComponentSummary `json:"components"`
}

func (productResource *productResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_product"
}

func (productResource *productResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "A product in the token's sbomify workspace.",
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
			"description": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(""),
			},
			"is_public": schema.BoolAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Unset keeps the workspace's default. Changing it also changes the attached components' visibility.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"component_ids": schema.SetAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: "Exact set of attached components. Unset leaves attachments unmanaged.",
			},
		},
	}
}

func (productResource *productResource) Configure(_ context.Context, request resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if request.ProviderData != nil {
		productResource.client = request.ProviderData.(*SbomifyClient)
	}
}

func (productResource *productResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan productModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	var created productAPIResponse
	createBody := map[string]any{"name": plan.Name.ValueString(), "description": plan.Description.ValueString()}
	if err := productResource.client.sendJSON(ctx, http.MethodPost, "/products", createBody, &created); err != nil {
		response.Diagnostics.AddError("Creating sbomify product failed", err.Error())
		return
	}
	// Save the id first so a failed follow-up PATCH leaves a tracked (tainted) product, not an orphan.
	plan.ID = types.StringValue(created.ID)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, path.Root("id"), created.ID)...)
	productResource.patchAndRead(ctx, &plan, &response.State, &response.Diagnostics)
}

func (productResource *productResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state productModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	product, err := productResource.fetchProduct(ctx, state.ID.ValueString())
	if isNotFound(err) {
		response.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		response.Diagnostics.AddError("Reading sbomify product failed", err.Error())
		return
	}
	response.Diagnostics.Append(copyProductIntoModel(ctx, product, &state)...)
	response.Diagnostics.Append(response.State.Set(ctx, &state)...)
}

func (productResource *productResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan productModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}
	productResource.patchAndRead(ctx, &plan, &response.State, &response.Diagnostics)
}

func (productResource *productResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state productModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	err := productResource.client.sendJSON(ctx, http.MethodDelete, "/products/"+state.ID.ValueString(), nil, nil)
	if err != nil && !isNotFound(err) {
		response.Diagnostics.AddError("Deleting sbomify product failed", err.Error())
	}
}

func (productResource *productResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	product, err := productResource.fetchProduct(ctx, request.ID)
	if err != nil {
		response.Diagnostics.AddError(fmt.Sprintf("Importing sbomify product %s failed", request.ID), err.Error())
		return
	}
	componentIDs := make([]string, 0, len(product.Components))
	for _, component := range product.Components {
		componentIDs = append(componentIDs, component.ID)
	}
	imported := productModel{ID: types.StringValue(request.ID)}
	// An imported product manages its attachments only if it has any; otherwise import would force an empty set.
	imported.ComponentIDs = types.SetNull(types.StringType)
	if len(componentIDs) > 0 {
		var diagnostics diag.Diagnostics
		imported.ComponentIDs, diagnostics = types.SetValueFrom(ctx, types.StringType, componentIDs)
		response.Diagnostics.Append(diagnostics...)
	}
	response.Diagnostics.Append(copyProductIntoModel(ctx, product, &imported)...)
	response.Diagnostics.Append(response.State.Set(ctx, &imported)...)
}

func (productResource *productResource) fetchProduct(ctx context.Context, productID string) (*productAPIResponse, error) {
	var product productAPIResponse
	err := productResource.client.sendJSON(ctx, http.MethodGet, "/products/"+productID, nil, &product)
	return &product, err
}

func (productResource *productResource) patchAndRead(ctx context.Context, plan *productModel, state *tfsdk.State, diagnostics *diag.Diagnostics) {
	patchBody := map[string]any{"name": plan.Name.ValueString(), "description": plan.Description.ValueString()}
	if !plan.IsPublic.IsUnknown() && !plan.IsPublic.IsNull() {
		patchBody["is_public"] = plan.IsPublic.ValueBool()
	}
	if !plan.ComponentIDs.IsNull() && !plan.ComponentIDs.IsUnknown() {
		componentIDs := []string{}
		diagnostics.Append(plan.ComponentIDs.ElementsAs(ctx, &componentIDs, false)...)
		patchBody["component_ids"] = componentIDs
	}
	productPath := "/products/" + plan.ID.ValueString()
	if err := productResource.client.sendJSON(ctx, http.MethodPatch, productPath, patchBody, nil); err != nil {
		diagnostics.AddError("Updating sbomify product failed", err.Error())
		return
	}
	product, err := productResource.fetchProduct(ctx, plan.ID.ValueString())
	if err != nil {
		diagnostics.AddError("Reading sbomify product failed", err.Error())
		return
	}
	diagnostics.Append(copyProductIntoModel(ctx, product, plan)...)
	diagnostics.Append(state.Set(ctx, plan)...)
}

// copyProductIntoModel refreshes the model from the API; component_ids is refreshed only while managed.
func copyProductIntoModel(ctx context.Context, product *productAPIResponse, model *productModel) diag.Diagnostics {
	model.ID = types.StringValue(product.ID)
	model.WorkspaceID = types.StringValue(product.WorkspaceID)
	model.Name = types.StringValue(product.Name)
	model.Description = types.StringValue(product.Description)
	model.IsPublic = types.BoolValue(product.IsPublic)
	if model.ComponentIDs.IsNull() {
		return nil
	}
	componentIDs := make([]string, 0, len(product.Components))
	for _, component := range product.Components {
		componentIDs = append(componentIDs, component.ID)
	}
	var diagnostics diag.Diagnostics
	model.ComponentIDs, diagnostics = types.SetValueFrom(ctx, types.StringType, componentIDs)
	return diagnostics
}
