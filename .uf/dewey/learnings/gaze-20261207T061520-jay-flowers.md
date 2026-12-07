---
tag: gaze
author: jay-flowers
category: gotcha
created_at: 2026-12-07T06:15:20Z
identity: gaze-20261207T061520-jay-flowers
tier: draft
as_of: "gaze@f740f7b35dd3d4f3398280435958e172923e210c"
---

internal/crap's isGeneratedFile (analyze.go) returns false when os.Open fails — a missing file classifies as non-generated, same as a real file without a "// Code generated ... DO NOT EDIT." header. Test fixtures justified as existing "so isGeneratedFile classifies the file as non-generated" are therefore outcome-neutral: the classification is identical without them. Verified in PR #474's join_collision_test.go, whose rows.ts fixture comment overstates the fixture's necessity.
