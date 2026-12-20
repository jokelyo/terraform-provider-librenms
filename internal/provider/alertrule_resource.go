package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"

	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"

	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32planmodifier"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/hashicorp/terraform-plugin-framework/path"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"

	"github.com/jokelyo/go-librenms"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                = &alertRuleResource{}
	_ resource.ResourceWithConfigure   = &alertRuleResource{}
	_ resource.ResourceWithImportState = &alertRuleResource{}
	_ resource.ResourceWithModifyPlan  = &alertRuleResource{}
)

// NewAlertRuleResource is a helper function to simplify the provider implementation.
func NewAlertRuleResource() resource.Resource {
	return &alertRuleResource{}
}

type (
	// alertRuleResource is the resource implementation.
	alertRuleResource struct {
		client *librenms.Client
	}

	// alertRuleModel maps resource schema data to a Go type.
	alertRuleModel struct {
		ID                                  types.Int32          `tfsdk:"id"`
		AlertOperationID                    types.Int32          `tfsdk:"alert_operation_id"`
		DefaultOperationStepDurationSeconds types.Int32          `tfsdk:"default_operation_step_duration_seconds"`
		Operations                          types.List           `tfsdk:"operations"`
		Builder                             jsontypes.Normalized `tfsdk:"builder"`
		Delay                               types.String         `tfsdk:"delay"`
		Devices                             types.Set            `tfsdk:"devices"`
		Disabled                            types.Bool           `tfsdk:"disabled"`
		Extra                               jsontypes.Normalized `tfsdk:"extra"`
		Groups                              types.Set            `tfsdk:"groups"`
		Interval                            types.String         `tfsdk:"interval"`
		Locations                           types.Set            `tfsdk:"locations"`
		MaxAlerts                           types.Int32          `tfsdk:"max_alerts"` // `count` is a reserved root attribute
		Mute                                types.Bool           `tfsdk:"mute"`
		Name                                types.String         `tfsdk:"name"`
		Notes                               types.String         `tfsdk:"notes"`
		ProcedureURL                        types.String         `tfsdk:"procedure_url"`
		Query                               types.String         `tfsdk:"query"`
		Severity                            types.String         `tfsdk:"severity"`
	}

	// alertRuleOperationModel maps a single alert rule operation (escalation segment).
	alertRuleOperationModel struct {
		OperationPhase      types.String `tfsdk:"operation_phase"`
		EscalationStepFrom  types.Int32  `tfsdk:"escalation_step_from"`
		EscalationStepTo    types.Int32  `tfsdk:"escalation_step_to"`
		StartInSeconds      types.Int32  `tfsdk:"start_in_seconds"`
		StepDurationSeconds types.Int32  `tfsdk:"step_duration_seconds"`
		Transports          types.Set    `tfsdk:"transports"`
	}
)

// alertRuleOperationAttrTypes are the object attribute types of an operations element.
var alertRuleOperationAttrTypes = map[string]attr.Type{
	"operation_phase":       types.StringType,
	"escalation_step_from":  types.Int32Type,
	"escalation_step_to":    types.Int32Type,
	"start_in_seconds":      types.Int32Type,
	"step_duration_seconds": types.Int32Type,
	"transports":            types.SetType{ElemType: types.StringType},
}

const legacyTimingDeprecation = "LibreNMS 26.x replaced rule timing with alert operations. " +
	"LibreNMS converts this into a new operation that notifies the default alert transports, and rejects it if there are none. " +
	"Use `alert_operation_id` or `operations` instead."

// Metadata returns the resource type name.
func (r *alertRuleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_alertrule"
}

