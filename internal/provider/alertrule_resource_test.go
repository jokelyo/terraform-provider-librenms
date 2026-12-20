package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const alertRuleSetupConfig = `
resource "librenms_device" "test_device1" {
  hostname  = "192.168.5.5"
  force_add = true

  snmp_v2c = {
    community = "public"
  }
}
resource "librenms_device" "test_device2" {
  hostname  = "192.168.5.6"
  force_add = true

  snmp_v2c = {
    community = "public"
  }
}

resource "librenms_devicegroup" "test1" {
  name = "test group static"
  type = "static"

  # Add out of order to verify it doesn't affect plan
  devices = [
    librenms_device.test_device2.id,
	librenms_device.test_device1.id,
  ]
}
resource "librenms_devicegroup" "test2" {
  name = "test group static 2"
  type = "static"

  # Add out of order to verify it doesn't affect plan
  devices = [
    librenms_device.test_device2.id,
	librenms_device.test_device1.id,
  ]
}

resource "librenms_location" "test_location" {
  name = "test location"

  fixed_coordinates = true
  latitude = -45.0862462
  longitude = 37.4220648
}
resource "librenms_location" "test_location2" {
  name = "test location 2"

  fixed_coordinates = true
  latitude = -35.0862462
  longitude = 47.4220648
}
`

func TestAccAlertRuleGroupResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: providerConfig + alertRuleSetupConfig + `
resource "librenms_alertrule" "testrule" {
  name  = "Test Rule (ICMP)"
  notes = "Alert when a device is down and the reason is ICMP"

  builder = jsonencode({
    "condition" : "AND",
    "rules" : [
      {
        "id" : "macros.device_down",
        "field" : "macros.device_down",
        "type" : "integer",
        "input" : "radio",
        "operator" : "equal",
        "value" : "1"
      },
      {
        "id" : "devices.status_reason",
        "field" : "devices.status_reason",
        "type" : "string",
        "input" : "text",
        "operator" : "equal",
        "value" : "icmp"
      }
    ],
    "valid" : true
  })

  delay      = "11m"
  interval   = "5m"
  max_alerts = 1

  disabled = false
  severity = "critical"
}

resource "librenms_alertrule" "testrule2" {
  name  = "Test Rule (ICMP) Device Set"
  notes = "Alert when a device is down and the reason is ICMP"

  builder = jsonencode({
    "condition" : "AND",
    "rules" : [
      {
        "id" : "macros.device_down",
        "field" : "macros.device_down",
        "type" : "integer",
        "input" : "radio",
        "operator" : "equal",
        "value" : "1"
      },
      {
        "id" : "devices.status_reason",
        "field" : "devices.status_reason",
        "type" : "string",
        "input" : "text",
        "operator" : "equal",
        "value" : "icmp"
      }
    ],
    "valid" : true
  })

  default_operation_step_duration_seconds = 600
  operations = [
    {
      escalation_step_to = 3
      start_in_seconds   = 60
      transports         = ["1"]
    },
    {
      operation_phase = "recovery"
      transports      = ["1"]
    },
  ]

  disabled = false
  severity = "critical"

  devices = [
    librenms_device.test_device2.id,
    librenms_device.test_device1.id
  ]
}

resource "librenms_alertrule" "testrule3" {
  name  = "Test Rule (ICMP) Group/Location Set"
  notes = "Alert when a device is down and the reason is ICMP"

  builder = jsonencode({
    "condition" : "AND",
    "rules" : [
      {
        "id" : "macros.device_down",
        "field" : "macros.device_down",
        "type" : "integer",
        "input" : "radio",
        "operator" : "equal",
        "value" : "1"
      },
      {
        "id" : "devices.status_reason",
        "field" : "devices.status_reason",
        "type" : "string",
        "input" : "text",
        "operator" : "equal",
        "value" : "icmp"
      }
    ],
    "valid" : true
  })

  alert_operation_id = librenms_alertrule.testrule2.alert_operation_id

  disabled = false
  severity = "critical"

  groups = [
	librenms_devicegroup.test2.id,
	librenms_devicegroup.test1.id
  ]

  locations = [
    librenms_location.test_location.id,
	librenms_location.test_location2.id
  ]
}

data "librenms_alert_operations" "test" {
  name       = "Test Rule (ICMP) Device Set — API"
  depends_on = [librenms_alertrule.testrule2, librenms_alertrule.testrule3]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("librenms_alertrule.testrule", "name", "Test Rule (ICMP)"),
					resource.TestCheckResourceAttr("librenms_alertrule.testrule", "severity", "critical"),
					// Verify dynamic values have any value set in the state.
					resource.TestCheckResourceAttrSet("librenms_alertrule.testrule", "id"),
					resource.TestCheckResourceAttrSet("librenms_alertrule.testrule", "query"),
					resource.TestCheckResourceAttrSet("librenms_alertrule.testrule2", "id"),
					resource.TestCheckResourceAttrSet("librenms_alertrule.testrule2", "query"),
					resource.TestCheckResourceAttrSet("librenms_alertrule.testrule3", "id"),
					resource.TestCheckResourceAttrSet("librenms_alertrule.testrule3", "query"),
					// legacy timing attributes create an operation using the default transport
					resource.TestCheckResourceAttrSet("librenms_alertrule.testrule", "alert_operation_id"),
					// inline operations
					resource.TestCheckResourceAttrSet("librenms_alertrule.testrule2", "alert_operation_id"),
					resource.TestCheckResourceAttr("librenms_alertrule.testrule2", "default_operation_step_duration_seconds", "600"),
					resource.TestCheckResourceAttr("librenms_alertrule.testrule2", "operations.#", "2"),
					resource.TestCheckResourceAttr("librenms_alertrule.testrule2", "operations.0.operation_phase", "problem"),
					resource.TestCheckResourceAttr("librenms_alertrule.testrule2", "operations.0.escalation_step_from", "1"),
					resource.TestCheckResourceAttr("librenms_alertrule.testrule2", "operations.0.escalation_step_to", "3"),
					resource.TestCheckResourceAttr("librenms_alertrule.testrule2", "operations.0.start_in_seconds", "60"),
					resource.TestCheckTypeSetElemAttr("librenms_alertrule.testrule2", "operations.0.transports.*", "1"),
					resource.TestCheckResourceAttr("librenms_alertrule.testrule2", "operations.1.operation_phase", "recovery"),
					resource.TestCheckNoResourceAttr("librenms_alertrule.testrule2", "operations.1.escalation_step_to"),
					// alert operations data source
					resource.TestCheckResourceAttr("data.librenms_alert_operations.test", "operations.#", "1"),
					resource.TestCheckResourceAttrPair("data.librenms_alert_operations.test", "operations.0.id", "librenms_alertrule.testrule2", "alert_operation_id"),
					resource.TestCheckResourceAttr("data.librenms_alert_operations.test", "operations.0.default_operation_step_duration_seconds", "600"),
					resource.TestCheckResourceAttr("data.librenms_alert_operations.test", "operations.0.rule_ids.#", "2"),
					// existing operation by ID
					resource.TestCheckResourceAttrPair("librenms_alertrule.testrule3", "alert_operation_id", "librenms_alertrule.testrule2", "alert_operation_id"),
				),
			},
			// ImportState testing
			{
				ResourceName:      "librenms_alertrule.testrule",
				ImportState:       true,
				ImportStateVerify: true,
				// These values are stored in the `extra` field in LibreNMS API after the create operation.
				ImportStateVerifyIgnore: []string{"delay", "interval", "max_alerts", "mute"},
			},
			{
				ResourceName:      "librenms_alertrule.testrule3",
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Update and Read testing
			{
				Config: providerConfig + alertRuleSetupConfig + `
