# Plugin implementation sequence

Design: [Uniform plugin permissions](../specs/2026-12-17-plugin-trust-design.md), approved 2026-12-17.

## First delivery — isolation and package contracts

- Verify a real Windows AppContainer helper with no direct network access, denied private files and child processes, and an allowed host communication channel. Keep the test probe separate from the existing launch path until the full boundary is verified.
- Build and inspect Windows ZIP packages without running plugin code. Reject ambiguous paths, duplicate files, mismatched digests, incompatible targets and oversized inputs. Exercise a local sample with the packaging CLI.
- Exercise uniform permission checks against the inspected content, installation identity, mode and requested loopback port. No publisher or signature exception. Verify denial, replacement, revocation and restart.
- Bind only authorized IPv4 loopback UDP ports. Verify port conflicts, rate and byte budgets, bounded delivery and cancellation with real local sockets.

## Integration sequence

- Stage and verify installed payloads, persist version and data snapshots, and add explicit confirmation, rollback and uninstall. Apply launch authorization to automatic starts and every restart, including builtins and development roots, alongside the authorization UI and safe startup.
- Integrate the restricted launcher, authenticated transport and negotiated datagram delivery. Validate existing native plugins and a restricted sample before exposing plugin installation.
- Add bilingual device setup, input testing and declarative configuration. Reuse the package pipeline for repository acquisition later.

Use the repository Go cache. Run targeted package and race checks, Windows integration checks and frontend tests for the respective changes.
