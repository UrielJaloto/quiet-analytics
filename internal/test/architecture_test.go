package test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const modulePath = "github.com/UrielJaloto/quiet-analytics"

const (
	layerCommand        = "cmd"
	layerDomain         = "domain"
	layerServices       = "services"
	layerPresentation   = "presentation"
	layerInfrastructure = "infrastructure"
	layerTest           = "test"
	layerUnknown        = "unknown"
)

var internalLayers = []string{layerDomain, layerServices, layerPresentation, layerInfrastructure}

var layerMayImport = map[string][]string{
	layerDomain:         {layerDomain},
	layerServices:       {layerDomain, layerServices},
	layerPresentation:   {layerDomain, layerServices, layerPresentation},
	layerInfrastructure: {layerDomain, layerServices, layerInfrastructure},
}

var domainMayUse = map[string][]string{
	"token":   {},
	"account": {"token"},
	"team":    {"account", "token"},
	"site":    {"team", "account"},
	"apikey":  {"team", "token"},
	"visitor": {"site"},
	"traffic": {},
	"event":   {"site", "visitor", "traffic"},
	"session": {"event", "traffic"},
	"report":  {"site", "traffic"},
}

var servicesMayUse = map[string][]string{
	"visitor":      {"visitor"},
	"client":       {"traffic"},
	"ingest":       {"event", "site", "visitor", "traffic"},
	"enrich":       {"event", "session", "traffic"},
	"registration": {"account", "team", "token"},
	"account":      {"account", "token"},
	"recovery":     {"account", "token"},
	"auth":         {"account", "token"},
	"team":         {"team", "account"},
	"invitation":   {"team", "account", "token"},
	"apikey":       {"apikey", "team", "token"},
	"site":         {"site", "team"},
	"report":       {"report", "site"},
	"runtime":      {},
}

var presentationMayUse = map[string][]string{
	"middleware": {},
	"collect":    {"middleware"},
	"statsapi":   {"middleware"},
	"dashboard":  {"middleware"},
	"cli":        {},
}

var thirdPartyAllowedIn = map[string][]string{
	"github.com/jackc/pgx":                {"internal/infrastructure/postgres", "internal/infrastructure/tracing", "cmd/quiet"},
	"github.com/ClickHouse/clickhouse-go": {"internal/infrastructure/clickhouse"},
	"github.com/twmb/franz-go":            {"internal/infrastructure/kafka"},
	"golang.org/x/crypto":                 {"internal/infrastructure/passwordhash"},
	"github.com/prometheus/client_golang": {"internal/infrastructure/metrics", "cmd/quiet"},
	"go.opentelemetry.io/otel":            {"internal/infrastructure/tracing", "internal/infrastructure/clickhouse", "internal/infrastructure/kafka", "cmd/quiet"},
}

var thirdPartyAllowedInTests = map[string][]string{
	"github.com/jackc/pgx":     {"cmd/quiet", "internal/test/e2e"},
	"github.com/twmb/franz-go": {"cmd/quiet", "internal/test/e2e"},
}

var domainStdlib = []string{
	"errors", "fmt", "strings", "strconv", "time", "math", "regexp", "slices", "unicode", "unicode/utf8",
	"net/mail", "net/url", "net/netip", "crypto/sha256", "encoding/binary", "encoding/hex", "encoding/base64",
}

type packageClass struct {
	Layer   string
	Context string
}

func (c packageClass) String() string {
	if c.Context == "" {
		return c.Layer
	}
	return c.Layer + "/" + c.Context
}

type packageImports struct {
	Path        string
	Imports     []string
	TestImports []string
}

func (p packageImports) allImports() []string {
	return append(slices.Clone(p.Imports), p.TestImports...)
}

type importRule func(subject packageImports, class packageClass, imported string) string

