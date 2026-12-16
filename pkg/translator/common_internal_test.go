// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package translator

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"google.golang.org/protobuf/types/known/structpb"
)

func TestArtifactDataBytes(t *testing.T) {
	urls := []any{"https://example.com/artifacts/payload"}

	tests := []struct {
		name       string
		artifact   map[string]any // nil: the module has no artifact (a legacy record)
		want       string
		wantErr    bool
		wantLinked bool // the error wraps ErrArtifactNotEmbedded
	}{
		{name: "no artifact"},
		{name: "embedded data", artifact: map[string]any{"data": base64.StdEncoding.EncodeToString([]byte("payload")), "urls": urls}, want: "payload"},
		{name: "embedded json", artifact: map[string]any{"json": map[string]any{"name": "card"}, "urls": urls}, want: `{"name":"card"}`},
		{name: "linked only", artifact: map[string]any{"urls": urls}, wantErr: true, wantLinked: true},
		{name: "null json is not embedded", artifact: map[string]any{"json": nil, "urls": urls}, wantErr: true, wantLinked: true},
		{name: "neither embedded nor linked", artifact: map[string]any{"media_type": a2aMediaType}, wantErr: true},
		{name: "data that is not base64", artifact: map[string]any{"data": "not base64!"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields := map[string]any{"name": A2AModuleName}
			if tt.artifact != nil {
				fields["artifact"] = tt.artifact
			}

			module, err := structpb.NewStruct(fields)
			if err != nil {
				t.Fatalf("Failed to build module: %v", err)
			}

			raw, hasArtifact, err := artifactDataBytes(module)
			if string(raw) != tt.want || hasArtifact != (tt.artifact != nil) || (err != nil) != tt.wantErr {
				t.Errorf("artifactDataBytes() = %q, %v, %v; want %q, %v, error %v", raw, hasArtifact, err, tt.want, tt.artifact != nil, tt.wantErr)
			}

			if got := errors.Is(err, ErrArtifactNotEmbedded); got != tt.wantLinked {
				t.Errorf("errors.Is(%v, ErrArtifactNotEmbedded) = %v, want %v", err, got, tt.wantLinked)
			}

			if err != nil && !strings.Contains(err.Error(), A2AModuleName) {
				t.Errorf("Error %q does not name module %q", err, A2AModuleName)
			}
		})
	}
}
