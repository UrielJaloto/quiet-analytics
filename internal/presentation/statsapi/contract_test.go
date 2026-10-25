package statsapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var documentedResponses = []string{"200", "400", "401", "404", "429", "500"}

func moduleRoot(t *testing.T) string {
	t.Helper()
	directory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for !fileExists(filepath.Join(directory, "go.mod")) {
		parent := filepath.Dir(directory)
		if parent == directory {
			t.Fatal("go.mod not found")
		}
		directory = parent
	}
	return directory
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func loadContract(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(moduleRoot(t), "docs", "openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	var contract map[string]any
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatalf("openapi.json: %v", err)
	}
	return contract
}

func operations(contract map[string]any) map[string]map[string]any {
	found := map[string]map[string]any{}
	for path, item := range contract["paths"].(map[string]any) {
		for method, operation := range item.(map[string]any) {
			found[strings.ToUpper(method)+" "+path] = operation.(map[string]any)
		}
	}
	return found
}

func routeDifferences(documented []string, registered []string) []string {
	var differences []string
	for _, route := range registered {
		if !slices.Contains(documented, route) {
			differences = append(differences, "undocumented "+route)
		}
	}
	for _, route := range documented {
		if !slices.Contains(registered, route) {
			differences = append(differences, "unregistered "+route)
		}
	}
	return differences
}

func documentedRoutes(t *testing.T) []string {
	t.Helper()
	var routes []string
	for route := range operations(loadContract(t)) {
		routes = append(routes, route)
	}
	return routes
}

func TestContract_EveryRouteDocumented(t *testing.T) {
	if differences := routeDifferences(documentedRoutes(t), Routes); len(differences) != 0 {
		t.Errorf("contract and router differ: %v", differences)
	}
}

func TestContract_FailsOnMissingRoute(t *testing.T) {
	differences := routeDifferences(documentedRoutes(t), append(slices.Clone(Routes), "GET /api/v1/x"))

	if len(differences) != 1 || differences[0] != "undocumented GET /api/v1/x" {
		t.Errorf("differences = %v, want the one undocumented route", differences)
	}
}

func TestContract_OperationsComplete(t *testing.T) {
	for route, operation := range operations(loadContract(t)) {
		if id, _ := operation["operationId"].(string); id == "" {
			t.Errorf("%s has no operationId", route)
		}
		responses, _ := operation["responses"].(map[string]any)
		for _, status := range documentedResponses {
			if _, found := responses[status]; !found {
				t.Errorf("%s does not document %s", route, status)
			}
		}
	}
}
