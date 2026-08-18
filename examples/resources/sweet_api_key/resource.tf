terraform {
  required_providers {
    sweet = {
      source = "sweet-security/sweet"
    }
  }
}

provider "sweet" {
  api_key = "00000000-0000-0000-0000-000000000000"
  secret = "00000000-0000-0000-0000-000000000000"
}

resource "sweet_api_key" "example" {
  description = "key for sensor installation with only ingestion permissions"

  # Optional: rotate the key after N days. Once the key is older than expiration_days,
  # the next `terraform apply` mints a fresh key (the old key is left untouched).
  expiration_days = 90
}