resource "librenms_alertrule" "testrule" {
  name  = "Test Rule (ICMP)"
  notes = "Alert when a device is down and the reason is ICMP"

  builder = jsonencode({
    "condition" : "AND",
    "rules" : [
      {
        "id" : "macros.device_down",
        "field" : "macros.device_down",
        "type" : "integer",
        "input" : "radio",
        "operator" : "equal",
        "value" : "1"
      },
      {
        "id" : "devices.status_reason",
        "field" : "devices.status_reason",
        "type" : "string",
        "input" : "text",
        "operator" : "equal",
        "value" : "icmp"
      }
    ],
    "valid" : true
  })

  delay      = "11m"
  interval   = "5m"
  max_alerts = 3

  disabled = false
  severity = "critical"
}

resource "librenms_alertrule" "testrule2" {
  name  = "Test Rule (ICMP) Device Set"
  notes = "Alert when a device is down and the reason is ICMP"

  builder = jsonencode({
    "condition" : "AND",
    "rules" : [
      {
        "id" : "macros.device_down",
        "field" : "macros.device_down",
        "type" : "integer",
        "input" : "radio",
        "operator" : "equal",
        "value" : "1"
      },
      {
        "id" : "devices.status_reason",
        "field" : "devices.status_reason",
        "type" : "string",
        "input" : "text",
        "operator" : "equal",
        "value" : "icmp"
      }
    ],
    "valid" : true
  })


  disabled = false
  severity = "critical"
}

resource "librenms_alertrule" "testrule3" {
  name  = "Test Rule (ICMP) Location Set"

  builder = jsonencode({
    "condition" : "AND",
    "rules" : [
      {
        "id" : "macros.device_down",
        "field" : "macros.device_down",
        "type" : "integer",
        "input" : "radio",
        "operator" : "equal",
        "value" : "1"
      },
      {
        "id" : "devices.status_reason",
        "field" : "devices.status_reason",
        "type" : "string",
        "input" : "text",
        "operator" : "equal",
        "value" : "icmp"
      }
    ],
    "valid" : true
  })

  alert_operation_id = librenms_alertrule.testrule.alert_operation_id

  disabled = false
  severity = "warning"

  groups = [
	librenms_devicegroup.test2.id,
	librenms_devicegroup.test1.id
  ]

  locations = [
    librenms_location.test_location.id,
	librenms_location.test_location2.id
  ]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					// Verify testrule updated
					resource.TestCheckResourceAttr("librenms_alertrule.testrule", "max_alerts", "3"),
					// Verify testrule2 updated
					resource.TestCheckResourceAttr("librenms_alertrule.testrule2", "devices.#", "0"),
					resource.TestCheckNoResourceAttr("librenms_alertrule.testrule2", "alert_operation_id"),
					resource.TestCheckNoResourceAttr("librenms_alertrule.testrule2", "operations"),
					resource.TestCheckResourceAttrPair("librenms_alertrule.testrule3", "alert_operation_id", "librenms_alertrule.testrule", "alert_operation_id"),
					// Verify testrule3 updated
					resource.TestCheckResourceAttr("librenms_alertrule.testrule3", "severity", "warning"),
				),
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}
