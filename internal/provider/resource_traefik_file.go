package provider

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/feng-brasil/terraform-provider-dokploy/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &TraefikFileResource{}
	_ resource.ResourceWithImportState = &TraefikFileResource{}
)

// traefikDynamicFilePathPattern confines writes to one YAML document in the
// Traefik file-provider directory. The Dokploy API resolves the path against
// /etc/dokploy/traefik and rejects escapes; this check does the same before
// the request is sent. A single path segment also refuses traversal and
// leaves traefik.yml, acme.json, and every other existing file untouched.
var traefikDynamicFilePathPattern = regexp.MustCompile(`^/etc/dokploy/traefik/dynamic/[A-Za-z0-9][A-Za-z0-9._-]*\.ya?ml$`)

// traefikFileClearedContent replaces a managed file on destroy. Dokploy has
// no endpoint that deletes a Traefik file, and an empty middleware map makes
// the file provider drop definitions from this file only.
const traefikFileClearedContent = "http:\n  middlewares: {}\n"

func NewTraefikFileResource() resource.Resource {
	return &TraefikFileResource{}
}

type TraefikFileResource struct {
	client *client.DokployClient
}

type TraefikFileResourceModel struct {
	ID       types.String `tfsdk:"id"`
	Path     types.String `tfsdk:"path"`
	Content  types.String `tfsdk:"content"`
	ServerID types.String `tfsdk:"server_id"`
}

func (r *TraefikFileResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_traefik_file"
}

func (r *TraefikFileResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Writes one Traefik dynamic configuration file through the Dokploy API (settings.updateTraefikFile). " +
			"The file is created when it does not already exist. Traefik is not restarted; the file provider loads the change. " +
			"No other file is read or written. Set server_id to store the file on a remote Dokploy server.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Import identifier. A remote file uses server_id|path. A local file uses the absolute path.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"path": schema.StringAttribute{
				Required:    true,
				Description: "Absolute path of the dynamic file. Must be a single .yml or .yaml file inside /etc/dokploy/traefik/dynamic.",
				Validators: []validator.String{
					stringvalidator.RegexMatches(
						traefikDynamicFilePathPattern,
						"Path must be a single .yml or .yaml file inside /etc/dokploy/traefik/dynamic.",
					),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"content": schema.StringAttribute{
				Required:    true,
				Description: "Full YAML contents of the file. The Dokploy API field is traefikConfig.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"server_id": schema.StringAttribute{
				Optional:    true,
				Description: "Remote Dokploy server ID passed as serverId. Omit it to write on the Dokploy host itself.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *TraefikFileResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.DokployClient)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *client.DokployClient, got: %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *TraefikFileResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan TraefikFileResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	filePath := plan.Path.ValueString()
	content := plan.Content.ValueString()
	serverID := optionalString(plan.ServerID)
	if err := r.writeAndConfirm(filePath, content, serverID); err != nil {
		resp.Diagnostics.AddError("Error creating Traefik file", err.Error())
		return
	}

	plan.ID = types.StringValue(traefikFileResourceID(serverID, filePath))
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *TraefikFileResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state TraefikFileResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	filePath := state.Path.ValueString()
	serverID := optionalString(state.ServerID)
	remote, err := r.client.ReadTraefikFile(filePath, serverID)
	if err != nil {
		if errors.Is(err, client.ErrNotFound) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading Traefik file", err.Error())
		return
	}

	if !traefikFileContentEqual(state.Content.ValueString(), remote) {
		state.Content = types.StringValue(remote)
	}
	state.ID = types.StringValue(traefikFileResourceID(serverID, filePath))

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *TraefikFileResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan TraefikFileResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	filePath := plan.Path.ValueString()
	content := plan.Content.ValueString()
	serverID := optionalString(plan.ServerID)
	if err := r.writeAndConfirm(filePath, content, serverID); err != nil {
		resp.Diagnostics.AddError("Error updating Traefik file", err.Error())
		return
	}

	plan.ID = types.StringValue(traefikFileResourceID(serverID, filePath))
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *TraefikFileResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state TraefikFileResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	filePath := state.Path.ValueString()
	serverID := optionalString(state.ServerID)
	if err := r.client.UpdateTraefikFile(filePath, traefikFileClearedContent, serverID); err != nil {
		resp.Diagnostics.AddError("Error clearing Traefik file", err.Error())
		return
	}

	remote, err := r.client.ReadTraefikFile(filePath, serverID)
	if err != nil {
		if errors.Is(err, client.ErrNotFound) {
			return
		}
		resp.Diagnostics.AddError("Error confirming Traefik file removal", err.Error())
		return
	}
	if !traefikFileContentEqual(remote, traefikFileClearedContent) {
		resp.Diagnostics.AddError(
			"Error clearing Traefik file",
			fmt.Sprintf("Dokploy left %s in place with its previous contents. The file provider would keep serving that configuration.", filePath),
		)
	}
}

func (r *TraefikFileResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	serverID, filePath, err := parseTraefikFileImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}
	if err := validateTraefikDynamicFilePath(filePath); err != nil {
		resp.Diagnostics.AddError("Invalid import path", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), traefikFileResourceID(serverID, filePath))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("path"), filePath)...)
	if serverID != "" {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("server_id"), serverID)...)
	}
}

func (r *TraefikFileResource) writeAndConfirm(filePath, content, serverID string) error {
	if err := validateTraefikDynamicFilePath(filePath); err != nil {
		return err
	}
	if strings.TrimSpace(content) == "" {
		return errors.New("traefik file content must not be empty")
	}

	if err := r.client.UpdateTraefikFile(filePath, content, serverID); err != nil {
		return err
	}

	remote, err := r.client.ReadTraefikFile(filePath, serverID)
	if err != nil {
		return fmt.Errorf("settings.updateTraefikFile reported success for %s, but the file could not be read back: %w", filePath, err)
	}
	if !traefikFileContentEqual(remote, content) {
		return fmt.Errorf("settings.updateTraefikFile reported success for %s, but the stored file does not match the requested contents", filePath)
	}
	return nil
}

func validateTraefikDynamicFilePath(filePath string) error {
	if !traefikDynamicFilePathPattern.MatchString(filePath) {
		return fmt.Errorf("path %q must be a single .yml or .yaml file inside /etc/dokploy/traefik/dynamic", filePath)
	}
	return nil
}

func traefikFileResourceID(serverID, filePath string) string {
	if serverID == "" {
		return filePath
	}
	return serverID + "|" + filePath
}

func parseTraefikFileImportID(id string) (string, string, error) {
	serverID, filePath, found := strings.Cut(id, "|")
	if !found {
		return "", id, nil
	}
	if serverID == "" || filePath == "" {
		return "", "", fmt.Errorf("import ID %q must be an absolute path or server_id|absolute_path", id)
	}
	return serverID, filePath, nil
}

func traefikFileContentEqual(left, right string) bool {
	return normalizeTraefikFileContent(left) == normalizeTraefikFileContent(right)
}

func normalizeTraefikFileContent(content string) string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	return strings.TrimRight(content, "\n")
}

func optionalString(value types.String) string {
	if value.IsNull() || value.IsUnknown() {
		return ""
	}
	return value.ValueString()
}
