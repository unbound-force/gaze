---
topic: markdown-escaping
tier: draft
compiled_at: 2026-12-27T23:15:38Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - markdown-escaping-20261102T202248-jay-flowers
  - markdown-escaping-20261115T011210-jay-flowers
  - markdown-escaping-20261115T024249-jay-flowers
---

# markdown-escaping

## Preventing GFM Autolinks

On GitHub-rendered surfaces such as Step Summaries and PR comments, wrap metadata values in code spans when they must remain literal: GFM does not autolink code-span content [markdown-escaping-20261102T202248-jay-flowers]. Gaze’s `aireport` package already provides a `codeSpan` helper that uses double-backtick delimiters for values containing backticks [markdown-escaping-20261102T202248-jay-flowers].

Do not assume backslash escaping works for autolink triggers just because it works for brackets and angle brackets: GFM resolves escapes into text during inline parsing, and the autolink extension can then linkify the resulting domain or email address, so `www\.` can still become a link [markdown-escaping-20261102T202248-jay-flowers]. Verify any escape-based approach against the GFM reference implementation and pin the chosen mechanism with byte-exact negative tests that render both a `www.`-prefixed branch name and a `user@evil.example` branch name through the metadata header [markdown-escaping-20261102T202248-jay-flowers]. Use a dotted domain in the email case, because a dotless `user@host` may not trigger GFM’s email autolinking at all [markdown-escaping-20261102T202248-jay-flowers].

## Scanning Code Spans in Golden Tests

A scanner that toggles code-span state at every backtick does not track actual span boundaries when double-backtick delimiters enclose embedded backticks, as in the `payload-full.json` golden fixture’s cell containing ``parse`raw`Literal`` [markdown-escaping-20261115T011210-jay-flowers]. The scanner mistakes the second opening backtick for a close and treats embedded backticks as delimiters; an even embedded-backtick count lets it resynchronize after the cell but does not make it correct inside the cell [markdown-escaping-20261115T011210-jay-flowers]. If a test relies on that shortcut, assert that the embedded-backtick count is even and that the target byte is absent from the fixture data, rather than leaving those assumptions in comments that can become stale when fixtures are edited or regenerated [markdown-escaping-20261115T011210-jay-flowers].

## Backslash Escaping and Character References

Byte-level escaping does not compose when an escaper adds a backslash before `&` but passes input backslashes through unchanged, as gaze’s `proseEscaper` and `escapeCellMarkup` do [markdown-escaping-20261115T024249-jay-flowers]. With an odd run of input backslashes before a character reference, the inserted backslash pairs with the last input backslash, leaving the reference free to decode: for example, `user\&#64;host.example` renders as `user\@host.example` because cmark-gfm consumes the doubled backslash as one literal backslash [markdown-escaping-20261115T024249-jay-flowers]. The same input does not trigger this decoding in `headerEscaper`, which also escapes literal backslashes [markdown-escaping-20261115T024249-jay-flowers].

A shared expected string in an escape-matrix fixture can hide this discrepancy: excluding bytes that sinks handle differently also excludes the interaction that exposes the least-safe sink [markdown-escaping-20261115T024249-jay-flowers]. Test backslash-adjacent hostile inputs separately for each sink, and state safety guarantees in terms of what the parser consumes: a byte immediately preceded by a backslash is not necessarily escaped in CommonMark [markdown-escaping-20261115T024249-jay-flowers].
