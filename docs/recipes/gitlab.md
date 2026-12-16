# GitLab CI/CD

**Not yet run.** This pipeline has not run on GitLab yet. [How they are tested](README.md#how-they-are-tested) says what has been checked.

Copy the `trustabl-discover` job from [gitlab/.gitlab-ci.yml](gitlab/.gitlab-ci.yml) into the project's `.gitlab-ci.yml`.

It runs on merge requests and on the default branch, in an `alpine` image, so the runner needs to reach github.com. The job installs curl, coreutils and git, downloads Trustabl Discover and the Analyzer into a temporary folder, and checks each archive against the SHA-256 beside its version. A failed check stops the job.

On a merge request it fetches the merge request's base commit, `CI_MERGE_REQUEST_DIFF_BASE_SHA`, and passes it as `--base` with `--fail-on high`. On the default branch it scans without a gate. To keep a merge request from merging while the job fails, turn on the project setting Pipelines must succeed.

The report folder is kept as an artifact even when the job fails (`artifacts: when: always`). The job does not hand GitLab a SARIF report.
