---
tag: structural-entropy
author: jay-flowers
category: pattern
created_at: 2026-12-01T08:19:46Z
identity: structural-entropy-20261201T081946-jay-flowers
tier: draft
as_of: "gaze@7f39ed8b549cfbe0490ccbaa33afeae14dcfd787"
---

Fifth consecutive gaze entropy zero-delta confirmation, and the first for a determinism/ordering change class (opsx/external-analyzer-quality-gap-order-is-n; base upstream/main 7f39ed8b, PR = uncommitted working tree per the head_sha == base_sha protocol from learning/structural-entropy-20261029T173020-jay-flowers): sorted total-order target iteration replacing map-iteration-driven union assembly, two sort comparators extended to total orders, an additive index-parallel struct field (taxonomy.ContractCoverage.GapTargets []FunctionTarget), two intra-package unexported free helpers (aireport gapOwnerName, quality gapOwner), and three new internal test files (+357/+120/+75 lines) produced exactly zero delta on all six Martin metrics across all 22 packages — adapter (Ca 2, Ce 20, I 0.9091, LCOM 6), aireport (Ca 1, Ce 36, I 0.9730, LCOM 7), quality (Ca 4, Ce 20, I 0.8333, LCOM 0), report (Ca 3, Ce 9, I 0.75, LCOM 1), taxonomy (Ca 11, Ce 4, I 0.2667, LCOM 2) all held; vibe-check diff verdict APPROVE, entropyDirection stable, unreliable=false, no cycles. Doubly confirms the non-test import-union rule (learning/structural-entropy-20261109T231639-jay-flowers): the tests' only new imports are test-file-only (bytes and encoding/json in adapter's internal test; taxonomy in aireport's render_markdown_test.go) and Ce did not move. Extends the metric-invisibility pattern (learning/structural-entropy-20261115T003808-jay-flowers) from helper extraction to ordering logic and parallel-slice fields: neither touches coupling, abstractness, or type-level LCOM4 absent new imports or new types. Incidental observation: quality's base duplication group (report.go writeGapsSection loop vs writeDiscardedReturns loop, 8-line blocks at similarity 1.0) dissolved to null in the PR graph — inserting a branch in one half of a duplicated pair desynchronizes it, a cheap accidental duplication fix, though duplication is an analyze-time ceiling and not a diff-gated metric.
