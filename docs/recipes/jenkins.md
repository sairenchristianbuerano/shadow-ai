# Jenkins

**Not yet run.** This Jenkinsfile has not run on Jenkins yet. [How they are tested](README.md#how-they-are-tested) says what has been checked.

Copy [jenkins/Jenkinsfile](jenkins/Jenkinsfile) to the repository and build it with a Multibranch Pipeline job, so that pull requests build. The agent needs curl, git and GNU coreutils for `sha256sum`.

The stage downloads Trustabl Discover and the Analyzer into a temporary folder and checks each archive against the SHA-256 beside its version. On a pull request, `CHANGE_TARGET` names the target branch: the stage fetches it into a local branch named `base` and passes `--base base` with `--fail-on high`. On other branches it scans without a gate.

In a private repository, the stage's `git fetch` needs the job's credentials, which Jenkins does not leave in the workspace. Wrap the `sh` step in `withCredentials([gitUsernamePassword(credentialsId: '<your credentials ID>')])` from the Git plugin, or use an SSH remote with `sshagent`.

`archiveArtifacts` in `post { always }` keeps the report folder when the scan fails.
