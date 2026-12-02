package api

import (
	"context"
	"encoding/json"
	"github.com/johnreginald/donewhen/internal/config"
	"github.com/johnreginald/donewhen/internal/models"
	"github.com/johnreginald/donewhen/internal/service"
	"testing"
)

func TestHandoffExpectedVersion(t *testing.T) {
	e := newEnv(t, config.Config{})
	uid, _ := e.user("")
	ws := e.workspace(uid)
	token := e.token(uid, ws.ID)
	ini, err := e.store.SaveInitiative(context.Background(), ws.ID, models.Initiative{Name: "CAS"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/initiatives/" + ini.ID + "/handoff"
	put := func(version int, suffix string) int {
		return e.do("PUT", path, map[string]any{"body": service.HandoffTemplate() + suffix, "summary": suffix, "expectedVersion": version}, bearer(token)).Code
	}
	if code := put(0, "first"); code != 200 {
		t.Fatalf("initial %d", code)
	}
	if code := put(1, "second"); code != 200 {
		t.Fatalf("next %d", code)
	}
	if code := put(1, "stale"); code != 409 {
		t.Fatalf("stale %d", code)
	}
	if code := put(-1, "invalid"); code != 400 {
		t.Fatalf("negative %d", code)
	}
	w := e.do("GET", path, nil, bearer(token))
	var result map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result["version"] != float64(2) || result["bodyMd"] != service.HandoffTemplate()+"second" {
		t.Fatalf("stale writer overwrote handoff: %v", result)
	}
	// Existing callers may omit the field; their version increments still serialize with CAS writers.
	w = e.do("PUT", path, map[string]string{"body": service.HandoffTemplate() + "legacy-client", "summary": "legacy-client"}, bearer(token))
	if w.Code != 200 {
		t.Fatalf("compatibility %d", w.Code)
	}
	if code := put(2, "stale-again"); code != 409 {
		t.Fatalf("legacy race %d", code)
	}
}

func TestCriterionExpectedSnapshot(t *testing.T) {
	e := newEnv(t, config.Config{})
	uid, _ := e.user("")
	ws := e.workspace(uid)
	token := e.token(uid, ws.ID)
	w := e.do("POST", "/api/issues", map[string]string{"title": "CAS test"}, bearer(token))
	if w.Code != 201 {
		t.Fatalf("issue %d %s", w.Code, w.Body.String())
	}
	var issue models.Issue
	if err := json.Unmarshal(w.Body.Bytes(), &issue); err != nil {
		t.Fatal(err)
	}
	w = e.do("POST", "/api/issues/"+issue.Key+"/criteria", map[string]any{"body": "test passes", "kind": "deterministic", "checkSpec": map[string]any{"cmd": "true", "expect_exit": 0}}, bearer(token))
	if w.Code != 201 && w.Code != 200 {
		t.Fatalf("criterion %d %s", w.Code, w.Body.String())
	}
	var criterion models.Criterion
	if err := json.Unmarshal(w.Body.Bytes(), &criterion); err != nil {
		t.Fatal(err)
	}
	path := "/api/criteria/" + criterion.ID
	expected := map[string]any{"body": criterion.Body, "kind": criterion.Kind, "done": false, "checkSpec": map[string]any{"cmd": "true", "expect_exit": 0}}
	// A legacy client changes the acceptance check after verification.
	w = e.do("PATCH", path, map[string]any{"checkSpec": map[string]any{"cmd": "false", "expect_exit": 0}}, bearer(token))
	if w.Code != 200 {
		t.Fatalf("edit %d", w.Code)
	}
	w = e.do("PATCH", path, map[string]any{"done": true, "expected": expected}, bearer(token))
	if w.Code != 409 {
		t.Fatalf("stale criterion %d %s", w.Code, w.Body.String())
	}
	w = e.do("GET", "/api/issues/"+issue.Key+"/criteria", nil, bearer(token))
	var criteria []models.Criterion
	if err := json.Unmarshal(w.Body.Bytes(), &criteria); err != nil {
		t.Fatal(err)
	}
	if len(criteria) != 1 || criteria[0].Done {
		t.Fatal("stale evidence ticked changed criterion")
	}
	expected["checkSpec"] = map[string]any{"cmd": "false", "expect_exit": 0}
	w = e.do("PATCH", path, map[string]any{"done": true, "expected": expected}, bearer(token))
	if w.Code != 200 {
		t.Fatalf("matching snapshot %d %s", w.Code, w.Body.String())
	}
}
