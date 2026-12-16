# Bitbucket Pipelines

**Not yet run.** This pipeline has not run on Bitbucket yet. [How they are tested](README.md#how-they-are-tested) says what has been checked.

Copy [bitbucket/bitbucket-pipelines.yml](bitbucket/bitbucket-pipelines.yml) to the repository, or add its step to your `pull-requests` pipelines.

It runs on every pull request. The step downloads Trustabl Discover and the Analyzer, checks each archive against the SHA-256 beside its version, fetches the destination branch, `BITBUCKET_PR_DESTINATION_BRANCH`, into a local branch named `base`, and passes `--base base` with `--fail-on high`.

Bitbucket has no SARIF view, so the report folder is kept as an artifact, even when the step fails (`capture-on: always`). For the same reason the recipe runs on pull requests only: a run on the default branch would only keep an artifact.

Bitbucket sets `BITBUCKET_WORKSPACE`, so the run shows the bitbucket source as not connected. That is expected.
