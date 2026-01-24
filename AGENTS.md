# AGENTS.md

Guidelines for agents working in this repository.
This project is **open source**, **community-facing**, and intended to be read, learned from, and extended by others.

Assume:

* The code will live on GitHub.
* Readers may be students, first-time contributors, or future maintainers.
* Many readers did **not** write the code and do **not** have the full context.

The goal is not just correct code, but **clear, structured, teachable systems**.

---

## Core principles

* **Clarity over cleverness**
  Write code that explains itself to someone new to the codebase. If something feels “too obvious to comment,” comment it anyway if it helps orientation.

* **Structure first**
  Architecture, boundaries, and file layout matter more than local optimizations.

* **Community-first mindset**
  Optimize for readability, contribution, and reuse by people you’ve never met.

* **Minimal footprint**
  Do less work, allocate less memory, import less code. Avoid unnecessary dependencies.

* **Scalable without rewrites**
  Favor patterns that scale with features and contributors, not ones that require heroic refactors later.

---

## Code organization

* **Split aggressively**

  * Prefer many small files over large ones.
  * Each file should have one clear responsibility.
  * If a file grows beyond easy scanning, split it.

* **Clear layering**

  * Separate concerns explicitly:

    * UI / presentation
    * State & data access
    * Domain / business logic
    * Utilities & helpers
  * Avoid cross-layer coupling except through explicit interfaces.

* **Reusable by default**

  * Extract shared logic early.
  * Prefer composition over duplication.
  * Shared components should be generic, predictable, and well-documented.

* **Intent-driven naming**

  * Names should describe purpose, not implementation.
  * Avoid vague containers like `misc` or `stuff`.
  * Examples: `useFolderEntries`, `FileGrid`, `parseWorkspaceConfig`, `formatBytes`.

---

## Comments & documentation (important)

This codebase is meant to be **read and studied**.

* **Comment more than you think is necessary**

  * Assume the reader is smart, but unfamiliar with the context.
  * Explain what a module, function, or block is *for*, even if the logic is simple.

* **Use comments for orientation**

  * Add brief comments at the top of files explaining their role.
  * Add comments before non-trivial sections to explain flow and intent.

* **Explain “why”, but also “what” when helpful**

  * Even obvious steps can benefit from explanation for learners.
  * Avoid sarcasm, jokes, or overly clever commentary.

* **Keep comments clean**

  * Short, clear, and up to date.
  * If comments feel excessive, that is usually a sign the structure is doing its job.

* **Use `//` comments**

  * Prefer inline or block comments close to the code they describe.

---

## Modern practices

* **Explicit data flow**

  * Make async behavior visible and readable.
  * Avoid hidden mutation, implicit globals, or magic side effects.

* **Predictable APIs**

  * Public modules must expose clear, stable interfaces.
  * Use explicit types and contracts at boundaries.

* **Composable primitives**

  * Build small pieces that combine cleanly.
  * Avoid monolithic “do-everything” functions or components.

---

## Performance & efficiency

* **Efficient by design**

  * Avoid unnecessary recomputation and allocations.
  * Prefer incremental work over batch work when possible.

* **Memory-aware**

  * Do not retain large objects longer than needed.
  * Clean up subscriptions, listeners, and resources explicitly.

* **Lazy where appropriate**

  * Lazy-load heavy views or optional functionality.
  * Defer work until it is actually required.

---

## UX considerations

* **Async-first**

  * Long operations must never block the main flow.
  * Always show loading, skeleton, or progress states when latency is visible.

* **Smooth, not flashy**

  * Use subtle transitions to clarify state changes.
  * Avoid unnecessary animation or visual noise.

* **Failure-aware**

  * Handle errors at boundaries.
  * Surface failures clearly and recover gracefully.

---

## Refactor mandate (important)

**Any time you touch existing code, you are allowed—and encouraged—to improve it.**

Refactoring is not optional cleanup; it is part of the job.

When refactoring existing code:

* Split large files into focused modules.
* Introduce clearer naming and structure.
* Add missing comments and file-level explanations.
* Remove dead code, duplication, and unused abstractions.
* Align the code with the principles in this document.
* Prefer small, incremental refactors over large rewrites.

Refactors should:

* Improve readability and structure first.
* Preserve behavior unless explicitly changing functionality.
* Leave the codebase cleaner than you found it.

---

## Safety & maintainability

* **Testable by construction**

  * Favor pure functions and explicit inputs.
  * Avoid hidden state and temporal coupling.

* **Change-friendly**

  * Optimize for ease of modification, not premature optimization.
  * Refactors should be localized, not cascading.

* **Consistency beats preference**

  * Follow existing patterns unless there is a strong reason to improve them.
  * When introducing a new pattern, apply it consistently.

---

### Guiding idea

This repository should feel:

* Easy to read
* Easy to learn from
* Easy to contribute to
* Hard to accidentally break

The best code here should feel calm, structured, and welcoming—like it was written with the *next* reader in mind, not just the original author.
