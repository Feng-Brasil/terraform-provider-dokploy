package provider

import "testing"

func TestValidateTraefikDynamicFilePath(t *testing.T) {
	t.Parallel()

	valid := []string{
		"/etc/dokploy/traefik/dynamic/gocache-whitelist.yml",
		"/etc/dokploy/traefik/dynamic/gocache-whitelist.yaml",
		"/etc/dokploy/traefik/dynamic/a.yml",
	}
	for _, filePath := range valid {
		if err := validateTraefikDynamicFilePath(filePath); err != nil {
			t.Errorf("validate(%q) = %v", filePath, err)
		}
	}

	invalid := []string{
		"dynamic/gocache-whitelist.yml",
		"/etc/dokploy/traefik/traefik.yml",
		"/etc/dokploy/traefik/dynamic/acme.json",
		"/etc/dokploy/traefik/dynamic/../traefik.yml",
		"/etc/dokploy/traefik/dynamic/nested/gocache-whitelist.yml",
		"/etc/dokploy/.env",
		"/etc/dokploy/traefik/dynamic/gocache-whitelist.yml/extra",
	}
	for _, filePath := range invalid {
		if err := validateTraefikDynamicFilePath(filePath); err == nil {
			t.Errorf("validate(%q) succeeded", filePath)
		}
	}
}

func TestParseTraefikFileImportID(t *testing.T) {
	t.Parallel()

	serverID, filePath, err := parseTraefikFileImportID("6LgwxFU6XaLS1eVCPLJog|/etc/dokploy/traefik/dynamic/gocache-whitelist.yml")
	if err != nil {
		t.Fatal(err)
	}
	if serverID != "6LgwxFU6XaLS1eVCPLJog" || filePath != "/etc/dokploy/traefik/dynamic/gocache-whitelist.yml" {
		t.Fatalf("parsed %q %q", serverID, filePath)
	}

	serverID, filePath, err = parseTraefikFileImportID("/etc/dokploy/traefik/dynamic/gocache-whitelist.yml")
	if err != nil {
		t.Fatal(err)
	}
	if serverID != "" || filePath != "/etc/dokploy/traefik/dynamic/gocache-whitelist.yml" {
		t.Fatalf("parsed local %q %q", serverID, filePath)
	}
}

func TestTraefikFileContentEqualIgnoresTrailingNewline(t *testing.T) {
	t.Parallel()

	left := "http:\n  middlewares: {}\n"
	right := "http:\r\n  middlewares: {}"
	if !traefikFileContentEqual(left, right) {
		t.Fatal("normalized contents differ")
	}
}
