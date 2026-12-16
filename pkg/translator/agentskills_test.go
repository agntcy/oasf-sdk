// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package translator

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	recordutil "github.com/agntcy/oasf-sdk/pkg/record"
	"google.golang.org/protobuf/types/known/structpb"
)

const minimalSkillMarkdown = `---
name: simple-skill
description: A simple skill.
---
`

const (
	testSkillVersion         = "1.0"
	testSkillMetadataVersion = "2.0"
)

// buildAgentSkillsRecord constructs a minimal OASF record with an agentskills module
// containing the provided manifest fields. No skill_body — it is not in the schema.
func buildAgentSkillsRecord(t *testing.T, manifestMap map[string]any) *structpb.Struct {
	t.Helper()

	manifestStruct, err := structpb.NewStruct(manifestMap)
	if err != nil {
		t.Fatalf("Failed to build manifest struct: %v", err)
	}

	record, err := structpb.NewStruct(map[string]any{
		"schema_version": "1.0.0",
		"modules": []any{
			map[string]any{
				"name": AgentSkillsModuleName,
				"id":   agentSkillsModuleID,
				"data": map[string]any{
					"skill_file":     "SKILL.md",
					"skill_manifest": manifestStruct.AsMap(),
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Failed to build record struct: %v", err)
	}

	return record
}

func TestRecordToSkillMarkdown(t *testing.T) {
	manifestMap := map[string]any{
		"name":          "pdf-processing",
		"description":   "Extract PDF text and merge files.",
		"license":       "Apache-2.0",
		"version":       "1.0",
		"compatibility": []any{"Requires python3"},
		"allowed_tools": []any{"Read", "Bash(jq:*)"},
		"frontmatter_metadata": map[string]any{
			"author": "example-org",
		},
	}

	record := buildAgentSkillsRecord(t, manifestMap)

	markdown, err := RecordToSkillMarkdown(record)
	if err != nil {
		t.Fatalf("RecordToSkillMarkdown() error: %v", err)
	}

	checks := []struct {
		contains bool
		fragment string
		label    string
	}{
		{true, "name: pdf-processing", "name"},
		{true, "description: Extract PDF text and merge files.", "description"},
		{true, "license: Apache-2.0", "license"},
		{true, "compatibility: Requires python3", "compatibility (joined)"},
		{true, "allowed-tools: Read Bash(jq:*)", "allowed-tools"},
		{true, "metadata:", "metadata section"},
		{true, "author: example-org", "metadata author"},
		// version must appear in metadata, not as a top-level frontmatter key (per spec).
		{true, "version: 1.0", "version in metadata"},
		{false, "\nversion: 1.0\n", "version as top-level key (not allowed by spec)"},
	}

	for _, c := range checks {
		got := strings.Contains(markdown, c.fragment)
		if got != c.contains {
			if c.contains {
				t.Errorf("Expected %s in output.\nmarkdown:\n%s", c.label, markdown)
			} else {
				t.Errorf("Expected %s NOT in output.\nmarkdown:\n%s", c.label, markdown)
			}
		}
	}
}

// setSkillArtifact sets module.artifact on the record's agentskills module.
func setSkillArtifact(t *testing.T, record *structpb.Struct, artifact map[string]any) {
	t.Helper()

	value, err := structpb.NewValue(artifact)
	if err != nil {
		t.Fatalf("Failed to build artifact: %v", err)
	}

	_, module := recordutil.GetModule(record, AgentSkillsModuleName)
	module.Fields["artifact"] = value
}

func TestRecordToSkillMarkdownArtifactIsTheOnlySource(t *testing.T) {
	skillMD := "---\nname: from-artifact\ndescription: Embedded skill.\n---\n# Body only in the artifact\n"

	// The record also has a skill_manifest, which is read only when the module has no artifact.
	manifest := map[string]any{"name": "from-manifest", "description": "Rebuilt from the manifest."}

	tests := []struct {
		name       string
		artifact   map[string]any
		want       string // the SKILL.md, or "" when RecordToSkillMarkdown fails
		wantLinked bool   // the error wraps ErrArtifactNotEmbedded
	}{
		{
			name:     "embedded artifact",
			artifact: map[string]any{"media_type": agentSkillsMediaType, "data": base64.StdEncoding.EncodeToString([]byte(skillMD))},
			want:     skillMD,
		},
		{
			name:       "linked-only artifact never rebuilds from skill_manifest",
			artifact:   map[string]any{"media_type": agentSkillsMediaType, "urls": []any{"https://example.com/skills/SKILL.md"}},
			wantLinked: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record := buildAgentSkillsRecord(t, manifest)
			setSkillArtifact(t, record, tt.artifact)

			markdown, err := RecordToSkillMarkdown(record)
			if markdown != tt.want || errors.Is(err, ErrArtifactNotEmbedded) != tt.wantLinked {
				t.Errorf("RecordToSkillMarkdown() = %q, %v; want %q, linked %v", markdown, err, tt.want, tt.wantLinked)
			}
		})
	}
}

func TestRecordToSkillMarkdownManifestOnlyBeforeSchema120(t *testing.T) {
	// A module without an artifact is rebuilt from skill_manifest only in records before schema 1.2.0.
	for _, version := range []string{"1.2.0-dev", "1.2.0", ""} {
		t.Run("schema "+version, func(t *testing.T) {
			record := buildAgentSkillsRecord(t, map[string]any{"name": "from-manifest", "description": "Rebuilt."})
			record.GetFields()["schema_version"] = structpb.NewStringValue(version)

			if md, err := RecordToSkillMarkdown(record); err == nil {
				t.Fatalf("expected an error, got %q", md)
			}
		})
	}
}

func TestRecordToSkillMarkdownMissingDescription(t *testing.T) {
	record := buildAgentSkillsRecord(t, map[string]any{
		"name": "missing-description",
	})

	_, err := RecordToSkillMarkdown(record)
	if err == nil {
		t.Fatalf("Expected error when description is missing")
	}
}

func TestRecordToSkillMarkdownNoModule(t *testing.T) {
	record, err := structpb.NewStruct(map[string]any{
		"schema_version": "1.0.0",
		"modules":        []any{},
	})
	if err != nil {
		t.Fatalf("Failed to build record struct: %v", err)
	}

	_, err = RecordToSkillMarkdown(record)
	if err == nil {
		t.Fatalf("Expected error when agentskills module is missing")
	}
}

func TestSkillMarkdownToRecord(t *testing.T) {
	// version is NOT a top-level frontmatter key per the spec; it lives in metadata.
	skillMD := `---
name: pdf-processing
description: Extract PDF text and merge files.
license: Apache-2.0
compatibility: Requires python3
allowed-tools: Read Bash(jq:*)
metadata:
  author: example-org
  version: "1.0"
---
Use this skill when handling PDFs.
`

	input, err := structpb.NewStruct(map[string]any{"skillMarkdown": skillMD})
	if err != nil {
		t.Fatalf("Failed to build input struct: %v", err)
	}

	record, err := SkillMarkdownToRecord(input)
	if err != nil {
		t.Fatalf("SkillMarkdownToRecord() error: %v", err)
	}

	assertSkillRecord(t, record)
}

func assertSkillRecord(t *testing.T, record *structpb.Struct) {
	t.Helper()

	fields := record.GetFields()

	if fields["name"].GetStringValue() != "pdf-processing" {
		t.Errorf("Expected record name 'pdf-processing', got %q", fields["name"].GetStringValue())
	}

	// version comes from metadata["version"].
	if fields["version"].GetStringValue() != testSkillVersion {
		t.Errorf("Expected record version %q, got %q", testSkillVersion, fields["version"].GetStringValue())
	}

	// authors derived from metadata.author.
	authorVals := fields["authors"].GetListValue().GetValues()
	if len(authorVals) != 1 || authorVals[0].GetStringValue() != "example-org" {
		t.Errorf("Expected authors = [\"example-org\"], got %v", authorVals)
	}

	assertSkillModule(t, record)
}

func assertSkillModule(t *testing.T, record *structpb.Struct) {
	t.Helper()

	found, module := recordutil.GetModule(record, AgentSkillsModuleName)
	if !found || module == nil {
		t.Fatalf("Expected agentskills module %q in record", AgentSkillsModuleName)
	}

	moduleData := module.GetFields()["data"].GetStructValue()

	manifest := moduleData.GetFields()["skill_manifest"].GetStructValue()
	if manifest == nil {
		t.Fatalf("Expected skill_manifest to be a struct")
	}

	mf := manifest.GetFields()

	if mf["name"].GetStringValue() != "pdf-processing" {
		t.Errorf("Expected manifest name 'pdf-processing'")
	}

	if mf["license"].GetStringValue() != "Apache-2.0" {
		t.Errorf("Expected manifest license 'Apache-2.0'")
	}

	// version is a top-level manifest field per the agentskills_manifest schema.
	if mf["version"].GetStringValue() != testSkillVersion {
		t.Errorf("Expected manifest version %q, got %q", testSkillVersion, mf["version"].GetStringValue())
	}

	// compatibility must be stored as []string per the agentskills_manifest schema.
	compatItems := mf["compatibility"].GetListValue().GetValues()
	if len(compatItems) != 1 || compatItems[0].GetStringValue() != "Requires python3" {
		t.Errorf("Expected compatibility = [\"Requires python3\"], got %v", compatItems)
	}

	// skill_body must NOT be stored (not in agentskills_data schema).
	if _, hasBody := moduleData.GetFields()["skill_body"]; hasBody {
		t.Errorf("skill_body must not be stored in the record: not defined in agentskills_data schema")
	}
}

func TestSkillMarkdownToRecordVersionFallback(t *testing.T) {
	// No version in frontmatter and no version in metadata → defaultVersion.
	input, err := structpb.NewStruct(map[string]any{"skillMarkdown": minimalSkillMarkdown})
	if err != nil {
		t.Fatalf("Failed to build input: %v", err)
	}

	record, err := SkillMarkdownToRecord(input)
	if err != nil {
		t.Fatalf("SkillMarkdownToRecord() error: %v", err)
	}

	if record.GetFields()["version"].GetStringValue() != defaultVersion {
		t.Errorf("Expected default version %q, got %q", defaultVersion, record.GetFields()["version"].GetStringValue())
	}

	_, module := recordutil.GetModule(record, AgentSkillsModuleName)
	moduleData := module.GetFields()["data"].GetStructValue()

	manifest := moduleData.GetFields()["skill_manifest"].GetStructValue()
	if manifest.GetFields()["version"].GetStringValue() != defaultVersion {
		t.Errorf("Expected manifest version %q, got %q", defaultVersion, manifest.GetFields()["version"].GetStringValue())
	}
}

func TestSkillMarkdownToRecordAuthorsUnknownFallback(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{"skillMarkdown": minimalSkillMarkdown})
	if err != nil {
		t.Fatalf("Failed to build input: %v", err)
	}

	record, err := SkillMarkdownToRecord(input)
	if err != nil {
		t.Fatalf("SkillMarkdownToRecord() error: %v", err)
	}

	authorVals := record.GetFields()["authors"].GetListValue().GetValues()
	if len(authorVals) != 1 || authorVals[0].GetStringValue() != defaultAuthor {
		t.Errorf("Expected authors = [%q], got %v", defaultAuthor, authorVals)
	}
}

func TestSkillMarkdownToRecordAuthorsWithOption(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{"skillMarkdown": minimalSkillMarkdown})
	if err != nil {
		t.Fatalf("Failed to build input: %v", err)
	}

	record, err := SkillMarkdownToRecord(input, WithAuthors([]string{"ACME Corp", "Example Team"}))
	if err != nil {
		t.Fatalf("SkillMarkdownToRecord() error: %v", err)
	}

	authorVals := record.GetFields()["authors"].GetListValue().GetValues()
	if len(authorVals) != 2 {
		t.Fatalf("Expected 2 authors, got %d", len(authorVals))
	}

	if authorVals[0].GetStringValue() != "ACME Corp" || authorVals[1].GetStringValue() != "Example Team" {
		t.Errorf("Expected authors = [\"ACME Corp\", \"Example Team\"], got %v", authorVals)
	}
}

func TestSkillMarkdownToRecordAuthorsWithOptionTakesPrecedence(t *testing.T) {
	skillMD := `---
name: simple-skill
description: A simple skill.
metadata:
  author: example-org
---
`

	input, err := structpb.NewStruct(map[string]any{"skillMarkdown": skillMD})
	if err != nil {
		t.Fatalf("Failed to build input: %v", err)
	}

	record, err := SkillMarkdownToRecord(input, WithAuthors([]string{"ACME Corp"}))
	if err != nil {
		t.Fatalf("SkillMarkdownToRecord() error: %v", err)
	}

	authorVals := record.GetFields()["authors"].GetListValue().GetValues()
	if len(authorVals) != 1 || authorVals[0].GetStringValue() != "ACME Corp" {
		t.Errorf("Expected WithAuthors to take precedence, got %v", authorVals)
	}
}

func TestSkillMarkdownToRecordVersionWithOptionTakesPrecedence(t *testing.T) {
	skillMD := `---
name: simple-skill
description: A simple skill.
metadata:
  version: "` + testSkillMetadataVersion + `"
---
`

	input, err := structpb.NewStruct(map[string]any{"skillMarkdown": skillMD})
	if err != nil {
		t.Fatalf("Failed to build input: %v", err)
	}

	record, err := SkillMarkdownToRecord(input, WithRecordVersion("9.9.9"))
	if err != nil {
		t.Fatalf("SkillMarkdownToRecord() error: %v", err)
	}

	if record.GetFields()["version"].GetStringValue() != "9.9.9" {
		t.Errorf("Expected WithRecordVersion to take precedence, got %q", record.GetFields()["version"].GetStringValue())
	}

	_, module := recordutil.GetModule(record, AgentSkillsModuleName)
	moduleData := module.GetFields()["data"].GetStructValue()

	manifest := moduleData.GetFields()["skill_manifest"].GetStructValue()
	if manifest.GetFields()["version"].GetStringValue() != "9.9.9" {
		t.Errorf("Expected manifest version from WithRecordVersion, got %q", manifest.GetFields()["version"].GetStringValue())
	}
}

func TestSkillMarkdownToRecordFoldedDescription(t *testing.T) {
	// Agent Skills commonly use YAML folded block scalars for long descriptions.
	// The previous line-oriented parser stored the indicator (">" / ">-") as the
	// description instead of the folded paragraph.
	skillMD := `---
name: oss-repository
description: >-
  Audits a local or startup repository against a well-organized open source
  layout and lists ordered transformation steps (license, README, contributing,
  security, CI, releases, governance). Optionally applies must-items after the
  user confirms. Use when the user wants to open-source a repo, prepare a
  project for GitHub, add community health files, turn a private experiment
  into a public OSS repository, or transform a startup repo.
---
# Open source repository
`

	want := "Audits a local or startup repository against a well-organized open source layout and lists ordered transformation steps (license, README, contributing, security, CI, releases, governance). Optionally applies must-items after the user confirms. Use when the user wants to open-source a repo, prepare a project for GitHub, add community health files, turn a private experiment into a public OSS repository, or transform a startup repo."

	input, err := structpb.NewStruct(map[string]any{"skillMarkdown": skillMD})
	if err != nil {
		t.Fatalf("Failed to build input: %v", err)
	}

	record, err := SkillMarkdownToRecord(input)
	if err != nil {
		t.Fatalf("SkillMarkdownToRecord() error: %v", err)
	}

	got := record.GetFields()["description"].GetStringValue()
	if got == ">" || got == ">-" {
		t.Fatalf("folded description stored as YAML indicator %q", got)
	}

	if got != want {
		t.Errorf("description mismatch\ngot:  %q\nwant: %q", got, want)
	}

	_, module := recordutil.GetModule(record, AgentSkillsModuleName)

	manifest := module.GetFields()["data"].GetStructValue().GetFields()["skill_manifest"].GetStructValue()
	if manifest.GetFields()["description"].GetStringValue() != want {
		t.Errorf("manifest description mismatch, got %q", manifest.GetFields()["description"].GetStringValue())
	}
}

func TestParseSkillMarkdownBlockScalars(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name: "folded strip",
			content: `---
name: folded-strip
description: >-
  first line
  second line
---
`,
			want: "first line second line",
		},
		{
			name: "folded clip",
			content: `---
name: folded-clip
description: >
  first line
  second line
---
`,
			want: "first line second line",
		},
		{
			name: "literal strip",
			content: `---
name: literal-strip
description: |-
  first line
  second line
---
`,
			want: "first line\nsecond line",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSkillMarkdownContent(tt.content)
			if err != nil {
				t.Fatalf("parseSkillMarkdownContent() error: %v", err)
			}

			if got.description == ">" || got.description == ">-" || got.description == "|" || got.description == "|-" {
				t.Fatalf("block scalar stored as indicator %q", got.description)
			}

			if got.description != tt.want {
				t.Errorf("description = %q, want %q", got.description, tt.want)
			}
		})
	}
}

