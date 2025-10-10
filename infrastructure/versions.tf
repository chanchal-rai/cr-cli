terraform {
  required_providers {
    aws = {
      source = "hashicorp/aws"
      # https://github.com/hashicorp/terraform-provider-aws/releases/
      version = "5.100.0"
    }
    circleci = {
      source  = "terraform-registry.deliveroo.net/deliveroo/circleci"
      version = "1.1.5"
    }
    datadog = {
      source  = "DataDog/datadog"
      version = "3.75.0"
    }
    hopper = {
      source  = "terraform-registry.deliveroo.net/deliveroo/hopper"
      version = "1.31.0"
    }
    identity = {
      source  = "terraform-registry.deliveroo.net/deliveroo/identity"
      version = "1.0.1"
    }
    random = {
      source  = "hashicorp/random"
      version = "3.7.2"
    }
    roo = {
      source  = "terraform-registry.deliveroo.net/deliveroo/roo"
      version = "1.82.0"
    }
  }
  required_version = ">= 1.1"
}
