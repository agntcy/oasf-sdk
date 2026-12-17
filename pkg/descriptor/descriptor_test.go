// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package descriptor

import (
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"hash"
	"strings"
	"testing"

	typesv1 "buf.build/gen/go/agntcy/oasf/protocolbuffers/go/agntcy/oasf/types/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

// The digests are computed with crypto, not go-digest, so that they check it.
var (
	payload = []byte("# skill\n")
	sha256D = hexDigest("sha256", sha256.New())
	sha384D = hexDigest("sha384", sha512.New384())
	sha512D = hexDigest("sha512", sha512.New())
	link    = []string{"https://example.com/SKILL.md"}
)

func hexDigest(algorithm string, h hash.Hash) string {
	h.Write(payload)

	return algorithm + ":" + hex.EncodeToString(h.Sum(nil))
}

func TestValidDigest(t *testing.T) {
	for _, d := range []string{sha256D, sha384D, sha512D} {
		if !ValidDigest(d) {
			t.Errorf("ValidDigest(%q) = false, want true", d)
		}
	}

	for _, d := range []string{
		"",
		"sha256",
		"sha256:",
		":" + strings.Repeat("a", 64),
		"md5:" + strings.Repeat("a", 32),
		strings.ToUpper(sha256D),
		"sha256:" + strings.ToUpper(strings.TrimPrefix(sha256D, "sha256:")),
		"sha256:" + strings.Repeat("a", 63),
		"sha256:" + strings.Repeat("g", 64),
		"sha384:" + strings.Repeat("a", 64),
		sha256D + "\n",
	} {
		if ValidDigest(d) {
			t.Errorf("ValidDigest(%q) = true, want false", d)
		}
	}
}

func TestVerify(t *testing.T) {
	size := uint64(len(payload))

	other := sha256.Sum256([]byte("other"))

	for _, tc := range []struct {
		name    string
		payload []byte
		digest  string
		size    uint64
		wantErr error
		wantMsg string
	}{
		{name: "sha256", payload: payload, digest: sha256D, size: size},
		{name: "sha384", payload: payload, digest: sha384D, size: size},
		{name: "sha512", payload: payload, digest: sha512D, size: size},
		{name: "size zero is not checked", payload: payload, digest: sha256D},
		{
			name: "digest mismatch", payload: []byte("other"), digest: sha256D, wantErr: ErrDigestMismatch,
			wantMsg: ErrDigestMismatch.Error() + ": got sha256:" + hex.EncodeToString(other[:]) + ", want " + sha256D,
		},
		{name: "sha512 digest mismatch", payload: []byte("other"), digest: sha512D, wantErr: ErrDigestMismatch},
		{
			name: "size mismatch", payload: payload, digest: sha256D, size: 1, wantErr: ErrSizeMismatch,
			wantMsg: ErrSizeMismatch.Error() + ": got 8 bytes, want 1",
		},
		{name: "unsupported algorithm", payload: payload, digest: "md5:abc", size: 1, wantErr: ErrUnsupportedDigest},
		{name: "uppercase digest", payload: payload, digest: strings.ToUpper(sha256D), wantErr: ErrUnsupportedDigest},
		{name: "empty digest", payload: payload, wantErr: ErrUnsupportedDigest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Verify(&typesv1.Descriptor{Digest: tc.digest, Size: tc.size}, tc.payload)
			if !errors.Is(err, tc.wantErr) || (tc.wantErr == nil) != (err == nil) {
				t.Fatalf("Verify() error = %v, want %v", err, tc.wantErr)
			}

			if tc.wantMsg != "" && err.Error() != tc.wantMsg {
				t.Errorf("Verify() error = %q, want %q", err, tc.wantMsg)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		name       string
		descriptor *typesv1.Descriptor
		wantErr    error
	}{
		{name: "embedded", descriptor: &typesv1.Descriptor{Digest: sha256D, Data: payload}},
		{name: "linked", descriptor: &typesv1.Descriptor{Digest: sha256D, Urls: link}},
		{name: "embedded data that does not hash to the digest", descriptor: &typesv1.Descriptor{Digest: sha256D, Data: []byte("tampered")}},
		{name: "linked, without a digest", descriptor: &typesv1.Descriptor{Urls: link}, wantErr: ErrUnsupportedDigest},
		{name: "linked, with an unsupported digest", descriptor: &typesv1.Descriptor{Digest: "md5:abc", Urls: link}, wantErr: ErrUnsupportedDigest},
		{name: "no payload", descriptor: &typesv1.Descriptor{Digest: sha256D}, wantErr: ErrNoPayload},
		{name: "no descriptor", wantErr: ErrNoPayload},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := Validate(tc.descriptor); !errors.Is(err, tc.wantErr) || (tc.wantErr == nil) != (err == nil) {
				t.Errorf("Validate() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestPayload(t *testing.T) {
	document, err := structpb.NewStruct(map[string]any{"specVersion": "1.0", "entries": []any{}})
	if err != nil {
		t.Fatal(err)
	}

	size := uint64(len(payload))

	for _, tc := range []struct {
		name       string
		descriptor *typesv1.Descriptor
		want       string
		wantErr    error
	}{
		{name: "embedded data", descriptor: &typesv1.Descriptor{Digest: sha256D, Size: size, Data: payload}, want: string(payload)},
		{name: "embedded and linked", descriptor: &typesv1.Descriptor{Digest: sha256D, Size: size, Data: payload, Urls: link}, want: string(payload)},
		{name: "json, encoded", descriptor: &typesv1.Descriptor{Digest: sha256D, Json: document, Urls: link}, want: `{"entries":[],"specVersion":"1.0"}`},
		{name: "data is not checked against the digest", descriptor: &typesv1.Descriptor{Digest: sha256D, Data: []byte("tampered")}, want: "tampered"},
		{name: "data is not checked against the size", descriptor: &typesv1.Descriptor{Digest: sha256D, Size: 1, Data: payload}, want: string(payload)},
		{name: "data without a digest", descriptor: &typesv1.Descriptor{Data: payload}, wantErr: ErrUnsupportedDigest},
		{name: "linked only", descriptor: &typesv1.Descriptor{Digest: sha256D, Size: size, Urls: link}, wantErr: ErrNotEmbedded},
		{name: "linked only, without a digest", descriptor: &typesv1.Descriptor{Urls: link}, wantErr: ErrUnsupportedDigest},
		{name: "no payload", descriptor: &typesv1.Descriptor{Digest: sha256D, Size: size}, wantErr: ErrNoPayload},
		{name: "no descriptor", wantErr: ErrNoPayload},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Payload(tc.descriptor)
			if !errors.Is(err, tc.wantErr) || (tc.wantErr == nil) != (err == nil) {
				t.Fatalf("Payload() error = %v, want %v", err, tc.wantErr)
			}

			if string(got) != tc.want {
				t.Errorf("Payload() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLinkedEmbedded(t *testing.T) {
	document, err := structpb.NewStruct(map[string]any{})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name             string
		descriptor       *typesv1.Descriptor
		linked, embedded bool
	}{
		{name: "nil"},
		{name: "empty", descriptor: &typesv1.Descriptor{}},
		{name: "data", descriptor: &typesv1.Descriptor{Data: payload}, embedded: true},
		{name: "json", descriptor: &typesv1.Descriptor{Json: document}, embedded: true},
		{name: "urls", descriptor: &typesv1.Descriptor{Urls: link}, linked: true},
		{name: "both", descriptor: &typesv1.Descriptor{Data: payload, Urls: link}, linked: true, embedded: true},
	} {
		if got := Linked(tc.descriptor); got != tc.linked {
			t.Errorf("%s: Linked() = %v, want %v", tc.name, got, tc.linked)
		}

		if got := Embedded(tc.descriptor); got != tc.embedded {
			t.Errorf("%s: Embedded() = %v, want %v", tc.name, got, tc.embedded)
		}
	}
}
