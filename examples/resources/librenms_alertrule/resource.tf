# Example: create an alert rule for down devices
resource "librenms_alertrule" "rule1" {
  name  = "Device Down (ICMP)"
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

  # Recommended: use an alert operation created in the LibreNMS UI (Alerts -> Operations).
  # The librenms_alert_operations data source can look up its ID by name.
  alert_operation_id = data.librenms_alert_operations.oncall.operations[0].id

  disabled = false
  severity = "critical"

  # defaults to all devices if devices is not defined
  # devices = [1, 2]
}

data "librenms_alert_operations" "oncall" {
  name = "On-call escalation"
}

# Example: define the rule's notifications inline. LibreNMS stores these as a new
# global alert operation each time they change.
resource "librenms_alertrule" "rule2" {
  name = "Device Down (SNMP)"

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
      }
    ],
    "valid" : true
  })

  default_operation_step_duration_seconds = 300
  operations = [
    {
      # notify transport 1 immediately, then every 5 minutes for 3 steps
      escalation_step_to = 3
      transports         = ["1"]
    },
    {
      # after 15 minutes, notify transport group 2 as well
      escalation_step_from = 4
      transports           = ["1", "g2"]
    },
    {
      operation_phase = "recovery"
      transports      = ["1", "g2"]
    },
  ]

  disabled = false
  severity = "critical"
}
