// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package translator

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	typesv1 "buf.build/gen/go/agntcy/oasf/protocolbuffers/go/agntcy/oasf/types/v1"
	"github.com/Masterminds/semver/v3"
	"github.com/agntcy/oasf-sdk/pkg/descriptor"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
)

// Constants for repeated strings.
const (
	packageTypeNPM      = "npm"
	packageTypePyPI     = "pypi"
	packageTypeOCI      = "oci"
	packageTypeNuGet    = "nuget"
	packageTypeMCPB     = "mcpb"
	defaultVersion      = "v1.0.0"
	defaultAuthor       = "Unknown"
	connectionTypeStdio = "stdio"
	connectionTypeSSE   = "sse"
	connectionTypeHTTP  = "streamable-http"
)

const (
	MCPModuleName        = "integration/mcp"
	A2AModuleName        = "integration/a2a"
	A2ACardSchemaVersion = "v1.0.0"
	OASFMajorVersion     = 1
	DefaultSchemaVersion = "1.0.0"
)

// artifactOnlySince is the first schema version, prereleases such as "1.2.0-dev"
// included, in which a module's payload lives only in module.artifact and
// module.data only indexes it.
var artifactOnlySince = semver.MustParse("1.2.0-0")

// legacyPayloadInData reports whether a record whose module has no artifact may have its
// payload read from module.data: only a record of a schema version before artifactOnlySince,
// where module.data held it. From artifactOnlySince the payload is only in module.artifact.
func legacyPayloadInData(record *structpb.Struct) bool {
	version, err := semver.NewVersion(record.GetFields()["schema_version"].GetStringValue())

	return err == nil && version.LessThan(artifactOnlySince)
}

// ErrArtifactNotEmbedded is returned, wrapped with the module name, when a module's
// artifact links its payload (artifact.urls) without embedding it (artifact.data or
// artifact.json). Resolve the link, check the bytes with descriptor.Verify, then call
// again with them base64-encoded in artifact.data. Translators validate the artifact
// but do not check its data against the digest. It is descriptor.ErrNotEmbedded.
var ErrArtifactNotEmbedded = descriptor.ErrNotEmbedded

// TranslatorOption is a function that configures translator options.
type TranslatorOption func(*translatorOptions)

// translatorOptions holds the options for translation operations.
type translatorOptions struct {
	version       string
	recordVersion string
	authors       []string
	artifactBytes []byte
}

// ErrArtifactBytesMismatch is returned when the bytes given with WithArtifactBytes are
// not JSON that decodes to the card or server being translated.
var ErrArtifactBytesMismatch = errors.New("artifact bytes do not match the translated input")

// WithVersion sets the schema version to use for translation.
// If not provided, the default version "1.0.0" will be used.
func WithVersion(version string) TranslatorOption {
	return func(opts *translatorOptions) {
		opts.version = version
	}
}

// WithRecordVersion sets the record version field, overriding any version from the source.
func WithRecordVersion(version string) TranslatorOption {
	return func(opts *translatorOptions) {
		opts.recordVersion = version
	}
}

// WithAuthors sets record authors, overriding any authors from the source.
func WithAuthors(authors []string) TranslatorOption {
	return func(opts *translatorOptions) {
		opts.authors = append([]string{}, authors...)
	}
}

// WithArtifactBytes embeds raw, the JSON the input was parsed from, as the module
// artifact instead of an encoding of the parsed value, so the artifact's digest and size
// are those of the published bytes. A2AToRecord uses it for the card and MCPToRecord for
// the server object (not the {"server": ...} wrapper). raw must decode to that same
// value, or they return an error wrapping ErrArtifactBytesMismatch.
func WithArtifactBytes(raw []byte) TranslatorOption {
	return func(opts *translatorOptions) {
		opts.artifactBytes = raw
	}
}

// artifactPayload returns the bytes a module artifact embeds for value: raw when it is
// given and decodes to value, or else value encoded with encoding/json.
func artifactPayload(value *structpb.Struct, raw []byte) ([]byte, error) {
	if raw == nil {
		payload, err := json.Marshal(value.AsMap())
		if err != nil {
			return nil, fmt.Errorf("failed to encode artifact: %w", err)
		}

		return payload, nil
	}

	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrArtifactBytesMismatch, err)
	}

	if !reflect.DeepEqual(decoded, any(value.AsMap())) {
		return nil, ErrArtifactBytesMismatch
	}

	return raw, nil
}

func nonEmptyAuthors(authors []string) []string {
	if len(authors) == 0 {
		return nil
	}

	filtered := make([]string, 0, len(authors))
	for _, author := range authors {
		if author != "" {
			filtered = append(filtered, author)
		}
	}

	return filtered
}

