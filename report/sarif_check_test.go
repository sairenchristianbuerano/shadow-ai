package report

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// allowedKeys lists the keys SARIF 2.1.0 allows on each kind of object.
var allowedKeys = map[string]string{
	"log":      "$schema version runs inlineExternalProperties properties",
	"run":      "tool invocations conversion language versionControlProvenance originalUriBaseIds artifacts logicalLocations graphs results automationDetails runAggregates baselineGuid redactionTokens defaultEncoding defaultSourceLanguage newlineSequences columnKind externalPropertyFileReferences threadFlowLocations taxonomies addresses translations policies webRequests webResponses specialLocations properties",
	"tool":     "driver extensions properties",
	"driver":   "guid name organization product productSuite shortDescription fullDescription fullName version semanticVersion dottedQuadFileVersion releaseDateUtc downloadUri informationUri globalMessageStrings notifications rules taxa locations language contents isComprehensive localizedDataSemanticVersion minimumRequiredLocalizedDataSemanticVersion associatedComponent translationMetadata supportedTaxonomies properties",
	"rule":     "id deprecatedIds guid deprecatedGuids name deprecatedNames shortDescription fullDescription messageStrings defaultConfiguration helpUri help relationships properties",
	"text":     "text markdown properties",
	"config":   "enabled level rank parameters properties",
	"result":   "ruleId ruleIndex rule kind level message analysisTarget locations guid correlationGuid occurrenceCount partialFingerprints fingerprints stacks codeFlows graphs graphTraversals relatedLocations suppressions baselineState rank attachments hostedViewerUri workItemUris provenance fixes taxa webRequest webResponse properties",
	"message":  "text markdown id arguments properties",
	"location": "id physicalLocation logicalLocations message annotations relationships properties",
	"physical": "address artifactLocation region contextRegion properties",
	"artifact": "uri uriBaseId index description properties",
	"region":   "startLine startColumn endLine endColumn charOffset charLength byteOffset byteLength snippet message sourceLanguage properties",
}

// checkSARIF fails the test unless data has the SARIF 2.1.0 shape this
// writer promises: known keys only, the required keys, and our own rules for
// results.
func checkSARIF(t *testing.T, data []byte) {
	t.Helper()
	var log map[string]any
	if err := json.Unmarshal(data, &log); err != nil {
		t.Fatalf("SARIF is not JSON: %v", err)
	}
	obj := func(kind, where string, v any, required ...string) map[string]any {
		t.Helper()
		m, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("%s: want an object, got %T", where, v)
		}
		allowed := strings.Fields(allowedKeys[kind])
		for k := range m {
			if !slices.Contains(allowed, k) {
				t.Errorf("%s: key %q is not allowed on a SARIF %s", where, k, kind)
			}
		}
		for _, k := range required {
			if _, ok := m[k]; !ok {
				t.Errorf("%s: required key %q is missing", where, k)
			}
		}
		return m
	}
	obj("log", "log", log, "version", "runs")
	if log["version"] != "2.1.0" {
		t.Errorf("version = %v, want 2.1.0", log["version"])
	}
	runs, _ := log["runs"].([]any)
	if len(runs) != 1 {
		t.Fatalf("runs = %d, want exactly 1", len(runs))
	}
	run := obj("run", "run", runs[0], "tool", "results")
	driver := obj("driver", "driver", obj("tool", "tool", run["tool"], "driver")["driver"], "name")
	ruleIDs := []string{}
	rules, _ := driver["rules"].([]any)
	for i, rv := range rules {
		where := "rule " + string(rune('0'+i))
		rule := obj("rule", where, rv, "id")
		id, _ := rule["id"].(string)
		if slices.Contains(ruleIDs, id) {
			t.Errorf("%s: id %q is not unique", where, id)
		}
		ruleIDs = append(ruleIDs, id)
		for _, k := range []string{"shortDescription", "fullDescription", "help"} {
			if v, ok := rule[k]; ok {
				obj("text", where+"."+k, v, "text")
			}
		}
		if v, ok := rule["defaultConfiguration"]; ok {
			obj("config", where+".defaultConfiguration", v)
		}
	}
	results, ok := run["results"].([]any)
	if !ok {
		t.Fatalf("results must be an array, got %T", run["results"])
	}
	for i, rv := range results {
		where := "result " + string(rune('0'+i))
		res := obj("result", where, rv)
		rid, _ := res["ruleId"].(string)
		idx, _ := res["ruleIndex"].(float64)
		if int(idx) >= len(ruleIDs) || ruleIDs[int(idx)] != rid {
			t.Errorf("%s: ruleId %q does not match ruleIndex %v", where, rid, res["ruleIndex"])
		}
		if lv, _ := res["level"].(string); !slices.Contains([]string{"none", "note", "warning", "error"}, lv) {
			t.Errorf("%s: level %q is not a SARIF level", where, lv)
		}
		msg := obj("message", where+".message", res["message"])
		if s, _ := msg["text"].(string); s == "" {
			t.Errorf("%s: message text is empty", where)
		}
		if pf, ok := res["partialFingerprints"].(map[string]any); ok {
			if _, bad := pf["primaryLocationLineHash"]; bad {
				t.Errorf("%s: primaryLocationLineHash must not be set", where)
			}
		}
		locs, _ := res["locations"].([]any)
		if len(locs) != 1 {
			t.Errorf("%s: locations = %d, want 1", where, len(locs))
			continue
		}
		loc := obj("location", where+".location", locs[0])
		phys := obj("physical", where+".physicalLocation", loc["physicalLocation"])
		art := obj("artifact", where+".artifactLocation", phys["artifactLocation"])
		uri, _ := art["uri"].(string)
		u, err := url.Parse(uri)
		switch {
		case uri == "", err != nil:
			t.Errorf("%s: uri %q is empty or invalid", where, uri)
		case u.Scheme != "" || strings.HasPrefix(uri, "/") || slices.Contains(strings.Split(uri, "/"), ".."):
			t.Errorf("%s: uri %q must be relative with no .. segment", where, uri)
		}
		if art["uriBaseId"] != "%SRCROOT%" {
			t.Errorf("%s: uriBaseId = %v, want %%SRCROOT%%", where, art["uriBaseId"])
		}
		reg := obj("region", where+".region", phys["region"])
		start, _ := reg["startLine"].(float64)
		end, _ := reg["endLine"].(float64)
		if start < 1 || end < start {
			t.Errorf("%s: region %v to %v is not a valid line range", where, start, end)
		}
	}
}
