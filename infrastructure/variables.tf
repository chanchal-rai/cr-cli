variable "datadog_api_key" {}
variable "datadog_app_key" {}

variable "region" {
  default = "eu-west-1"
}

variable "env_name" {
  default = "staging"
}

variable "shard" {
  type        = string
  description = "The name of the shard to deploy to. This is automatically set by Hopper/Geopoiesis."
}
