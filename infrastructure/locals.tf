locals {
  team_name = "no"

  datadog_alert_channels = {
    production = "@slack-${local.team_name}-alerts"
    staging    = "@slack-${local.team_name}-alerts-staging"
  }

  datadog_warning_channels = {
    production = "@slack-${local.team_name}-alerts"
    staging    = "@slack-${local.team_name}-alerts-staging"
  }

  default_aws_tags = {
    ApplicationName = module.cr-cli.app_name,
  }
}