// Schema defines the schema for the resource.
func (r *alertRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"id": schema.Int32Attribute{
				Computed:    true,
				Description: "The unique numeric identifier of the LibreNMS alert rule.",
				PlanModifiers: []planmodifier.Int32{
					int32planmodifier.UseStateForUnknown(),
				},
			},
			"alert_operation_id": schema.Int32Attribute{
				Description: "The ID of a global alert operation (Alerts -> Operations in the LibreNMS UI) that controls who is notified and when. " +
					"This is the recommended way to configure notifications. Computed when `operations` or the deprecated timing attributes are used. " +
					"If neither this nor `operations` is set, the rule does not send notifications.",
				Optional: true,
				Computed: true,
				Validators: []validator.Int32{
					int32validator.AtLeast(1),
					int32validator.ConflictsWith(path.MatchRoot("operations")),
				},
			},
			"default_operation_step_duration_seconds": schema.Int32Attribute{
				Description: "Default escalation step duration in seconds, used by operations whose `step_duration_seconds` is 0. " +
					"This is stored on the alert operation, so with `alert_operation_id` it changes that shared operation.",
				Optional: true,
				Validators: []validator.Int32{
					int32validator.AtLeast(0),
				},
			},
			"operations": schema.ListNestedAttribute{
				Description: "Inline notification operations for this rule. LibreNMS stores these as a new global alert operation named `<rule name> — API` " +
					"every time they change, and does not delete the previous one. Prefer `alert_operation_id` where possible.",
				Optional: true,
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
				},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"operation_phase": schema.StringAttribute{
							Description: "When this operation runs [`problem`, `recovery`, `update`]. Defaults to `problem`.",
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString("problem"),
							Validators: []validator.String{
								stringvalidator.OneOf("problem", "recovery", "update"),
							},
						},
						"escalation_step_from": schema.Int32Attribute{
							Description: "The first escalation step this operation applies to. Defaults to 1.",
							Optional:    true,
							Computed:    true,
							Default:     int32default.StaticInt32(1),
							Validators: []validator.Int32{
								int32validator.AtLeast(1),
							},
						},
						"escalation_step_to": schema.Int32Attribute{
							Description: "The last escalation step this operation applies to. If not set, it applies to every following step.",
							Optional:    true,
							Validators: []validator.Int32{
								int32validator.AtLeast(1),
							},
						},
						"start_in_seconds": schema.Int32Attribute{
							Description: "Seconds to wait before the first notification. Defaults to 0.",
							Optional:    true,
							Computed:    true,
							Default:     int32default.StaticInt32(0),
							Validators: []validator.Int32{
								int32validator.AtLeast(0),
							},
						},
						"step_duration_seconds": schema.Int32Attribute{
							Description: "Seconds between escalation steps. 0 uses `default_operation_step_duration_seconds` or the global default. Defaults to 0.",
							Optional:    true,
							Computed:    true,
							Default:     int32default.StaticInt32(0),
							Validators: []validator.Int32{
								int32validator.AtLeast(0),
							},
						},
						"transports": schema.SetAttribute{
							Description: "Alert transport IDs to notify, e.g. `\"1\"`, or transport group IDs prefixed with `g`, e.g. `\"g2\"`.",
							Required:    true,
							ElementType: types.StringType,
							Validators: []validator.Set{
								setvalidator.SizeAtLeast(1),
							},
						},
					},
				},
			},
			"builder": schema.StringAttribute{
				Description: "The alert rule builder field defines the rule logic in serialized JSON format.",
				Required:    true,
				CustomType:  jsontypes.NormalizedType{},
			},
			"delay": schema.StringAttribute{
				Description:        "The delay before the alert rule is triggered, in a format like `5m` or `1h`.",
				Optional:           true,
				DeprecationMessage: legacyTimingDeprecation,
			},
			"devices": schema.SetAttribute{
				Description: "The set of device IDs attached to the alert rule. If not set, the rule applies to all devices.",
				Optional:    true,
				ElementType: types.Int32Type,
			},
			"disabled": schema.BoolAttribute{
				Description: "Whether the alert rule is disabled.",
				Required:    true,
			},
			"extra": schema.StringAttribute{
				Description: "Extra information stored in serialized JSON format. This is set by LibreNMS.",
				Computed:    true,
				CustomType:  jsontypes.NormalizedType{},
			},
			"groups": schema.SetAttribute{
				Description: "The set of group IDs attached to the alert rule. This can be defined alongside `devices` and `locations`.",
				Optional:    true,
				ElementType: types.Int32Type,
			},
			"interval": schema.StringAttribute{
				Description:        "The interval at which the alert rule is checked, in a format like `5m` or `1h`.",
				Optional:           true,
				DeprecationMessage: legacyTimingDeprecation,
			},
			"locations": schema.SetAttribute{
				Description: "The set of location IDs attached to the alert rule. This can be defined alongside `devices` and `groups`.",
				Optional:    true,
				ElementType: types.Int32Type,
			},
			"max_alerts": schema.Int32Attribute{
				Description:        "The number of times the alert rule will send an alert.",
				Optional:           true,
				DeprecationMessage: legacyTimingDeprecation,
				Validators: []validator.Int32{
					int32validator.AtLeast(0),
				},
			},
			"mute": schema.BoolAttribute{
				Description:        "Whether the alert rule is muted. Muted rules do not trigger alerts.",
				Optional:           true,
				DeprecationMessage: legacyTimingDeprecation,
			},
			"name": schema.StringAttribute{
				Description: "The alert rule name.",
				Required:    true,
			},
			"notes": schema.StringAttribute{
				Description: "The alert rule notes.",
				Optional:    true,
			},
			"procedure_url": schema.StringAttribute{
				Description: "A procedure URL (runbook) related to the alert.",
				Optional:    true,
			},
			"query": schema.StringAttribute{
				Description: "The SQL query rendered from the builder rules. This is set by LibreNMS.",
				Computed:    true,
			},
			"severity": schema.StringAttribute{
				Description: "The severity of the alert rule [`ok`, `warning`, `critical`].",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("ok", "warning", "critical"),
				},
			},
		},
	}
}