func TestClassify_Paths(t *testing.T) {
	cases := map[string]string{
		"internal/domain/site":     "domain/site",
		"internal/services/report": "services/report",
		"cmd/quiet":                "cmd/quiet",
		"internal/test/e2e":        "test/e2e",
		"internal/test":            "test",
		"internal/other/x":         "unknown",
		"internal/domain":          "unknown",
	}
	for path, want := range cases {
		t.Run(path, func(t *testing.T) {
			got := classify(path).String()

			if got != want {
				t.Errorf("classify(%q) = %q, want %q", path, got, want)
			}
		})
	}
}

func TestRules_SyntheticImports(t *testing.T) {
	cases := []struct {
		name     string
		rule     func([]packageImports) []string
		packages []packageImports
		wants    []string
	}{
		{
			name:     "LayerRule_DomainImportingServices_Reports",
			rule:     layerViolations,
			packages: []packageImports{imports("internal/domain/site", internalImport("internal/services/site"))},
			wants:    []string{"internal/domain/site imports " + internalImport("internal/services/site") + ": domain may not import services"},
		},
		{
			name:     "LayerRule_PresentationImportingInfrastructure_Reports",
			rule:     layerViolations,
			packages: []packageImports{imports("internal/presentation/collect", internalImport("internal/infrastructure/kafka"))},
			wants:    []string{"internal/presentation/collect imports " + internalImport("internal/infrastructure/kafka") + ": presentation may not import infrastructure"},
		},
		{
			name:     "LayerRule_InfrastructureImportingPresentation_Reports",
			rule:     layerViolations,
			packages: []packageImports{imports("internal/infrastructure/metrics", internalImport("internal/presentation/middleware"))},
			wants:    []string{"internal/infrastructure/metrics imports " + internalImport("internal/presentation/middleware") + ": infrastructure may not import presentation"},
		},
		{
			name: "LayerRule_CmdImportingAll_Allowed",
			rule: layerViolations,
			packages: []packageImports{imports("cmd/quiet",
				internalImport("internal/domain/site"),
				internalImport("internal/services/site"),
				internalImport("internal/presentation/collect"),
				internalImport("internal/infrastructure/kafka"),
			)},
		},
		{
			name:     "ContextRule_UndeclaredDomainUse_Reports",
			rule:     contextViolations,
			packages: []packageImports{imports("internal/domain/traffic", internalImport("internal/domain/site"))},
			wants:    []string{"internal/domain/traffic imports " + internalImport("internal/domain/site") + ": domain/traffic may not use domain/site"},
		},
		{
			name:     "ContextRule_UnknownContext_Reports",
			rule:     contextViolations,
			packages: []packageImports{imports("internal/domain/zzz")},
			wants:    []string{"unknown context domain/zzz"},
		},
		{
			name: "ContextRule_DeclaredUse_Passes",
			rule: contextViolations,
			packages: []packageImports{
				imports("internal/domain/event", internalImport("internal/domain/site"), internalImport("internal/domain/event")),
				imports("internal/services/ingest", internalImport("internal/domain/event")),
				imports("internal/presentation/collect", internalImport("internal/presentation/middleware"), internalImport("internal/services/ingest")),
			},
		},
		{
			name:     "ContextRule_UndeclaredServiceUse_Reports",
			rule:     contextViolations,
			packages: []packageImports{imports("internal/services/client", internalImport("internal/domain/site"))},
			wants:    []string{"internal/services/client imports " + internalImport("internal/domain/site") + ": services/client may not use domain/site"},
		},
		{
			name:     "ContextRule_UndeclaredPresentationUse_Reports",
			rule:     contextViolations,
			packages: []packageImports{imports("internal/presentation/collect", internalImport("internal/presentation/statsapi"))},
			wants:    []string{"internal/presentation/collect imports " + internalImport("internal/presentation/statsapi") + ": presentation/collect may not use presentation/statsapi"},
		},
		{
			name:     "ServicesRule_CrossImport_Reports",
			rule:     serviceCrossViolations,
			packages: []packageImports{imports("internal/services/ingest", internalImport("internal/services/visitor"), internalImport("internal/services/ingest"))},
			wants:    []string{"internal/services/ingest imports " + internalImport("internal/services/visitor") + ": services may not import each other"},
		},
		{
			name:     "InfrastructureRule_CrossImport_Reports",
			rule:     infrastructureCrossViolations,
			packages: []packageImports{imports("internal/infrastructure/kafka", internalImport("internal/infrastructure/identifier"))},
			wants:    []string{"internal/infrastructure/kafka imports " + internalImport("internal/infrastructure/identifier") + ": infrastructure units may not import each other"},
		},
		{
			name:     "DomainStdlib_ForbiddenImport_Reports",
			rule:     domainStdlibViolations,
			packages: []packageImports{imports("internal/domain/event", "os", "strings", internalImport("internal/domain/site"))},
			wants:    []string{"internal/domain/event imports os: domain may import only the allowed standard library"},
		},
		{
			name:     "DomainStdlib_OuterLayerImport_Reports",
			rule:     domainStdlibViolations,
			packages: []packageImports{imports("internal/domain/event", internalImport("internal/services/ingest"))},
			wants:    []string{"internal/domain/event imports " + internalImport("internal/services/ingest") + ": domain may import only the allowed standard library"},
		},
		{
			name: "DomainStdlib_TestFileImport_Passes",
			rule: domainStdlibViolations,
			packages: []packageImports{
				{Path: "internal/domain/site", TestImports: []string{"testing", "time/tzdata"}},
				imports("internal/services/site", "context"),
			},
		},
		{
			name:     "ThirdParty_OutsideAllowedPackage_Reports",
			rule:     thirdPartyViolations,
			packages: []packageImports{imports("internal/services/report", "github.com/jackc/pgx/v5")},
			wants:    []string{"internal/services/report imports github.com/jackc/pgx/v5: third-party module not allowed here"},
		},
		{
			name:     "ThirdParty_UnlistedModuleInTest_Reports",
			rule:     thirdPartyViolations,
			packages: []packageImports{{Path: "cmd/quiet", TestImports: []string{"github.com/stretchr/testify/assert"}}},
			wants:    []string{"cmd/quiet imports github.com/stretchr/testify/assert: third-party module not allowed here"},
		},
		{
			name:     "ThirdParty_StoreClientInEndToEndTest_Passes",
			rule:     thirdPartyViolations,
			packages: []packageImports{{Path: "internal/test/e2e", TestImports: []string{"github.com/jackc/pgx/v5", "github.com/twmb/franz-go/pkg/kgo"}}},
		},
		{
			name:     "ThirdParty_TestOnlyModuleInProductionCode_Reports",
			rule:     thirdPartyViolations,
			packages: []packageImports{imports("cmd/quiet", "github.com/twmb/franz-go/pkg/kgo")},
			wants:    []string{"cmd/quiet imports github.com/twmb/franz-go/pkg/kgo: third-party module not allowed here"},
		},
		{
			name:     "ThirdParty_AllowedPackage_Passes",
			rule:     thirdPartyViolations,
			packages: []packageImports{imports("internal/infrastructure/postgres", "github.com/jackc/pgx/v5/pgxpool", "context", internalImport("internal/domain/site"))},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := testCase.rule(testCase.packages)

			if !slices.Equal(got, testCase.wants) {
				t.Errorf("violations = %q, want %q", got, testCase.wants)
			}
		})
	}
}

