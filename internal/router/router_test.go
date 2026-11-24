package router_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chris-pasquali/engineer-factory/internal/router"
)

func TestConfidentialRejectsUnapprovedProvider(t *testing.T) {
	err := router.Allow("confidential", router.Provider{Name: "openai-compatible", Kind: "openai-compatible", Enabled: true})
	if err == nil || !strings.Contains(err.Error(), "non-approved") {
		t.Fatal(err)
	}
	if err := router.Allow("confidential", router.Provider{Name: "anthropic", Enabled: true, Approved: true, ZeroRetention: true, NoTraining: true}); err != nil {
		t.Fatal(err)
	}
	dec, err := router.Decide(router.Request{TaskID: "t", Title: "Fix the auth check", Classification: "restricted"})
	if err != nil {
		t.Fatal(err)
	}
	if !dec.Rejected || dec.Model != "" {
		t.Fatalf("%+v", dec)
	}
}

func TestCrossVendorReviewerRequiresZeroRetention(t *testing.T) {
	impl := router.Provider{Name: "anthropic", ZeroRetention: true, NoTraining: true, Approved: true, Enabled: true}
	ok := router.Provider{Name: "openai", ZeroRetention: true, NoTraining: true, Approved: true, Enabled: true}
	if err := router.AllowReviewer("confidential", impl, ok); err != nil {
		t.Fatal(err)
	}
	bad := router.Provider{Name: "openai-compatible", Enabled: true}
	if err := router.AllowReviewer("confidential", impl, bad); err == nil {
		t.Fatal("expected reject")
	}
}

func TestHeuristicTiersAndOverride(t *testing.T) {
	chore := router.Classify(router.Request{Title: "typo in README"}, nil)
	if chore.Tier != "T0" {
		t.Fatalf("%+v", chore)
	}
	hard := router.Classify(router.Request{Title: "refactor the architecture"}, nil)
	if hard.Tier != "T3" || !hard.NeedsPlan {
		t.Fatalf("%+v", hard)
	}
	over := router.Classify(router.Request{Title: "typo", Labels: []string{"factory:tier-2"}}, nil)
	if over.Tier != "T2" {
		t.Fatalf("%+v", over)
	}
}

func TestRouteChoreToSelfHosted(t *testing.T) {
	dec, err := router.Decide(router.Request{TaskID: "c", Title: "docs changelog typo"})
	if err != nil {
		t.Fatal(err)
	}
	if dec.Rejected || dec.Tier != "T0" || !dec.SelfHosted || dec.Provider != "ollama" {
		t.Fatalf("%+v", dec)
	}
	if dec.VirtualKey == "" {
		t.Fatal("missing virtual key")
	}
}

func TestSelfHostedCostIsZero(t *testing.T) {
	usd, tokens := router.Cost(router.Price{Model: "qwen2.5-coder:7b", SelfHosted: true}, 1000, 500)
	if usd != 0 || tokens != 1500 {
		t.Fatalf("usd %v tokens %d", usd, tokens)
	}
	usd, _ = router.Cost(router.Price{Model: "claude-haiku-4-5", InputPerMillion: 1, OutputPerMillion: 5}, 1_000_000, 0)
	if usd != 1 {
		t.Fatal(usd)
	}
}

func TestHardLimitOpensNoFurtherSpend(t *testing.T) {
	led := router.NewLedger()
	key := led.Issue("task", "run", 0.01)
	if _, err := led.Charge(key.Token, 0.02, 10); err != router.ErrHardLimit {
		t.Fatal(err)
	}
	got, err := led.Charge(key.Token, 0.005, 10)
	if err != nil || got.Spent != 0.005 {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestTaskCapRejectsExpensiveRoute(t *testing.T) {
	dec, err := router.Decide(router.Request{TaskID: "b", Title: "Fix the auth check", BudgetCapUSD: 0.01})
	if err != nil {
		t.Fatal(err)
	}
	if !dec.Rejected || !strings.Contains(dec.Reason, "cap") {
		t.Fatalf("%+v", dec)
	}
}

func TestClimbLadder(t *testing.T) {
	next, human := router.Climb([]string{"T2", "T3", "human"}, "T1")
	if next != "T2" || human {
		t.Fatalf("%s %v", next, human)
	}
	next, human = router.Climb([]string{"T2", "T3", "human"}, "T3")
	if next != "human" || !human {
		t.Fatalf("%s %v", next, human)
	}
}

func TestLiteLLMKeyGenerateUsesMasterKeyOnly(t *testing.T) {
	var sawAuth, sawBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		sawBody = string(b)
		if strings.Contains(r.URL.Path, "key") && r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"key":"sk-virtual-1"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	key, err := (router.KeyAPI{BaseURL: srv.URL, MasterKey: "sk-master", Do: srv.Client().Do}).Issue(context.Background(), "task", "r1", 2)
	if err != nil || key != "sk-virtual-1" {
		t.Fatal(err, key)
	}
	if sawAuth != "Bearer sk-master" {
		t.Fatal(sawAuth)
	}
	if strings.Contains(sawBody, "ANTHROPIC") || strings.Contains(sawBody, "sk-ant") {
		t.Fatal(sawBody)
	}
	if _, err := (router.KeyAPI{}).Issue(context.Background(), "task", "r1", 1); err == nil {
		t.Fatal("expected unconfigured error")
	}
}
