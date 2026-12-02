package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/sosalejandro/grunnr/packages/store/sqlc"
)

// The config keys recording where the index came from: the commit HEAD
// pointed at when the scan that produced the current index started, and the
// tree it walked.
//
// They ride the config table for the same reason the skipped-ledger marker
// does (see SkippedLedgerWrittenAtKey): there is no row of any other table
// to hang a fact about "the last scan" on in the cases that need it most —
// an empty index, or a store built before the key existed. Absence is an
// answer: it means "this index predates provenance recording", which the
// reader surfaces as an empty IndexCommit rather than as a guess.
const (
	IndexCommitConfigKey = "scan.index_commit"
	TreeRootConfigKey    = "scan.tree_root"
)

// IndexProvenance is the answer to "what is this index an index OF". It is
// stamped inside the ingest transaction, so it can never describe a scan
// that did not commit.
type IndexProvenance struct {
	// IndexCommit is the full `git rev-parse HEAD` of the scan, empty when
	// the scanned tree is not a git repository (or the scan predates this
	// key). Empty is not zero: it says "not attested", and a consumer that
	// needs the attestation must refuse, not fall back to "current HEAD".
	IndexCommit string

	// TreeRoot is the absolute path the scan walked. The paths inside the
	// index are repository-relative; a reader citing them to a human needs
	// the root to make them absolute, and an answer that cannot say which
	// repository it describes is not an answer.
	TreeRoot string
}

// stampIndexProvenanceTx writes the provenance keys through the caller's
// *sqlc.Queries, which is the whole point of taking one: passed the ingest's
// WithTx handle, the keys land in the same transaction as the rows they
// describe, so a crash mid-scan cannot leave an index provenance pointing at
// a scan that never finished.
//
// Empty values are skipped, not written as empty strings: an unset key and a
// key holding "" must not be two spellings of "not attested".
func stampIndexProvenanceTx(ctx context.Context, q *sqlc.Queries, p IndexProvenance) error {
	if p.TreeRoot != "" {
		if err := q.SetConfig(ctx, sqlc.SetConfigParams{
			Key:   TreeRootConfigKey,
			Value: p.TreeRoot,
		}); err != nil {
			return fmt.Errorf("stamp tree root: %w", err)
		}
	}
	if p.IndexCommit != "" {
		if err := q.SetConfig(ctx, sqlc.SetConfigParams{
			Key:   IndexCommitConfigKey,
			Value: p.IndexCommit,
		}); err != nil {
			return fmt.Errorf("stamp index commit: %w", err)
		}
	}
	return nil
}

// ReadIndexProvenance returns the provenance of the last committed ingest.
// Both fields are empty when the store has never recorded one — which is the
// honest answer for every index built before the keys existed, and the reason
// the empty string means "not attested" rather than "attested as nothing".
func (s *Store) ReadIndexProvenance(ctx context.Context) (IndexProvenance, error) {
	var p IndexProvenance
	v, err := s.queries().GetConfig(ctx, IndexCommitConfigKey)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return p, fmt.Errorf("read index commit: %w", err)
	}
	p.IndexCommit = v
	v, err = s.queries().GetConfig(ctx, TreeRootConfigKey)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return p, fmt.Errorf("read tree root: %w", err)
	}
	p.TreeRoot = v
	return p, nil
}