func TestDependencyMatrix_LayersAreLowerTriangular(t *testing.T) {
	reportViolations(t, layerViolations(loadRepository(t)))
}

func TestDependencyMatrix_ContextsFollowDeclaredOrder(t *testing.T) {
	reportViolations(t, contextViolations(loadRepository(t)))
}

func TestServices_DoNotImportEachOther(t *testing.T) {
	reportViolations(t, serviceCrossViolations(loadRepository(t)))
}

func TestInfrastructure_UnitsDoNotImportEachOther(t *testing.T) {
	reportViolations(t, infrastructureCrossViolations(loadRepository(t)))
}

func TestDomain_ImportsOnlyAllowedStandardLibrary(t *testing.T) {
	reportViolations(t, domainStdlibViolations(loadRepository(t)))
}

func TestThirdPartyImports_StayInTheirPackages(t *testing.T) {
	reportViolations(t, thirdPartyViolations(loadRepository(t)))
}

func imports(path string, imported ...string) packageImports {
	return packageImports{Path: path, Imports: imported}
}

func internalImport(path string) string {
	return modulePath + "/" + path
}

func reportViolations(t *testing.T, violations []string) {
	t.Helper()
	for _, violation := range violations {
		t.Errorf("%s", violation)
	}
}

func classify(path string) packageClass {
	parts := strings.Split(path, "/")
	if len(parts) == 2 && parts[0] == layerCommand {
		return packageClass{Layer: layerCommand, Context: parts[1]}
	}
	if len(parts) < 2 || parts[0] != "internal" {
		return packageClass{Layer: layerUnknown}
	}
	if parts[1] == layerTest {
		return packageClass{Layer: layerTest, Context: strings.Join(parts[2:], "/")}
	}
	if len(parts) < 3 || !slices.Contains(internalLayers, parts[1]) {
		return packageClass{Layer: layerUnknown}
	}
	return packageClass{Layer: parts[1], Context: parts[2]}
}

