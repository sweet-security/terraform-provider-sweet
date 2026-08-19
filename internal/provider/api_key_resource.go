package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/sweet-security/go-sweet/sweet"
)

var _ resource.Resource = &ApiKeyResource{}
var _ resource.ResourceWithImportState = &ApiKeyResource{}

func NewApiKeyResource() resource.Resource {
	return &ApiKeyResource{}
}

type ApiKeyResource struct {
	client *sweet.ApiClient
}

type ApiKeyResourceModel struct {
	ApiKey         types.String `tfsdk:"api_key"`
	Secret         types.String `tfsdk:"secret"`
	Description    types.String `tfsdk:"description"`
	Roles          types.List   `tfsdk:"roles"`
	ExpirationDays types.Int64  `tfsdk:"expiration_days"`
	CreatedAt      types.String `tfsdk:"created_at"`
}

func (r *ApiKeyResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_key"
}

func (r *ApiKeyResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Api key",

		Attributes: map[string]schema.Attribute{
			"api_key": schema.StringAttribute{
				MarkdownDescription: "Api Key",
				Computed:            true,
				Sensitive:           true,
			},
			"secret": schema.StringAttribute{
				MarkdownDescription: "Api Secret",
				Computed:            true,
				Sensitive:           true,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Key Description",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"roles": schema.ListAttribute{
				MarkdownDescription: "Attach Roles",
				Optional:            true,
				ElementType:         types.StringType,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.RequiresReplace(),
				},
			},
			"expiration_days": schema.Int64Attribute{
				MarkdownDescription: "Rotate the key after this many days. Once the key is older than " +
					"expiration_days, the next `terraform apply` mints a fresh key (the old key is left " +
					"untouched, not deleted). Omit to disable rotation.",
				Optional: true,
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "RFC3339 timestamp of when this key was minted (drives expiration_days rotation). " +
					"Keys that predate this attribute are stamped with the time of the first apply that refreshes them.",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *ApiKeyResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*sweet.ApiClient)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *http.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.client = client
}

func (r *ApiKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ApiKeyResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	roles := make([]string, 0, len(data.Roles.Elements()))
	diag := data.Roles.ElementsAs(ctx, &roles, false)
	if diag.HasError() {
		resp.Diagnostics.AddError("Cannot convert roles", fmt.Sprintf("Cannot convert roles: %s", diag.Errors()))
		return
	}

	res, err := r.client.CreateApiKey(data.Description.ValueString(), roles)
	if err != nil {
		resp.Diagnostics.AddError("Cannot create api key", fmt.Sprintf("Cannot api key: %s", err))
		return
	}
	data.ApiKey = types.StringValue(res.ApiKey)
	data.Secret = types.StringValue(res.Secret)
	data.Description = types.StringValue(res.Description)
	data.CreatedAt = types.StringValue(time.Now().UTC().Format(time.RFC3339))
	if len(roles) > 0 {
		rolesList, diags := types.ListValueFrom(ctx, types.StringType, res.Roles)
		if diags.HasError() {
			resp.Diagnostics.AddError("Cannot read roles", fmt.Sprintf("Cannot read roles: %s", res.Roles))
		}
		data.Roles = rolesList
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ApiKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ApiKeyResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if data.CreatedAt.IsNull() || data.CreatedAt.ValueString() == "" {
		data.CreatedAt = types.StringValue(time.Now().UTC().Format(time.RFC3339))
	}

	if !data.ExpirationDays.IsNull() && data.ExpirationDays.ValueInt64() > 0 && !data.CreatedAt.IsNull() {
		created, err := time.Parse(time.RFC3339, data.CreatedAt.ValueString())
		if err == nil {
			expiry := created.AddDate(0, 0, int(data.ExpirationDays.ValueInt64()))
			if time.Now().UTC().After(expiry) {
				resp.State.RemoveResource(ctx)
				return
			}
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ApiKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data ApiKeyResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ApiKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ApiKeyResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteApiKey(data.ApiKey.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Cannot delete api key", fmt.Sprintf("Cannot delete api key: %s", err))
		return
	}
}

func (r *ApiKeyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("api_key"), req, resp)
}
