# Git repository workflow

Project reviews keep the submitted source instead of deleting it after a scan. ZIPs are extracted, and uploaded files or pasted snippets are copied into a review-specific folder. Git reviews retain the checkout itself.

## Checkout location

The backend stores the checkout at:

```text
WORK_DIR/projects/<project-id>/reviews/<review-id>/source
WORK_DIR/projects/<project-id>/repository
```

The first path stores ZIP, single-file, and pasted-code reviews. The second stores Git checkouts.

With Docker Compose, `WORK_DIR` is `/app/data/work` and the persistent host folder is `backend/data/work`. For a locally run backend, the location is relative to the backend working directory unless `WORK_DIR` is configured differently.

## Pull and push

1. Open a project's review page and submit a GitHub HTTPS or SSH clone URL and branch.
2. The backend clones the selected branch into the persistent project checkout and scans it. The project keeps the repository URL and branch for later synchronization.
3. Use **Pull latest** to update the selected branch. Pulls use fast-forward-only behavior and will not overwrite local commits.
4. Use **Push changes** to push to `main` or create a named branch. Confirm the action before it stages and commits all changes in the project checkout.

Configure Git credentials for the backend runtime before using private repositories or pushing. Do not put credentials in the repository URL. Branch protection and remote permission rules still apply; a rejected push is reported and is not force-pushed.

## Deleting projects and reviews

Project owners can delete a project, which removes its review history, findings, uploaded source, and project checkout. A review creator or project owner can delete an individual review after it finishes; this removes that review's saved source and findings. Deleting a Git review keeps the project's shared repository checkout. Active reviews must finish before the project or review can be deleted.

Each completed review also snapshots every scanner-supported file it processed into the `scanned_files` database table. The report's **Scanned files** section reads the saved paths and file contents from that snapshot, so later uploads or Git pulls do not change an earlier report. Existing reviews are backfilled from their retained workspace when their file list is first opened.