func internalClass(imported string) (packageClass, bool) {
	rest, isInternal := strings.CutPrefix(imported, modulePath+"/")
	if !isInternal {
		return packageClass{}, false
	}
	return classify(rest), true
}

func layerViolations(packages []packageImports) []string {
	return collect(packages, func(imports packageImports, class packageClass, imported string) string {
		target, isInternal := internalClass(imported)
		allowed, isRestricted := layerMayImport[class.Layer]
		if !isInternal || !isRestricted || slices.Contains(allowed, target.Layer) {
			return ""
		}
		return class.Layer + " may not import " + target.Layer
	})
}

func contextViolations(packages []packageImports) []string {
	var violations []string
	for _, entry := range packages {
		class := classify(entry.Path)
		if table, isDeclared := contextTables[class.Layer]; isDeclared && !hasRow(table, class.Context) {
			violations = append(violations, "unknown context "+class.String())
		}
	}
	return append(violations, collect(packages, contextRule)...)
}

var contextTables = map[string]map[string][]string{
	layerDomain:       domainMayUse,
	layerServices:     servicesMayUse,
	layerPresentation: presentationMayUse,
}

func hasRow(table map[string][]string, context string) bool {
	_, exists := table[context]
	return exists
}

func contextRule(imports packageImports, class packageClass, imported string) string {
	target, isInternal := internalClass(imported)
	if !isInternal || target == class {
		return ""
	}
	allowed, isChecked := contextUses(class, target)
	if !isChecked || slices.Contains(allowed, target.Context) {
		return ""
	}
	return class.String() + " may not use " + target.String()
}

func contextUses(class, target packageClass) ([]string, bool) {
	switch {
	case class.Layer == layerDomain && target.Layer == layerDomain:
		return domainMayUse[class.Context], true
	case class.Layer == layerServices && target.Layer == layerDomain:
		return servicesMayUse[class.Context], true
	case class.Layer == layerPresentation && target.Layer == layerPresentation:
		return presentationMayUse[class.Context], true
	}
	return nil, false
}

func serviceCrossViolations(packages []packageImports) []string {
	return collect(packages, sameLayerRule(layerServices, "services may not import each other"))
}

func infrastructureCrossViolations(packages []packageImports) []string {
	return collect(packages, sameLayerRule(layerInfrastructure, "infrastructure units may not import each other"))
}

func sameLayerRule(layer, message string) importRule {
	return func(imports packageImports, class packageClass, imported string) string {
		target, isInternal := internalClass(imported)
		isOtherUnit := class.Layer == layer && target.Layer == layer && target.Context != class.Context
		if !isInternal || !isOtherUnit {
			return ""
		}
		return message
	}
}

func domainStdlibViolations(packages []packageImports) []string {
	var violations []string
	for _, entry := range packages {
		if classify(entry.Path).Layer != layerDomain {
			continue
		}
		for _, imported := range entry.Imports {
			if isAllowedInDomain(imported) {
				continue
			}
			violations = append(violations, violation(entry, imported, "domain may import only the allowed standard library"))
		}
	}
	return violations
}

