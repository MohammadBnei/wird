# Releasing the APK

A release is one button and one small pull request. The button checks the app, picks the newest release tag on `main`, and builds and uploads a signed Android APK. The pull request publishes it at `https://wird.bnei.dev/download/android`, the link behind the public page's Download button. Nobody edits a version or types a tag: `release.yml` cuts the tags for the server and the app alike ([ADR 0041](../adr/0041-one-version-line-cut-by-git-cliff.md)). [ADR 0019](../adr/0019-the-apk-is-built-on-a-tag-and-published-by-ci.md) records the APK, and [ADR 0022](../adr/0022-a-release-is-cut-by-one-button-from-the-pubspec.md) records the button, and [ADR 0043](../adr/0043-a-pull-request-on-forgejo-publishes-the-apk.md) the pull request. The same button also feeds Google Play and TestFlight once they are switched on: see [releasing to the stores](releasing-to-stores.md).

```mermaid
sequenceDiagram
  participant You
  participant RA as release-app
  participant AC as app-checks
  participant Main as main
  participant APK as apk
  participant OS as Object store
  participant API as wird-api

  You->>RA: Run workflow on main
  RA->>AC: flutter analyze, app tests
  AC-->>RA: pass
  RA->>Main: latest vX.Y.Z tag, nothing unreleased past it, not yet published
  RA->>APK: dispatch on main, tag as input
  APK->>APK: tag is vX.Y.Z and on main, then build and check the release key
  APK->>OS: upload android/wird-<digest>.apk
  APK-->>You: run summary names the key and the version
  You->>Main: pull request on Forgejo sets WIRD_APK_KEY and WIRD_APK_VERSION
  Main-->>API: ArgoCD rolls the pod
```

## Where the version lives

In the tag. Every push to `main` that passes the checks is released by [`release.yml`](../../.github/workflows/release.yml): git-cliff reads the Conventional Commit subjects since the last tag and tags `vX.Y.Z` on the merged commit. The app build takes `X.Y.Z` from that tag as its build name, and the commit count at the tag as its build number `N`, which only rises. It passes `X.Y.Z` into the app as `--dart-define=WIRD_VERSION`, which is what a bug report names ([report.dart](../../app/lib/features/report/report.dart#L16-L22)). A laptop run or a walk build reports `dev`.

The `version:` line in [`app/pubspec.yaml`](../../app/pubspec.yaml) is what a local build uses. Releases override it, so leave it alone.

## Cut a release

1. Merge what should ship to `main`, after `./scripts/qa.sh` passes on a Mac.
2. Wait for `release.yml` on that merge to finish its `release` job: it is what tags it. A `feat` raises the minor version, anything else the patch; a breaking change at `0.x` raises the minor.
3. On GitHub (the app builds still run there), open **Actions → release-app → Run workflow** and keep the branch on `main`. [`release-app.yml`](../../.github/workflows/release-app.yml) runs [`app-checks.yml`](../../.github/workflows/app-checks.yml), then picks the newest `vX.Y.Z` tag on `main`.
4. It then starts [`apk.yml`](../../.github/workflows/apk.yml) on `main`, with the tag as its `tag` input. The workflow file that runs is always the one on `main`, never the tag's. Its run summary ends with the key and the version it uploaded.
5. Set `WIRD_APK_KEY` and `WIRD_APK_VERSION` to those two values in [`helm/values.yaml`](../../helm/values.yaml), in one pull request on Forgejo with one commit, `chore(deploy): publish vX.Y.Z at /download/android`. The button reads that subject, so keep it. The new build is live once it is merged and ArgoCD syncs it.

The button refuses in two cases. One: `main` has commits past the tag that are not the bots' own `chore(release)` or `chore(deploy)` commits, so the tag would leave them out. Usually `release.yml` is still running. If those commits touch only Markdown or `helm/`, they have no run of their own: run `release` by hand on `main` in Forgejo's Actions tab to release them, then press the button again. Two: the tag is already published at `/download/android`. `apk.yml` refuses a tag that is not `vX.Y.Z` or is not on `main`, any missing signing value, and an APK signed with the debug key. Nothing is published then.

A tag pushed by hand publishes nothing: `apk.yml` no longer starts on a tag push.

## A new key in a sync op ships server first

When a release adds a key to the body of a sync op, release it only after the `wird-api` that accepts that key is deployed. The server decodes every body strictly and refuses a key it does not know ([Sync endpoints](../architecture/api/sync-endpoints.md#5-apply-by-kind)). A refused op is a **parked op**: it is never sent again on its own, and the reader has to send it again by hand in Settings. `locale` and `sense_hash` on `report_written` are such keys ([ADR 0026](../adr/0026-reports-are-triaged-and-turned-into-issues.md#consequences)). Check the running image tag against `helm/values.yaml` before pressing the button ([Deploy](../architecture/deploy.md#8-knowing-your-commit-is-live)).

## When the build fails after the tag

The tag was on `main` before the button was pressed. If a build then fails — the secret store, signing, the upload — do not press the button again: it dispatches both builds, and the one that passed (TestFlight, say) fails the second time on the build number it already used. Retry only the failed workflow: **Actions → apk** (or **ipa**) **→ Run workflow**, keep the branch on `main`, and type the tag `vX.Y.Z` in the `tag` input. It builds and uploads as if the button had started it.

The object key carries the first 12 characters of the APK's sha256. A published key is never overwritten, so a phone resuming a download never gets half of one build and half of another. The route is served by [`apk.go`](../../server/internal/api/apk.go#L26).

## The checks, and where the rest of the gate runs

`app-checks.yml` runs `flutter analyze` and `flutter test --exclude-tags golden` on Linux, on every pull request that touches `app/` and before every release. The screenshot tests carry the `golden` tag ([dart_test.yaml](../../app/dart_test.yaml)) because they are drawn on macOS and differ by a few pixels elsewhere. They, the end-to-end journeys and the audits run in `./scripts/qa.sh` on a Mac, which stays the merge gate.

## Installing over an older build

- **A phone with a debug-signed build** cannot take a release APK as an update. Android refuses it because the signing key differs. Uninstall first. That deletes the app's local data, including the downloaded voice model.
- **A phone with a release APK** refuses a later local walk build. The release APK carries version code 2000 plus the commit count (2548 or more; it was 2015 up to v0.0.14), and a walk build passes `force-version-code-ignoring-abi`, which makes it 1. Install the walk build with `adb install -d`, or uninstall first.

## A build without a release

Run the `apk` workflow by hand from the Actions tab, on `main`, leaving `tag` empty. It builds and uploads, and the run summary names the key, but it does not publish: only a release moves `/download/android`. That build reports itself as the last release plus its commit, `X.Y.Z+<sha>`, so a report from it names no release it is not.

## Who can read the signing key

The workflow reads the release keystore and the store key over OIDC, from Wird's own secret project. The machine identity it uses can read only that project, and accepts only this workflow file, run from `main` ([ADR 0042](../adr/0042-secret-jobs-run-main-workflow-only.md)). It is never the identity the image build uses: that one can read a project every app shares, and the keystore must never live there.
