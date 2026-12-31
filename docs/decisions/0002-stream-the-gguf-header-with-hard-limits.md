# Stream the GGUF header with hard limits

Status: accepted (generated, pending human review)

## Context

GGUF headers come from untrusted files and declare counts and lengths that can be huge. The tool must report facts without loading tensor data or crashing.

## Decision

Parse with a streaming bufio reader capped at 1 GiB, validate every declared count and length against named limits before allocating, skip array values by discarding bytes, and return typed *Error values with stable codes instead of panicking.

## Consequences

Malicious headers fail fast with bounded memory. Array metadata such as token lists is not exposed, and only GGUF versions 2 and 3 with known ggml types are supported. The RAM estimate is a coarse weights plus 10 percent heuristic.