func isAllowedInDomain(imported string) bool {
	target, isInternal := internalClass(imported)
	if isInternal {
		return target.Layer == layerDomain
	}
	return slices.Contains(domainStdlib, imported)
}

func thirdPartyViolations(packages []packageImports) []string {
	return collect(packages, func(imports packageImports, class packageClass, imported string) string {
		if !isThirdParty(imported) || isThirdPartyAllowed(thirdPartyAllowedIn, imports.Path, imported) {
			return ""
		}
		if imports.importsOnlyInTests(imported) && isThirdPartyAllowed(thirdPartyAllowedInTests, imports.Path, imported) {
			return ""
		}
		return "third-party module not allowed here"
	})
}

func isThirdParty(imported string) bool {
	first, _, _ := strings.Cut(imported, "/")
	isModule := imported == modulePath || strings.HasPrefix(imported, modulePath+"/")
	return strings.Contains(first, ".") && !isModule
}

func (p packageImports) importsOnlyInTests(imported string) bool {
	return slices.Contains(p.TestImports, imported) && !slices.Contains(p.Imports, imported)
}

func isThirdPartyAllowed(rules map[string][]string, packagePath, imported string) bool {
	for prefix, allowed := range rules {
		matchesPrefix := imported == prefix || strings.HasPrefix(imported, prefix+"/")
		if matchesPrefix && slices.Contains(allowed, packagePath) {
			return true
		}
	}
	return false
}

func collect(packages []packageImports, rule importRule) []string {
	var violations []string
	for _, entry := range packages {
		class := classify(entry.Path)
		for _, imported := range entry.allImports() {
			if message := rule(entry, class, imported); message != "" {
				violations = append(violations, violation(entry, imported, message))
			}
		}
	}
	return violations
}

func violation(imports packageImports, imported, message string) string {
	return imports.Path + " imports " + imported + ": " + message
}

func loadRepository(t *testing.T) []packageImports {
	t.Helper()
	root := moduleRoot(t)
	byDirectory := map[string]*packageImports{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return skipDir(root, path, entry)
		}
		if filepath.Ext(path) != ".go" {
			return nil
		}
		return addFile(root, path, byDirectory)
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
	return sortedPackages(byDirectory)
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	directory, err := os.Getwd()
	if err != nil {
		t.Fatalf("reading working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(directory, "go.mod")); err == nil {
			return directory
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			t.Fatalf("go.mod not found above the working directory")
		}
		directory = parent
	}
}

func skipDir(root, path string, entry fs.DirEntry) error {
	if path == root {
		return nil
	}
	isHidden := strings.HasPrefix(entry.Name(), ".")
	isPackagesFolder := filepath.Dir(path) == root && entry.Name() == "packages"
	if isHidden || isPackagesFolder {
		return filepath.SkipDir
	}
	return nil
}

func addFile(root, path string, byDirectory map[string]*packageImports) error {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(root, filepath.Dir(path))
	if err != nil {
		return err
	}
	entry := packageFor(byDirectory, filepath.ToSlash(rel))
	isTestFile := strings.HasSuffix(path, "_test.go")
	for _, specification := range file.Imports {
		imported := strings.Trim(specification.Path.Value, "\"")
		if isTestFile {
			entry.TestImports = append(entry.TestImports, imported)
			continue
		}
		entry.Imports = append(entry.Imports, imported)
	}
	return nil
}

func packageFor(byDirectory map[string]*packageImports, directory string) *packageImports {
	if entry, exists := byDirectory[directory]; exists {
		return entry
	}
	entry := &packageImports{Path: directory}
	byDirectory[directory] = entry
	return entry
}

func sortedPackages(byDirectory map[string]*packageImports) []packageImports {
	packages := make([]packageImports, 0, len(byDirectory))
	for _, entry := range byDirectory {
		packages = append(packages, *entry)
	}
	slices.SortFunc(packages, func(first, second packageImports) int { return strings.Compare(first.Path, second.Path) })
	return packages
}
