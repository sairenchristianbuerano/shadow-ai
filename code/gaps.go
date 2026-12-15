package code

import "sort"

// Gap names this package adds to a report, beyond the ones the schema owns.
const (
	// GapAnalyzerNotInstalled: the open-source Analyzer was not found.
	GapAnalyzerNotInstalled = "analyzer_not_installed"
	// GapAnalyzerSkipped: the caller asked not to run the Analyzer.
	GapAnalyzerSkipped = "analyzer_skipped"
	// GapAnalyzerTooOld: the Analyzer is older than the minimum version.
	GapAnalyzerTooOld = "analyzer_too_old"
	// GapAnalyzerVersionUnknown: the Analyzer's version line could not be read.
	GapAnalyzerVersionUnknown = "analyzer_version_unknown"
	// GapAnalyzerFailed: the Analyzer exited with an error.
	GapAnalyzerFailed = "analyzer_failed"
	// GapAnalyzerTimeout: the Analyzer was stopped at its time limit.
	GapAnalyzerTimeout = "analyzer_timeout"
	// GapAnalyzerRulesNotCached: the Analyzer has no rules cached locally.
	GapAnalyzerRulesNotCached = "analyzer_rules_not_cached"
	// GapAnalyzerWrongBinary: the program found is not the open-source Analyzer.
	GapAnalyzerWrongBinary = "analyzer_wrong_binary"
	// GapAnalyzerBadOutput: the Analyzer's output could not be read.
	GapAnalyzerBadOutput = "analyzer_bad_output"
	// GapAnalyzerFilesSkipped: the Analyzer skipped some files.
	GapAnalyzerFilesSkipped = "analyzer_files_skipped"
	// GapAnalyzerRulesStale: the Analyzer's cached rules are past their signed date.
	GapAnalyzerRulesStale = "analyzer_rules_stale"
	// GapAnalyzerRulesSkipped: the Analyzer skipped rules it cannot run.
	GapAnalyzerRulesSkipped = "analyzer_rules_skipped"
	// GapRepoNoRemote: the repo has no usable remote origin.
	GapRepoNoRemote = "repo_no_remote"
	// GapGitNotInstalled: git was not found.
	GapGitNotInstalled = "git_not_installed"
	// GapGitFailed: a git command failed.
	GapGitFailed = "git_failed"
	// GapSetupPartsNotRead: a coding-agent setup was found but its parts were not read.
	GapSetupPartsNotRead = "setup_parts_not_read"
	// GapValuesLeftOut: values the schema refuses were left out of the report.
	GapValuesLeftOut = "values_left_out"
)

// gaps is a set of gap names collected during a scan.
type gaps map[string]bool

// add records a gap.
func (g gaps) add(name string) { g[name] = true }

// list returns the gap names sorted, or nil when there are none.
func (g gaps) list() []string {
	if len(g) == 0 {
		return nil
	}
	out := make([]string, 0, len(g))
	for n := range g {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
