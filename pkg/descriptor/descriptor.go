// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

// Package descriptor reads the payload of an OASF artifact descriptor
// (module.artifact), which is embedded (data, or json) or linked (urls).
//
// Validate and Payload check the descriptor itself: that it carries a payload
// and a digest Verify can use. They do not compare payload bytes with the
// digest. A caller that fetches a linked payload, or relies on an embedded one,
// checks the bytes with Verify.
package descriptor

import (
	_ "crypto/sha256" // registers sha256 for go-digest
	_ "crypto/sha512" // registers sha384 and sha512 for go-digest
	"encoding/json"
	"errors"
	"fmt"

	typesv1 "buf.build/gen/go/agntcy/oasf/protocolbuffers/go/agntcy/oasf/types/v1"
	"github.com/opencontainers/go-digest"
)

var (
	// ErrNotEmbedded is returned for a descriptor that links its payload
	// (urls) without embedding it (data or json). Fetch it from one of the
	// urls and check it with Verify.
	ErrNotEmbedded = errors.New("artifact payload is linked, not embedded")
	// ErrNoPayload is returned for a descriptor with neither data, json nor urls.
	ErrNoPayload = errors.New("artifact has neither data, json nor urls")
	// ErrUnsupportedDigest is returned for a digest other than sha256, sha384
	// or sha512 in lowercase hex.
	ErrUnsupportedDigest = errors.New("unsupported artifact digest")
	// ErrDigestMismatch is returned for a payload that does not hash to the digest.
	ErrDigestMismatch = errors.New("artifact payload does not match its digest")
	// ErrSizeMismatch is returned for a payload whose length is not the size.
	ErrSizeMismatch = errors.New("artifact payload does not match its size")
)

// Linked reports whether the descriptor names at least one location of its payload.
func Linked(d *typesv1.Descriptor) bool {
	return len(d.GetUrls()) > 0
}

// Embedded reports whether the descriptor carries its payload inline.
func Embedded(d *typesv1.Descriptor) bool {
	return len(d.GetData()) > 0 || d.GetJson() != nil
}

// Validate checks the descriptor, not its payload: it must embed or link a
// payload (ErrNoPayload otherwise) and name a digest Verify accepts
// (ErrUnsupportedDigest otherwise).
func Validate(d *typesv1.Descriptor) error {
	if !Embedded(d) && !Linked(d) {
		return ErrNoPayload
	}

	if !ValidDigest(d.GetDigest()) {
		return fmt.Errorf("%w %q", ErrUnsupportedDigest, d.GetDigest())
	}

	return nil
}

// Payload returns the payload a valid descriptor embeds: its data, or else its
// json, encoded with encoding/json. It returns the error from Validate for an
// invalid descriptor, and ErrNotEmbedded for one that only links its payload.
// The payload is not checked against the digest; use Verify for that.
func Payload(d *typesv1.Descriptor) ([]byte, error) {
	if err := Validate(d); err != nil {
		return nil, err
	}

	switch {
	case len(d.GetData()) > 0:
		return d.GetData(), nil
	case d.GetJson() != nil:
		payload, err := json.Marshal(d.GetJson().AsMap())
		if err != nil {
			return nil, fmt.Errorf("encode artifact json: %w", err)
		}

		return payload, nil
	default:
		return nil, ErrNotEmbedded
	}
}

// Verify checks payload against the descriptor's digest and, unless it is
// zero, its size. The error wraps ErrUnsupportedDigest, ErrSizeMismatch or
// ErrDigestMismatch.
func Verify(d *typesv1.Descriptor, payload []byte) error {
	want, err := digest.Parse(d.GetDigest())
	if err != nil {
		return fmt.Errorf("%w %q: %w", ErrUnsupportedDigest, d.GetDigest(), err)
	}

	if size := d.GetSize(); size > 0 && uint64(len(payload)) != size {
		return fmt.Errorf("%w: got %d bytes, want %d", ErrSizeMismatch, len(payload), size)
	}

	if got := want.Algorithm().FromBytes(payload); got != want {
		return fmt.Errorf("%w: got %s, want %s", ErrDigestMismatch, got, want)
	}

	return nil
}

// ValidDigest reports whether digest is one Verify accepts: sha256, sha384 or
// sha512 in lowercase hex, as "algorithm:hex".
func ValidDigest(d string) bool {
	return digest.Digest(d).Validate() == nil
}
