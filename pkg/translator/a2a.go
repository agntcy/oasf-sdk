// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package translator

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	recordutil "github.com/agntcy/oasf-sdk/pkg/record"
	"google.golang.org/protobuf/types/known/structpb"
)

// RecordToA2A translates a record into an A2A card structure.
// Supports OASF versions 0.7.0, 0.8.0, and 1.0.0.
// Returns the A2A card data as a structpb.Struct, preserving all fields
// from the A2A protocol definition to prevent schema drift.
//
// Card source:
//  1. module.artifact – when the module has an artifact, the card comes only from it:
//     artifact.data holds the base64-encoded original card JSON (lossless round-trip),
//     or artifact.json holds the card as a JSON object.
//     An artifact that only links the card (artifact.urls) returns an error wrapping
//     ErrArtifactNotEmbedded; resolve the link, check the bytes with descriptor.Verify,
//     and call again with artifact.data set.
//  2. module.data.card_data – only for records before schema 1.2.0 whose module has no artifact.
//     From 1.2.0 a module without an artifact returns an error.
func RecordToA2A(record *structpb.Struct) (*structpb.Struct, error) {
	// Try "integration/a2a" (0.8.0, 1.0.0) first, then fall back to "runtime/a2a" (0.7.0).
	found, a2aModule := recordutil.GetModule(record, A2AModuleName)
	if !found {
		found, a2aModule = recordutil.GetModule(record, "runtime/a2a")
	}

	if !found {
		return nil, errors.New("A2A module not found in record")
	}

	// When the module has an artifact, the card comes only from it: never from card_data.
	card, hasArtifact, err := structFromArtifactData(a2aModule)
	if err != nil {
		return nil, err
	}

	if hasArtifact {
		return card, nil
	}

	if !legacyPayloadInData(record) {
		return nil, errors.New("A2A module has no artifact: from schema 1.2.0 the card is only in module.artifact")
	}

	a2aModuleData := a2aModule.GetFields()["data"].GetStructValue()

	if cardDataVal, ok := a2aModuleData.GetFields()["card_data"]; ok {
		if cardData := cardDataVal.GetStructValue(); cardData != nil && len(cardData.GetFields()) > 0 {
			return cardData, nil
		}
	}

	return nil, errors.New("A2A card data not found in module")
}

// a2aModuleData returns the A2A module data and the media type of the card's artifact.
// The data conforms to the OASF A2A data schema: card_schema_version, then the url and
// supported_protocols index fields from 1.2.0 (artifactOnly), or the inline card_data copy before it.
func a2aModuleData(card *structpb.Struct, cardMap map[string]any, artifactOnly bool) (*structpb.Struct, string, error) {
	data := &structpb.Struct{
		Fields: map[string]*structpb.Value{
			"card_schema_version": structpb.NewStringValue(A2ACardSchemaVersion),
		},
	}

	if !artifactOnly {
		data.Fields["card_data"] = structpb.NewStructValue(card)

		return data, a2aMediaType, nil
	}

	cardURL, protocols := a2aIndexFields(cardMap)
	if cardURL != "" {
		data.Fields["url"] = structpb.NewStringValue(cardURL)
	}

	if len(protocols) > 0 {
		values := make([]any, len(protocols))
		for i, p := range protocols {
			values[i] = p
		}

		list, err := structpb.NewList(values)
		if err != nil {
			return nil, "", fmt.Errorf("failed to build supported_protocols: %w", err)
		}

		data.Fields["supported_protocols"] = structpb.NewListValue(list)
	}

	return data, A2ACatalogMediaType, nil
}

