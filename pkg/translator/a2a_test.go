// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package translator_test

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"reflect"
	"testing"

	recordutil "github.com/agntcy/oasf-sdk/pkg/record"
	"github.com/agntcy/oasf-sdk/pkg/translator"
	"google.golang.org/protobuf/types/known/structpb"
)

const testAuthorACME = "ACME Corp"

// --- A2AToRecord ---

func TestA2AToRecord_WrappedFormat(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{
		"a2aCard": map[string]any{
			"name":        "my-agent",
			"description": "does things",
			"version":     "2.0.0",
			"provider": map[string]any{
				"organization": testAuthorACME,
			},
		},
	})
	if err != nil {
		t.Fatalf("failed to build input: %v", err)
	}

	record, err := translator.A2AToRecord(input)
	if err != nil {
		t.Fatalf("A2AToRecord() error: %v", err)
	}

	fields := record.GetFields()

	if fields["name"].GetStringValue() != "my-agent" {
		t.Errorf("expected name 'my-agent', got %q", fields["name"].GetStringValue())
	}

	if fields["description"].GetStringValue() != "does things" {
		t.Errorf("expected description 'does things'")
	}

	if fields["version"].GetStringValue() != "2.0.0" {
		t.Errorf("expected version '2.0.0', got %q", fields["version"].GetStringValue())
	}

	authors := fields["authors"].GetListValue().GetValues()
	if len(authors) == 0 || authors[0].GetStringValue() != testAuthorACME {
		t.Errorf("expected authors=[%q], got %v", testAuthorACME, authors)
	}

	if fields["schema_version"].GetStringValue() != translator.DefaultSchemaVersion {
		t.Errorf("expected schema_version %q", translator.DefaultSchemaVersion)
	}

	if fields["created_at"].GetStringValue() == "" {
		t.Error("expected non-empty created_at")
	}
}

func TestA2AToRecord_AuthorsWithOption(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{
		"name":        "unwrapped-agent",
		"description": "direct card",
	})
	if err != nil {
		t.Fatalf("failed to build input: %v", err)
	}

	record, err := translator.A2AToRecord(input, translator.WithAuthors([]string{testAuthorACME}))
	if err != nil {
		t.Fatalf("A2AToRecord() error: %v", err)
	}

	authors := record.GetFields()["authors"].GetListValue().GetValues()
	if len(authors) != 1 || authors[0].GetStringValue() != testAuthorACME {
		t.Errorf("expected authors=[%q], got %v", testAuthorACME, authors)
	}
}

func TestA2AToRecord_AuthorsWithOptionTakesPrecedence(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{
		"name":        "my-agent",
		"description": "does things",
		"provider": map[string]any{
			"organization": testAuthorACME,
		},
	})
	if err != nil {
		t.Fatalf("failed to build input: %v", err)
	}

	record, err := translator.A2AToRecord(input, translator.WithAuthors([]string{"Other Org"}))
	if err != nil {
		t.Fatalf("A2AToRecord() error: %v", err)
	}

	authors := record.GetFields()["authors"].GetListValue().GetValues()
	if len(authors) != 1 || authors[0].GetStringValue() != "Other Org" {
		t.Errorf("expected WithAuthors to take precedence, got %v", authors)
	}
}

func TestA2AToRecord_VersionWithOptionTakesPrecedence(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{
		"name":        "my-agent",
		"description": "does things",
		"version":     "2.0.0",
	})
	if err != nil {
		t.Fatalf("failed to build input: %v", err)
	}

	record, err := translator.A2AToRecord(input, translator.WithRecordVersion("9.9.9"))
	if err != nil {
		t.Fatalf("A2AToRecord() error: %v", err)
	}

	if record.GetFields()["version"].GetStringValue() != "9.9.9" {
		t.Errorf("expected WithRecordVersion to take precedence, got %q", record.GetFields()["version"].GetStringValue())
	}
}

func TestA2AToRecord_AuthorUnknownFallback(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{
		"name":        "unwrapped-agent",
		"description": "direct card",
	})
	if err != nil {
		t.Fatalf("failed to build input: %v", err)
	}

	record, err := translator.A2AToRecord(input)
	if err != nil {
		t.Fatalf("A2AToRecord() error: %v", err)
	}

	authors := record.GetFields()["authors"].GetListValue().GetValues()
	if len(authors) != 1 || authors[0].GetStringValue() != "Unknown" {
		t.Errorf("expected authors=['Unknown'], got %v", authors)
	}
}

