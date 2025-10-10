module "cr-cli" {
  source  = "terraform-registry.deliveroo.net/deliveroo/roo_app_basic/aws"
  version = "~> 5.0"

  description   = "description_to_be_provided"
  owner_email   = "owner_email_to_be_provided"
  playbook_link = "playbook_link_to_be_provided"
  repo_name     = "cr-cli"
  rota_link     = "rota_link_to_be_provided"
  slack_url     = "slack_url_to_be_provided"
  team_name     = local.team_name
  tier          = 3

  enable_dd_api_key_env_var   = false
  enable_default_image_source = true # Set this to false if your app only contains lambda services.

  # enable_lambda      = true
  sentry_enabled     = false
  uses_feature_flags = true

  datadog_api_key        = var.datadog_api_key
  datadog_alert_target   = local.datadog_alert_channels
  datadog_warning_target = local.datadog_warning_channels
}
