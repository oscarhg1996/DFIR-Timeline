# DFIR-Timeline Threat Intelligence Skill

This optional extraction skill helps investigators convert
public threat intelligence into the portable JSON format
supported by DFIR-Timeline.

DFIR-Timeline does not require an AI subscription, AI API,
internet connection, or external intelligence provider.

## Files

- SKILL.md: Instructions for an external AI assistant.
- threat-intelligence.schema.json: Version 1 output schema.
- example.json: Synthetic demonstration intelligence.

## Usage

1. Open an AI assistant of your choice.
2. Provide SKILL.md and threat-intelligence.schema.json.
3. Provide the public threat intelligence articles or documents
   you want analyzed.
4. Request a downloadable threat-intelligence.json file.
5. Review the extracted information.
6. Open DFIR-Timeline.
7. Select Threat Hunting.
8. Create or open a hunt.
9. Open the Intelligence section.
10. Select the generated JSON file.
11. Review the import preview.
12. Confirm the import.

Additional intelligence documents can be imported into the same
hunt as new research becomes available.

Matching indicators and source references are merged where
supported. Existing hunting activities and assessments are
preserved.

## Suggested Prompt

Use the supplied DFIR-Timeline Threat Intelligence Extraction
skill and version 1 JSON schema to analyze these public threat
intelligence sources.

Extract the relevant IOCs, IOAs, TTPs, threat actors, malware,
vulnerabilities, mitigations, and source references.

Distinguish explicitly reported intelligence from inferred
ATT&CK mappings.

Produce a downloadable threat-intelligence.json file.

Do not generate investigative findings or conclusions about
my organization.

## Privacy

External AI assistants process information according to their
own privacy policies and product configuration.

Do not upload confidential investigation records, credentials,
internal telemetry, customer information, or other restricted
organizational data without authorization.

The extraction skill is intended for public threat intelligence.

## Validation

AI-generated intelligence may contain mistakes.

Review the intelligence before importing it and verify relevant
indicators and source attribution before making investigative
decisions.

The JSON schema is a formatting contract. DFIR-Timeline's
backend performs additional validation during import.

The example.json document contains synthetic data only.

## Analyst Responsibilities

DFIR-Timeline does not automatically execute hunting queries,
determine relationships between intelligence and findings,
or conclude whether an organization is compromised.

These decisions remain the responsibility of the investigator.
