// Command fake_analyzer is a test double for external analyzer
// binaries used in protocol client integration tests.
//
// It reads JSON-RPC 2.0 requests from stdin (line-delimited JSON)
// and writes canned JSON-RPC responses to stdout. Supports all 11
// protocol methods with deterministic test data matching the spec:
//
//   - complexity: 3 functions (add/2, multiply/3, divide/5)
//   - coverage: 3 functions (add/90%, multiply/60%, divide/0%)
//   - analyze: divide has ReturnValue+ErrorReturn, multiply has ReturnValue
//   - doc_coverage: 3 symbols (divide/documented, multiply/documented, add/undocumented)
//   - cognitive_complexity: 3 functions (add/2, multiply/3, divide/5)
//
// Flags:
//
//	--stdio               Required flag (matches real analyzer convention)
//	--crash-after=M       Exit immediately after responding to method M
//	--hang                Sleep forever after responding to initialize
//	--malformed-json      Return invalid JSON for the first non-initialize request
//	--error-response      Return a JSON-RPC error for the first non-initialize request
//	--no-doc-coverage     Disable doc_coverage capability in initialize response
//	--no-classify-signals Disable classify_signals capability in initialize response
//	--no-cognitive-complexity Disable cognitive_complexity capability in initialize response
//	--unclassified-effect Add an unclassified ContainerMutation effect to "add" in the analyze response
//	--echo-init-params    Write the raw initialize params to stderr
//	--multi-target-mapping Swap the analyze/test_mapping/discover fixtures to one test whose
//	                       mappings reference two targets (multi-target determinism tests)
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"
)

