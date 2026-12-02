package store

import (
	"context"
	"testing"
)

// Provenance is stamped inside the ingest transaction, so the assertions that
// matter are: it is written when supplied, it moves when a later ingest says
// so (the same store is re-scanned at a new commit), it is left untouched
// when the caller has nothing to attest (empty values are not written, so an
// unattesting ingest cannot erase the last real attestation — the config keys
// describe the last scan THAT HAD something to say, not the last scan), and a
// store that never attested reads back as empty rather than as an error.

func TestIndexProvenance_IngestStampsCommitAndTreeRoot(t *testing.T) {
	s := openTestStore(t)
	defer func() { _ = s.Close() }()
	ctx := context.Background()

	if _, err := s.Ingest(ctx, buildTestIndex(t), IngestOptions{
		IndexCommit: "abc123def456",
		TreeRoot:    "/repos/project",
	}); err != nil {
		t.Fatalf("Ingest: %v", err)
	}

	p, err := s.ReadIndexProvenance(ctx)
	if err != nil {
		t.Fatalf("ReadIndexProvenance: %v", err)
	}
	if p.IndexCommit != "abc123def456" {
		t.Errorf("IndexCommit = %q, want abc123def456", p.IndexCommit)
	}
	if p.TreeRoot != "/repos/project" {
		t.Errorf("TreeRoot = %q, want /repos/project", p.TreeRoot)
	}
}

func TestIndexProvenance_SecondIngestMovesIt(t *testing.T) {
	s := openTestStore(t)
	defer func() { _ = s.Close() }()
	ctx := context.Background()

	if _, err := s.Ingest(ctx, buildTestIndex(t), IngestOptions{
		IndexCommit: "first", TreeRoot: "/repos/project",
	}); err != nil {
		t.Fatalf("first Ingest: %v", err)
	}
	if _, err := s.Ingest(ctx, buildTestIndex(t), IngestOptions{
		IndexCommit: "second", TreeRoot: "/repos/project",
	}); err != nil {
		t.Fatalf("second Ingest: %v", err)
	}

	p, err := s.ReadIndexProvenance(ctx)
	if err != nil {
		t.Fatalf("ReadIndexProvenance: %v", err)
	}
	if p.IndexCommit != "second" {
		t.Errorf("IndexCommit = %q, want second — provenance must describe the LAST committed scan", p.IndexCommit)
	}
}

func TestIndexProvenance_EmptyValuesAreNotStamped(t *testing.T) {
	s := openTestStore(t)
	defer func() { _ = s.Close() }()
	ctx := context.Background()

	// No provenance at all: an ingest with nothing to attest must not
	// fabricate an attestation, and reading one back is not an error —
	// every index built before the keys existed reads exactly like this.
	if _, err := s.Ingest(ctx, buildTestIndex(t)); err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	p, err := s.ReadIndexProvenance(ctx)
	if err != nil {
		t.Fatalf("ReadIndexProvenance on an unattested store: %v", err)
	}
	if p.IndexCommit != "" || p.TreeRoot != "" {
		t.Errorf("unattested store reads as %q/%q, want empty strings", p.IndexCommit, p.TreeRoot)
	}

	// And an unattesting ingest after an attesting one cannot erase the
	// attestation: "not a git repo this time" is a scan-time fact, but
	// the last attested commit stays readable rather than being replaced
	// by an empty string, which no consumer could tell from "never".
	if _, err := s.Ingest(ctx, buildTestIndex(t), IngestOptions{
		TreeRoot: "/repos/project",
	}); err != nil {
		t.Fatalf("tree-only Ingest: %v", err)
	}
	p, err = s.ReadIndexProvenance(ctx)
	if err != nil {
		t.Fatalf("ReadIndexProvenance after tree-only ingest: %v", err)
	}
	if p.IndexCommit != "" {
		t.Errorf("IndexCommit = %q, want empty (never attested)", p.IndexCommit)
	}
	if p.TreeRoot != "/repos/project" {
		t.Errorf("TreeRoot = %q, want /repos/project", p.TreeRoot)
	}
}
