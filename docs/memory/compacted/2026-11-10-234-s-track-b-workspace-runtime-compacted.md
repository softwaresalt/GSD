---
title: "Compacted Session Memory: 234-S / 227-F — Track B Workspace-Root Runtime & Versioned Release ZIPs"
description: "Compacted Stage + Ship session memory for Shipment 234-S (Feature 227-F, tasks 227.001-T..227.007-T; source stash 4E313C26, 9EC66BB0, 3F8CD2EF)"
doc_type: memory
date: 2026-11-10T19:11:30Z
shipment_id: "234-S"
feature_id: "227-F"
source_memories:
  - "docs/memory/2026-11-01/2026-11-01-stage-233-s-234-s-track-a-and-b.md"
  - "docs/archive/memory/2026-11-10-234-s-ship-closure.md"
---

# Compacted Memory: `234-S` / `227-F` (`4E313C26`, `9EC66BB0`, `3F8CD2EF`)

* **Delivered Capabilities (Track B)**:
  1. **Canonical Versioned Bundle Compatibility Policy & `.gsd` Home Resolution (`227.001-T`)**: `VersionedBundleFilename`, `ParseVersionedBundleFilename`, `CompareSemver`, `ListVersionedArchivesInDir`, `ValidateCompleteness`, `ResolveArchiveForVersion`, `ValidateDirectArchiveForVersion`, and `version.Home()` / `version.HomeE()` failing closed on `ErrRuntimeManifestInvalid`, `ErrBundleVersionMismatch`, and `ErrActivationRecoveryRequired`.
  2. **Workspace-Root `.gsd/` Runtime Provisioning & Transactional `gsd update` (`227.002-T`, `227.003-T`, `227.006-T`, `227.007-T`)**: `RuntimeManifest` (`schema_version == "1.0.0"`), `EnsureWorkspaceRuntimeIgnoreRules` (`# gsd-runtime-ignore`), single-resolution `ResolveReleaseTag`, mandatory `SHA256SUMS` / `ValidateExecutableHeader` / `bundle.ValidateCompleteness` staging verification, OS-level `.runtime-activate.lock`, `activation-intent.json` journal, `runtime-manifest.json` single commit point, `RecoverInterruptedActivation`, and live Windows running-executable replacement (`RunningBinaryReplacedWhileInUse`, `RestartRequired`).
  3. **Release CI & Skill/Instruction Provenance (`227.004-T`, `227.005-T`)**: `.github/workflows/release.yml` pre-built `gsd-assets-v<version>.zip` + `SHA256SUMS` with `ci-security.instructions.md` compliance, and `install-harness` / `tune-harness` / `copilot-instructions` provenance alignment.
* **Merge & Closure**: Merged in PR #81 (`274c84ed4b9e97e87f1602f918226a7ff23a2d46`); closed in `docs/closure/234-S-227-F-post-merge-closure.md` (`READY`, `compaction_status: done`).
