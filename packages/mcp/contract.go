package mcp

import "context"

// ContractVersion is the version of the response contract between grunnr and
// its consuming orchestrator (Volley Relay), defined on the Relay side in
// docs/backlog/RELAY-ATLAS-contract.md.
//
// The contract's rule for a consumer is: refuse an answer whose
// contract_version is not the one you were built against, the same way a
// client refuses a protocol revision it cannot speak. Bumping it is a
// breaking change (a field removed or retyped, a required field made
// optional); adding a field is not.
const ContractVersion = "1"

// Provenance is what every tool result is stamped with: the commit the index
// was built from and the tree it walked. A result that cannot say which
// repository and which revision it describes is not an answer an orchestrator
// can act on — the fields are the difference between "the index said so" and
// "the index at THIS commit said so".
type Provenance struct {
	// IndexCommit is the store's recorded scan commit, empty when the index
	// predates provenance recording or the scanned tree is not a git
	// repository. Empty means "not attested": a consumer that needs the
	// attestation must refuse the answer, not fall back to current HEAD.
	IndexCommit string

	// TreeRoot is the absolute path the index was built over. The paths in
	// a result are repository-relative; this is what makes them citable.
	TreeRoot string
}

// ProvenanceFunc supplies the provenance for a tool result. It is a function
// for the same reason FreshnessFunc is: the read path stays on the store side
// of the seam, wired in by the command that owns the store, so this package
// never learns how provenance is stored.
//
// A nil ProvenanceFunc is legal (the server then answers with empty
// provenance fields rather than failing) because a server built for tests,
// or over a store with no recorded provenance, must still be able to answer:
// the contract field is present and empty, which says "not attested" — an
// honest answer, not a broken one. An ERROR from the function, by contrast,
// fails the call: a store too broken to read its own provenance is a store
// whose answers cannot be trusted either.
type ProvenanceFunc func(ctx context.Context) (Provenance, error)
