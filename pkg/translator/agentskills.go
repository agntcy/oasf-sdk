// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package translator

import (
	"errors"
	"fmt"
	"maps"
	"sort"
	"strconv"
	"strings"
	"time"

	recordutil "github.com/agntcy/oasf-sdk/pkg/record"
	yaml "go.yaml.in/yaml/v3"
	"google.golang.org/protobuf/types/known/structpb"
)

const agentSkillsMediaType = "application/agent-skills+md"

const (
	AgentSkillsModuleName = "core/language_model/agentskills"
	agentSkillsModuleID   = 10302
)

const (
	frontmatterParts    = 3
	frontmatterMinParts = 3
	yamlMappingPairSize = 2
)

// RecordToSkillMarkdown returns the full SKILL.md content for a record containing
// the agentskills module (name: "core/language_model/agentskills").
//
// If the module has an artifact, the SKILL.md comes only from it: the original SKILL.md
// (including its body) is decoded from artifact.data and returned directly. An artifact
// that only links the SKILL.md (artifact.urls) returns an error wrapping
// ErrArtifactNotEmbedded; resolve the link, check the bytes with descriptor.Verify, and call
// again with artifact.data set.
// Only a record before schema 1.2.0 whose module has no artifact gets a SKILL.md
// reconstructed from the stored manifest (frontmatter only, no body). From 1.2.0 a
// module without an artifact returns an error.
func RecordToSkillMarkdown(record *structpb.Struct) (string, error) {
	if record == nil {
		return "", errors.New("record is nil")
	}

	found, moduleStruct := recordutil.GetModule(record, AgentSkillsModuleName)
	if !found || moduleStruct == nil {
		return "", errors.New("agentskills module not found in record")
	}

	mediaType := moduleStruct.GetFields()["artifact"].GetStructValue().GetFields()["media_type"].GetStringValue()
	if mediaType == agentSkillsBundleMediaType {
		return "", fmt.Errorf("record artifact is %q; SKILL.md cannot be extracted directly from a bundle archive", mediaType)
	}

	// When the module has an artifact, return the full original SKILL.md from it, never a rebuilt one.
	raw, hasArtifact, err := artifactDataBytes(moduleStruct)
	if err != nil {
		return "", err
	}

	if hasArtifact {
		return string(raw), nil
	}

	if !legacyPayloadInData(record) {
		return "", errors.New("agentskills module has no artifact: from schema 1.2.0 the SKILL.md is only in module.artifact")
	}

	moduleData := moduleStruct.GetFields()["data"].GetStructValue()

	return buildSkillMarkdownFromManifest(moduleData)
}

// buildSkillMarkdownFromManifest reconstructs a SKILL.md frontmatter string from the
// skill_manifest stored in the agentskills module data. Used as fallback only when no artifact is present.
func buildSkillMarkdownFromManifest(moduleData *structpb.Struct) (string, error) {
	manifestField := moduleData.GetFields()["skill_manifest"]
	if manifestField == nil {
		return "", errors.New("skill_manifest is missing")
	}

	manifest := manifestField.GetStructValue()
	if manifest == nil {
		return "", errors.New("skill_manifest is not a struct")
	}

	manifestMap := manifest.AsMap()
	name := getString(manifestMap, "name")
	description := getString(manifestMap, "description")

	if name == "" || description == "" {
		return "", errors.New("manifest must include name and description")
	}

	license := getString(manifestMap, "license")
	version := getString(manifestMap, "version")
	compatibilityItems := getStringSlice(manifestMap, "compatibility")
	compatibility := strings.Join(compatibilityItems, ", ")
	allowedTools := getStringSlice(manifestMap, "allowed_tools")
	metadata := getStringMap(manifestMap, "frontmatter_metadata")

	// Ensure version appears in metadata (not as a top-level frontmatter key per spec).
	if version != "" {
		if _, ok := metadata["version"]; !ok {
			metadata["version"] = version
		}
	}

	return renderSkillMarkdownFrontmatter(name, description, license, compatibility, allowedTools, metadata), nil
}

