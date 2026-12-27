# Code signing

The policy (what is signed, who approves, what the app sends over the network) is
[CODE_SIGNING_POLICY.md](../CODE_SIGNING_POLICY.md). This page is how the release is wired up.

## Unsigned and signed releases

`release.yml` asks whether SignPath is configured:

| `SIGNPATH_API_TOKEN` (secret) | `SIGNPATH_ORGANIZATION_ID` (variable or secret) | Release |
| --- | --- | --- |
| not set | not set | the installer of the build job, unsigned |
| set | set | signed with SignPath, see below |
| only one of them | | fails |

Pull requests, pushes to `main` and local builds never sign and need no SignPath settings.

## The signed build

SignPath signs files that a GitHub-hosted runner uploaded as an artifact. The app and the uninstaller have to be
signed before they are packed, so there are two signing requests:

1. `app/build.sh --uninstaller-stub` builds the app and a stub that writes `Uninstall.exe`.
2. `WoW Tools Forever.exe` and `Uninstall.exe` are uploaded and signed (artifact configuration `programs`).
3. `app/build.sh --signed-installer` packs the signed files from `app/build/signed/`.
4. The installer is uploaded and signed (artifact configuration `installer`).
5. `scripts/installer_smoke.ps1 -RequireSignature` checks all three signatures and their timestamps with
   `signtool verify /pa /tw`, installs, starts the app once and uninstalls.
6. Only then is `SHA256SUMS.txt` computed from the signed installer and the release published.

CI runs steps 1 and 3 with unsigned files on every pull request.

## Setup in SignPath, after the project is approved

1. Install the SignPath GitHub App on this repository and add the trusted build system "GitHub.com" to the project.
2. Project slug `wow-tools-forever`, signing policy slug `release-signing` with manual approval. Other names go
   into the repository variables `SIGNPATH_PROJECT_SLUG` and `SIGNPATH_SIGNING_POLICY_SLUG`.
3. Two artifact configurations:

   `programs`

   ```xml
   <artifact-configuration xmlns="http://signpath.io/artifact-configuration/v1">
     <zip-file>
       <pe-file path="WoW Tools Forever.exe" product-name="WoW Tools Forever"><authenticode-sign/></pe-file>
       <pe-file path="Uninstall.exe" product-name="WoW Tools Forever"><authenticode-sign/></pe-file>
     </zip-file>
   </artifact-configuration>
   ```

   `installer`

   ```xml
   <artifact-configuration xmlns="http://signpath.io/artifact-configuration/v1">
     <zip-file>
       <pe-file path="WoW-Tools-Forever-Setup-*.exe" product-name="WoW Tools Forever"><authenticode-sign/></pe-file>
     </zip-file>
   </artifact-configuration>
   ```

4. `gh secret set SIGNPATH_API_TOKEN` (a token of a submitter user) and
   `gh variable set SIGNPATH_ORGANIZATION_ID`.
5. Approve both signing requests of a release in SignPath; each waits up to an hour.

## Not yet done: the updater

The app's updater (`app/update.go`) checks size and SHA-256, not the Authenticode signature. A signature check
there belongs in a later version, once signed releases exist and the certificate's subject is known from them: a
wrong expectation would stop every installed app from updating.