func TestA2AToRecord_UnwrappedFormat(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{
		"name":        "unwrapped-agent",
		"description": "direct card",
	})
	if err != nil {
		t.Fatalf("failed to build input: %v", err)
	}

	record, err := translator.A2AToRecord(input)
	if err != nil {
		t.Fatalf("A2AToRecord() error: %v", err)
	}

	if record.GetFields()["name"].GetStringValue() != "unwrapped-agent" {
		t.Errorf("expected name 'unwrapped-agent'")
	}
}

func TestA2AToRecord_DefaultNameAndDescription(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{
		"a2aCard": map[string]any{},
	})
	if err != nil {
		t.Fatalf("failed to build input: %v", err)
	}

	record, err := translator.A2AToRecord(input)
	if err != nil {
		t.Fatalf("A2AToRecord() error: %v", err)
	}

	if record.GetFields()["name"].GetStringValue() == "" {
		t.Error("expected fallback name to be set")
	}

	if record.GetFields()["description"].GetStringValue() == "" {
		t.Error("expected fallback description to be set")
	}
}

func TestA2AToRecord_ContainsA2AModule(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{
		"a2aCard": map[string]any{"name": "agent", "description": "desc"},
	})
	if err != nil {
		t.Fatalf("failed to build input: %v", err)
	}

	record, err := translator.A2AToRecord(input)
	if err != nil {
		t.Fatalf("A2AToRecord() error: %v", err)
	}

	found := false

	for _, mod := range record.GetFields()["modules"].GetListValue().GetValues() {
		if mod.GetStructValue().GetFields()["name"].GetStringValue() == translator.A2AModuleName {
			found = true

			break
		}
	}

	if !found {
		t.Errorf("expected module %q in record", translator.A2AModuleName)
	}
}

func TestA2AToRecord_InvalidWrappedCard(t *testing.T) {
	// "a2aCard" key exists but is not a struct value
	s := &structpb.Struct{
		Fields: map[string]*structpb.Value{
			"a2aCard": {Kind: &structpb.Value_StringValue{StringValue: "not-a-struct"}},
		},
	}

	_, err := translator.A2AToRecord(s)
	if err == nil {
		t.Error("expected error when a2aCard is not a struct")
	}
}

// --- RecordToA2A ---