func (r *alertRuleResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data alertRuleModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// verify the builder is valid JSON
	var generic map[string]interface{}
	err := json.Unmarshal([]byte(data.Builder.ValueString()), &generic)
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("builder"),
			"Invalid Builder Value",
			"The builder field must be a valid JSON string representing the alert rule logic. Unmarshal Error: "+err.Error(),
		)
		return
	}
}

// Configure sets the provider client for the resource.
func (r *alertRuleResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*librenms.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *librenms.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = client
}

// Create creates the resource and sets the initial Terraform state.
func (r *alertRuleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	// Retrieve values from plan
	var plan alertRuleModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create the alert rule using the LibreNMS client.
	payload := &librenms.AlertRuleCreateRequest{
		Builder:      librenms.JSONString(plan.Builder.ValueString()),
		Disabled:     librenms.Bool(plan.Disabled.ValueBool()),
		Name:         plan.Name.ValueString(),
		Notes:        plan.Notes.ValueString(),
		ProcedureURL: plan.ProcedureURL.ValueString(),
		Severity:     plan.Severity.ValueString(),
	}
	setLegacyTiming(plan, payload)

	if !plan.AlertOperationID.IsNull() && !plan.AlertOperationID.IsUnknown() {
		id := int(plan.AlertOperationID.ValueInt32())
		payload.AlertOperationID = &id
	}
	if !plan.DefaultOperationStepDurationSeconds.IsNull() {
		payload.DefaultOperationStepDuration = strconv.Itoa(int(plan.DefaultOperationStepDurationSeconds.ValueInt32()))
	}
	if !plan.Operations.IsNull() {
		payload.Operations, diags = operationsToRequest(ctx, plan.Operations)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	diags = plan.Devices.ElementsAs(ctx, &payload.Devices, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = plan.Groups.ElementsAs(ctx, &payload.Groups, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = plan.Locations.ElementsAs(ctx, &payload.Locations, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.CreateAlertRule(payload)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Alert Rule",
			fmt.Sprintf("Could not create alert rule: %s", err),
		)
		return
	}

	// have to get all the alert rules, so we can match by name to get computed values
	rulesResp, err := r.client.GetAlertRules()
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Getting Alert Rules",
			fmt.Sprintf("Could not get alert rules after creation: %s", err),
		)
		return
	}

	// Find the created alert rule by name
	var createdRule *librenms.AlertRule
	for _, rule := range rulesResp.Rules {
		if rule.Name == payload.Name {
			createdRule = &rule
			break
		}
	}
	if createdRule == nil {
		resp.Diagnostics.AddError(
			"Error Finding Created Alert Rule",
			fmt.Sprintf("Could not find the created alert rule with name %s in the response: %s", payload.Name, err),
		)
		return
	}

	// Map response body to schema and populate Computed attribute values
	plan.ID = types.Int32Value(int32(createdRule.ID))
	plan.Extra = jsontypes.NewNormalizedValue(string(createdRule.Extra))
	plan.Query = types.StringValue(createdRule.Query)
	resp.Diagnostics.Append(setOperationsFromAPI(ctx, createdRule, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Set state to fully populated data
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Read refreshes the Terraform state with the latest data.
func (r *alertRuleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	// Get current state
	var state alertRuleModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Get refreshed value from LibreNMS API
	alertResp, err := r.client.GetAlertRule(int(state.ID.ValueInt32()))
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Alert Rules",
			fmt.Sprintf("Could not read LibreNMS alert rule ID %d: %s", state.ID.ValueInt32(), err.Error()),
		)
		return
	}

	if alertResp == nil {
		resp.Diagnostics.AddError(
			"Error Reading Alert Rules",
			"Received nil response when creating alert rule. Please check the LibreNMS API.",
		)
		return
	}

	if len(alertResp.Rules) != 1 {
		resp.Diagnostics.AddError(
			"Unexpected Alert Rule Get Response",
			fmt.Sprintf("Expected one alert rule to be retrieved, got %d alert rules. Please check the LibreNMS API.", len(alertResp.Rules)),
		)
		return
	}

	// Overwrite items with refreshed state
	alertRule := alertResp.Rules[0]
	state.ID = types.Int32Value(int32(alertRule.ID))
	state.Builder = jsontypes.NewNormalizedValue(string(alertRule.Builder))
	state.Disabled = types.BoolValue(bool(alertRule.Disabled))
	state.Extra = jsontypes.NewNormalizedValue(string(alertRule.Extra))
	state.Name = types.StringValue(alertRule.Name)
	state.Query = types.StringValue(alertRule.Query)
	state.Severity = types.StringValue(alertRule.Severity)

	resp.Diagnostics.Append(setOperationsFromAPI(ctx, &alertRule, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// count, delay, interval, mute are all stored in extra as serialized JSON.
	// The delay and interval are represented in seconds, even though their input is in a format like `5m` or `1h`.
	// I've also seen inconsistent responses from the API where not all fields are returned in extra.
	//
	// So, these fields will not be updated in Read(). This will cause apply changes after an initial import, but
	// it shouldn't cause errors on apply.

	// check possibly null fields
	// LibreNMS 26.x stores missing notes as an empty string
	if alertRule.Notes != nil && *alertRule.Notes != "" {
		state.Notes = types.StringValue(*alertRule.Notes)
	} else {
		state.Notes = types.StringNull()
	}

	if alertRule.ProcedureURL != nil {
		state.ProcedureURL = types.StringValue(*alertRule.ProcedureURL)
	} else {
		state.ProcedureURL = types.StringNull()
	}

	// Populate Devices list
	if len(alertRule.Devices) > 0 {
		var devicesDiags diag.Diagnostics
		state.Devices, devicesDiags = types.SetValueFrom(ctx, types.Int32Type, alertRule.Devices)
		resp.Diagnostics.Append(devicesDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		state.Devices = types.SetNull(types.Int32Type)
	}

	// Populate Groups list
	if len(alertRule.Groups) > 0 {
		var groupsDiags diag.Diagnostics
		state.Groups, groupsDiags = types.SetValueFrom(ctx, types.Int32Type, alertRule.Groups)
		resp.Diagnostics.Append(groupsDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		state.Groups = types.SetNull(types.Int32Type)
	}

	// Populate Locations list
	if len(alertRule.Locations) > 0 {
		var locationsDiags diag.Diagnostics
		state.Locations, locationsDiags = types.SetValueFrom(ctx, types.Int32Type, alertRule.Locations)
		resp.Diagnostics.Append(locationsDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
	} else {
		state.Locations = types.SetNull(types.Int32Type)
	}

	// Set refreshed state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *alertRuleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// Retrieve values from plan, state and config
	var plan, state, config alertRuleModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Update the alert rule using the LibreNMS client.
	payload := &librenms.AlertRuleUpdateRequest{
		ID: int(plan.ID.ValueInt32()),
		AlertRuleCreateRequest: librenms.AlertRuleCreateRequest{
			Builder:      librenms.JSONString(plan.Builder.ValueString()),
			Disabled:     librenms.Bool(plan.Disabled.ValueBool()),
			Name:         plan.Name.ValueString(),
			Notes:        plan.Notes.ValueString(),
			ProcedureURL: plan.ProcedureURL.ValueString(),
			Severity:     plan.Severity.ValueString(),
		},
	}

	// Only send notification settings that changed: LibreNMS creates a new alert
	// operation every time inline operations or the legacy timing fields are sent.
	switch {
	case !config.AlertOperationID.IsNull():
		if !plan.AlertOperationID.Equal(state.AlertOperationID) {
			id := int(plan.AlertOperationID.ValueInt32())
			payload.AlertOperationID = &id
		}
	case !plan.Operations.IsNull():
		if !plan.Operations.Equal(state.Operations) {
			payload.Operations, diags = operationsToRequest(ctx, plan.Operations)
			resp.Diagnostics.Append(diags...)
			if resp.Diagnostics.HasError() {
				return
			}
		}
	case legacyTimingConfigured(config):
		if legacyTimingChanged(plan, state) {
			setLegacyTiming(plan, &payload.AlertRuleCreateRequest)
		}
	case !state.AlertOperationID.IsNull():
		// notifications removed from the config: detach the rule's operation
		payload.Operations = []librenms.AlertRuleOperationRequest{}
	}

	if !plan.DefaultOperationStepDurationSeconds.IsNull() {
		payload.DefaultOperationStepDuration = strconv.Itoa(int(plan.DefaultOperationStepDurationSeconds.ValueInt32()))
	}

	diags = plan.Devices.ElementsAs(ctx, &payload.Devices, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = plan.Groups.ElementsAs(ctx, &payload.Groups, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = plan.Locations.ElementsAs(ctx, &payload.Locations, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.UpdateAlertRule(payload)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Alert Rule",
			fmt.Sprintf("Could not update alert rule: %s", err),
		)
		return
	}

	// have to get all the alert rules, so we can match by name to get computed values
	ruleResp, err := r.client.GetAlertRule(payload.ID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Getting Alert Rule",
			fmt.Sprintf("Could not get alert rule after creation: %s", err),
		)
		return
	}

	if ruleResp == nil {
		resp.Diagnostics.AddError(
			"Error Reading Alert Rule",
			"Received nil response when getting alert rule. Please check the LibreNMS API.",
		)
		return
	}

	if len(ruleResp.Rules) != 1 {
		resp.Diagnostics.AddError(
			"Unexpected Alert Rule Get Response",
			fmt.Sprintf("Expected one alert rule to be retrieved, got %d alert rules. Please check the LibreNMS API.", len(ruleResp.Rules)),
		)
		return
	}

	// Map response body to schema and populate updated attribute values
	alertRule := ruleResp.Rules[0]
	plan.Extra = jsontypes.NewNormalizedValue(string(alertRule.Extra))
	plan.Query = types.StringValue(alertRule.Query)
	resp.Diagnostics.Append(setOperationsFromAPI(ctx, &alertRule, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *alertRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state alertRuleModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Delete existing group
	_, err := r.client.DeleteAlertRule(int(state.ID.ValueInt32()))
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Deleting LibreNMS Alert Rule",
			"Could not delete alert rule, unexpected error: "+err.Error(),
		)
		return
	}
}

func (r *alertRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.ParseInt(req.ID, 10, 32)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Parsing ID for Import",
			fmt.Sprintf("Expected a numeric ID for import, but got %q: %s", req.ID, err.Error()),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.Int32Value(int32(id)))...)
}

// ModifyPlan sets the planned alert_operation_id. It is only known ahead of time when configured
// directly; inline operations and the deprecated timing attributes create a new operation when they change.
func (r *alertRuleResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return // destroy
	}

	var config, plan alertRuleModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !config.AlertOperationID.IsNull() {
		return
	}

	usesOperations := !config.Operations.IsNull()
	usesLegacy := legacyTimingConfigured(config)
	if !usesOperations && !usesLegacy {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("alert_operation_id"), types.Int32Null())...)
		return
	}

	if req.State.Raw.IsNull() {
		return // create: leave unknown
	}

	var state alertRuleModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	changed := (usesOperations && !plan.Operations.Equal(state.Operations)) ||
		(usesLegacy && legacyTimingChanged(plan, state))
	if changed {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("alert_operation_id"), types.Int32Unknown())...)
	} else {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("alert_operation_id"), state.AlertOperationID)...)
	}
}

