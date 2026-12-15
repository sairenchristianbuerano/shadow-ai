package code

import (
	"reflect"
	"testing"
)

func TestManifestPackages(t *testing.T) {
	pyproject := `[project]
name = "x"
classifiers = [
  "Programming Language :: Python",
]
dependencies = [
  "openai-agents>=0.2",
  'crewai[tools]~=0.1',
  "other"
]

[project.optional-dependencies]
dev = ["pytest"]

[dependency-groups]
lint = ["ruff", {include-group = "dev"}]

[tool.poetry.dependencies]
python = "^3.11"
fastmcp = "*"

[tool.poetry.group.ml.dependencies]
dspy = "1"
`
	reqs := `# comment
-r other.txt
-e .
--index-url x
https://x/y.whl
semantic_kernel[azure]==1.0 ; python_version > "3.9"
`
	tests := []struct {
		name, rel, data, eco string
		want                 []string
	}{
		{"package.json", "package.json", `{"dependencies":{"a":"1"},"devDependencies":{"b":"1"},"peerDependencies":{"c":"1"},"optionalDependencies":{"d":"1"}}`, "npm", []string{"a", "b", "c", "d"}},
		{"package.json invalid", "package.json", `{nope`, "npm", nil},
		{"pyproject", "pyproject.toml", pyproject, "pypi", []string{"crewai", "dspy", "fastmcp", "openai-agents", "other", "pytest", "ruff"}},
		{"requirements-dev", "requirements-dev.txt", reqs, "pypi", []string{"semantic_kernel"}},
		{"requirements dir", "requirements/base.txt", reqs, "pypi", []string{"semantic_kernel"}},
		{"Pipfile", "Pipfile", "[packages]\nmcp = \"*\"\n[dev-packages]\nblack = \"*\"\n", "pypi", []string{"black", "mcp"}},
		{"go.mod", "go.mod", "module m\n\nrequire github.com/cloudwego/eino v0.3.0\n\nrequire (\n\tgithub.com/mark3labs/mcp-go v0.8.0 // indirect\n)\n", "go", []string{"github.com/cloudwego/eino", "github.com/mark3labs/mcp-go"}},
		{"pom.xml", "pom.xml", `<project xmlns="http://maven.apache.org/POM/4.0.0"><dependencies><dependency><groupId>dev.langchain4j</groupId><artifactId>langchain4j</artifactId></dependency></dependencies><dependencyManagement><dependencies><dependency><groupId>ai.koog</groupId><artifactId>koog-agents-jvm</artifactId></dependency></dependencies></dependencyManagement></project>`, "maven", []string{"ai.koog:koog-agents-jvm", "dev.langchain4j:langchain4j"}},
		{"gradle kts", "build.gradle.kts", `implementation("dev.langchain4j:langchain4j-open-ai:0.35.0")`, "maven", []string{"dev.langchain4j:langchain4j-open-ai"}},
		{"gradle", "app/build.gradle", `implementation 'com.google.adk:google-adk:0.2.0'`, "maven", []string{"com.google.adk:google-adk"}},
		{"libs toml", "gradle/libs.versions.toml", `adk = { module = "com.google.adk:google-adk-dev", version = "1" }`, "maven", []string{"com.google.adk:google-adk-dev"}},
		{"csproj", "src/App.csproj", `<PackageReference Include="Microsoft.SemanticKernel" Version="1.0" />`, "nuget", []string{"Microsoft.SemanticKernel"}},
		{"props", "Directory.Packages.props", `<PackageVersion Include="ModelContextProtocol" Version="0.1" />`, "nuget", []string{"ModelContextProtocol"}},
		{"packages.config", "packages.config", `<package id="Microsoft.AutoGen.Core" version="0.1" />`, "nuget", []string{"Microsoft.AutoGen.Core"}},
		{"readme", "README.md", "# hi", "", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			eco, names := manifestPackages(tc.rel, []byte(tc.data))
			if eco != tc.eco || !reflect.DeepEqual(names, tc.want) {
				t.Fatalf("got %q %v, want %q %v", eco, names, tc.eco, tc.want)
			}
			if isManifest(tc.rel) != (tc.eco != "") {
				t.Fatalf("isManifest(%q) wrong", tc.rel)
			}
		})
	}
}

func TestManifestFrameworks_EmbeddedBundle(t *testing.T) {
	b := embeddedBundle(t)
	for _, tc := range []struct{ eco, name, id string }{
		{"pypi", "openai-agents", "openai-agents"},
		{"npm", "@anthropic-ai/claude-agent-sdk", "claude-agent-sdk"},
		{"go", "github.com/cloudwego/eino", "eino"},
		{"maven", "dev.langchain4j:langchain4j", "langchain4j"},
		{"nuget", "Microsoft.SemanticKernel", "semantic-kernel"},
	} {
		f, ok := b.FrameworkByPackage(tc.eco, tc.name)
		if !ok || f.ID != tc.id {
			t.Errorf("%s %s: got %v %v, want %s", tc.eco, tc.name, f, ok, tc.id)
		}
	}
}

func TestEcosystemLanguage(t *testing.T) {
	for eco, lang := range map[string]string{"npm": "javascript", "pypi": "python", "go": "go", "maven": "java", "nuget": "csharp", "other": ""} {
		if got := ecosystemLanguage(eco); got != lang {
			t.Errorf("%s: got %q", eco, got)
		}
	}
}