// renderSkillMarkdownFrontmatter renders the YAML frontmatter block for a SKILL.md file.
func renderSkillMarkdownFrontmatter(name, description, license, compatibility string, allowedTools []string, metadata map[string]string) string {
	lines := []string{"---"}
	lines = append(lines, "name: "+yamlScalar(name))
	lines = append(lines, "description: "+yamlScalar(description))

	if license != "" {
		lines = append(lines, "license: "+yamlScalar(license))
	}

	if compatibility != "" {
		lines = append(lines, "compatibility: "+yamlScalar(compatibility))
	}

	if len(allowedTools) > 0 {
		lines = append(lines, "allowed-tools: "+strings.Join(allowedTools, " "))
	}

	if len(metadata) > 0 {
		lines = append(lines, "metadata:")

		keys := make([]string, 0, len(metadata))
		for key := range metadata {
			keys = append(keys, key)
		}

		sort.Strings(keys)

		for _, key := range keys {
			lines = append(lines, "  "+key+": "+yamlScalar(metadata[key]))
		}
	}

	lines = append(lines, "---")
	lines = append(lines, "")

	return strings.Join(lines, "\n") + "\n"
}

// SkillMarkdownToRecord converts a SKILL.md file content into an OASF-compliant record.
// The input must be wrapped as {"skillMarkdown": "<content>"}.
// Generates records using the specified schema version (via WithVersion option) or the default schema version.
func SkillMarkdownToRecord(skillData *structpb.Struct, opts ...TranslatorOption) (*structpb.Struct, error) {
	content, err := extractSkillMarkdown(skillData)
	if err != nil {
		return nil, err
	}

	return skillToRecord(content, []byte(content), agentSkillsMediaType, opts...)
}

func skillToRecord(content string, artifactPayload []byte, artifactMediaType string, opts ...TranslatorOption) (*structpb.Struct, error) {
	parsed, err := parseSkillMarkdownContent(content)
	if err != nil {
		return nil, fmt.Errorf("failed to parse SKILL.md content: %w", err)
	}

	options := &translatorOptions{}
	for _, opt := range opts {
		opt(options)
	}

	// version is not a spec frontmatter field; source it from metadata["version"].
	recordVersion := resolveRecordVersion(parsed.metadata["version"], options.recordVersion)

	var sourceAuthors []string
	if author := parsed.metadata["author"]; author != "" {
		sourceAuthors = []string{author}
	}

	authors := authorsToValues(resolveRecordAuthors(sourceAuthors, options.authors))
	manifestFields := buildManifestFields(parsed, recordVersion)
	moduleDataFields := buildModuleDataFields(manifestFields)

	artifactStruct := buildArtifactDescriptor(artifactPayload, artifactMediaType)
	agentSkillsModule := buildAgentSkillsModule(moduleDataFields, artifactStruct)

	schemaVersion, err := resolveSchemaVersion(options)
	if err != nil {
		return nil, err
	}

	return buildRecord(parsed.name, parsed.description, schemaVersion.Original(), recordVersion, authors, agentSkillsModule), nil
}

func authorsToValues(authors []string) []*structpb.Value {
	values := make([]*structpb.Value, 0, len(authors))
	for _, author := range authors {
		values = append(values, &structpb.Value{
			Kind: &structpb.Value_StringValue{StringValue: author},
		})
	}

	return values
}

func buildManifestFields(parsed skillMarkdownFields, version string) map[string]*structpb.Value {
	fields := map[string]*structpb.Value{
		"name":        {Kind: &structpb.Value_StringValue{StringValue: parsed.name}},
		"description": {Kind: &structpb.Value_StringValue{StringValue: parsed.description}},
	}

	if parsed.license != "" {
		fields["license"] = &structpb.Value{Kind: &structpb.Value_StringValue{StringValue: parsed.license}}
	}

	fields["version"] = &structpb.Value{Kind: &structpb.Value_StringValue{StringValue: version}}

	if parsed.compatibility != "" {
		fields["compatibility"] = &structpb.Value{
			Kind: &structpb.Value_ListValue{
				ListValue: &structpb.ListValue{
					Values: []*structpb.Value{
						{Kind: &structpb.Value_StringValue{StringValue: parsed.compatibility}},
					},
				},
			},
		}
	}

	if len(parsed.allowedTools) > 0 {
		toolValues := make([]*structpb.Value, 0, len(parsed.allowedTools))
		for _, tool := range parsed.allowedTools {
			toolValues = append(toolValues, &structpb.Value{Kind: &structpb.Value_StringValue{StringValue: tool}})
		}

		fields["allowed_tools"] = &structpb.Value{
			Kind: &structpb.Value_ListValue{ListValue: &structpb.ListValue{Values: toolValues}},
		}
	}

	if len(parsed.metadata) > 0 {
		metaFields := make(map[string]*structpb.Value, len(parsed.metadata))
		for k, v := range parsed.metadata {
			metaFields[k] = &structpb.Value{Kind: &structpb.Value_StringValue{StringValue: v}}
		}

		fields["frontmatter_metadata"] = &structpb.Value{
			Kind: &structpb.Value_StructValue{StructValue: &structpb.Struct{Fields: metaFields}},
		}
	}

	return fields
}