// legacyTimingConfigured reports whether any deprecated timing attribute is set.
func legacyTimingConfigured(m alertRuleModel) bool {
	return !m.Delay.IsNull() || !m.Interval.IsNull() || !m.MaxAlerts.IsNull() || !m.Mute.IsNull()
}

// legacyTimingChanged reports whether any deprecated timing attribute differs between plan and state.
func legacyTimingChanged(plan, state alertRuleModel) bool {
	return !plan.Delay.Equal(state.Delay) || !plan.Interval.Equal(state.Interval) ||
		!plan.MaxAlerts.Equal(state.MaxAlerts) || !plan.Mute.Equal(state.Mute)
}

// setLegacyTiming copies the deprecated timing attributes into the request payload.
// The provider still supports these (deprecated) attributes, so the deprecated
// go-librenms fields are used intentionally.
func setLegacyTiming(m alertRuleModel, payload *librenms.AlertRuleCreateRequest) {
	payload.Count = int(m.MaxAlerts.ValueInt32()) //nolint:staticcheck // deprecated attribute still supported
	payload.Delay = m.Delay.ValueString()         //nolint:staticcheck // deprecated attribute still supported
	payload.Interval = m.Interval.ValueString()   //nolint:staticcheck // deprecated attribute still supported
	payload.Mute = m.Mute.ValueBool()             //nolint:staticcheck // deprecated attribute still supported
}

