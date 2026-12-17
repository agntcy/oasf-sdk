// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package translator

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/agntcy/oasf-sdk/pkg/descriptor"
	"google.golang.org/protobuf/types/known/structpb"
)

// testDigest is a well-formed digest for artifacts whose bytes the test never reads.
const testDigest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"

// embeddedArtifact returns artifact fields that embed payload in data, with its digest and size.
func embeddedArtifact(payload string) map[string]any {
	return map[string]any{
		"data":   base64.StdEncoding.EncodeToString([]byte(payload)),
		"digest": fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(payload))),
		"size":   len(payload),
	}
}

// withFields returns a copy of artifact with fields added or replaced.
func withFields(artifact map[string]any, fields map[string]any) map[string]any {
	out := maps.Clone(artifact)
	maps.Copy(out, fields)

	return out
}

func TestArtifactDataBytes(t *testing.T) {
	urls := []any{"https://example.com/artifacts/payload"}

	tests := []struct {
		name       string
		artifact   map[string]any // nil: the module has no artifact (a legacy record)
		want       string
		wantErr    bool
		wantLinked bool  // the error wraps ErrArtifactNotEmbedded
		wantIs     error // the error wraps this one, when set
	}{
		{name: "no artifact"},
		{name: "embedded data", artifact: withFields(embeddedArtifact("payload"), map[string]any{"urls": urls}), want: "payload"},
		{
			name:     "data is not checked against its digest",
			artifact: withFields(embeddedArtifact("payload"), map[string]any{"data": base64.StdEncoding.EncodeToString([]byte("changed"))}),
			want:     "changed",
		},
		{
			name:     "data without a digest",
			artifact: map[string]any{"data": base64.StdEncoding.EncodeToString([]byte("payload"))},
			wantErr:  true, wantIs: descriptor.ErrUnsupportedDigest,
		},
		{name: "embedded json", artifact: map[string]any{"json": map[string]any{"name": "card"}, "urls": urls, "digest": testDigest}, want: `{"name":"card"}`},
		{name: "linked only", artifact: map[string]any{"urls": urls, "digest": testDigest}, wantErr: true, wantLinked: true},
		{name: "linked only, without a digest", artifact: map[string]any{"urls": urls}, wantErr: true, wantIs: descriptor.ErrUnsupportedDigest},
		{name: "null json is not embedded", artifact: map[string]any{"json": nil, "urls": urls, "digest": testDigest}, wantErr: true, wantLinked: true},
		{name: "neither embedded nor linked", artifact: map[string]any{"media_type": a2aMediaType}, wantErr: true, wantIs: descriptor.ErrNoPayload},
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

			if tt.wantIs != nil && !errors.Is(err, tt.wantIs) {
				t.Errorf("error %v does not wrap %v", err, tt.wantIs)
			}

			if err != nil && !strings.Contains(err.Error(), A2AModuleName) {
				t.Errorf("Error %q does not name module %q", err, A2AModuleName)
			}
		})
	}
}
