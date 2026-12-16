# Azure Pipelines

**Not yet run.** This pipeline has not run on Azure Pipelines yet. [How they are tested](README.md#how-they-are-tested) says what has been checked.

Copy [azure-pipelines/azure-pipelines.yml](azure-pipelines/azure-pipelines.yml) to the repository, or add its steps to your pipeline.

It runs on pushes to `main` and on pull requests into `main`. `pr:` works for GitHub and Bitbucket repositories. For Azure Repos, add a build validation branch policy that runs this pipeline instead.

The checkout step keeps the job's credentials in the checkout (`persistCredentials: true`), so the scan can fetch the target branch of a private repository. The first script step downloads Trustabl Discover and the Analyzer, checks each archive against the SHA-256 beside its version, installs both and pulls the Analyzer's rules. The second runs the scan. Both start with `set -euo pipefail`, because an Azure script step does not stop at a failed command by itself.

On a pull request, the scan fetches the target branch, `System.PullRequest.TargetBranch`, into a local branch named `base`, and passes `--base base` with `--fail-on high`. On `main` it scans without a gate. The report folder is published as a pipeline artifact even when the scan fails (`condition: succeededOrFailed()`).

The Microsoft-hosted Ubuntu image has `az`, `gh` and `kubectl`, so the run shows the sources that use them as not connected. That is expected: none has a credential there.