// A2AToRecord translates an A2A card data back into an OASF-compliant record format.
// Generates records using the specified schema version (via WithVersion option) or the default schema version.
// The version must be 1.x.x format. Accepts both wrapped format ({"a2aCard": {...}}) and unwrapped format (direct card object).
//
// The card is stored in module.artifact. From schema version 1.2.0 (prereleases such as 1.2.0-dev included)
// it lives only there, with media type application/a2a-agent-card+json, and module.data only indexes it
// ({card_schema_version, url, supported_protocols}); earlier versions also keep an inline copy in module.data.card_data.
func A2AToRecord(a2aData *structpb.Struct, opts ...TranslatorOption) (*structpb.Struct, error) { //nolint:cyclop
	// Extract the a2aCard from the input data - handle both wrapped and unwrapped formats
	var A2ACardStruct *structpb.Struct

	if a2aCardVal, ok := a2aData.GetFields()["a2aCard"]; ok {
		// Wrapped format: {"a2aCard": {...}}
		A2ACardStruct = a2aCardVal.GetStructValue()
		if A2ACardStruct == nil {
			return nil, errors.New("'a2aCard' is not a struct")
		}
	} else {
		// Unwrapped format: direct card object
		A2ACardStruct = a2aData
	}

	// Convert A2A card struct to map for easier access
	cardMap := A2ACardStruct.AsMap()

	options := &translatorOptions{}
	for _, opt := range opts {
		opt(options)
	}

	// Extract name and description from A2A card for record metadata
	cardName := "generated-agent"
	cardDescription := "Agent generated from A2A card"
	sourceVersion := ""

	if name, ok := cardMap["name"]; ok {
		if nameStr, ok := name.(string); ok {
			cardName = nameStr
		}
	}

	if description, ok := cardMap["description"]; ok {
		if descStr, ok := description.(string); ok {
			cardDescription = descStr
		}
	}

	if version, ok := cardMap["version"]; ok {
		if versionStr, ok := version.(string); ok {
			sourceVersion = versionStr
		}
	}

	cardVersion := resolveRecordVersion(sourceVersion, options.recordVersion)

	var sourceAuthors []string

	if provider, ok := cardMap["provider"].(map[string]any); ok {
		if org, ok := provider["organization"].(string); ok && org != "" {
			sourceAuthors = []string{org}
		}
	}

	authors := resolveRecordAuthors(sourceAuthors, options.authors)

	// Use current timestamp for created_at (RFC3339 format)
	// Note: For consistent test results, this could be overridden in test fixtures
	createdAt := time.Now().UTC().Format(time.RFC3339)

	schemaVersion, err := resolveSchemaVersion(options)
	if err != nil {
		return nil, err
	}

	// From 1.2.0 the card lives only in the module artifact, and the module data only indexes it.
	A2AModuleData, artifactMediaType, err := a2aModuleData(A2ACardStruct, cardMap, schemaVersion.GreaterThanEqual(artifactOnlySince))
	if err != nil {
		return nil, err
	}

	// Build module fields and attach the artifact containing the original A2A card JSON.
	A2AModuleFields := map[string]*structpb.Value{
		"name": {
			Kind: &structpb.Value_StringValue{StringValue: A2AModuleName},
		},
		"data": {
			Kind: &structpb.Value_StructValue{StructValue: A2AModuleData},
		},
	}

	raw, err := json.Marshal(A2ACardStruct.AsMap())
	if err != nil {
		return nil, fmt.Errorf("failed to marshal A2A card: %w", err)
	}

	A2AModuleFields["artifact"] = structpb.NewStructValue(buildArtifactDescriptor(raw, artifactMediaType))

	// Create the A2A module with schema-compliant data
	A2AModule := &structpb.Struct{
		Fields: A2AModuleFields,
	}

	// Create the modules list
	modulesList := &structpb.ListValue{
		Values: []*structpb.Value{
			{
				Kind: &structpb.Value_StructValue{StructValue: A2AModule},
			},
		},
	}

	// Create OASF-compliant record with all required fields
	record := &structpb.Struct{
		Fields: map[string]*structpb.Value{
			"name": {
				Kind: &structpb.Value_StringValue{StringValue: cardName},
			},
			"schema_version": {
				Kind: &structpb.Value_StringValue{StringValue: schemaVersion.Original()},
			},
			"version": {
				Kind: &structpb.Value_StringValue{StringValue: cardVersion},
			},
			"description": {
				Kind: &structpb.Value_StringValue{StringValue: cardDescription},
			},
			"authors": {
				Kind: &structpb.Value_ListValue{
					ListValue: &structpb.ListValue{
						Values: func() []*structpb.Value {
							authorValues := make([]*structpb.Value, 0, len(authors))
							for _, author := range authors {
								authorValues = append(authorValues, &structpb.Value{
									Kind: &structpb.Value_StringValue{StringValue: author},
								})
							}

							return authorValues
						}(),
					},
				},
			},
			"created_at": {
				Kind: &structpb.Value_StringValue{StringValue: createdAt},
			},
			"skills": {
				Kind: &structpb.Value_ListValue{
					ListValue: &structpb.ListValue{
						Values: []*structpb.Value{},
					},
				},
			},
			"domains": {
				Kind: &structpb.Value_ListValue{
					ListValue: &structpb.ListValue{
						Values: []*structpb.Value{},
					},
				},
			},
			"modules": {
				Kind: &structpb.Value_ListValue{ListValue: modulesList},
			},
		},
	}

	return record, nil
}

const a2aMediaType = "application/json"

// a2aIndexFields derives the indexed url and supported protocols from an A2A card.
// v1.0 cards list supportedInterfaces[{url, protocolBinding}]; v0.3 cards carry url,
// preferredTransport (default JSONRPC) and additionalInterfaces[{url, transport}].
// Values that cannot be derived are returned empty.
func a2aIndexFields(card map[string]any) (string, []string) {
	var (
		cardURL   string
		protocols []string
	)

	add := func(p any) {
		if s, ok := p.(string); ok && s != "" && !slices.Contains(protocols, s) {
			protocols = append(protocols, s)
		}
	}

	if ifaces, ok := card["supportedInterfaces"].([]any); ok && len(ifaces) > 0 {
		for i, raw := range ifaces {
			iface, _ := raw.(map[string]any)
			if u, ok := iface["url"].(string); ok && i == 0 {
				cardURL = u
			}

			add(iface["protocolBinding"])
		}

		return cardURL, protocols
	}

	cardURL, _ = card["url"].(string)

	if pt, ok := card["preferredTransport"].(string); ok && pt != "" {
		add(pt)
	} else if cardURL != "" {
		add("JSONRPC") // v0.3 default transport, only meaningful when the card has an endpoint
	}

	if extra, ok := card["additionalInterfaces"].([]any); ok {
		for _, raw := range extra {
			iface, _ := raw.(map[string]any)
			add(iface["transport"])
		}
	}

	return cardURL, protocols
}
