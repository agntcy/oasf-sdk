// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package translator_test

import (
	"maps"
	"testing"

	recordutil "github.com/agntcy/oasf-sdk/pkg/record"
	"github.com/agntcy/oasf-sdk/pkg/translator"
	"google.golang.org/protobuf/types/known/structpb"
)

const testServerName = "io.github.example/my-server"

func minimalMCPInput(t *testing.T, extras map[string]any) *structpb.Struct {
	t.Helper()

	server := map[string]any{
		"name":        testServerName,
		"description": "A test MCP server",
		"version":     "1.0.0",
		"packages": []any{
			map[string]any{
				"registryType": "npm",
				"identifier":   "@example/my-server",
				"version":      "1.0.0",
				"transport":    map[string]any{"type": "stdio"},
			},
		},
	}

	maps.Copy(server, extras)

	s, err := structpb.NewStruct(map[string]any{"server": server})
	if err != nil {
		t.Fatalf("failed to build mcp input: %v", err)
	}

	return s
}

// --- MCPToRecord ---

func TestMCPToRecord_BasicFields(t *testing.T) {
	record, err := translator.MCPToRecord(minimalMCPInput(t, nil))
	if err != nil {
		t.Fatalf("MCPToRecord() error: %v", err)
	}

	fields := record.GetFields()

	if fields["name"].GetStringValue() != testServerName {
		t.Errorf("unexpected name: %q", fields["name"].GetStringValue())
	}

	if fields["description"].GetStringValue() != "A test MCP server" {
		t.Error("description mismatch")
	}

	if fields["version"].GetStringValue() != "1.0.0" {
		t.Error("version mismatch")
	}

	if fields["schema_version"].GetStringValue() != translator.DefaultSchemaVersion {
		t.Errorf("expected default schema_version, got %q", fields["schema_version"].GetStringValue())
	}

	if fields["created_at"].GetStringValue() == "" {
		t.Error("expected non-empty created_at")
	}
}

func TestMCPToRecord_AuthorsWithOption(t *testing.T) {
	record, err := translator.MCPToRecord(minimalMCPInput(t, map[string]any{
		"name": "my-server",
	}), translator.WithAuthors([]string{testAuthorACME}))
	if err != nil {
		t.Fatalf("MCPToRecord() error: %v", err)
	}

	authors := record.GetFields()["authors"].GetListValue().GetValues()
	if len(authors) != 1 || authors[0].GetStringValue() != testAuthorACME {
		t.Errorf("expected authors=[%q], got %v", testAuthorACME, authors)
	}
}

func TestMCPToRecord_AuthorsWithOptionTakesPrecedence(t *testing.T) {
	record, err := translator.MCPToRecord(minimalMCPInput(t, nil), translator.WithAuthors([]string{"Other Org"}))
	if err != nil {
		t.Fatalf("MCPToRecord() error: %v", err)
	}

	authors := record.GetFields()["authors"].GetListValue().GetValues()
	if len(authors) != 1 || authors[0].GetStringValue() != "Other Org" {
		t.Errorf("expected WithAuthors to take precedence, got %v", authors)
	}
}

func TestMCPToRecord_VersionWithOptionTakesPrecedence(t *testing.T) {
	record, err := translator.MCPToRecord(minimalMCPInput(t, map[string]any{
		"version": "1.0.0",
	}), translator.WithRecordVersion("9.9.9"))
	if err != nil {
		t.Fatalf("MCPToRecord() error: %v", err)
	}

	if record.GetFields()["version"].GetStringValue() != "9.9.9" {
		t.Errorf("expected WithRecordVersion to take precedence, got %q", record.GetFields()["version"].GetStringValue())
	}
}

func TestMCPToRecord_AuthorUnknownFallback(t *testing.T) {
	record, err := translator.MCPToRecord(minimalMCPInput(t, map[string]any{
		"name": "my-server",
	}))
	if err != nil {
		t.Fatalf("MCPToRecord() error: %v", err)
	}

	authors := record.GetFields()["authors"].GetListValue().GetValues()
	if len(authors) != 1 || authors[0].GetStringValue() != "Unknown" {
		t.Errorf("expected authors=['Unknown'], got %v", authors)
	}
}

