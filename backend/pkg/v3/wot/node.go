package wot

import "fmt"

// TagRating holds how much a node trusts and rates the quality
// of another node under a specific tag.
type TagRating struct {
	Quality         int
	Trust           int
	NumberOfRatings int
}

// Opinion is one node's set of ratings for another node, keyed by tag name.
type Opinion struct {
	Ratings map[string]TagRating
}

// Node represents a participant in the web of trust.
// Opinions maps target node IDs to this node's opinion of them.
type Node struct {
	ID       string
	Opinions map[string]Opinion

	// trustWeightsCache: tag → peerID → myTrust
	// Rebuilt lazily per tag; invalidated when AddRating changes that tag.
	trustWeightsCache map[string]map[string]int

	// scoreCache: tag → posterID → transitive trust score
	// Invalidated when my ratings change (conservative) or via InvalidateScores.
	scoreCache map[string]map[string]int
}

func NewNode(id string) *Node {
	return &Node{
		ID:                id,
		Opinions:          make(map[string]Opinion),
		trustWeightsCache: make(map[string]map[string]int),
		scoreCache:        make(map[string]map[string]int),
	}
}

// AddRating adds a new rating for targetID under the given tag, updating the running average.
// Invalidates caches for the affected tag.
func (n *Node) AddRating(targetID, tag string, quality, trust int) {
	opinion, ok := n.Opinions[targetID]
	if !ok {
		opinion = Opinion{Ratings: make(map[string]TagRating)}
	}
	existing := opinion.Ratings[tag]
	count := existing.NumberOfRatings + 1
	opinion.Ratings[tag] = TagRating{
		Quality:         (existing.Quality*existing.NumberOfRatings + quality) / count,
		Trust:           (existing.Trust*existing.NumberOfRatings + trust) / count,
		NumberOfRatings: count,
	}
	n.Opinions[targetID] = opinion

	delete(n.trustWeightsCache, tag)
	delete(n.scoreCache, tag)
}

// GetRating returns the rating for targetID under the given tag, or nil if not found.
func (n *Node) GetRating(targetID, tag string) *TagRating {
	opinion, ok := n.Opinions[targetID]
	if !ok {
		return nil
	}
	rating, ok := opinion.Ratings[tag]
	if !ok {
		return nil
	}
	return &rating
}

// GetOpinion returns all tag ratings this node has for targetID, or nil if none.
func (n *Node) GetOpinion(targetID string) *Opinion {
	opinion, ok := n.Opinions[targetID]
	if !ok {
		return nil
	}
	return &opinion
}

// RemoveRating removes the rating for targetID under the given tag.
func (n *Node) RemoveRating(targetID, tag string) {
	opinion, ok := n.Opinions[targetID]
	if !ok {
		return
	}
	delete(opinion.Ratings, tag)
	if len(opinion.Ratings) == 0 {
		delete(n.Opinions, targetID)
	} else {
		n.Opinions[targetID] = opinion
	}
	delete(n.trustWeightsCache, tag)
	delete(n.scoreCache, tag)
}

// trustWeights returns (and caches) my trust in each peer for the given tag.
func (n *Node) trustWeights(tag string) map[string]int {
	if weights, ok := n.trustWeightsCache[tag]; ok {
		return weights
	}
	weights := make(map[string]int, len(n.Opinions))
	for peerID, opinion := range n.Opinions {
		if rating, ok := opinion.Ratings[tag]; ok {
			weights[peerID] = rating.Trust
		}
	}
	n.trustWeightsCache[tag] = weights
	return weights
}

// TransitiveTrust calculates how much the nodes I trust, trust the poster under a given tag.
// Score = SUM over peers: myTrust(peer, tag) * peer's trust(poster, tag)
// Results are cached per (tag, posterID) and reused on repeated calls.
func (n *Node) TransitiveTrust(posterID, tag string, network map[string]*Node) int {
	if scores, ok := n.scoreCache[tag]; ok {
		if score, ok := scores[posterID]; ok {
			return score
		}
	}

	weights := n.trustWeights(tag)
	total := 0
	for peerID, myTrust := range weights {
		peer, ok := network[peerID]
		if !ok {
			continue
		}
		peerOpinion := peer.GetOpinion(posterID)
		if peerOpinion == nil {
			continue
		}
		peerRating, ok := peerOpinion.Ratings[tag]
		if !ok {
			continue
		}
		total += myTrust * peerRating.Trust
	}

	if n.scoreCache[tag] == nil {
		n.scoreCache[tag] = make(map[string]int)
	}
	n.scoreCache[tag][posterID] = total
	return total
}

// InvalidateScores drops cached scores for a specific poster+tag.
// Call this when a peer's ratings for that poster may have changed externally.
func (n *Node) InvalidateScores(posterID, tag string) {
	if scores, ok := n.scoreCache[tag]; ok {
		delete(scores, posterID)
	}
}

func (n *Node) String() string {
	return fmt.Sprintf("Node{ID: %s, Opinions: %v}", n.ID, n.Opinions)
}

func (r TagRating) String() string {
	return fmt.Sprintf("{Quality: %d, Trust: %d, NumberOfRatings: %d}", r.Quality, r.Trust, r.NumberOfRatings)
}
