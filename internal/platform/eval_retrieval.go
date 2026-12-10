package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/urmzd/humagen-sdk/orchestration/turn/native"
	ragtypes "github.com/urmzd/humagen-sdk/rag/types"
	"github.com/urmzd/humagen/pkg/evals"
	"github.com/urmzd/humagen/pkg/knowledge"
)

func (r retriever) recordRetrieval(input, query string, ac *ragtypes.AssembledContext) error {
	snapshot := evals.Retrieval{Input: input, Query: query, Sources: slices.Clone(r.sources), Blocks: []evals.ContextBlock{}}
	if ac != nil {
		raw, err := json.Marshal(ac)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &snapshot); err != nil {
			return err
		}
	}
	if err := r.p.Evals.RecordRetrieval(r.tenant, r.runID, max(r.attempt, 1), snapshot.Seal()); err != nil {
		return fmt.Errorf("record retrieval context: %w", err)
	}
	return nil
}

func (p *Platform) recordedRetrievalFor(tenant, own, runID, input string) (*evals.Retrieval, error) {
	proofs, err := p.recordedSourceEvidence(tenant, own, runID)
	if err != nil {
		return nil, err
	}
	r, err := p.Evals.LastRetrieval(tenant, runID)
	if errors.Is(err, evals.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	open := p.openFor(tenant, own)
	for _, name := range r.Sources {
		src, err := p.Knowledge.Get(tenant, name)
		// Retained provider material needs a current per-file authorizer. A
		// project-visible run does not grant that authority to an eval suite.
		if err != nil || src.RequiresUpstreamRead() || src.Lifecycle != nil && !open(src.Lifecycle.Project) {
			return nil, ErrForbidden
		}
	}
	for _, block := range r.Blocks {
		digest := knowledge.EvidenceDigest(block.Provenance.DocumentUUID, block.Provenance.DocumentTitle, block.Provenance.SourceURI, block.Text, block.Provenance.SectionIndex)
		if !slices.ContainsFunc(proofs, func(proof knowledge.CitationEvidence) bool {
			return proof.Label == block.Citation && proof.Digest == digest && slices.Contains(r.Sources, proof.Source)
		}) {
			return nil, ErrForbidden
		}
	}
	r.Input = input
	r = r.Seal()
	return &r, nil
}

func (p *Platform) recordedSourceEvidence(tenant, own, runID string) ([]knowledge.CitationEvidence, error) {
	proofs, err := p.SourceEvidence.ForRun(tenant, runID)
	if err != nil {
		return nil, err
	}
	open := p.openFor(tenant, own)
	for _, proof := range proofs {
		if proof.Provider != "manual" || proof.Person != "" || !open(proof.Project) {
			return nil, ErrForbidden
		}
		src, err := p.Knowledge.Get(tenant, proof.Source)
		if err != nil || src.RequiresUpstreamRead() {
			return nil, ErrForbidden
		}
		project := ""
		if src.Lifecycle != nil {
			project = src.Lifecycle.Project
		}
		if project != proof.Project {
			return nil, ErrForbidden
		}
	}
	return proofs, nil
}

func replayRetrieval(c evals.Case, sources []native.Source) (native.Retriever, []native.Source, error) {
	return c.ReplayRetrieval(sources)
}
