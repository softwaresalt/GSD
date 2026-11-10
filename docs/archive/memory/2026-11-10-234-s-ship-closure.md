---
title: "Ship Session Memory: 234-S / 227-F — Track B Workspace-Root Runtime & Versioned Release ZIPs"
description: "Ship execution and post-merge closure memory for Shipment 234-S (Feature 227-F, tasks 227.001-T..227.007-T)"
doc_type: memory
date: 2026-11-10T19:11:00Z
shipment_id: "234-S"
feature_id: "227-F"
---

# Ship Session Memory: `234-S` / `227-F`

* **Tasks Completed**:
  - `227.001-T` (`f434db6f0f32aa596add14b107d2475077c0b1db`): Versioned bundle compatibility policy (`VersionedBundleFilename`, `ParseVersionedBundleFilename`, `CompareSemver`, `ListVersionedArchivesInDir`, `ValidateCompleteness`, `ResolveArchiveForVersion`, `ResolveArchiveInDir`, `ValidateDirectArchiveForVersion`) and `version.Home()` / `version.HomeE()` `.gsd` resolution.
  - `227.004-T` (`2a410800d6572030c3efb9c2419383ee353fe94d`): `.github/workflows/release.yml` pre-built `gsd-assets-v<version>.zip` + `SHA256SUMS` + CI security compliance, `.gitignore` rules, and `TestReleaseWorkflowAndInstallTuneZipProvenanceContract`.
  - `227.002-T` (`4d7d49f5500412debafd06a512562daf77b3a418`): `RuntimeManifest`, `ValidateRuntimeManifest`, `ReadRuntimeManifest`, `WriteRuntimeManifestAtomic`, `EnsureWorkspaceRuntimeIgnoreRules`, and `RunInstall` `.gsd` provisioning.
  - `227.003-T` (`082cc5a3c81bdb8c0a9976415ca842eb01b7300f`): Single-resolution immutable tag (`ResolveReleaseTag`), mandatory `SHA256SUMS` / `ValidateExecutableHeader` / `bundle.ValidateCompleteness` staging verification, and `copyFile(src == dst)` refusal in `RunUpdate`.
  - `227.006-T` (`230fcb9fe8f017439d58915e8afe8c1cde107d7e`): OS-level exclusive `.runtime-activate.lock`, `activation-intent.json` journal, `runtime-manifest.json` single commit point, and deterministic pre-commit rollback / post-commit roll-forward (`RecoverInterruptedActivation`).
  - `227.007-T` (`5ebef0a3acd51bb6c80ba5b539a0efd61f47c209`): `RunningBinaryReplacedWhileInUse` and `RestartRequired` reporting and live Windows running-executable replacement test (`deploy_windows_live_test.go`).
  - `227.005-T` (`1f903b1bebb7c07475608f30beaad1eef8234428`): `install-harness`, `tune-harness`, and `copilot-instructions` alignment + `.gsd/harness-manifest.yaml` checksum refresh.
* **PR & Merge**: PR #81 (`4f2db5cd5074602973d5fc88cc236dfd974568cd`) merged to `main` via merge commit `274c84ed4b9e97e87f1602f918226a7ff23a2d46` after resolving all 34 Copilot review findings across 4 rounds (`85177c4c8df881ee8652edfa2720ce6fafcdc337`, `c8c43cf598c0f0f90d114a975f004b6fc418bb05`, `73a89981e650ce5a154a9c40f731ae61e13f5f25`, `4f2db5cd5074602973d5fc88cc236dfd974568cd`) and passing P-018 `copilot-review` and all CI checks.
