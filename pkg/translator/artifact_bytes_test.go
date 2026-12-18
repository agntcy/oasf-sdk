// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package translator_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	recordutil "github.com/agntcy/oasf-sdk/pkg/record"
	"github.com/agntcy/oasf-sdk/pkg/translator"
	"google.golang.org/protobuf/types/known/structpb"
)

// A published card or server.json: indented, keys out of order, and characters
// encoding/json would escape (&, <, >).
const (
	publishedCard = `{
  "version": "1.0.0",
  "name": "agent",
  "description": "Search & summarize <docs>",
  "url": "https://agent.example.com/rpc"
}
`
	publishedServer = `{
  "$schema": "https://static.modelcontextprotocol.io/schemas/2025-09-29/server.schema.json",
  "name": "io.github.example/my-server",
  "version": "1.0.0",
  "description": "Files & folders <beta>",
  "x-custom": {"a": 1},
  "remotes": [{"type": "streamable-http", "url": "https://example.com/mcp"}]
}
`
)

func parseJSONObject(t *testing.T, raw string) *structpb.Struct {
	t.Helper()

	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("parse: %v", err)
	}

	return mustStruct(t, m)
}

// assertEmbedsBytes checks that the module's artifact embeds want exactly, with its digest and size.
func assertEmbedsBytes(t *testing.T, record *structpb.Struct, moduleName, want string) {
	t.Helper()

	_, module := recordutil.GetModule(record, moduleName)
	artifact := module.GetFields()["artifact"].GetStructValue().GetFields()

	data, err := base64.StdEncoding.DecodeString(artifact["data"].GetStringValue())
	if err != nil {
		t.Fatalf("artifact data: %v", err)
	}

	if string(data) != want {
		t.Errorf("artifact data = %q, want the published bytes %q", data, want)
	}

	if got, wantDigest := artifact["digest"].GetStringValue(), fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(want))); got != wantDigest {
		t.Errorf("digest = %s, want %s", got, wantDigest)
	}

	if got := int(artifact["size"].GetNumberValue()); got != len(want) {
		t.Errorf("size = %d, want %d", got, len(want))
	}
}

func TestWithArtifactBytes_A2AEmbedsThePublishedCard(t *testing.T) {
	for _, version := range []string{"1.0.0", "1.2.0"} {
		t.Run(version, func(t *testing.T) {
			record, err := translator.A2AToRecord(parseJSONObject(t, publishedCard),
				translator.WithVersion(version), translator.WithArtifactBytes([]byte(publishedCard)))
			if err != nil {
				t.Fatalf("A2AToRecord() error: %v", err)
			}

			assertEmbedsBytes(t, record, translator.A2AModuleName, publishedCard)
		})
	}
}

func TestWithArtifactBytes_MCPEmbedsThePublishedServer(t *testing.T) {
	for _, version := range []string{"1.1.0", "1.2.0"} {
		t.Run(version, func(t *testing.T) {
			input := mustStruct(t, map[string]any{"server": parseJSONObject(t, publishedServer).AsMap()})

			record, err := translator.MCPToRecord(input,
				translator.WithVersion(version), translator.WithArtifactBytes([]byte(publishedServer)))
			if err != nil {
				t.Fatalf("MCPToRecord() error: %v", err)
			}

			assertEmbedsBytes(t, record, translator.MCPModuleName, publishedServer)
		})
	}
}

func TestWithArtifactBytes_RefusesBytesThatDoNotMatchTheInput(t *testing.T) {
	card := parseJSONObject(t, publishedCard)
	server := mustStruct(t, map[string]any{"server": parseJSONObject(t, publishedServer).AsMap()})

	for name, raw := range map[string]string{
		"another document": `{"name": "other"}`,
		"not JSON":         `not json`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := translator.A2AToRecord(card, translator.WithArtifactBytes([]byte(raw))); !errors.Is(err, translator.ErrArtifactBytesMismatch) {
				t.Errorf("A2AToRecord() error = %v, want ErrArtifactBytesMismatch", err)
			}

			if _, err := translator.MCPToRecord(server, translator.WithArtifactBytes([]byte(raw))); !errors.Is(err, translator.ErrArtifactBytesMismatch) {
				t.Errorf("MCPToRecord() error = %v, want ErrArtifactBytesMismatch", err)
			}
		})
	}
}

// Without the option, the artifact is still an encoding of the parsed value.
func TestWithoutArtifactBytes_ArtifactIsEncodedFromTheInput(t *testing.T) {
	record, err := translator.A2AToRecord(parseJSONObject(t, publishedCard))
	if err != nil {
		t.Fatalf("A2AToRecord() error: %v", err)
	}

	want, err := json.Marshal(parseJSONObject(t, publishedCard).AsMap())
	if err != nil {
		t.Fatal(err)
	}

	assertEmbedsBytes(t, record, translator.A2AModuleName, string(want))
}
