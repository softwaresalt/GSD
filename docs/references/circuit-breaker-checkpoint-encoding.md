---
title: Circuit Breaker Checkpoint Encoding
description: Regression cases for free-form YAML scalars in circuit breaker checkpoints.
---

# Circuit Breaker Checkpoint Encoding

The circuit breaker instruction requires a JSON string encoder for the free-form
frontmatter fields `agent`, `skill`, `operation`, and `identity`. When changing
that format, verify both that the YAML parses and that each decoded field equals
its input exactly. Checking parse success alone misses silent truncation.

| Hazard | Input | JSON string literal | Bare YAML | Naively double-quoted YAML |
|---|---|---|---|---|
| Embedded quote | `say "hi"` | `"say \"hi\""` | Round-trips | Parse failure |
| Embedded backslash | `C:\path\file` | `"C:\\path\\file"` | Round-trips | Parse failure |
| Trailing backslash | `ends\` | `"ends\\"` | Round-trips | Parse failure |
| Colon-space | `key: value` | `"key: value"` | Parse failure | Round-trips |
| Space-hash | `note #1` | `"note #1"` | Parses as `note` | Round-trips |

JSON string literals round-trip in all five cases. The escape rules and plain
scalar hazards in this matrix apply to both YAML 1.1 and YAML 1.2.