func buildModuleDataFields(manifestFields map[string]*structpb.Value) map[string]*structpb.Value {
	return map[string]*structpb.Value{
		"skill_file": {Kind: &structpb.Value_StringValue{StringValue: "SKILL.md"}},
		"skill_manifest": {
			Kind: &structpb.Value_StructValue{StructValue: &structpb.Struct{Fields: manifestFields}},
		},
	}
}

func buildAgentSkillsModule(moduleDataFields map[string]*structpb.Value, artifactStruct *structpb.Struct) *structpb.Struct {
	return &structpb.Struct{
		Fields: map[string]*structpb.Value{
			"name":     {Kind: &structpb.Value_StringValue{StringValue: AgentSkillsModuleName}},
			"id":       {Kind: &structpb.Value_NumberValue{NumberValue: agentSkillsModuleID}},
			"data":     {Kind: &structpb.Value_StructValue{StructValue: &structpb.Struct{Fields: moduleDataFields}}},
			"artifact": {Kind: &structpb.Value_StructValue{StructValue: artifactStruct}},
		},
	}
}

func buildRecord(name, description, schemaVersion, version string, authors []*structpb.Value, module *structpb.Struct) *structpb.Struct {
	return &structpb.Struct{
		Fields: map[string]*structpb.Value{
			"name":           {Kind: &structpb.Value_StringValue{StringValue: name}},
			"schema_version": {Kind: &structpb.Value_StringValue{StringValue: schemaVersion}},
			"version":        {Kind: &structpb.Value_StringValue{StringValue: version}},
			"description":    {Kind: &structpb.Value_StringValue{StringValue: description}},
			"authors": {
				Kind: &structpb.Value_ListValue{ListValue: &structpb.ListValue{Values: authors}},
			},
			"created_at": {Kind: &structpb.Value_StringValue{StringValue: time.Now().UTC().Format(time.RFC3339)}},
			"skills": {
				Kind: &structpb.Value_ListValue{ListValue: &structpb.ListValue{Values: []*structpb.Value{}}},
			},
			"domains": {
				Kind: &structpb.Value_ListValue{ListValue: &structpb.ListValue{Values: []*structpb.Value{}}},
			},
			"modules": {
				Kind: &structpb.Value_ListValue{
					ListValue: &structpb.ListValue{
						Values: []*structpb.Value{
							{Kind: &structpb.Value_StructValue{StructValue: module}},
						},
					},
				},
			},
		},
	}
}

// skillMarkdownFields holds the parsed frontmatter fields from a SKILL.md file.
type skillMarkdownFields struct {
	name          string
	description   string
	license       string
	compatibility string
	allowedTools  []string
	metadata      map[string]string
}

// skillFrontmatterYAML is the YAML shape of a SKILL.md frontmatter block.
// Descriptions are decoded with a real YAML parser so folded/literal block
// scalars (`>`, `>-`, `|`, `|-`) become the folded text rather than the
// indicator itself.
type skillFrontmatterYAML struct {
	Name          string        `yaml:"name"`
	Description   string        `yaml:"description"`
	License       string        `yaml:"license"`
	Compatibility string        `yaml:"compatibility"`
	AllowedTools  string        `yaml:"allowed-tools"`
	Metadata      yamlStringMap `yaml:"metadata"`
}

