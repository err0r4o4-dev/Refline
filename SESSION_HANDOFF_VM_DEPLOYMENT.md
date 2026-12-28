# SESSION HANDOFF BRIEF: VM deployment

Handoff ID: HND-20261228-052304
Timestamp: 2026-12-28T05:23:04+07:00
Branch/Workspace: checked out `feat/ui-redesign` at `d3f256b`, `D:\!Project\Refline(Web_Application)`. The VM work is `08e2bca`, contained in `origin/develop` (`76485d0`) and `origin/feat/ui-redesign`, not in `origin/main` (`f49f9c2`).

This brief covers only the move to the VM. It replaces HND-20261228-043602, which is in the Git history (`08e2bca`). [SESSION_HANDOFF.md](SESSION_HANDOFF.md) covers the other work.

## 1. Objective And Authorization

Active Task ID: none in [TODO.md](TODO.md). The [plan](docs/superpowers/plans/2026-12-28-vm-deployment.md), Tasks 1 to 9, tracks the work.

Objective: move production from Vercel and Neon to the VM, behind the existing Cloudflare Tunnel, with the existing data.

Authorized and done: Tasks 1 to 5, one reviewer subagent, removal of VM details from the public documents, and a soft reset with two new commits. Nothing further is authorized.

**The move itself has not started.** Production still runs on Vercel and Neon.

## 2. Completed And Verified Work

Changed Files: see `git show --stat 08e2bca`. In short: the login limit per client, `/api check token-key`, `compose.vm.yaml`, `tools/vm/`, the CI job `images`, their tests and the [operating guide](docs/VM_DEPLOYMENT.md). These files are unchanged between `08e2bca` and `d3f256b`.

Test Results: run earlier in this session, before the commit, and not repeated for this handoff. Only documents changed after the last run.

| Check | Result |
| --- | --- |
| Frontend test, lint, typecheck, build | Pass, 621 tests |
| Backend `go test ./...`, `go vet ./...`, build | Pass |
| `tests/vm-compose.ps1` | Pass |
| `tests/vm-scripts.sh`, in a Linux container | 27 of 27 |
| Disposable stack with real PostgreSQL and images | 33 of 33 |
| `tests/foundation-smoke.ps1`, `tests/domain-e2e.ps1` | Pass |

Independent review (reading only): the login change was approved with changes. All 4 important findings and 6 of 7 minor ones were fixed. The fixes were not reviewed again.

Hosted CI on `develop` `76485d0`, checked just before this handoff: run 52180508328 in progress, run 52180597689 queued. Result unknown.

## 3. Pending Work

Tasks 6 to 9 in the plan. Open before Task 6:

1. Do copies of the production `TOKEN_ENCRYPTION_KEY` and `SESSION_SECRET` exist? Asked, not answered. Ask only for yes or no, never for the values.
2. The migration version in Neon. Expected: 20. The query is in Task 6, Step 1.
3. Images exist only after CI passes on `main`. That push also deploys to Vercel.
4. The owner chooses the off-site storage and checks its price. Proposed: Cloudflare R2.

## 4. Verified Decisions

- The host runs 24 hours a day, and the user accepts downtime when it fails.
- The owner deploys by hand. The public repository must not get a self-hosted runner.
- The plan's Status section lists where the code differs from the plan. The reasons are in `.superpowers/sdd/2026-12-28-vm-deployment/progress.md`, which Git ignores.

## 5. Known Failures And Limits

- **Not tested:** pulling from GHCR, the check of the public URL, R2, and whether Cloudflare overwrites `CF-Connecting-IP`. The login limit depends on the last one. Task 6 tests it and must not skip it.
- Deferred minor finding: a failed image pull or an unhealthy PostgreSQL shows only Docker's own error.
- Self-hosted HTTPS now requires `LOGIN_PROXY_HMAC_KEY`. This also applies to the old Windows stack, if it is used as a fallback.
- The scripts are not executable in Git. The guide sets the mode with `chmod`.
- **Never push `b2ade62` or `7396117`.** They contain details of the VM. They were replaced before any push and are on no local or remote branch, only in the local reflog.
- The VM details for Task 6 are in `.superpowers/private/vm-details.md`, which Git ignores. Never commit it.
- The firewall on the VM and the tunnel routes were not inspected. A shared backup script on the VM does not encrypt its copies, and the plan does not change it.
- Git Bash's `ssh` fails on a byte order mark in `~/.ssh/config`. The Windows OpenSSH client works.
- Another session works on the UI redesign in this same directory. `TODO.md` has its uncommitted changes. Check `git status` and the branch before any edit.

## 6. Resume Boundary

Next Authorized Action: none. Await the answers in section 3 and approval for Task 6.

Required Approval:

- Each Git operation, including a merge into `main`.
- Separately, Tasks 6, 7 and 8, and every change to the VM, Cloudflare, GitHub, Vercel or Neon.
- Any further subagent.

Never start the application on a copy of production data while production runs. It would invalidate the GitHub tokens that production holds.