func TestMCPToRecord_AuthorFromNamespace(t *testing.T) {
	record, err := translator.MCPToRecord(minimalMCPInput(t, nil))
	if err != nil {
		t.Fatalf("MCPToRecord() error: %v", err)
	}

	authors := record.GetFields()["authors"].GetListValue().GetValues()
	if len(authors) == 0 {
		t.Fatal("expected at least one author")
	}

	if authors[0].GetStringValue() != "example" {
		t.Errorf("expected author 'example' extracted from namespace, got %q", authors[0].GetStringValue())
	}
}

func TestMCPToRecord_ContainsMCPModule(t *testing.T) {
	record, err := translator.MCPToRecord(minimalMCPInput(t, nil))
	if err != nil {
		t.Fatalf("MCPToRecord() error: %v", err)
	}

	found := false

	for _, mod := range record.GetFields()["modules"].GetListValue().GetValues() {
		if mod.GetStructValue().GetFields()["name"].GetStringValue() == translator.MCPModuleName {
			found = true

			break
		}
	}

	if !found {
		t.Errorf("expected module %q in record", translator.MCPModuleName)
	}
}

func TestMCPToRecord_RepositoryLocator(t *testing.T) {
	record, err := translator.MCPToRecord(minimalMCPInput(t, map[string]any{
		"repository": map[string]any{
			"type": "git",
			"url":  "https://github.com/example/my-server",
		},
	}))
	if err != nil {
		t.Fatalf("MCPToRecord() error: %v", err)
	}

	locators := record.GetFields()["locators"].GetListValue().GetValues()
	if len(locators) == 0 {
		t.Fatal("expected at least one locator when repository URL is provided")
	}

	urls := locators[0].GetStructValue().GetFields()["urls"].GetListValue().GetValues()
	if len(urls) == 0 || urls[0].GetStringValue() != "https://github.com/example/my-server" {
		t.Errorf("expected locator URL 'https://github.com/example/my-server'")
	}
}

func TestMCPToRecord_MissingServer(t *testing.T) {
	s, err := structpb.NewStruct(map[string]any{"other": "field"})
	if err != nil {
		t.Fatalf("failed to build struct: %v", err)
	}

	_, err = translator.MCPToRecord(s)
	if err == nil {
		t.Error("expected error when 'server' field is missing")
	}
}

func TestMCPToRecord_NoPackagesOrRemotes(t *testing.T) {
	s, err := structpb.NewStruct(map[string]any{
		"server": map[string]any{
			"name":        "empty-server",
			"description": "no packages",
			"version":     "1.0.0",
		},
	})
	if err != nil {
		t.Fatalf("failed to build struct: %v", err)
	}

	_, err = translator.MCPToRecord(s)
	if err == nil {
		t.Error("expected error when no packages or remotes are present")
	}
}

func TestMCPToRecord_PyPIPackage(t *testing.T) {
	record, err := translator.MCPToRecord(minimalMCPInput(t, map[string]any{
		"packages": []any{
			map[string]any{
				"registryType": "pypi",
				"identifier":   "my-mcp-server",
				"version":      "0.1.0",
				"transport":    map[string]any{"type": "stdio"},
			},
		},
	}))
	if err != nil {
		t.Fatalf("MCPToRecord() error: %v", err)
	}

	// Find the MCP module and check the connection command
	for _, mod := range record.GetFields()["modules"].GetListValue().GetValues() {
		ms := mod.GetStructValue()
		if ms.GetFields()["name"].GetStringValue() != translator.MCPModuleName {
			continue
		}

		connections := ms.GetFields()["data"].GetStructValue().
			GetFields()["connections"].GetListValue().GetValues()

		if len(connections) == 0 {
			t.Fatal("expected at least one connection")
		}

		cmd := connections[0].GetStructValue().GetFields()["command"].GetStringValue()
		if cmd != "python" {
			t.Errorf("expected command 'python' for pypi, got %q", cmd)
		}
	}
}

