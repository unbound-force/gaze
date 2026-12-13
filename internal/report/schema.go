// Package report provides output formatters for Gaze analysis results.
package report

// Schema is the JSON Schema (Draft 2020-12) for the Gaze analysis
// JSON output. It documents the structure returned by WriteJSON.
const Schema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://github.com/unbound-force/gaze/analysis-report.schema.json",
  "title": "Gaze Analysis Report",
  "description": "Output schema for gaze analyze --format=json",
  "type": "object",
  "required": ["version", "results"],
  "properties": {
    "version": {
      "type": "string",
      "description": "Schema version (semver)"
    },
    "results": {
      "type": "array",
      "items": { "$ref": "#/$defs/AnalysisResult" }
    }
  },
  "$defs": {
    "AnalysisResult": {
      "type": "object",
      "required": ["target", "side_effects", "metadata"],
      "properties": {
        "target": { "$ref": "#/$defs/FunctionTarget" },
        "side_effects": {
          "type": "array",
          "items": { "$ref": "#/$defs/SideEffect" }
        },
        "metadata": { "$ref": "#/$defs/Metadata" }
      }
    },
    "FunctionTarget": {
      "type": "object",
      "required": ["package", "function", "signature", "location"],
      "properties": {
        "package": {
          "type": "string",
          "description": "Full import path"
        },
        "function": {
          "type": "string",
          "description": "Function or method name. The value '<package>' indicates package-level declarations (e.g., sentinel errors) not associated with a specific function."
        },
        "receiver": {
          "type": "string",
          "description": "Receiver type for methods (e.g., '*Store')"
        },
        "signature": {
          "type": "string",
          "description": "Full function signature"
        },
        "location": {
          "type": "string",
          "description": "Source position (file:line:col)"
        }
      }
    },
    "SideEffect": {
      "type": "object",
      "required": ["id", "type", "tier", "location", "description", "target"],
      "properties": {
        "id": {
          "type": "string",
          "description": "Stable identifier (se-XXXXXXXX)"
        },
        "type": {
          "type": "string",
          "description": "Side effect type from taxonomy",
          "enum": [
            "ReturnValue", "ErrorReturn", "SentinelError",
            "ReceiverMutation", "PointerArgMutation",
            "SliceMutation", "MapMutation", "GlobalMutation",
            "WriterOutput", "HTTPResponseWrite",
            "ChannelSend", "ChannelClose", "DeferredReturnMutation",
            "FileSystemWrite", "FileSystemDelete", "FileSystemMeta",
            "DatabaseWrite", "DatabaseTransaction",
            "GoroutineSpawn", "Panic", "CallbackInvocation",
            "LogWrite", "ContextCancellation",
            "StdoutWrite", "StderrWrite", "EnvVarMutation",
            "MutexOp", "WaitGroupOp", "AtomicOp",
            "TimeDependency", "ProcessExit", "RecoverBehavior",
            "ReflectionMutation", "UnsafeMutation", "CgoCall",
            "FinalizerRegistration", "SyncPoolOp",
            "ClosureCaptureMutation",
            "GeneratorYield", "AsyncGeneratorYield",
            "MetaprogrammingMutation", "DescriptorEffect",
            "ResourceManagement", "ImportSideEffect",
            "MonkeyPatch", "ContainerMutation",
            "StreamOutput", "ErrorSignal"
          ]
        },
        "tier": {
          "type": "string",
          "enum": ["P0", "P1", "P2", "P3", "P4"],
          "description": "Priority tier"
        },
        "location": {
          "type": "string",
          "description": "Source position"
        },
        "description": {
          "type": "string",
          "description": "Human-readable explanation"
        },
        "target": {
          "type": "string",
          "description": "Affected entity (field, variable, type, etc.)"
        },
        "classification": {
          "$ref": "#/$defs/Classification",
          "description": "Contractual classification (only present when --classify is used)"
        },
        "detail": {
          "type": "object",
          "description": "Language-specific metadata from external analyzers (opaque to scoring)"
        }
      }
    },
    "Classification": {
      "type": "object",
      "required": ["label", "confidence", "signals"],
      "properties": {
        "label": {
          "type": "string",
          "enum": ["contractual", "incidental", "ambiguous"],
          "description": "Classification result"
        },
        "confidence": {
          "type": "integer",
          "minimum": 0,
          "maximum": 100,
          "description": "Confidence score (0-100)"
        },
        "signals": {
          "type": "array",
          "items": { "$ref": "#/$defs/Signal" },
          "description": "Evidence signals that contributed to the score"
        },
        "reasoning": {
          "type": "string",
          "description": "Human-readable summary of the classification"
        }
      }
    },
    "Signal": {
      "type": "object",
      "required": ["source", "weight"],
      "properties": {
        "source": {
          "type": "string",
          "description": "Signal source (e.g., 'interface', 'caller', 'naming', 'godoc', 'readme')"
        },
        "weight": {
          "type": "integer",
          "description": "Numeric contribution to confidence score (can be negative)"
        },
        "source_file": {
          "type": "string",
          "description": "File path that provided this signal (verbose mode only)"
        },
        "excerpt": {
          "type": "string",
          "description": "Short quote from the source (verbose mode only)"
        },
        "reasoning": {
          "type": "string",
          "description": "Explanation of why this signal was applied (verbose mode only)"
        }
      }
    },
    "Metadata": {
      "type": "object",
      "required": ["gaze_version", "language", "language_version", "duration_ms"],
      "properties": {
        "gaze_version": { "type": "string" },
        "language": {
          "type": "string",
          "description": "The analyzed language (e.g., go, python)"
        },
        "language_version": {
          "type": "string",
          "description": "The runtime/compiler version for the analyzed language"
        },
        "duration_ms": {
          "type": "integer",
          "description": "Analysis duration in milliseconds"
        },
        "timestamp": {
          "type": "string",
          "format": "date-time",
          "description": "ISO 8601 timestamp of when the analysis was run"
        },
        "warnings": {
          "oneOf": [
            { "type": "array", "items": { "type": "string" } },
            { "type": "null" }
          ],
          "description": "Analysis warnings, if any"
        }
      }
    }
  }
}`

// QualitySchema is the JSON Schema (Draft 2020-12) for the Gaze
// quality analysis JSON output. It documents the structure returned
// by quality.WriteJSON.
const QualitySchema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://github.com/unbound-force/gaze/quality-report.schema.json",
  "title": "Gaze Quality Report",
  "description": "Output schema for gaze quality --format=json",
  "type": "object",
  "required": ["quality_reports", "quality_summary"],
  "properties": {
    "quality_reports": {
      "type": "array",
      "items": { "$ref": "#/$defs/QualityReport" }
    },
    "quality_summary": { "$ref": "#/$defs/PackageSummary" }
  },
  "$defs": {
    "QualityReport": {
      "type": "object",
      "required": [
        "test_function", "test_location", "target_function",
        "contract_coverage", "over_specification",
        "assertion_detection_confidence", "metadata"
      ],
      "properties": {
        "test_function": {
          "type": "string",
          "description": "Name of the test function"
        },
        "test_location": {
          "type": "string",
          "description": "Source position (file:line)"
        },
        "target_function": { "$ref": "#/$defs/FunctionTarget" },
        "contract_coverage": { "$ref": "#/$defs/ContractCoverage" },
        "over_specification": { "$ref": "#/$defs/OverSpecificationScore" },
        "ambiguous_effects": {
          "oneOf": [
            { "type": "array", "items": { "$ref": "#/$defs/SideEffectRef" } },
            { "type": "null" }
          ],
          "description": "Effects excluded from metrics due to ambiguous classification"
        },
        "unmapped_assertions": {
          "oneOf": [
            { "type": "array", "items": { "$ref": "#/$defs/AssertionMapping" } },
            { "type": "null" }
          ],
          "description": "Assertions that could not be linked to any side effect"
        },
        "assertion_count": {
          "type": "integer",
          "minimum": 0,
          "description": "Total number of detected assertion sites in the test function"
        },
        "assertion_detection_confidence": {
          "type": "integer",
          "minimum": 0,
          "maximum": 100,
          "description": "Fraction of test assertions successfully pattern-matched (0-100)"
        },
        "metadata": { "$ref": "#/$defs/Metadata" }
      }
    },
    "FunctionTarget": {
      "type": "object",
      "required": ["package", "function", "signature", "location"],
      "properties": {
        "package": { "type": "string" },
        "function": { "type": "string" },
        "receiver": { "type": "string" },
        "signature": { "type": "string" },
        "location": { "type": "string" }
      }
    },
    "ContractCoverage": {
      "type": "object",
      "required": ["percentage", "covered_count", "total_contractual"],
      "properties": {
        "percentage": {
          "type": "number",
          "minimum": 0,
          "maximum": 100,
          "description": "Coverage ratio (0-100)"
        },
        "covered_count": {
          "type": "integer",
          "description": "Number of contractual effects asserted on"
        },
        "total_contractual": {
          "type": "integer",
          "description": "Total number of contractual effects"
        },
        "gaps": {
          "oneOf": [
            { "type": "array", "items": { "$ref": "#/$defs/SideEffectRef" } },
            { "type": "null" }
          ],
          "description": "Contractual effects NOT asserted on"
        },
        "gap_hints": {
          "oneOf": [
            { "type": "array", "items": { "type": "string" } },
            { "type": "null" }
          ],
          "description": "Go code snippets suggesting how to assert on each gap. Parallel to gaps: len(gap_hints) == len(gaps). Omitted when there are no gaps."
        },
        "gap_targets": {
          "oneOf": [
            { "type": "array", "items": { "$ref": "#/$defs/FunctionTarget" } },
            { "type": "null" }
          ],
          "description": "Function that owns each gap, for test functions whose mappings reference more than one target. Index-parallel to gaps: len(gap_targets) == len(gaps) when populated. Populated only by the external-analyzer quality path; omitted on the Go-native path and when there are no gaps."
        },
        "discarded_returns": {
          "oneOf": [
            { "type": "array", "items": { "$ref": "#/$defs/SideEffectRef" } },
            { "type": "null" }
          ],
          "description": "Contractual return/error effects explicitly discarded (e.g., _ = target())"
        },
        "discarded_return_hints": {
          "oneOf": [
            { "type": "array", "items": { "type": "string" } },
            { "type": "null" }
          ],
          "description": "Go code snippets suggesting how to assert on each discarded return. Parallel to discarded_returns: len(discarded_return_hints) == len(discarded_returns). Omitted when there are no discarded returns."
        },
        "no_contract_expected": {
          "type": "boolean",
          "description": "True when this report's test function targets a confirmed test file with no production contract to assert on. Omitted when false."
        },
        "reason": {
          "type": "string",
          "description": "Machine-readable explanation for an unusual ContractCoverage state (e.g., 'test_function_no_target_effects'). Omitted when empty."
        }
      }
    },
    "OverSpecificationScore": {
      "type": "object",
      "required": ["count", "ratio"],
      "properties": {
        "count": {
          "type": "integer",
          "description": "Number of incidental side effects asserted on"
        },
        "ratio": {
          "type": "number",
          "minimum": 0,
          "maximum": 1,
          "description": "Incidental assertions / total assertions"
        },
        "incidental_assertions": {
          "oneOf": [
            { "type": "array", "items": { "$ref": "#/$defs/AssertionMapping" } },
            { "type": "null" }
          ]
        },
        "suggestions": {
          "oneOf": [
            { "type": "array", "items": { "type": "string" } },
            { "type": "null" }
          ],
          "description": "Actionable advice per incidental assertion"
        }
      }
    },
    "AssertionMapping": {
      "type": "object",
      "required": ["assertion_location", "assertion_type", "confidence"],
      "properties": {
        "assertion_location": {
          "type": "string",
          "description": "Source position (file:line)"
        },
        "assertion_type": {
          "type": "string",
          "enum": ["equality", "error_check", "nil_check", "diff_check", "custom"],
          "description": "Kind of assertion"
        },
        "side_effect_id": {
          "type": "string",
          "description": "Stable ID of the mapped side effect"
        },
        "confidence": {
          "type": "integer",
          "minimum": 0,
          "maximum": 100,
          "description": "Mapping confidence (0-100)"
        },
        "unmapped_reason": {
          "type": "string",
          "enum": ["helper_param", "inline_call", "no_effect_match"],
          "description": "Why this assertion could not be mapped to a side effect. Only present on unmapped assertions (confidence 0). helper_param: assertion is inside a helper body at depth > 0; inline_call: target was called inline without assigning the return value; no_effect_match: no side effect object matched the assertion."
        }
      }
    },
    "SideEffectRef": {
      "type": "object",
      "required": ["id", "type", "tier", "description"],
      "properties": {
        "id": { "type": "string" },
        "type": { "type": "string" },
        "tier": { "type": "string" },
        "location": { "type": "string" },
        "description": { "type": "string" },
        "target": { "type": "string" },
        "detail": {
          "type": "object",
          "description": "Language-specific metadata from external analyzers (opaque to scoring)"
        }
      }
    },
    "PackageSummary": {
      "type": "object",
      "required": [
        "total_tests", "average_contract_coverage",
        "total_over_specifications", "assertion_detection_confidence"
      ],
      "properties": {
        "reason": {
          "type": "string",
          "description": "Stable machine-readable degradation identifier when quality metrics are unavailable (e.g., \"test_mapping_unavailable\" or \"test_mapping_error\")"
        },
        "total_tests": { "type": "integer" },
        "average_contract_coverage": {
          "type": "number",
          "description": "Mean coverage across tests (0-100)"
        },
        "total_over_specifications": { "type": "integer" },
        "worst_coverage_tests": {
          "oneOf": [
            { "type": "array", "items": { "$ref": "#/$defs/QualityReport" } },
            { "type": "null" }
          ],
          "description": "Bottom 5 tests by coverage"
        },
        "assertion_detection_confidence": { "type": "integer" },
        "ssa_degraded": {
          "type": "boolean",
          "description": "True when SSA construction failed and quality results are partial"
        },
        "ssa_degraded_packages": {
          "type": "array",
          "items": { "type": "string" },
          "description": "Package paths where SSA construction failed"
        },
        "ssa_degraded_details": {
          "type": "array",
          "items": { "$ref": "#/$defs/SSADegradedPackage" },
          "description": "Per-package SSA degradation details. Present only when at least one package degraded; index-aligned with ssa_degraded_packages (same package at i)."
        },
        "ssa_all_degraded": {
          "type": "boolean",
          "description": "True when SSA construction failed for every analyzed package. Present only when true (omitempty; absent means false)."
        },
        "skipped_tests": {
          "type": "integer",
          "description": "Number of test functions skipped because no target function could be resolved"
        },
        "skipped_test_names": {
          "type": "array",
          "items": { "type": "string" },
          "description": "Names of test functions that were skipped (no target resolved)"
        },
        "classification_counts": {
          "type": "object",
          "description": "Module-wide distribution of side effects by contractual classification (external analyzers only)",
          "properties": {
            "contractual": { "type": "integer" },
            "incidental": { "type": "integer" },
            "ambiguous": { "type": "integer" }
          }
        }
      }
    },
    "SSADegradedPackage": {
      "type": "object",
      "required": ["package", "cause"],
      "properties": {
        "package": {
          "type": "string",
          "description": "Full import path of the degraded package"
        },
        "cause": {
          "type": "string",
          "description": "Reason the package's SSA construction failed"
        }
      }
    },
    "Metadata": {
      "type": "object",
      "required": ["gaze_version", "language", "language_version", "duration_ms"],
      "properties": {
        "gaze_version": { "type": "string" },
        "language": {
          "type": "string",
          "description": "The analyzed language"
        },
        "language_version": {
          "type": "string",
          "description": "The language runtime/compiler version"
        },
        "duration_ms": { "type": "integer" },
        "timestamp": {
          "type": "string",
          "format": "date-time"
        },
        "warnings": {
          "oneOf": [
            { "type": "array", "items": { "type": "string" } },
            { "type": "null" }
          ]
        }
      }
    }
  }
}`

