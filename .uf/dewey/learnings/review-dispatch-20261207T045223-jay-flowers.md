---
tag: review-dispatch
author: jay-flowers
category: gotcha
created_at: 2026-12-07T04:52:23Z
identity: review-dispatch-20261207T045223-jay-flowers
tier: draft
as_of: "gaze@dab9161ba6bbebf2c7ea284b42142ec3cabec9b6"
---

capture_review_diff excludes untracked files that live outside the feature dir — only untracked/gitignored files UNDER the feature directory are captured. A new source file created by an implementation task outside openspec/changes/ or specs/ (e.g. internal/crap/join_collision_test.go, the e2e regression test for the crap-coverage-join-collision change) silently vanishes from the review diff and the dispatched reviewers never see it. Fix: stage such files (git add <path>) before calling capture_review_diff so they enter the tracked-changes diff. Always diff the tool's returned files list against git status --short before dispatching a review.
