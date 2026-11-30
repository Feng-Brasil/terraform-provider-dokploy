# Dynamic middleware available to routers as gocache-whitelist@file.
# ipAllowList without ipStrategy matches the TCP source address.
resource "dokploy_traefik_file" "gocache_whitelist" {
  server_id = var.server_id
  path      = "/etc/dokploy/traefik/dynamic/gocache-whitelist.yml"
  content   = <<-YAML
    http:
      middlewares:
        gocache-whitelist:
          ipAllowList:
            sourceRange:
              - 203.0.113.0/24
  YAML
}