// yamlStringMap unmarshals a YAML mapping to map[string]string using each
// scalar's original text, so values like `version: 1.0` stay "1.0".
type yamlStringMap map[string]string

func (m *yamlStringMap) UnmarshalYAML(value *yaml.Node) error {
	if value == nil || value.Tag == "!!null" {
		return nil
	}

	if value.Kind != yaml.MappingNode {
		return fmt.Errorf("metadata must be a mapping, got %s", value.ShortTag())
	}

	out := make(map[string]string, len(value.Content)/yamlMappingPairSize)
	for i := 0; i+1 < len(value.Content); i += yamlMappingPairSize {
		out[value.Content[i].Value] = yamlNodeString(value.Content[i+1])
	}

	*m = out

	return nil
}

func yamlNodeString(n *yaml.Node) string {
	if n == nil {
		return ""
	}

	if n.Kind == yaml.ScalarNode {
		return n.Value
	}

	var decoded any
	if err := n.Decode(&decoded); err != nil {
		return n.Value
	}

	if s, ok := decoded.(string); ok {
		return s
	}

	return fmt.Sprint(decoded)
}

// parseSkillMarkdownContent parses a SKILL.md and returns its spec-defined frontmatter fields.
// Spec frontmatter fields: name, description, license, compatibility, allowed-tools, metadata.
// There is no top-level version field in the spec; version lives inside metadata.
func parseSkillMarkdownContent(content string) (skillMarkdownFields, error) {
	frontmatter, err := extractSkillFrontmatter(content)
	if err != nil {
		return skillMarkdownFields{}, err
	}

	var parsed skillFrontmatterYAML
	if err := yaml.Unmarshal([]byte(frontmatter), &parsed); err != nil {
		return skillMarkdownFields{}, fmt.Errorf("parse SKILL.md frontmatter: %w", err)
	}

	result := skillMarkdownFields{
		name:          strings.TrimSpace(parsed.Name),
		description:   strings.TrimSpace(parsed.Description),
		license:       strings.TrimSpace(parsed.License),
		compatibility: strings.TrimSpace(parsed.Compatibility),
		allowedTools:  strings.Fields(parsed.AllowedTools),
		metadata:      map[string]string(parsed.Metadata),
	}
	if result.metadata == nil {
		result.metadata = map[string]string{}
	}

	if result.name == "" || result.description == "" {
		return skillMarkdownFields{}, errors.New("SKILL.md must include name and description in frontmatter")
	}

	return result, nil
}

func extractSkillFrontmatter(content string) (string, error) {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")

	sections := strings.SplitN(normalized, "---", frontmatterParts)
	if len(sections) < frontmatterMinParts {
		return "", errors.New("invalid SKILL.md: missing frontmatter delimiters")
	}

	return strings.TrimSpace(sections[1]), nil
}

func getString(data map[string]any, key string) string {
	if value, ok := data[key]; ok {
		if str, ok := value.(string); ok {
			return str
		}
	}

	return ""
}

func getStringSlice(data map[string]any, key string) []string {
	value, ok := data[key]
	if !ok {
		return nil
	}

	switch typed := value.(type) {
	case []string:
		return append([]string{}, typed...)
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			if str, ok := item.(string); ok {
				result = append(result, str)
			}
		}

		return result
	default:
		return nil
	}
}

func getStringMap(data map[string]any, key string) map[string]string {
	value, ok := data[key]
	if !ok {
		return map[string]string{}
	}

	metadata := map[string]string{}
	if rawMap, ok := value.(map[string]any); ok {
		maps.Copy(metadata, toStringMap(rawMap))

		return metadata
	}

	if rawMap, ok := value.(map[string]string); ok {
		maps.Copy(metadata, rawMap)
	}

	return metadata
}

func toStringMap(rawMap map[string]any) map[string]string {
	metadata := make(map[string]string, len(rawMap))
	for k, v := range rawMap {
		metadata[k] = fmt.Sprint(v)
	}

	return metadata
}

func yamlScalar(value string) string {
	if value == "" {
		return "\"\""
	}

	if strings.ContainsAny(value, ":#\n") || strings.HasPrefix(value, " ") || strings.HasSuffix(value, " ") {
		return strconv.Quote(value)
	}

	return value
}
