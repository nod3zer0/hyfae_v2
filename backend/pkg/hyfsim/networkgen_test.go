package hyfsim

import (
	"testing"
)

// TestGenerateNetwork_Deterministic pins reproducibility: the same
// parameters produce the byte-identical graph — the comparison
// harness's runs must be replayable.
func TestGenerateNetwork_Deterministic(t *testing.T) {
	p := NetworkGenParams{
		Camps: map[string]int{"red": 30, "blue": 30}, Bridges: 4,
		M: 3, Homophily: 0.8, Seed: 42,
	}
	a, err := GenerateNetwork(p)
	if err != nil {
		t.Fatalf("GenerateNetwork: %v", err)
	}
	b, err := GenerateNetwork(p)
	if err != nil {
		t.Fatalf("GenerateNetwork: %v", err)
	}
	if len(a.Follows) != len(b.Follows) {
		t.Fatalf("follow count differs: %d vs %d", len(a.Follows), len(b.Follows))
	}
	for i := range a.Follows {
		if a.Follows[i] != b.Follows[i] {
			t.Fatalf("edge %d differs: %v vs %v", i, a.Follows[i], b.Follows[i])
		}
	}
}

// TestGenerateNetwork_ScaleFreeShape pins the complex-network property:
// the in-degree distribution is heavy-tailed (the top decile's degree
// exceeds the median's by the scale-free factor) — the starting network
// must not be an Erdős–Rényi lookalike.
func TestGenerateNetwork_ScaleFreeShape(t *testing.T) {
	p := NetworkGenParams{
		Camps: map[string]int{"red": 60, "blue": 60}, Bridges: 6,
		M: 3, Homophily: 0.8, Seed: 7,
	}
	g, err := GenerateNetwork(p)
	if err != nil {
		t.Fatalf("GenerateNetwork: %v", err)
	}
	degree := map[string]int{}
	for _, f := range g.Follows {
		degree[f[1]]++
		degree[f[0]]++
	}
	degs := make([]int, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		degs = append(degs, degree[n.Name])
	}
	// Sort descending.
	for i := 1; i < len(degs); i++ {
		for j := i; j > 0 && degs[j] > degs[j-1]; j-- {
			degs[j], degs[j-1] = degs[j-1], degs[j]
		}
	}
	median := degs[len(degs)/2]
	hubs := 0
	hubSum := 0
	for _, n := range g.Nodes {
		if n.Hub {
			hubs++
			hubSum += degree[n.Name]
		}
	}
	if hubs == 0 {
		t.Fatal("no hubs marked")
	}
	hubMean := float64(hubSum) / float64(hubs)
	if hubMean < float64(median)*3 {
		t.Fatalf("hub mean in-degree %.1f vs median %d — the graph is not heavy-tailed enough for a scale-free claim", hubMean, median)
	}
	// The minimum TOTAL degree is at least ~m (the attachment
	// parameter: every node carries its m attachment edges).
	minDeg := degs[len(degs)-1]
	if minDeg < p.M-1 {
		t.Fatalf("minimum total degree %d below the attachment parameter %d", minDeg, p.M)
	}
}

// TestGenerateNetwork_CampHomophily pins the planted-camp property: at
// high homophily most follow edges stay within the camp, and the
// bridges carry the cross-camp edges.
func TestGenerateNetwork_CampHomophily(t *testing.T) {
	p := NetworkGenParams{
		Camps: map[string]int{"red": 30, "blue": 30}, Bridges: 4,
		M: 4, Homophily: 0.9, Seed: 99,
	}
	g, err := GenerateNetwork(p)
	if err != nil {
		t.Fatalf("GenerateNetwork: %v", err)
	}
	campOf := map[string]string{}
	for _, n := range g.Nodes {
		campOf[n.Name] = n.Camp
	}
	within, across := 0, 0
	for _, f := range g.Follows {
		if campOf[f[0]] == campOf[f[1]] {
			within++
		} else {
			across++
		}
	}
	if within < across*4 {
		t.Fatalf("edges: %d within vs %d across — homophily 0.9 should keep the camps mostly separate", within, across)
	}
}
