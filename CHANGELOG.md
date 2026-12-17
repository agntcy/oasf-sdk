# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- **Translator**: `WithArtifactBytes(raw)` makes `A2AToRecord` and `MCPToRecord` embed raw, the JSON the card or server was parsed from, as the module artifact instead of an encoding of the parsed value, so the artifact's digest and size are those of the published bytes. raw must decode to the translated card or server object, or the call returns an error wrapping `ErrArtifactBytesMismatch` (#198)

## [v1.4.0] - 2026-12-17

### Added
- **Descriptor**: `pkg/descriptor` reads an OASF artifact descriptor (`module.artifact`), whether its payload is embedded (`data`, `json`) or linked (`urls`). `Validate` checks that it embeds or links a payload and names a supported digest (sha256, sha384 or sha512 in lowercase hex). `Payload` returns the embedded `data` or `json`, or `ErrNotEmbedded` for a linked-only descriptor. Neither function compares the payload with the digest; `Verify` does that for bytes a caller pulled (#192)
- **Docs**: CONTRIBUTORS.md (#187)
- **CI**: OpenSSF Scorecard analysis, with CI workflow permissions reduced to what each job needs (#185)

### Changed
- **Translator**: **BREAKING**: `RecordToA2A`, `RecordToSkillMarkdown` and `RecordToSkillBundle` read the payload only from `module.artifact` when the module has one, validated with `descriptor.Payload`. An artifact that only links its payload returns `ErrArtifactNotEmbedded` (`descriptor.ErrNotEmbedded`) instead of a payload rebuilt from `module.data`: fetch it, check it with `descriptor.Verify`, and call again with it in `artifact.data`. A record of schema 1.2.0 or later whose module has no artifact is an error; earlier records still fall back to `module.data` (#193)
- **Translator**: with schema 1.2.0 or later (`WithVersion`, prereleases such as `1.2.0-dev` included), `A2AToRecord`, `MCPToRecord`, `SkillMarkdownToRecord` and `SkillBundleToRecord` write the payload only in `module.artifact`. The A2A module indexes the card's `url` and `supported_protocols` instead of copying it into `card_data`, and the MCP module drops its `mcp_data` copy and `description`. Earlier schema versions are unchanged, and the default schema version stays 1.0.0 (#193)
- **Translator**: an MCP artifact is typed `application/mcp-server-card+json` when its `$schema` names an MCP Server Card, and `application/mcp-server+json` otherwise (#193)
- **E2E**: the end-to-end tests no longer validate 0.7.0 records against the public schema server, which no longer serves 0.7.0. The 0.7.0 decoding and translation tests still run (#189)
- **CI**: the PR title check runs on `pull_request` instead of `pull_request_target`, whose runs had stopped starting, so the required check never reported (#194)

### Fixed
- **Translator**: SKILL.md frontmatter is parsed with a YAML parser, so folded and literal descriptions (`>`, `>-`, `|`, `|-`) become their text instead of the block indicator, and metadata values such as `version: 1.0` keep their original text (#186)

### Security
- **Deps**: bump Go to 1.26.12 (CVE-2026-97044, CVE-2026-97047, CVE-2026-97048, CVE-2026-97049, CVE-2026-97053) and `golang.org/x/net` to v0.64.0 (#196)
- **Deps**: bump Go to 1.26.11 for earlier stdlib CVEs, `golang.org/x/net` to v0.63.0, `golang.org/x/text` to v0.44.0, `golang.org/x/sys` to v0.50.0 and `google.golang.org/grpc` to v1.85.0, and refresh the `distroless/static` base image digest for tzdata updates (#190)

## Legend

- **Added** for new features
- **Changed** for changes in existing functionality
- **Deprecated** for soon-to-be removed features
- **Removed** for now removed features
- **Fixed** for any bug fixes
- **Security** for vulnerability fixes
