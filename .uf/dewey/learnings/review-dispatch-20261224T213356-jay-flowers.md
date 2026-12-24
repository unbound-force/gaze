---
tag: review-dispatch
author: jay-flowers
category: gotcha
created_at: 2026-12-24T21:33:56Z
identity: review-dispatch-20261224T213356-jay-flowers
tier: draft
as_of: "gaze@74fc3f19ad380175a8f9a3735f0679550c099658"
---

capture_review_diff excludes untracked files outside the feature directory by design: new test files added outside the spec dir never enter the council's review diff. Before capturing a review diff over an uncommitted implementation, stage the new files (git add, no commit) so the review surface is complete — here that grew the diff from 26 to 32 files, adding ~2,900 lines of tests the council would otherwise never see.