func TestSkillMarkdownToRecordVersionSingleQuotedMetadata(t *testing.T) {
	skillMD := `---
name: angular-new-app
description: Creates a new Angular app.
metadata:
  author: Angular Team @ Google
  version: '1.0'
---
`

	input, err := structpb.NewStruct(map[string]any{"skillMarkdown": skillMD})
	if err != nil {
		t.Fatalf("Failed to build input: %v", err)
	}

	record, err := SkillMarkdownToRecord(input)
	if err != nil {
		t.Fatalf("SkillMarkdownToRecord() error: %v", err)
	}

	if record.GetFields()["version"].GetStringValue() != testSkillVersion {
		t.Errorf("Expected version %q, got %q", testSkillVersion, record.GetFields()["version"].GetStringValue())
	}
}

func TestSkillMarkdownToRecordVersionFromMetadata(t *testing.T) {
	// No top-level version → falls back to metadata["version"].
	skillMD := `---
name: simple-skill
description: A simple skill.
metadata:
  version: "` + testSkillMetadataVersion + `"
---
`

	input, err := structpb.NewStruct(map[string]any{"skillMarkdown": skillMD})
	if err != nil {
		t.Fatalf("Failed to build input: %v", err)
	}

	record, err := SkillMarkdownToRecord(input)
	if err != nil {
		t.Fatalf("SkillMarkdownToRecord() error: %v", err)
	}

	if record.GetFields()["version"].GetStringValue() != testSkillMetadataVersion {
		t.Errorf("Expected version %q from metadata, got %q", testSkillMetadataVersion, record.GetFields()["version"].GetStringValue())
	}
}

func TestSkillMarkdownToRecordMissingName(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{
		"skillMarkdown": "---\ndescription: Only description, no name.\n---\n",
	})
	if err != nil {
		t.Fatalf("Failed to build input: %v", err)
	}

	_, err = SkillMarkdownToRecord(input)
	if err == nil {
		t.Fatalf("Expected error for missing name")
	}
}

func TestSkillMarkdownToRecordMissingWrapper(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{
		"notSkillMarkdown": "---\nname: x\ndescription: y\n---\n",
	})
	if err != nil {
		t.Fatalf("Failed to build input: %v", err)
	}

	_, err = SkillMarkdownToRecord(input)
	if err == nil {
		t.Fatalf("Expected error for missing 'skillMarkdown' key")
	}
}
