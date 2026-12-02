package mcp

import (
	"context"
	"strings"
	"testing"
)

// The response contract (contract.go) is a property of the SERVER, not of any
// handler: every successful tools/call result — including the no_data shapes,
// which are the results an agent meets first on a fresh store — carries
// contract_version, index_commit and tree_root. These tests hold that from
// the wire side, the way a consuming orchestrator reads it.

func newProvenanceServer(t *testing.T, prov ProvenanceFunc) *Server {
	t.Helper()
	s := openTestStore(t)
	t.Cleanup(func() { _ = s.Close() })
	idx := FromStore(s)
	srv, err := New(Options{
		Graph: idx, Coverage: idx, Scorer: idx.Scorer(),
		Provenance: prov,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return srv
}

func contractOf(t *testing.T, sc map[string]any) (version, commit, root any) {
	t.Helper()
	version, ok := sc["contract_version"]
	if !ok {
		t.Fatalf("result carries no contract_version: %v", sc)
	}
	commit, ok = sc["index_commit"]
	if !ok {
		t.Fatalf("result carries no index_commit: %v", sc)
	}
	root, ok = sc["tree_root"]
	if !ok {
		t.Fatalf("result carries no tree_root: %v", sc)
	}
	return version, commit, root
}

func TestContract_EveryToolResultCarriesTheContractFields(t *testing.T) {
	srv := newProvenanceServer(t, func(context.Context) (Provenance, error) {
		return Provenance{IndexCommit: "abc123", TreeRoot: "/repos/project"}, nil
	})
	w := startWire(t, srv)
	w.handshake()

	// find_feature over an empty store answers with the no_data shape, not
	// a list — which is exactly the result an agent meets first, and the
	// one most likely to be forgotten by a per-handler contract field.
	res := w.call(2, "find_feature", map[string]any{"query": "invoice"})
	sc := w.structured(res)
	version, commit, root := contractOf(t, sc)
	if version != ContractVersion {
		t.Errorf("contract_version = %v, want %q", version, ContractVersion)
	}
	if commit != "abc123" {
		t.Errorf("index_commit = %v, want abc123", commit)
	}
	if root != "/repos/project" {
		t.Errorf("tree_root = %v, want /repos/project", root)
	}

	// The text block must carry the same stamp: clients that render only
	// `content` (the reason successResult duplicates the payload) must not
	// be second-class readers of the contract.
	text := textOf(t, res)
	for _, want := range []string{"contract_version", "index_commit", "tree_root"} {
		if !strings.Contains(text, want) {
			t.Errorf("text block lacks %q: %s", want, text)
		}
	}
}

func TestContract_NilProvenanceFuncAnswersEmptyNotBroken(t *testing.T) {
	// A server built without a provenance hook (tests, embedders) must
	// still answer: the fields are present and empty, which the contract
	// reader treats as "not attested" — an answer it can gate on, not a
	// dead server.
	srv := newProvenanceServer(t, nil)
	w := startWire(t, srv)
	w.handshake()

	res := w.call(2, "find_feature", map[string]any{"query": "invoice"})
	sc := w.structured(res)
	version, commit, root := contractOf(t, sc)
	if version != ContractVersion {
		t.Errorf("contract_version = %v, want %q", version, ContractVersion)
	}
	if commit != "" || root != "" {
		t.Errorf("empty provenance = %q/%q, want empty strings", commit, root)
	}
}

func TestContract_ProvenanceReadErrorFailsTheCall(t *testing.T) {
	// Fail closed: a store too broken to say what its index is an index of
	// is a store whose rows cannot be vouched for either. The alternative
	// — answering with silent empty provenance — turns a broken read into
	// a false "not attested". sendJSON/recv rather than w.call, which
	// fatals on protocol errors and would hide the very error asserted
	// here.
	srv := newProvenanceServer(t, func(context.Context) (Provenance, error) {
		return Provenance{}, context.Canceled
	})
	w := startWire(t, srv)
	w.handshake()

	w.sendJSON(map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{"name": "find_feature",
			"arguments": map[string]any{"query": "invoice"}},
	})
	resp := w.recv()
	if _, isErr := resp["error"]; !isErr {
		t.Fatalf("call with a failing provenance hook = %v, want a JSON-RPC error", resp)
	}
}

func TestContract_DescriptionAdvertisesTheContractVersion(t *testing.T) {
	srv := newProvenanceServer(t, nil)
	d := srv.Describe(Limits{})
	if d.ContractVersion != ContractVersion {
		t.Errorf("Description.ContractVersion = %q, want %q — the handshake a doctor checks", d.ContractVersion, ContractVersion)
	}
}

func textOf(t *testing.T, res map[string]any) string {
	t.Helper()
	content, ok := res["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("response carries no content blocks: %v", res)
	}
	block, ok := content[0].(map[string]any)
	if !ok {
		t.Fatalf("first content block is not an object: %v", content[0])
	}
	text, _ := block["text"].(string)
	return text
}
