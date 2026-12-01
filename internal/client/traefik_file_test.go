package client

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpdateTraefikFileCreatesMissingFileRequest(t *testing.T) {
	t.Parallel()

	var gotMethod, gotPath, gotAPIKey string
	var gotBody map[string]string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAPIKey = r.Header.Get("x-api-key")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		if err := json.Unmarshal(body, &gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("true"))
	}))
	t.Cleanup(server.Close)

	c := NewDokployClient(server.URL+"/api", "test-key")
	content := "http:\n  middlewares:\n    gocache-whitelist:\n      ipAllowList:\n        sourceRange:\n          - 203.0.113.0/24\n"
	err := c.UpdateTraefikFile("/etc/dokploy/traefik/dynamic/gocache-whitelist.yml", content, "server-1")
	if err != nil {
		t.Fatalf("UpdateTraefikFile: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Fatalf("method = %s, want POST", gotMethod)
	}
	if gotPath != "/api/settings.updateTraefikFile" {
		t.Fatalf("path = %s", gotPath)
	}
	if gotAPIKey != "test-key" {
		t.Fatalf("x-api-key = %q", gotAPIKey)
	}
	if gotBody["path"] != "/etc/dokploy/traefik/dynamic/gocache-whitelist.yml" {
		t.Fatalf("path field = %q", gotBody["path"])
	}
	if gotBody["traefikConfig"] != content {
		t.Fatalf("traefikConfig = %q", gotBody["traefikConfig"])
	}
	if gotBody["serverId"] != "server-1" {
		t.Fatalf("serverId = %q", gotBody["serverId"])
	}
}

func TestUpdateTraefikFileOmitsEmptyServerID(t *testing.T) {
	t.Parallel()

	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		if err := json.Unmarshal(body, &gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = w.Write([]byte("true"))
	}))
	t.Cleanup(server.Close)

	c := NewDokployClient(server.URL+"/api", "test-key")
	if err := c.UpdateTraefikFile("/etc/dokploy/traefik/dynamic/gocache-whitelist.yml", "http: {}\n", ""); err != nil {
		t.Fatalf("UpdateTraefikFile: %v", err)
	}
	if _, ok := gotBody["serverId"]; ok {
		t.Fatalf("serverId was sent: %#v", gotBody["serverId"])
	}
}

func TestReadTraefikFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		status     int
		response   string
		want       string
		wantAbsent bool
	}{
		{
			name:     "json string",
			status:   http.StatusOK,
			response: `"http:\n  middlewares: {}\n"`,
			want:     "http:\n  middlewares: {}\n",
		},
		{
			name:       "null means missing",
			status:     http.StatusOK,
			response:   "null",
			wantAbsent: true,
		},
		{
			name:       "remote cat missing file",
			status:     http.StatusInternalServerError,
			response:   `{"message":"cat: /etc/dokploy/traefik/dynamic/gocache-whitelist.yml: No such file or directory"}`,
			wantAbsent: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("method = %s", r.Method)
				}
				if r.URL.Path != "/api/settings.readTraefikFile" {
					t.Errorf("path = %s", r.URL.Path)
				}
				if r.URL.Query().Get("path") != "/etc/dokploy/traefik/dynamic/gocache-whitelist.yml" {
					t.Errorf("path query = %q", r.URL.Query().Get("path"))
				}
				if r.URL.Query().Get("serverId") != "server-1" {
					t.Errorf("serverId query = %q", r.URL.Query().Get("serverId"))
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.response))
			}))
			t.Cleanup(server.Close)

			c := NewDokployClient(server.URL+"/api", "test-key")
			got, err := c.ReadTraefikFile("/etc/dokploy/traefik/dynamic/gocache-whitelist.yml", "server-1")
			if tt.wantAbsent {
				if !errors.Is(err, ErrNotFound) {
					t.Fatalf("err = %v, want ErrNotFound", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ReadTraefikFile: %v", err)
			}
			if got != tt.want {
				t.Fatalf("content = %q, want %q", got, tt.want)
			}
		})
	}
}