// operationsToRequest converts the operations attribute into API request operations.
func operationsToRequest(ctx context.Context, list types.List) ([]librenms.AlertRuleOperationRequest, diag.Diagnostics) {
	var models []alertRuleOperationModel
	diags := list.ElementsAs(ctx, &models, false)
	if diags.HasError() {
		return nil, diags
	}

	ops := make([]librenms.AlertRuleOperationRequest, 0, len(models))
	for i, m := range models {
		position := i
		op := librenms.AlertRuleOperationRequest{
			OperationPhase:      m.OperationPhase.ValueString(),
			EscalationStepFrom:  int(m.EscalationStepFrom.ValueInt32()),
			Position:            &position,
			StartInSeconds:      int(m.StartInSeconds.ValueInt32()),
			StepDurationSeconds: int(m.StepDurationSeconds.ValueInt32()),
		}
		if !m.EscalationStepTo.IsNull() {
			to := int(m.EscalationStepTo.ValueInt32())
			op.EscalationStepTo = &to
		}
		diags.Append(m.Transports.ElementsAs(ctx, &op.Transports, false)...)
		ops = append(ops, op)
	}
	return ops, diags
}

// operationsFromAPI converts API rule operations into the operations attribute value.
func operationsFromAPI(ctx context.Context, ops []librenms.AlertRuleOperation) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	elemType := types.ObjectType{AttrTypes: alertRuleOperationAttrTypes}

	models := make([]alertRuleOperationModel, 0, len(ops))
	for _, op := range ops {
		transports := make([]string, 0, len(op.Transports))
		for _, t := range op.Transports {
			transports = append(transports, t.ID)
		}
		set, d := types.SetValueFrom(ctx, types.StringType, transports)
		diags.Append(d...)

		m := alertRuleOperationModel{
			OperationPhase:      types.StringValue(op.OperationPhase),
			EscalationStepFrom:  types.Int32Value(int32(op.EscalationStepFrom)),
			EscalationStepTo:    types.Int32Null(),
			StartInSeconds:      types.Int32Value(int32(op.StartInSeconds)),
			StepDurationSeconds: types.Int32Value(int32(op.StepDurationSeconds)),
			Transports:          set,
		}
		if op.EscalationStepTo != nil {
			m.EscalationStepTo = types.Int32Value(int32(*op.EscalationStepTo))
		}
		models = append(models, m)
	}

	list, d := types.ListValueFrom(ctx, elemType, models)
	diags.Append(d...)
	return list, diags
}

// setOperationsFromAPI refreshes the operation attributes of the model from an API alert rule.
// Operations and the default step duration are only refreshed when they are managed (non-null).
func setOperationsFromAPI(ctx context.Context, rule *librenms.AlertRule, m *alertRuleModel) diag.Diagnostics {
	var diags diag.Diagnostics

	m.AlertOperationID = int32PointerValue(rule.AlertOperationID)

	if !m.Operations.IsNull() {
		var d diag.Diagnostics
		m.Operations, d = operationsFromAPI(ctx, rule.Operations)
		diags.Append(d...)
	}

	if !m.DefaultOperationStepDurationSeconds.IsNull() {
		m.DefaultOperationStepDurationSeconds = int32PointerValue(rule.DefaultOperationStepDurationSeconds)
	}
	return diags
}

// int32PointerValue converts a nullable int into a types.Int32.
func int32PointerValue(v *int) types.Int32 {
	if v == nil {
		return types.Int32Null()
	}
	return types.Int32Value(int32(*v))
}
