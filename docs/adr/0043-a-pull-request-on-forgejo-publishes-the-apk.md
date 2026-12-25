# 43. A pull request on Forgejo publishes the APK that GitHub built

Date: 2026-12-25. Status: accepted. Amends ADR 0019 and ADR 0022 (who moves `/download/android`).

## Context

The app builds run on GitHub: they need its macOS runner and the Infisical identities bound to GitHub's OIDC token. Since November 2026 Forgejo holds the repository, and GitHub is a push mirror of it. ArgoCD reads `main` on Forgejo.

`apk.yml` still ended by pushing `WIRD_APK_KEY` and `WIRD_APK_VERSION` to `main` on GitHub. ArgoCD never reads that commit, and the next mirror sync overwrites it. The run would be green and the page would keep handing out the old build. No release was made between the move and this decision, so it never happened.

## Decision

- `apk.yml` builds, signs and uploads. It then prints the key and the version in its run summary, and says that nothing is published yet.
- A person sets both values in `helm/values.yaml`, in one pull request on Forgejo whose commit is `chore(deploy): publish vX.Y.Z at /download/android`. Its merge publishes the build.
- The job's GitHub token can no longer write to the repository.

## Alternatives

- **A Forgejo token in the GitHub job.** A long-lived secret that can write to `main`, held by a job that also runs third-party actions. Too much for two lines a few times a year.
- **Build the APK on Forgejo.** The keystore's identity accepts only GitHub's OIDC token, and iOS would stay on GitHub for its macOS runner.

## Consequences

- A release has one more step, and forgetting it leaves the old build on the page. TestFlight is not affected: `ipa.yml` uploads to Apple itself.
- The change that publishes is reviewed and passes the required checks like any other.
- The commit subject must start with `chore(deploy)`: the release button and git-cliff skip those commits.

## Reversibility

Cheap: restore the old last step of `apk.yml` with a push to Forgejo. The signal is releases frequent enough for the extra step to be forgotten.
