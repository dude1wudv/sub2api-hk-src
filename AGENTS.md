Changes to the managed-protocol contract must be checked against `../apps/heliosgen-sub2api/` on both ends.

## Git, PR, and Manual HK Deployment
1. Create a feature branch from `main`/`master`. Never force push maintenance branches, never rewrite history, and never commit directly to `main`/`master`.
2. Read the target repository's `AGENTS.md`, `README`, and existing check commands first.
3. After editing, run the repository's existing tests, type checks, and builds; do not skip failing checks.
4. Open a PR clearly stating: what changed, why, what was verified, what was not verified, and what the risks are. Record local checks for the affected components. HK push and PR events do not run GitHub CI. For chat-demo use pnpm install --frozen-lockfile, pnpm test:run, pnpm type and pnpm build in the client repository.
5. Merge into `main`/`master`.

For an authorized HK release, run the following command manually after local checks pass and the PR merges. Replace `<SHA>` with the full 40-character merge commit on `main`. The GitHub deployment webhook is disabled.

```bash
ssh hk "flock -n /var/lib/cloud-maintenance/worker.lock python3 /opt/cloud-maintenance/deploy.py --config /etc/cloud-maintenance/projects.json run sub2api --sha <SHA> --mode deploy"
```

The command shares the HK worker lock and runs the pinned `deploy/chat_release.py` with backups, migration checks, billing fingerprints and rollback protection. If the lock is busy, check the running job and retry once it finishes. Verify the running SHA, migrations, embedded assets, and health at the application, Caddy and public endpoints. Record authorized paid acceptance separately.

If modifying the `chat-demo` submodule:
- First open and merge a PR in `dude1wudv/chat-demo`.
- Then update the submodule pointer in `dude1wudv/sub2api-hk-src` via PR and merge.
- Manually deploy the merged `sub2api-hk-src` commit on HK.