// resolveRecordAuthors returns authors with precedence: WithAuthors > sourceAuthors > defaultAuthor.
func resolveRecordAuthors(sourceAuthors, optionAuthors []string) []string {
	if explicit := nonEmptyAuthors(optionAuthors); len(explicit) > 0 {
		return explicit
	}

	if explicit := nonEmptyAuthors(sourceAuthors); len(explicit) > 0 {
		return explicit
	}

	return []string{defaultAuthor}
}

// resolveRecordVersion returns version with precedence: WithRecordVersion > sourceVersion > defaultVersion.
func resolveRecordVersion(sourceVersion, optionVersion string) string {
	if optionVersion != "" {
		return optionVersion
	}

	if sourceVersion != "" {
		return sourceVersion
	}

	return defaultVersion
}

// resolveSchemaVersion returns the schema version to generate a record for: the one
// set with WithVersion, which must be 1.x.x, or DefaultSchemaVersion.
func resolveSchemaVersion(opts *translatorOptions) (*semver.Version, error) {
	return validateMajorVersion(cmp.Or(opts.version, DefaultSchemaVersion))
}

// buildArtifactDescriptor creates an OCI-like artifact descriptor struct from raw bytes.
// The payload is base64-encoded into the `data` field; `size` and `digest` are derived
// from the raw bytes so they remain verifiable independently of any serialization choice.
func buildArtifactDescriptor(payload []byte, mediaType string) *structpb.Struct {
	encoded := base64.StdEncoding.EncodeToString(payload)
	sum := sha256.Sum256(payload)
	digest := fmt.Sprintf("sha256:%x", sum)

	return &structpb.Struct{
		Fields: map[string]*structpb.Value{
			"media_type": {Kind: &structpb.Value_StringValue{StringValue: mediaType}},
			"size":       {Kind: &structpb.Value_NumberValue{NumberValue: float64(len(payload))}},
			"digest":     {Kind: &structpb.Value_StringValue{StringValue: digest}},
			"data":       {Kind: &structpb.Value_StringValue{StringValue: encoded}},
		},
	}
}

// artifactDataBytes returns the module's artifact payload, embedded either base64-encoded
// in module.artifact.data or as a JSON value in module.artifact.json (returned serialized),
// and whether the module has an artifact at all.
//
// Only a module without an artifact (a legacy record) reports false; callers may then
// fall back to module.data. When the module has an artifact, the payload comes only
// from it, read with descriptor.Payload, which validates the artifact without checking
// its data against the digest: an artifact that only links its payload (artifact.urls)
// returns an error wrapping ErrArtifactNotEmbedded, and an invalid one an error wrapping
// descriptor.ErrNoPayload or descriptor.ErrUnsupportedDigest.
func artifactDataBytes(moduleStruct *structpb.Struct) ([]byte, bool, error) {
	artifact := moduleStruct.GetFields()["artifact"].GetStructValue()
	if artifact == nil {
		return nil, false, nil
	}

	moduleName := moduleStruct.GetFields()["name"].GetStringValue()

	desc, err := artifactDescriptor(artifact)
	if err != nil {
		return nil, true, fmt.Errorf("module %q: %w", moduleName, err)
	}

	payload, err := descriptor.Payload(desc)
	if err != nil {
		return nil, true, fmt.Errorf("module %q: %w", moduleName, err)
	}

	return payload, true, nil
}

// artifactDescriptor reads a module.artifact struct as an OASF descriptor.
func artifactDescriptor(artifact *structpb.Struct) (*typesv1.Descriptor, error) {
	raw, err := protojson.Marshal(artifact)
	if err != nil {
		return nil, fmt.Errorf("failed to encode artifact: %w", err)
	}

	desc := &typesv1.Descriptor{}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(raw, desc); err != nil {
		return nil, fmt.Errorf("invalid artifact: %w", err)
	}

	return desc, nil
}

// structFromArtifactData decodes the module's artifact payload, which must be a JSON object.
// It reports whether the module has an artifact and returns errors as artifactDataBytes does.
func structFromArtifactData(moduleStruct *structpb.Struct) (*structpb.Struct, bool, error) {
	raw, hasArtifact, err := artifactDataBytes(moduleStruct)
	if err != nil || !hasArtifact {
		return nil, hasArtifact, err
	}

	s := &structpb.Struct{}
	if err := protojson.Unmarshal(raw, s); err != nil {
		moduleName := moduleStruct.GetFields()["name"].GetStringValue()

		return nil, true, fmt.Errorf("module %q: artifact payload is not a JSON object: %w", moduleName, err)
	}

	return s, true, nil
}

// validateMajorVersion parses the version string and checks that it has the supported major version.
func validateMajorVersion(versionStr string) (*semver.Version, error) {
	version, err := semver.NewVersion(versionStr)
	if err != nil {
		return nil, fmt.Errorf("failed to parse schema version %s: %w", versionStr, err)
	}

	major := version.Major()
	if major != OASFMajorVersion {
		return nil, fmt.Errorf("unsupported schema version: %s (major version %d not supported, only version 1.x.x is supported for record generation)", versionStr, major)
	}

	return version, nil
}
