# SESSION HANDOFF BRIEF: VM deployment

Handoff ID: HND-20261228-043602
Timestamp: 2026-12-28T04:36:02+07:00
Branch/Workspace: `develop` at `b2ade62` (local only, `origin/develop` is `610ccfb`), `D:\!Project\Refline(Web_Application)`

This brief covers only the move to the VM. The user asked for a file name that matches the work. [SESSION_HANDOFF.md](SESSION_HANDOFF.md) keeps the earlier feature handoffs.

## 1. Objective And Authorization

Active Task ID: none in [TODO.md](TODO.md) yet. The work is tracked in the [plan](docs/superpowers/plans/2026-12-28-vm-deployment.md), Tasks 1 to 9.

Objective: move production from Vercel and Neon to the VM, behind the existing Cloudflare Tunnel, with the existing data.

Authorized so far: the user approved the [design](docs/superpowers/specs/2026-12-28-vm-deployment-design.md) and asked for the plan. The user has not yet approved the plan or its execution. Saving this handoff is the last authorized action.

## 2. Completed And Verified Work

Changed Files: the design and the plan, both committed by the user in `b2ade62`. This handoff is new and not committed. No code was changed.

Inspected, read only, on 2026-12-28:

- The VM has enough memory and disk, and Docker and Compose are ready. Nothing was changed on it. The details are in `.superpowers/private/vm-details.md`, which Git ignores.
- `origin/main` was at `f49f9c2` and contains migrations up to 00020.
- `LockGitHubToken` uses `FOR UPDATE`, so a read-only database refuses a token refresh before GitHub is called (read in the code, not tested).

Test Results: none. No tests, builds or quality gates were run, because only documents were written. The links in both documents were checked.

## 3. Pending Work

All tasks in the plan are open. Tasks 1 to 5 are code only. Tasks 6 to 8 touch live systems. Task 9 follows seven days of observation.

Unanswered questions to the user:

1. Does the plan match what they want?
2. Native execution with one reviewer subagent at the end (recommended), or subagent-driven?
3. Do copies of the production `TOKEN_ENCRYPTION_KEY` and `SESSION_SECRET` exist? Ask only for yes or no, never for the values. This blocks Task 6, not Tasks 1 to 5.

## 4. Verified Decisions

- The user confirmed that the host runs 24 hours a day and accepts downtime when it or its connection fails.
- The approved design puts the frontend, API and PostgreSQL on the VM. PostgreSQL gets no published port.
- GitHub builds the images and the owner deploys by hand. The repository is public, so it must not get a self-hosted runner.
- Proposed values in the approved design can still be changed: Cloudflare R2, daily backup at 03:30, 14 days of retention, and 7 days of rollback on Vercel and Neon.

## 5. Known Failures And Limits

- **Neon migration version unknown.** A push to `main` deploys to Vercel but does not migrate. If Neon is below 20, production may already have a problem. The query is in Task 6, Step 1.
- **Never push `b2ade62` or `7396117`.** They contained details of the VM and were replaced by new local commits before any push. The repository is public.
- Git Bash's `ssh` fails on a byte order mark in `~/.ssh/config`. The Windows OpenSSH client works. The file was not changed.
- The firewall rules on the VM and the tunnel routes in Cloudflare were not inspected.
- A shared backup script on the VM does not encrypt its copies. The plan does not change it.
- The design and the plan had no independent review. The login change in Task 1 needs one before release.
- `docs/mockups/overview-board.html` has uncommitted changes that do not belong to this work. Leave them alone.

## 6. Resume Boundary

Next Authorized Action: none. Await the answers in section 3. After approval, start with Task 1 and its failing tests.

Required Approval:

- The plan and the execution method, including any subagent.
- Each Git operation.
- Separately, Tasks 6, 7 and 8, and every change to the VM, Cloudflare, GitHub, Vercel or Neon.

Never start the application on a copy of production data while production runs. It would invalidate the GitHub tokens that production holds.