type analyzerOptions struct {
	noDiscover         bool
	discoverError      bool
	emptyDiscover      bool
	reportCounts       bool
	multiTargetMapping bool
	methodCounts       map[string]int
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      int64     `json:"id"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func main() {
	options := analyzerOptions{methodCounts: make(map[string]int)}
	stdio := flag.Bool("stdio", false, "run in stdio mode")
	crashAfter := flag.String("crash-after", "", "crash after responding to this method")
	hang := flag.Bool("hang", false, "hang after initialize")
	hangStream := flag.Bool("hang-stream", false, "enable streaming mode and write JSONL for analyze/stream")
	hangDiscover := flag.Bool("hang-discover", false, "hang forever on discover requests")
	malformedJSON := flag.Bool("malformed-json", false, "return malformed JSON for first non-initialize request")
	errorResponse := flag.Bool("error-response", false, "return JSON-RPC error for first non-initialize request")
	noDocCoverage := flag.Bool("no-doc-coverage", false, "disable doc_coverage capability in initialize response")
	noCognitiveComplexity := flag.Bool("no-cognitive-complexity", false, "disable cognitive_complexity capability in initialize response")
	flag.BoolVar(&options.noDiscover, "no-discover", false, "disable discover capability in initialize response")
	flag.BoolVar(&options.discoverError, "discover-error", false, "return a JSON-RPC error for discover requests")
	flag.BoolVar(&options.emptyDiscover, "empty-discover", false, "return an empty test_files list for discover requests")
	flag.BoolVar(&options.reportCounts, "report-counts", false, "write per-method invocation counts to stderr at EOF")
	flag.BoolVar(&options.multiTargetMapping, "multi-target-mapping", false, "swap analyze/test_mapping/discover fixtures to one test whose mappings reference two targets")
	noClassifySignals := flag.Bool("no-classify-signals", false, "disable classify_signals capability in initialize response")
	echoInitParams := flag.Bool("echo-init-params", false, "write the raw initialize params to stderr")
	unclassifiedEffect := flag.Bool("unclassified-effect", false, "add an unclassified ContainerMutation effect to \"add\" in the analyze response")
	flag.Parse()

	if !*stdio {
		fmt.Fprintln(os.Stderr, "fake_analyzer: --stdio flag is required")
		os.Exit(1)
	}

	scanner := bufio.NewScanner(os.Stdin)
	// Increase scanner buffer for large requests.
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

	pastInitialize := false

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "fake_analyzer: failed to parse request: %v\n", err)
			continue
		}
		options.methodCounts[req.Method]++

		if *echoInitParams && req.Method == "initialize" {
			_, _ = fmt.Fprintf(os.Stderr, "fake_analyzer init params: %s\n", req.Params)
		}

		// Handle --malformed-json: return garbage for first non-initialize request.
		if *malformedJSON && pastInitialize {
			fmt.Fprintln(os.Stdout, "{invalid json!!!")
			os.Stdout.Sync()
			*malformedJSON = false // only once
			continue
		}

		// Handle --error-response: return JSON-RPC error for first non-initialize request.
		if *errorResponse && pastInitialize {
			resp := response{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error: &rpcError{
					Code:    -32603,
					Message: "internal error: simulated failure",
					Data:    "test error data",
				},
			}
			writeResponse(resp)
			*errorResponse = false // only once
			continue
		}

		// Handle analyze/stream: write JSONL lines instead of a single response.
		if req.Method == "analyze/stream" {
			writeStreamResponse(req.ID)
			if *crashAfter == "analyze/stream" {
				os.Exit(0)
			}
			continue
		}

		// Handle --hang-discover: sleep forever on discover requests.
		if *hangDiscover && req.Method == "discover" {
			time.Sleep(24 * time.Hour)
		}

		resp := handleRequest(req, *hangStream, *noDocCoverage, *noClassifySignals, *noCognitiveComplexity, *unclassifiedEffect, options)
		writeResponse(resp)

		if req.Method == "initialize" {
			pastInitialize = true
		}

		// Handle --crash-after: exit after responding to the specified method.
		if *crashAfter != "" && req.Method == *crashAfter {
			os.Exit(1)
		}

		// Handle --hang: sleep forever after initialize.
		if *hang && req.Method == "initialize" {
			time.Sleep(24 * time.Hour)
		}
	}

	if options.reportCounts {
		counts, _ := json.Marshal(options.methodCounts)
		_, _ = fmt.Fprintf(os.Stderr, "fake_analyzer counts: %s\n", counts)
	}
}

func handleRequest(req request, streaming, noDocCoverage, noClassifySignals, noCognitiveComplexity, unclassifiedEffect bool, options analyzerOptions) response {
	switch req.Method {
	case "initialize":
		return response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"capabilities": map[string]any{
					"discover":             !options.noDiscover,
					"test_mapping":         true,
					"classify_signals":     !noClassifySignals,
					"streaming":            streaming,
					"doc_coverage":         !noDocCoverage,
					"cognitive_complexity": !noCognitiveComplexity,
				},
				"protocol_version": "1.3.0",
				"analyzer_name":    "fake-analyzer",
				"language":         "python",
				"language_version": "3.12.0",
			},
		}

	case "analyze":
		if options.multiTargetMapping {
			return multiTargetAnalyzeResponse(req.ID)
		}
		addEffects := []map[string]any{}
		if unclassifiedEffect {
			addEffects = append(addEffects, map[string]any{
				"type":        "ContainerMutation",
				"description": "mutates a shared container",
				"location":    "math_utils/ops.py:5:3",
				"target":      "items",
			})
		}
		return response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"functions": []map[string]any{
					{
						"name":    "divide",
						"package": "math_utils",
						"file":    "math_utils/ops.py",
						"line":    20,
						"side_effects": []map[string]any{
							{
								"type":        "ReturnValue",
								"description": "returns division result",
								"location":    "math_utils/ops.py:25:5",
								"target":      "result",
								"classification": map[string]any{
									"label":      "contractual",
									"confidence": 90,
								},
							},
							{
								"type":        "ErrorReturn",
								"description": "raises ZeroDivisionError",
								"location":    "math_utils/ops.py:22:9",
								"target":      "ZeroDivisionError",
								"classification": map[string]any{
									"label":      "contractual",
									"confidence": 85,
								},
							},
						},
					},
					{
						"name":    "multiply",
						"package": "math_utils",
						"file":    "math_utils/ops.py",
						"line":    10,
						"side_effects": []map[string]any{
							{
								"type":        "ReturnValue",
								"description": "returns multiplication result",
								"location":    "math_utils/ops.py:12:5",
								"target":      "result",
								"classification": map[string]any{
									"label":      "contractual",
									"confidence": 95,
								},
							},
						},
					},
					{
						"name":         "add",
						"package":      "math_utils",
						"file":         "math_utils/ops.py",
						"line":         1,
						"side_effects": addEffects,
					},
				},
			},
		}

	case "complexity":
		return response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"functions": []map[string]any{
					{"name": "add", "package": "math_utils", "file": "math_utils/ops.py", "line": 1, "complexity": 2},
					{"name": "multiply", "package": "math_utils", "file": "math_utils/ops.py", "line": 10, "complexity": 3},
					{"name": "divide", "package": "math_utils", "file": "math_utils/ops.py", "line": 20, "complexity": 5},
					{"name": "test_add", "package": "tests", "file": "tests/test_ops.py", "line": 5, "complexity": 1},
				},
			},
		}

	case "coverage":
		return response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"functions": []map[string]any{
					{"file": "math_utils/ops.py", "function": "add", "start_line": 1, "end_line": 3, "covered_stmts": 9, "total_stmts": 10, "percentage": 90.0},
					{"file": "math_utils/ops.py", "function": "multiply", "start_line": 10, "end_line": 15, "covered_stmts": 6, "total_stmts": 10, "percentage": 60.0},
					{"file": "math_utils/ops.py", "function": "divide", "start_line": 20, "end_line": 30, "covered_stmts": 0, "total_stmts": 10, "percentage": 0.0},
				},
			},
		}

	case "discover":
		if options.discoverError {
			return response{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error: &rpcError{
					Code:    -32603,
					Message: "internal error: simulated discover failure",
				},
			}
		}
		testFiles := []string{"tests/test_ops.py"}
		if options.emptyDiscover {
			testFiles = []string{}
		}
		if options.multiTargetMapping {
			testFiles = []string{"tests/test_pipeline.py"}
		}
		return response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"source_files": []string{"math_utils/ops.py", "math_utils/helpers.py"},
				"test_files":   testFiles,
				"framework":    "pytest",
			},
		}

	case "test_mapping":
		if options.multiTargetMapping {
			return multiTargetTestMappingResponse(req.ID)
		}
		return response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"mappings": []map[string]any{
					{
						"test_function":      "test_multiply",
						"test_file":          "tests/test_ops.py",
						"assertion_location": "tests/test_ops.py:10",
						"assertion_type":     "equality",
						"target_function":    "multiply",
						"target_package":     "math_utils",
						"side_effect_type":   "ReturnValue",
						"confidence":         80,
					},
					{
						"test_function":      "test_divide_basic",
						"test_file":          "tests/test_ops.py",
						"assertion_location": "tests/test_ops.py:20",
						"assertion_type":     "equality",
						"target_function":    "divide",
						"target_package":     "math_utils",
						"side_effect_type":   "ReturnValue",
						"confidence":         75,
					},
					{
						"test_function":      "test_divide_error",
						"test_file":          "tests/test_ops.py",
						"assertion_location": "tests/test_ops.py:25",
						"assertion_type":     "",
						"target_function":    "divide",
						"target_package":     "math_utils",
						"side_effect_type":   "ErrorReturn",
						"confidence":         60,
					},
					{
						"test_function":      "test_add",
						"test_file":          "tests/test_ops.py",
						"assertion_location": "tests/test_ops.py:5",
						"assertion_type":     "",
						"target_function":    "add",
						"target_package":     "math_utils",
						"side_effect_type":   "",
						"confidence":         0,
					},
				},
			},
		}

	case "classify_signals":
		return response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"signals": []map[string]any{
					{
						"function":         "divide",
						"package":          "math_utils",
						"side_effect_type": "ErrorReturn",
						"source":           "docstring",
						"weight":           20,
						"reasoning":        "docstring mentions ZeroDivisionError",
					},
					{
						"function":         "multiply",
						"package":          "math_utils",
						"side_effect_type": "ReturnValue",
						"source":           "naming_convention",
						"weight":           -15,
						"reasoning":        "function name implies pure computation",
					},
				},
			},
		}

	case "doc_coverage":
		return response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"symbols": []map[string]any{
					{"name": "divide", "package": "math_utils", "file": "math_utils/ops.py", "line": 20, "kind": "function", "documented": true, "doc_snippet": "Divides two numbers."},
					{"name": "multiply", "package": "math_utils", "file": "math_utils/ops.py", "line": 10, "kind": "function", "documented": true, "doc_snippet": "Multiplies two numbers."},
					{"name": "add", "package": "math_utils", "file": "math_utils/ops.py", "line": 1, "kind": "function", "documented": false, "doc_snippet": ""},
				},
			},
		}

	case "cognitive_complexity":
		return response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"functions": []map[string]any{
					{"name": "add", "package": "math_utils", "file": "math_utils/ops.py", "line": 1, "cognitive_complexity": 2},
					{"name": "multiply", "package": "math_utils", "file": "math_utils/ops.py", "line": 10, "cognitive_complexity": 3},
					{"name": "divide", "package": "math_utils", "file": "math_utils/ops.py", "line": 20, "cognitive_complexity": 5},
				},
			},
		}

	case "shutdown":
		return response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{},
		}

	default:
		return response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error: &rpcError{
				Code:    -32601,
				Message: fmt.Sprintf("method not found: %s", req.Method),
			},
		}
	}
}

// writeStreamResponse writes JSONL lines for analyze/stream.
// Each line is one AnalyzedFunction as a standalone JSON object.
func writeStreamResponse(id int64) {
	_ = id // not used in JSONL mode — each line is independent
	funcs := []map[string]any{
		{
			"name":    "divide",
			"package": "math_utils",
			"file":    "math_utils/ops.py",
			"line":    20,
			"side_effects": []map[string]any{
				{
					"type":        "ReturnValue",
					"description": "returns division result",
					"location":    "math_utils/ops.py:25:5",
					"target":      "result",
					"classification": map[string]any{
						"label":      "contractual",
						"confidence": 90,
					},
				},
				{
					"type":        "ErrorReturn",
					"description": "raises ZeroDivisionError",
					"location":    "math_utils/ops.py:22:9",
					"target":      "ZeroDivisionError",
					"classification": map[string]any{
						"label":      "contractual",
						"confidence": 85,
					},
				},
			},
		},
		{
			"name":    "multiply",
			"package": "math_utils",
			"file":    "math_utils/ops.py",
			"line":    10,
			"side_effects": []map[string]any{
				{
					"type":        "ReturnValue",
					"description": "returns multiplication result",
					"location":    "math_utils/ops.py:12:5",
					"target":      "result",
					"classification": map[string]any{
						"label":      "contractual",
						"confidence": 95,
					},
				},
			},
		},
		{
			"name":         "add",
			"package":      "math_utils",
			"file":         "math_utils/ops.py",
			"line":         1,
			"side_effects": []map[string]any{},
		},
	}

	for _, fn := range funcs {
		data, err := json.Marshal(fn)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "fake_analyzer: failed to marshal stream line: %v\n", err)
			continue
		}
		fmt.Fprintln(os.Stdout, string(data))
		os.Stdout.Sync()
	}
}

// multiTargetAnalyzeResponse builds the analyze response for
// --multi-target-mapping: two target functions — alpha_utils.combine (the
// alphabetically first package) and zeta_utils.blend — each carrying
// contractual side effects. The effect IDs (sha256-derived by the adapter
// from pkg:func:type:location) and locations are chosen so that
// target-grouped order, ID-lexicographic order, and location-lexicographic
// order are pairwise distinct: combine's declared-first gap (ErrorReturn,
// ":9:5") sorts after its declared-second gap (MapMutation, ":14:5") by
// location, and blend's DatabaseWrite holds the lexicographically smallest
// effect ID. An implementation that orders gaps by effect ID or location
// instead of grouping by target fails the session determinism tests.
func multiTargetAnalyzeResponse(id int64) response {
	return response{
		JSONRPC: "2.0",
		ID:      id,
		Result: map[string]any{
			"functions": []map[string]any{
				{
					"name":    "combine",
					"package": "alpha_utils",
					"file":    "alpha_utils/blend.py",
					"line":    10,
					"side_effects": []map[string]any{
						{
							"type":        "ReturnValue",
							"description": "returns the combined result",
							"location":    "alpha_utils/blend.py:12:5",
							"target":      "result",
							"classification": map[string]any{
								"label":      "contractual",
								"confidence": 90,
							},
						},
						{
							"type":        "ErrorReturn",
							"description": "raises BlendError on invalid input",
							"location":    "alpha_utils/blend.py:9:5",
							"target":      "BlendError",
							"classification": map[string]any{
								"label":      "contractual",
								"confidence": 85,
							},
						},
						{
							"type":        "MapMutation",
							"description": "updates the blend options map",
							"location":    "alpha_utils/blend.py:14:5",
							"target":      "options",
							"classification": map[string]any{
								"label":      "contractual",
								"confidence": 80,
							},
						},
					},
				},
				{
					"name":    "blend",
					"package": "zeta_utils",
					"file":    "zeta_utils/blend.py",
					"line":    30,
					"side_effects": []map[string]any{
						{
							"type":        "DatabaseWrite",
							"description": "persists the blend record",
							"location":    "zeta_utils/blend.py:32:5",
							"target":      "records",
							"classification": map[string]any{
								"label":      "contractual",
								"confidence": 88,
							},
						},
						{
							"type":        "ReturnValue",
							"description": "returns the blend identifier",
							"location":    "zeta_utils/blend.py:34:5",
							"target":      "id",
							"classification": map[string]any{
								"label":      "contractual",
								"confidence": 92,
							},
						},
					},
				},
			},
		},
	}
}

// multiTargetTestMappingResponse builds the test_mapping response for
// --multi-target-mapping: a single test function, test_pipeline, whose
// mappings reference both analyze targets. combine's ReturnValue and
// blend's ReturnValue are asserted, leaving combine's ErrorReturn and
// MapMutation and blend's DatabaseWrite as contract-coverage gaps owned by
// both targets (2 of 5 contractual effects asserted → 40%).
func multiTargetTestMappingResponse(id int64) response {
	return response{
		JSONRPC: "2.0",
		ID:      id,
		Result: map[string]any{
			"mappings": []map[string]any{
				{
					"test_function":      "test_pipeline",
					"test_file":          "tests/test_pipeline.py",
					"assertion_location": "tests/test_pipeline.py:10",
					"assertion_type":     "equality",
					"target_function":    "combine",
					"target_package":     "alpha_utils",
					"side_effect_type":   "ReturnValue",
					"confidence":         80,
				},
				{
					"test_function":      "test_pipeline",
					"test_file":          "tests/test_pipeline.py",
					"assertion_location": "tests/test_pipeline.py:12",
					"assertion_type":     "equality",
					"target_function":    "blend",
					"target_package":     "zeta_utils",
					"side_effect_type":   "ReturnValue",
					"confidence":         75,
				},
			},
		},
	}
}

func writeResponse(resp response) {
	data, err := json.Marshal(resp)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "fake_analyzer: failed to marshal response: %v\n", err)
		return
	}
	fmt.Fprintln(os.Stdout, string(data))
	os.Stdout.Sync()
}
