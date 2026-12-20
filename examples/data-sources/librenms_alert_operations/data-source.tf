# Look up an alert operation by name. Only operations assigned to at least one
# alert rule can be found, because LibreNMS has no alert operations API.
data "librenms_alert_operations" "oncall" {
  name = "On-call escalation"
}

output "oncall_operation_id" {
  value = data.librenms_alert_operations.oncall.operations[0].id
}