func TestRecordToA2A_ValidRecord(t *testing.T) {
	cardData, err := structpb.NewStruct(map[string]any{
		"name":        "test-agent",
		"description": "an agent",
	})
	if err != nil {
		t.Fatalf("failed to build card data: %v", err)
	}

	record, err := structpb.NewStruct(map[string]any{
		"schema_version": "1.0.0",
		"modules": []any{
			map[string]any{
				"name": "integration/a2a",
				"data": map[string]any{
					"card_data":           cardData.AsMap(),
					"card_schema_version": "v1.0.0",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("failed to build record: %v", err)
	}

	a2a, err := translator.RecordToA2A(record)
	if err != nil {
		t.Fatalf("RecordToA2A() error: %v", err)
	}

	if a2a.GetFields()["name"].GetStringValue() != "test-agent" {
		t.Errorf("expected name 'test-agent'")
	}
}

func TestRecordToA2A_MissingModule(t *testing.T) {
	record, err := structpb.NewStruct(map[string]any{
		"schema_version": "1.0.0",
		"modules":        []any{},
	})
	if err != nil {
		t.Fatalf("failed to build record: %v", err)
	}

	_, err = translator.RecordToA2A(record)
	if err == nil {
		t.Error("expected error when A2A module is missing")
	}
}

func TestRecordToA2A_MissingCardData(t *testing.T) {
	// Module exists but has no card_data and no artifact — should return an error.
	record, err := structpb.NewStruct(map[string]any{
		"schema_version": "1.0.0",
		"modules": []any{
			map[string]any{
				"name": "integration/a2a",
				"data": map[string]any{
					"card_schema_version": "v1.0.0",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("failed to build record: %v", err)
	}

	_, err = translator.RecordToA2A(record)
	if err == nil {
		t.Error("expected error when card_data is absent and no artifact is present")
	}
}

func TestRecordToA2A_CardDataOnlyBeforeSchema120(t *testing.T) {
	// A module without an artifact is read from card_data only in records before schema 1.2.0.
	tests := []struct {
		schemaVersion string
		wantCard      bool
	}{
		{schemaVersion: "1.0.0", wantCard: true},
		{schemaVersion: "1.1.0", wantCard: true},
		{schemaVersion: "1.2.0-dev"},
		{schemaVersion: "1.2.0"},
		{schemaVersion: ""},
	}

	for _, tt := range tests {
		t.Run("schema "+tt.schemaVersion, func(t *testing.T) {
			record, err := structpb.NewStruct(map[string]any{
				"schema_version": tt.schemaVersion,
				"modules": []any{
					map[string]any{
						"name": "integration/a2a",
						"data": map[string]any{
							"card_data":           map[string]any{"name": "from-card-data"},
							"card_schema_version": "v1.0.0",
						},
					},
				},
			})
			if err != nil {
				t.Fatalf("failed to build record: %v", err)
			}

			card, err := translator.RecordToA2A(record)
			if !tt.wantCard {
				if err == nil {
					t.Fatalf("expected an error, got card %v", card)
				}

				return
			}

			if err != nil {
				t.Fatalf("RecordToA2A() error: %v", err)
			}

			if card.GetFields()["name"].GetStringValue() != "from-card-data" {
				t.Errorf("expected the card from card_data, got %v", card)
			}
		})
	}
}

// --- Schema version paths and module.artifact as the only card source ---

func TestA2AToRecord_SchemaVersions(t *testing.T) {
	card := map[string]any{"name": "agent", "description": "desc", "version": "2.0.0"}

	tests := []struct {
		name          string
		version       string // passed with WithVersion when set
		wantCardData  bool
		wantMediaType string
	}{
		{name: "default version keeps card_data", wantCardData: true, wantMediaType: testJSONMediaType},
		{name: "1.0.0 keeps card_data", version: "1.0.0", wantCardData: true, wantMediaType: testJSONMediaType},
		{name: "1.1.0 keeps card_data", version: "1.1.0", wantCardData: true, wantMediaType: testJSONMediaType},
		{name: "1.2.0-dev prerelease is artifact-only", version: "1.2.0-dev", wantMediaType: translator.A2ACatalogMediaType},
		{name: "1.2.0 is artifact-only", version: "1.2.0", wantMediaType: translator.A2ACatalogMediaType},
		{name: "1.3.0 is artifact-only", version: "1.3.0", wantMediaType: translator.A2ACatalogMediaType},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var opts []translator.TranslatorOption
			if tt.version != "" {
				opts = append(opts, translator.WithVersion(tt.version))
			}

			record, err := translator.A2AToRecord(mustStruct(t, map[string]any{"a2aCard": card}), opts...)
			if err != nil {
				t.Fatalf("A2AToRecord() error: %v", err)
			}

			// The module data indexes the card, and before 1.2.0 also keeps a copy of it.
			wantData := map[string]any{"card_schema_version": translator.A2ACardSchemaVersion}
			if tt.wantCardData {
				wantData["card_data"] = card
			}

			_, module := recordutil.GetModule(record, translator.A2AModuleName)
			if got := module.GetFields()["data"].GetStructValue().AsMap(); !reflect.DeepEqual(got, wantData) {
				t.Errorf("module data = %v, want %v", got, wantData)
			}

			assertJSONArtifact(t, module.GetFields()["artifact"].GetStructValue(), tt.wantMediaType, card)

			got, err := translator.RecordToA2A(record)
			if err != nil {
				t.Fatalf("RecordToA2A() error: %v", err)
			}

			if !reflect.DeepEqual(got.AsMap(), card) {
				t.Errorf("RecordToA2A() = %v, want %v", got.AsMap(), card)
			}
		})
	}
}

func TestRecordToA2A_ArtifactIsTheOnlyCardSource(t *testing.T) {
	embed := func(payload string) map[string]any {
		return map[string]any{
			"data":   base64.StdEncoding.EncodeToString([]byte(payload)),
			"digest": fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(payload))),
			"size":   len(payload),
		}
	}
	urls := []any{"https://example.com/agent-card.json"}
	linkedDigest := "sha256:0000000000000000000000000000000000000000000000000000000000000000"

	// Every module also has a legacy card_data, which RecordToA2A never reads when the
	// module has an artifact. RecordToA2A does not read schema_version.
	tests := []struct {
		name       string
		artifact   map[string]any
		wantName   string // the card's name, or "" when RecordToA2A fails
		wantLinked bool   // the error wraps ErrArtifactNotEmbedded
	}{
		{name: "embedded data wins over card_data", artifact: embed(`{"name":"from-data"}`), wantName: "from-data"},
		{name: "embedded json wins over urls", artifact: map[string]any{"json": map[string]any{"name": "from-json"}, "urls": urls, "digest": linkedDigest}, wantName: "from-json"},
		{name: "linked-only artifact never falls back to card_data", artifact: map[string]any{"urls": urls, "digest": linkedDigest}, wantLinked: true},
		{name: "null payload is an error, not an empty card", artifact: embed("null")},
		{name: "non-object payload is an error", artifact: embed(`["card"]`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			module := moduleMap(translator.A2AModuleName, map[string]any{
				"card_schema_version": translator.A2ACardSchemaVersion,
				"card_data":           map[string]any{"name": "from-card-data"},
			})
			module["artifact"] = tt.artifact

			card, err := translator.RecordToA2A(mustStruct(t, map[string]any{"modules": []any{module}}))
			if got := errors.Is(err, translator.ErrArtifactNotEmbedded); got != tt.wantLinked {
				t.Errorf("errors.Is(%v, ErrArtifactNotEmbedded) = %v, want %v", err, got, tt.wantLinked)
			}

			if tt.wantName == "" {
				if err == nil {
					t.Errorf("RecordToA2A() = %v, want error", card.AsMap())
				}

				return
			}

			if err != nil {
				t.Fatalf("RecordToA2A() error: %v", err)
			}

			if got := card.GetFields()["name"].GetStringValue(); got != tt.wantName {
				t.Errorf("card name = %q, want %q", got, tt.wantName)
			}
		})
	}
}

func TestA2AToRecord_IndexesURLAndProtocols(t *testing.T) {
	tests := []struct {
		name          string
		card          map[string]any
		wantURL       string
		wantProtocols []any
	}{
		{
			name:          "v0.3 url only defaults to JSONRPC",
			card:          map[string]any{"name": "a", "url": "https://a.example/rpc"},
			wantURL:       "https://a.example/rpc",
			wantProtocols: []any{"JSONRPC"},
		},
		{
			name: "v0.3 preferredTransport and additionalInterfaces",
			card: map[string]any{
				"name": "a", "url": "https://a.example/rpc", "preferredTransport": "GRPC",
				"additionalInterfaces": []any{
					map[string]any{"url": "https://a.example/rest", "transport": "HTTP+JSON"},
					map[string]any{"url": "https://a.example/rpc", "transport": "GRPC"},
					map[string]any{"url": "https://a.example/rpc2", "transport": "JSONRPC"},
				},
			},
			wantURL:       "https://a.example/rpc",
			wantProtocols: []any{"GRPC", "HTTP+JSON", "JSONRPC"},
		},
		{
			name: "v1.0 supportedInterfaces",
			card: map[string]any{
				"name": "a",
				"supportedInterfaces": []any{
					map[string]any{"url": "https://a.example/grpc", "protocolBinding": "GRPC"},
					map[string]any{"url": "https://a.example/rpc", "protocolBinding": "JSONRPC"},
					map[string]any{"url": "https://a.example/rpc2", "protocolBinding": "GRPC"},
				},
			},
			wantURL:       "https://a.example/grpc",
			wantProtocols: []any{"GRPC", "JSONRPC"},
		},
		{name: "card with no url indexes nothing", card: map[string]any{"name": "a"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record, err := translator.A2AToRecord(mustStruct(t, tt.card), translator.WithVersion("1.2.0-dev"))
			if err != nil {
				t.Fatalf("A2AToRecord() error: %v", err)
			}

			_, module := recordutil.GetModule(record, translator.A2AModuleName)
			want := map[string]any{"card_schema_version": translator.A2ACardSchemaVersion}

			if tt.wantURL != "" {
				want["url"] = tt.wantURL
			}

			if tt.wantProtocols != nil {
				want["supported_protocols"] = tt.wantProtocols
			}

			if got := module.GetFields()["data"].GetStructValue().AsMap(); !reflect.DeepEqual(got, want) {
				t.Errorf("module data = %v, want %v", got, want)
			}
		})
	}
}