func TestMCPToRecord_SSERemote(t *testing.T) {
	record, err := translator.MCPToRecord(minimalMCPInput(t, map[string]any{
		"remotes": []any{
			map[string]any{
				"type": "sse",
				"url":  "https://api.example.com/mcp/sse",
			},
		},
	}))
	if err != nil {
		t.Fatalf("MCPToRecord() error: %v", err)
	}

	for _, mod := range record.GetFields()["modules"].GetListValue().GetValues() {
		ms := mod.GetStructValue()
		if ms.GetFields()["name"].GetStringValue() != translator.MCPModuleName {
			continue
		}

		connections := ms.GetFields()["data"].GetStructValue().
			GetFields()["connections"].GetListValue().GetValues()

		// First connection is from the default npm package, second from SSE remote
		for _, conn := range connections {
			cs := conn.GetStructValue()
			if cs.GetFields()["type"].GetStringValue() == "sse" {
				if cs.GetFields()["url"].GetStringValue() != "https://api.example.com/mcp/sse" {
					t.Errorf("unexpected SSE url: %q", cs.GetFields()["url"].GetStringValue())
				}

				return
			}
		}

		t.Error("expected SSE connection in record")
	}
}

// --- RecordToGHCopilot ---

func makeRecordWithMCPModule100(t *testing.T, serverName, command string) *structpb.Struct {
	t.Helper()

	record, err := structpb.NewStruct(map[string]any{
		"schema_version": "1.0.0",
		"modules": []any{
			map[string]any{
				"name": translator.MCPModuleName,
				"data": map[string]any{
					"name": serverName,
					"connections": []any{
						map[string]any{
							"type":    "stdio",
							"command": command,
							"args":    []any{"-y", "@example/server"},
						},
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("failed to build record: %v", err)
	}

	return record
}

func TestRecordToGHCopilot_BasicStdio(t *testing.T) {
	record := makeRecordWithMCPModule100(t, "my-server", "npx")

	config, err := translator.RecordToGHCopilot(record)
	if err != nil {
		t.Fatalf("RecordToGHCopilot() error: %v", err)
	}

	if len(config.Servers) == 0 {
		t.Fatal("expected at least one server in GH Copilot config")
	}

	server, ok := config.Servers["my"]
	if !ok {
		t.Fatalf("expected server 'my' (normalized from 'my-server'), got: %v", config.Servers)
	}

	if server.Command != "npx" {
		t.Errorf("expected command 'npx', got %q", server.Command)
	}
}

func TestRecordToGHCopilot_MissingModule(t *testing.T) {
	record, err := structpb.NewStruct(map[string]any{
		"schema_version": "1.0.0",
		"modules":        []any{},
	})
	if err != nil {
		t.Fatalf("failed to build record: %v", err)
	}

	_, err = translator.RecordToGHCopilot(record)
	if err == nil {
		t.Error("expected error when MCP module is missing")
	}
}

func TestRecordToGHCopilot_EnvVarsCreateInputs(t *testing.T) {
	record, err := structpb.NewStruct(map[string]any{
		"schema_version": "1.0.0",
		"modules": []any{
			map[string]any{
				"name": translator.MCPModuleName,
				"data": map[string]any{
					"name": "secret-server",
					"connections": []any{
						map[string]any{
							"type":    "stdio",
							"command": "npx",
							"env_vars": []any{
								map[string]any{"name": "API_KEY"},
							},
						},
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("failed to build record: %v", err)
	}

	config, err := translator.RecordToGHCopilot(record)
	if err != nil {
		t.Fatalf("RecordToGHCopilot() error: %v", err)
	}

	if len(config.Inputs) == 0 {
		t.Error("expected at least one input for env var without default")
	}

	found := false

	for _, inp := range config.Inputs {
		if inp.ID == "API_KEY" {
			found = true

			break
		}
	}

	if !found {
		t.Errorf("expected input for API_KEY, got: %v", config.Inputs)
	}
}

func TestRecordToGHCopilot_InvalidModuleData(t *testing.T) {
	// Module data has neither 'name' (1.0.0 format) nor 'servers' (0.7.0/0.8.0)
	record, err := structpb.NewStruct(map[string]any{
		"schema_version": "1.0.0",
		"modules": []any{
			map[string]any{
				"name": translator.MCPModuleName,
				"data": map[string]any{
					"unexpected_field": "value",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("failed to build record: %v", err)
	}

	_, err = translator.RecordToGHCopilot(record)
	if err == nil {
		t.Error("expected error for invalid MCP module data format")
	}
}

// --- Schema version paths ---

func TestMCPToRecord_SchemaVersions(t *testing.T) {
	tests := []struct {
		name        string
		version     string // passed with WithVersion when set
		wantMCPData bool
	}{
		{name: "default version keeps mcp_data", wantMCPData: true},
		{name: "1.0.0 keeps mcp_data", version: "1.0.0", wantMCPData: true},
		{name: "1.1.0 keeps mcp_data", version: "1.1.0", wantMCPData: true},
		{name: "1.2.0-dev prerelease drops mcp_data", version: "1.2.0-dev"},
		{name: "1.2.0 drops mcp_data", version: "1.2.0"},
		{name: "1.3.0 drops mcp_data", version: "1.3.0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := minimalMCPInput(t, map[string]any{
				"$schema": "https://static.modelcontextprotocol.io/schemas/2025-09-29/server.schema.json",
			})

			var opts []translator.TranslatorOption
			if tt.version != "" {
				opts = append(opts, translator.WithVersion(tt.version))
			}

			record, err := translator.MCPToRecord(input, opts...)
			if err != nil {
				t.Fatalf("MCPToRecord() error: %v", err)
			}

			_, module := recordutil.GetModule(record, translator.MCPModuleName)
			data := module.GetFields()["data"].GetStructValue()

			if _, got := data.GetFields()["mcp_data"]; got != tt.wantMCPData {
				t.Errorf("mcp_data present = %v, want %v", got, tt.wantMCPData)
			}

			// The index stays on both paths.
			if got := data.GetFields()["name"].GetStringValue(); got != testServerName {
				t.Errorf("data name = %q", got)
			}

			if len(data.GetFields()["connections"].GetListValue().GetValues()) == 0 {
				t.Error("expected connections in module data")
			}

			// Before 1.2.0 the artifact is the server.json without $schema, as application/json; from
			// 1.2.0 it is the server.json exactly as given, $schema included, as AI Catalog's server.json type.
			server, mediaType := input.GetFields()["server"].GetStructValue().AsMap(), translator.MCPCatalogMediaType
			if tt.wantMCPData {
				delete(server, "$schema")

				mediaType = testJSONMediaType
			}

			assertJSONArtifact(t, module.GetFields()["artifact"].GetStructValue(), mediaType, server)

			// RecordToGHCopilot reads only the index, so it works on both paths.
			config, err := translator.RecordToGHCopilot(record)
			if err != nil {
				t.Fatalf("RecordToGHCopilot() error: %v", err)
			}

			if len(config.Servers) != 1 {
				t.Errorf("expected one server, got %v", config.Servers)
			}
		})
	}
}

// An MCP Server Card shares a server.json's fields; its $schema tells it apart, and AI Catalog types it apart.
func TestMCPToRecord_ServerCardMediaType(t *testing.T) {
	input := minimalMCPInput(t, map[string]any{
		"$schema": "https://static.modelcontextprotocol.io/schemas/v1/server-card.schema.json",
	})

	record, err := translator.MCPToRecord(input, translator.WithVersion("1.2.0"))
	if err != nil {
		t.Fatalf("MCPToRecord() error: %v", err)
	}

	_, module := recordutil.GetModule(record, translator.MCPModuleName)
	assertJSONArtifact(t, module.GetFields()["artifact"].GetStructValue(), "application/mcp-server-card+json",
		input.GetFields()["server"].GetStructValue().AsMap())
}

// --- Module data index (1.2.0+) ---

func TestMCPToRecord_ModuleDataConnections(t *testing.T) {
	stdioPkg := map[string]any{
		"registryType": "npm", "identifier": "@example/my-server", "version": "1.0.0",
		"transport":            map[string]any{"type": "stdio"},
		"environmentVariables": []any{map[string]any{"name": "API_KEY", "description": "key"}},
	}
	tests := []struct {
		name      string
		server    map[string]any
		wantTypes []string
		wantURLs  []string
	}{
		{
			name:      "stdio only",
			server:    map[string]any{"packages": []any{stdioPkg}},
			wantTypes: []string{"stdio"},
		},
		{
			name: "remote streamable-http and sse",
			server: map[string]any{"remotes": []any{
				map[string]any{"type": "streamable-http", "url": "https://example.com/mcp"},
				map[string]any{"type": "sse", "url": "https://example.com/sse"},
			}},
			wantTypes: []string{"streamable-http", "sse"},
			wantURLs:  []string{"https://example.com/mcp", "https://example.com/sse"},
		},
		{
			name: "mixed",
			server: map[string]any{
				"packages": []any{stdioPkg},
				"remotes":  []any{map[string]any{"type": "streamable-http", "url": "https://example.com/mcp"}},
			},
			wantTypes: []string{"stdio", "streamable-http"},
			wantURLs:  []string{"", "https://example.com/mcp"},
		},
	}

	for _, tt := range tests {
		for _, version := range []string{"1.1.0", "1.2.0-dev", "1.2.0"} {
			t.Run(tt.name+"/"+version, func(t *testing.T) {
				data := mcpModuleData(t, tt.server, version)
				assertConnections(t, data["connections"].GetListValue().GetValues(), tt.wantTypes, tt.wantURLs)

				if data["name"].GetStringValue() != testServerName {
					t.Errorf("name = %v", data["name"])
				}

				_, hasDesc := data["description"]
				_, hasMCPData := data["mcp_data"]

				if version == "1.1.0" {
					if !hasDesc || !hasMCPData {
						t.Errorf("1.1.0 must keep description and mcp_data")
					}

					return
				}

				if len(data) != 2 {
					t.Errorf("1.2.0+ data must be exactly {name, connections}, got %v", data)
				}
			})
		}
	}
}

// mcpModuleData translates a test server with the given extra fields at a schema version
// and returns the MCP module's data fields.
func mcpModuleData(t *testing.T, extra map[string]any, version string) map[string]*structpb.Value {
	t.Helper()

	server := map[string]any{"name": testServerName, "description": "A test MCP server", "version": "1.0.0"}
	maps.Copy(server, extra)

	input, err := structpb.NewStruct(map[string]any{"server": server})
	if err != nil {
		t.Fatal(err)
	}

	record, err := translator.MCPToRecord(input, translator.WithVersion(version))
	if err != nil {
		t.Fatalf("MCPToRecord() error: %v", err)
	}

	_, module := recordutil.GetModule(record, translator.MCPModuleName)

	return module.GetFields()["data"].GetStructValue().GetFields()
}

// assertConnections checks each connection's type, and a stdio connection's command,
// args and env_vars or a remote connection's url.
func assertConnections(t *testing.T, conns []*structpb.Value, wantTypes, wantURLs []string) {
	t.Helper()

	if len(conns) != len(wantTypes) {
		t.Fatalf("got %d connections, want %d", len(conns), len(wantTypes))
	}

	for i, c := range conns {
		f := c.GetStructValue().GetFields()
		if got := f["type"].GetStringValue(); got != wantTypes[i] {
			t.Errorf("conn %d type = %q, want %q", i, got, wantTypes[i])
		}

		if wantTypes[i] == "stdio" {
			if f["command"].GetStringValue() == "" || f["args"] == nil || f["env_vars"] == nil {
				t.Errorf("conn %d: stdio needs command, args, env_vars: %v", i, f)
			}
		} else if got := f["url"].GetStringValue(); got != wantURLs[i] {
			t.Errorf("conn %d url = %q, want %q", i, got, wantURLs[i])
		}
	}
}