// CrapSchema is the JSON Schema (Draft 2020-12) for the Gaze CRAP
// JSON output. It documents the structure returned by crap.WriteJSON
// and, when --gate-on-change is active, crap.WriteJSONWithChangeGate
// (which appends the changed_functions and changed_functions_summary
// sections).
const CrapSchema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://github.com/unbound-force/gaze/crap-report.schema.json",
  "title": "Gaze CRAP Report",
  "description": "Output schema for gaze crap --format=json",
  "type": "object",
  "required": ["scores", "summary"],
  "properties": {
    "scores": {
      "type": "array",
      "items": { "$ref": "#/$defs/Score" }
    },
    "summary": { "$ref": "#/$defs/Summary" },
    "changed_functions": {
      "type": "array",
      "items": { "$ref": "#/$defs/ChangedFunction" },
      "description": "Scores for functions changed by the diff, each with a pass/fail indicator. Present only when --gate-on-change is active."
    },
    "changed_functions_summary": {
      "$ref": "#/$defs/ChangedFunctionsSummary",
      "description": "Aggregate pass/fail counts for the change gate. Present only when --gate-on-change is active."
    }
  },
  "$defs": {
    "Score": {
      "type": "object",
      "required": [
        "package", "function", "file", "line", "end_line",
        "complexity", "line_coverage", "crap"
      ],
      "properties": {
        "package": { "type": "string" },
        "function": { "type": "string" },
        "file": { "type": "string" },
        "line": { "type": "integer" },
        "end_line": { "type": "integer" },
        "complexity": { "type": "integer" },
        "line_coverage": {
          "type": "number",
          "minimum": 0,
          "maximum": 100,
          "description": "Line coverage percentage (0-100)"
        },
        "crap": { "type": "number" },
        "contract_coverage": {
          "type": "number",
          "description": "Contract coverage percentage (0-100); omitted when unavailable"
        },
        "gaze_crap": {
          "type": "number",
          "description": "CRAP score computed from contract coverage; omitted when unavailable"
        },
        "cognitive_complexity": {
          "type": "integer",
          "description": "Cognitive complexity score; omitted when unavailable"
        },
        "gaze_crap_cc": {
          "type": "number",
          "description": "GazeCRAP-CC score computed from cognitive complexity and coverage; omitted when unavailable"
        },
        "quadrant": { "type": "string" },
        "fix_strategy": {
          "type": "string",
          "enum": ["decompose", "add_tests", "add_assertions", "decompose_and_test"]
        },
        "contract_coverage_reason": { "type": "string" },
        "effect_confidence_range": {
          "type": "array",
          "minItems": 2,
          "maxItems": 2,
          "items": { "type": "integer" }
        }
      }
    },
    "Summary": {
      "type": "object",
      "required": [
        "total_functions", "avg_complexity", "avg_line_coverage",
        "avg_crap", "crapload", "crap_threshold", "worst_crap"
      ],
      "properties": {
        "total_functions": { "type": "integer" },
        "avg_complexity": { "type": "number" },
        "avg_line_coverage": { "type": "number" },
        "avg_crap": { "type": "number" },
        "crapload": { "type": "integer" },
        "crap_threshold": { "type": "number" },
        "gaze_crapload": { "type": "integer" },
        "gaze_crap_threshold": { "type": "number" },
        "avg_gaze_crap": { "type": "number" },
        "avg_contract_coverage": { "type": "number" },
        "quadrant_counts": { "type": "object" },
        "fix_strategy_counts": { "type": "object" },
        "cognitive_complexity_total": {
          "type": "integer",
          "description": "Sum of cognitive complexity across all analyzed functions"
        },
        "cognitive_complexity_exceeded": {
          "type": "integer",
          "description": "Count of functions whose cognitive complexity exceeds the threshold"
        },
        "worst_crap": {
          "type": "array",
          "items": { "$ref": "#/$defs/Score" }
        },
        "worst_gaze_crap": {
          "type": "array",
          "items": { "$ref": "#/$defs/Score" }
        },
        "recommended_actions": {
          "type": "array",
          "items": { "$ref": "#/$defs/RecommendedAction" }
        },
        "ssa_degraded_packages": {
          "type": "array",
          "items": { "type": "string" }
        },
        "ssa_degraded_details": {
          "type": "array",
          "items": { "$ref": "#/$defs/SSADegradedPackage" },
          "description": "Per-package SSA degradation details. Present only when at least one package degraded; index-aligned with ssa_degraded_packages (same package at i)."
        },
        "ssa_all_degraded": {
          "type": "boolean",
          "description": "True when SSA construction failed for every analyzed package. Present only when true (omitempty; absent means false)."
        }
      }
    },
    "SSADegradedPackage": {
      "type": "object",
      "required": ["package", "cause"],
      "properties": {
        "package": {
          "type": "string",
          "description": "Full import path of the degraded package"
        },
        "cause": {
          "type": "string",
          "description": "Reason the package's SSA construction failed"
        }
      }
    },
    "RecommendedAction": {
      "type": "object",
      "properties": {
        "function": { "type": "string" },
        "package": { "type": "string" },
        "file": { "type": "string" },
        "line": { "type": "integer" },
        "fix_strategy": { "type": "string" },
        "crap": { "type": "number" },
        "gaze_crap": { "type": "number" },
        "complexity": { "type": "integer" },
        "quadrant": { "type": "string" }
      }
    },
    "ChangedFunction": {
      "type": "object",
      "required": [
        "package", "function", "file", "line", "end_line",
        "complexity", "line_coverage", "crap", "passed"
      ],
      "properties": {
        "package": { "type": "string" },
        "function": { "type": "string" },
        "file": { "type": "string" },
        "line": { "type": "integer" },
        "end_line": { "type": "integer" },
        "complexity": { "type": "integer" },
        "line_coverage": {
          "type": "number",
          "minimum": 0,
          "maximum": 100
        },
        "crap": { "type": "number" },
        "contract_coverage": { "type": "number" },
        "gaze_crap": { "type": "number" },
        "quadrant": { "type": "string" },
        "fix_strategy": { "type": "string" },
        "contract_coverage_reason": { "type": "string" },
        "effect_confidence_range": {
          "type": "array",
          "minItems": 2,
          "maxItems": 2,
          "items": { "type": "integer" }
        },
        "passed": {
          "type": "boolean",
          "description": "True when the function passes both the CRAP and GazeCRAP thresholds"
        }
      }
    },
    "ChangedFunctionsSummary": {
      "type": "object",
      "required": ["total", "passed", "failed"],
      "properties": {
        "total": { "type": "integer" },
        "passed": { "type": "integer" },
        "failed": { "type": "integer" }
      }
    }
  }
}`
