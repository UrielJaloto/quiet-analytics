//go:build integration

package e2e

import (
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func TestE2E_APIKeys(t *testing.T) {
	t.Parallel()
	stack, owner := startWithOwner(t)
	aggregatePath := "/api/v1/stats/aggregate?site_id=" + owner.domain

	team := owner.browser.get("/teams/" + owner.teamID).body
	if strings.Contains(team, owner.key) || !strings.Contains(team, "qa_"+owner.key[3:11]+"...") {
		t.Errorf("team page must show only the key prefix:\n%s", team)
	}
	if answer := apiGet(t, stack, owner.key, aggregatePath); answer.status != http.StatusOK {
		t.Errorf("aggregate with the key = %d", answer.status)
	}
	keyID := regexp.MustCompile(`/keys/([^/]+)/revoke`).FindStringSubmatch(team)
	if keyID == nil {
		t.Fatal("team page lacks the revoke form")
	}
	owner.browser.postForm("/teams/"+owner.teamID+"/keys/"+keyID[1]+"/revoke", url.Values{})
	if answer := apiGet(t, stack, owner.key, aggregatePath); answer.status != http.StatusUnauthorized {
		t.Errorf("aggregate with a revoked key = %d, want 401", answer.status)
	}
	other := newOwner(t, stack)
	if answer := apiGet(t, stack, other.key, aggregatePath); answer.status != http.StatusNotFound {
		t.Errorf("key of another team = %d, want 404", answer.status)
	}
	for index := 0; index < 20; index++ {
		if key, answer := owner.browser.createKey(owner.teamID, "bulk"); key == "" {
			t.Fatalf("key %d = %d", index+1, answer.status)
		}
	}
	if key, answer := owner.browser.createKey(owner.teamID, "one too many"); key != "" || answer.status != http.StatusUnprocessableEntity || !strings.Contains(answer.body, "api key limit reached") {
		t.Errorf("21st key = %d", answer.status)
	}
}

type openAPI struct {
	Paths      map[string]map[string]operation `json:"paths"`
	Components struct {
		Schemas   map[string]map[string]any `json:"schemas"`
		Responses map[string]struct {
			Content map[string]struct {
				Schema map[string]any `json:"schema"`
			} `json:"content"`
		} `json:"responses"`
	} `json:"components"`
}

type operation struct {
	Responses map[string]map[string]any `json:"responses"`
}

func loadOpenAPI(t *testing.T) openAPI {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "docs", "openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document openAPI
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	return document
}

func TestE2E_StatsAPIContract(t *testing.T) {
	t.Parallel()
	stack, owner := startWithOwner(t)
	pageview(t, stack, "203.0.113.80", owner.domain, "/")
	eventually(t, startTimeout, func() bool { return aggregate(t, stack, owner.key, owner.domain, "&period=7d")["pageviews"] == 1 })
	document := loadOpenAPI(t)
	paths := make([]string, 0, len(document.Paths))
	for path := range document.Paths {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	for _, path := range paths {
		query := url.Values{"site_id": {owner.domain}, "period": {"7d"}}
		if strings.HasSuffix(path, "/breakdown") {
			query.Set("property", "source")
		}
		responses := document.Paths[path]["get"].Responses
		document.expect(t, path, apiGet(t, stack, owner.key, path+"?"+query.Encode()), http.StatusOK, responses["200"])
		document.expect(t, path, apiGet(t, stack, "", path+"?"+query.Encode()), http.StatusUnauthorized, responses["401"])
		query.Set("site_id", "unknown.example")
		document.expect(t, path, apiGet(t, stack, owner.key, path+"?"+query.Encode()), http.StatusNotFound, responses["404"])
	}
}

func (d openAPI) expect(t *testing.T, path string, answer response, status int, documented map[string]any) {
	t.Helper()
	if answer.status != status {
		t.Errorf("%s: status %d, want %d (%s)", path, answer.status, status, answer.body)
		return
	}
	var body any
	if err := json.Unmarshal([]byte(answer.body), &body); err != nil {
		t.Errorf("%s %d: body is not JSON: %s", path, status, answer.body)
		return
	}
	for _, problem := range d.check(body, d.responseSchema(documented), "$") {
		t.Errorf("%s %d: %s", path, status, problem)
	}
}

func (d openAPI) responseSchema(documented map[string]any) map[string]any {
	if reference, isReference := documented["$ref"].(string); isReference {
		return d.Components.Responses[strings.TrimPrefix(reference, "#/components/responses/")].Content["application/json"].Schema
	}
	content := documented["content"].(map[string]any)["application/json"].(map[string]any)
	return content["schema"].(map[string]any)
}

func (d openAPI) resolve(schema map[string]any) map[string]any {
	if reference, isReference := schema["$ref"].(string); isReference {
		return d.Components.Schemas[strings.TrimPrefix(reference, "#/components/schemas/")]
	}
	return schema
}

func (d openAPI) check(value any, schema map[string]any, at string) []string {
	schema = d.resolve(schema)
	switch schema["type"] {
	case "integer":
		if number, isNumber := value.(float64); !isNumber || number != math.Trunc(number) {
			return []string{at + " is not an integer"}
		}
	case "string":
		if _, isString := value.(string); !isString {
			return []string{at + " is not a string"}
		}
	case "array":
		return d.checkArray(value, schema, at)
	case "object":
		return d.checkObject(value, schema, at)
	}
	return nil
}

func (d openAPI) checkArray(value any, schema map[string]any, at string) []string {
	items, isArray := value.([]any)
	if !isArray {
		return []string{at + " is not an array"}
	}
	var problems []string
	for _, item := range items {
		problems = append(problems, d.check(item, schema["items"].(map[string]any), at+"[]")...)
	}
	return problems
}

func (d openAPI) checkObject(value any, schema map[string]any, at string) []string {
	object, isObject := value.(map[string]any)
	if !isObject {
		return []string{at + " is not an object"}
	}
	var problems []string
	properties, _ := schema["properties"].(map[string]any)
	required, _ := schema["required"].([]any)
	for _, name := range required {
		if _, present := object[name.(string)]; !present {
			problems = append(problems, at+"."+name.(string)+" is missing")
		}
	}
	for name, field := range object {
		if property, documented := properties[name].(map[string]any); documented {
			problems = append(problems, d.check(field, property, at+"."+name)...)
		} else if extra, typed := schema["additionalProperties"].(map[string]any); typed {
			problems = append(problems, d.check(field, extra, at+"."+name)...)
		}
	}
	return problems
}
