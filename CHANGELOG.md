# Changelog

## [0.3.1](https://github.com/jokelyo/terraform-provider-librenms/compare/v0.3.0...v0.3.1) (2026-12-20)


### Dependencies

* bump github.com/hashicorp/terraform-plugin-log from 0.10.0 to 0.11.0 in the all-go-updates group across 1 directory ([#45](https://github.com/jokelyo/terraform-provider-librenms/issues/45)) ([8dd16b9](https://github.com/jokelyo/terraform-provider-librenms/commit/8dd16b9e1198835d3f140d6fd1ab9624dfa34482))

## [0.3.0](https://github.com/jokelyo/terraform-provider-librenms/compare/v0.2.2...v0.3.0) (2026-12-20)


### ⚠ BREAKING CHANGES

* support LibreNMS 26.x ([#50](https://github.com/jokelyo/terraform-provider-librenms/issues/50))

### Features

* support LibreNMS 26.x ([#50](https://github.com/jokelyo/terraform-provider-librenms/issues/50)) ([3d4cce8](https://github.com/jokelyo/terraform-provider-librenms/commit/3d4cce8312ba713d97198cb05def2a358b94d14f))

## 0.2.2
 * Add doc templates for ruleset explanations.

## 0.2.1
 * Update alertrule `devices`, `groups`, and `locations` to Set instead of List

## 0.2.0
 * Add `librenms_location` resource support
 * Update `librenms_devicegroup.devices` to Set instead of List
 * Add device `display` and `location` attributes
 * Fix snmp_ attr handling in device resource
 * Refresh go-librenms to fix some float64 handling
 * Add test scenarios

## 0.1.4
 * Update service.device_id to RequiresReplace
 * Simplify list handling in alertrule

## 0.1.3
 * Documentation updates

## 0.1.2
 * Refresh go-librenms pkg

## 0.1.1
 * Documentation updates

## 0.1.0
 * Initial release
