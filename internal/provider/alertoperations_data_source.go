package provider

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/jokelyo/go-librenms"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ datasource.DataSource              = &alertOperationsDataSource{}
	_ datasource.DataSourceWithConfigure = &alertOperationsDataSource{}
)

// NewAlertOperationsDataSource is a helper function to simplify the provider implementation.
func NewAlertOperationsDataSource() datasource.DataSource {
	return &alertOperationsDataSource{}
}

type (
	// alertOperationsDataSource lists the alert operations used by alert rules.
	alertOperationsDataSource struct {
		client *librenms.Client
	}

	alertOperationsDataSourceModel struct {
		Name       types.String                 `tfsdk:"name"`
		Operations []alertOperationSummaryModel `tfsdk:"operations"`
	}

	alertOperationSummaryModel struct {
		ID                                  types.Int32   `tfsdk:"id"`
		Name                                types.String  `tfsdk:"name"`
		DefaultOperationStepDurationSeconds types.Int32   `tfsdk:"default_operation_step_duration_seconds"`
		RuleIDs                             []types.Int32 `tfsdk:"rule_ids"`
	}
)

// Metadata returns the data source type name.
func (d *alertOperationsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_alert_operations"
}

// Schema defines the schema for the data source.
func (d *alertOperationsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists LibreNMS alert operations (Alerts -> Operations in the UI), for use with `librenms_alertrule.alert_operation_id`. " +
			"LibreNMS has no API for alert operations, so they are discovered from the alert rules that use them: " +
			"an operation that is not assigned to any alert rule is not listed.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				Description: "Only return operations with this exact name.",
				Optional:    true,
			},
			"operations": schema.ListNestedAttribute{
				Description: "The alert operations, sorted by ID.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.Int32Attribute{
							Description: "The alert operation ID.",
							Computed:    true,
						},
						"name": schema.StringAttribute{
							Description: "The alert operation name.",
							Computed:    true,
						},
						"default_operation_step_duration_seconds": schema.Int32Attribute{
							Description: "The operation's default escalation step duration in seconds, if set.",
							Computed:    true,
						},
						"rule_ids": schema.ListAttribute{
							Description: "IDs of the alert rules that use this operation.",
							Computed:    true,
							ElementType: types.Int32Type,
						},
					},
				},
			},
		},
	}
}

// Configure sets the provider client for the data source.
func (d *alertOperationsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client = client
}

// Read refreshes the Terraform state with the latest data.
func (d *alertOperationsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data alertOperationsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	rulesResp, err := d.client.GetAlertRules()
	if err != nil {
		// LibreNMS returns 404 when there are no alert rules
		if !strings.Contains(err.Error(), "404") {
			resp.Diagnostics.AddError(
				"Error Reading Alert Rules",
				fmt.Sprintf("Could not read LibreNMS alert rules: %s", err),
			)
			return
		}
		rulesResp = &librenms.AlertRuleResponse{}
	}

	data.Operations = alertOperationsFromRules(rulesResp.Rules, data.Name.ValueString())

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// alertOperationsFromRules groups alert rules by their alert operation. If name is not empty,
// only operations with that name are returned.
func alertOperationsFromRules(rules []librenms.AlertRule, name string) []alertOperationSummaryModel {
	byID := map[int]*alertOperationSummaryModel{}
	for _, rule := range rules {
		if rule.AlertOperationID == nil {
			continue
		}
		id := *rule.AlertOperationID

		op, ok := byID[id]
		if !ok {
			op = &alertOperationSummaryModel{
				ID:                                  types.Int32Value(int32(id)),
				Name:                                types.StringNull(),
				DefaultOperationStepDurationSeconds: int32PointerValue(rule.DefaultOperationStepDurationSeconds),
				RuleIDs:                             []types.Int32{},
			}
			byID[id] = op
		}
		// the operation name is only returned on its segments
		if op.Name.IsNull() {
			for _, segment := range rule.Operations {
				if segment.AlertOperationID == id && segment.Name != "" {
					op.Name = types.StringValue(segment.Name)
					break
				}
			}
		}
		op.RuleIDs = append(op.RuleIDs, types.Int32Value(int32(rule.ID)))
	}

	ids := make([]int, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Ints(ids)

	ops := make([]alertOperationSummaryModel, 0, len(ids))
	for _, id := range ids {
		op := byID[id]
		if name != "" && op.Name.ValueString() != name {
			continue
		}
		ops = append(ops, *op)
	}
	return ops
}
