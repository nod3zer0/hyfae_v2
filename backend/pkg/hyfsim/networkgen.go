package hyfsim

// networkgen.go is the population-network generator (the anti-abuse
// ticket's complex-network input): a seeded, deterministic scale-free
// follow graph with planted camps — the starting network the scenarios
// run on. Real social networks are scale-free (a few hubs, many
// leaves); the camp structure rides that backbone as communities, so
// hub reach, camp echo and cross-camp exposure all behave the way the
// literature's networks do instead of the way uniform random graphs
// pretend they do.
//
// The model is Barabási–Albert preferential attachment with two
// planted camps and a homophily weight: each new node attaches to m
// existing nodes, chosen with probability proportional to degree, and
// the attach candidates are drawn with in-camp preference (the
// homophily parameter biases the degree-proportional draw toward the
// node's own camp; bridges are the declared cross-camp nodes whose
// attachments ignore homophily). Determinism: a caller-supplied seed
// drives a local math/rand source, so the same parameters produce the
// byte-identical graph.

import (
	"fmt"
	"math/rand/v2"
)

// NetworkGenParams is one generated population's shape.
type NetworkGenParams struct {
	// Camps maps camp name → member count (e.g. {"red": 40, "blue": 40}).
	Camps map[string]int
	// Bridges names nodes that ignore homophily and attach across
	// camps (the bridge group; the per-viewer architecture's
	// cross-camp verdict material).
	Bridges int
	// M is the number of attachment edges per new node (the
	// Barabási–Albert parameter; the minimum degree of the resulting
	// graph is ~m).
	M int
	// Homophily is the probability that an attachment candidate is
	// drawn from the node's own camp (1.0 = echo-chamber start,
	// 0.5 = neutral mixing, 0.0 = pure cross-camp).
	Homophily float64
	// Seed drives the local random source; the same seed produces the
	// same graph.
	Seed int64
}

// GeneratedNetwork is the seed follow graph plus the node roster.
type GeneratedNetwork struct {
	Follows [][2]string // [follower, followed]
	Nodes   []GenNode   // name, camp, hub flag
	Camps   map[string][]string
}

// GenNode is one generated persona.
type GenNode struct {
	Name string
	Camp string
	// Hub marks the nodes whose degree reached the top decile — the
	// influencers the reach metrics and the quarantine countermeasures
	// key on.
	Hub bool
}

// GenerateNetwork builds the scale-free camp graph. Node naming is
// deterministic: <camp-prefix>-NN per camp, bridges named bridge-NN.
// The graph starts from a small fully-connected core (one node per
// camp plus the bridges, when the counts allow) so preferential
// attachment has degrees to attach to.
func GenerateNetwork(p NetworkGenParams) (*GeneratedNetwork, error) {
	total := 0
	for camp, n := range p.Camps {
		if n <= 0 {
			return nil, fmt.Errorf("networkgen: camp %q has %d members", camp, n)
		}
		total += n
	}
	if p.Bridges < 0 || p.M <= 0 || p.M >= total+p.Bridges {
		return nil, fmt.Errorf("networkgen: m=%d out of range for %d nodes", p.M, total+p.Bridges)
	}
	if p.Homophily < 0 || p.Homophily > 1 {
		return nil, fmt.Errorf("networkgen: homophily %v out of [0,1]", p.Homophily)
	}

	rng := rand.New(rand.NewPCG(uint64(p.Seed), uint64(p.Seed)))
	g := &GeneratedNetwork{Camps: map[string][]string{}}

	// The roster: camp members first, bridges last. Names are stable.
	campNames := make([]string, 0, len(p.Camps))
	for camp, n := range p.Camps {
		prefix := campPrefix(camp)
		for i := 1; i <= n; i++ {
			name := fmt.Sprintf("%s-%02d", prefix, i)
			g.Nodes = append(g.Nodes, GenNode{Name: name, Camp: camp})
			g.Camps[camp] = append(g.Camps[camp], name)
		}
		campNames = append(campNames, camp)
	}
	// Deterministic camp order for stable name assignment.
	sortStrings(campNames)
	g.Nodes = nil
	for _, camp := range campNames {
		for _, name := range g.Camps[camp] {
			g.Nodes = append(g.Nodes, GenNode{Name: name, Camp: camp})
		}
	}
	for i := 1; i <= p.Bridges; i++ {
		name := fmt.Sprintf("bridge-%02d", i)
		g.Nodes = append(g.Nodes, GenNode{Name: name, Camp: "bridge"})
	}

	// The core: the first (camps + bridges) nodes form a fully
	// connected seed so attachment always has edges to draw.
	core := len(campNames) + p.Bridges
	if core > len(g.Nodes) {
		core = len(g.Nodes)
	}
	for i := 0; i < core; i++ {
		for j := 0; j < core; j++ {
			if i != j {
				g.Follows = append(g.Follows, [2]string{g.Nodes[i].Name, g.Nodes[j].Name})
			}
		}
	}

	// Degree tracking for preferential attachment: who each node is
	// FOLLOWED by (in-degree — attachment targets high-degree nodes).
	inDegree := map[string]int{}
	for _, f := range g.Follows {
		inDegree[f[1]]++
	}

	// Preferential attachment over the remaining nodes, camp-homophilic.
	for i := core; i < len(g.Nodes); i++ {
		node := g.Nodes[i]
		var pool []string
		if node.Camp == "bridge" || p.Homophily <= 0 {
			pool = g.allBefore(i)
		} else {
			sameCamp := g.campBefore(node.Camp, i)
			otherCamp := g.otherBefore(node.Camp, i)
			// Homophily splits the m draws: the homophily share from
			// the own camp, the rest from everywhere (degree-weighted
			// either way).
			for d := 0; d < p.M; d++ {
				if rng.Float64() < p.Homophily && len(sameCamp) > 0 {
					pool = sameCamp
				} else if len(otherCamp) > 0 {
					pool = otherCamp
				} else {
					pool = sameCamp
				}
				target := drawDegreeWeighted(rng, pool, inDegree)
				if target == "" || target == node.Name {
					continue
				}
				g.Follows = append(g.Follows, [2]string{node.Name, target})
				inDegree[target]++
			}
			continue
		}
		for d := 0; d < p.M; d++ {
			target := drawDegreeWeighted(rng, pool, inDegree)
			if target == "" || target == node.Name {
				continue
			}
			g.Follows = append(g.Follows, [2]string{node.Name, target})
			inDegree[target]++
		}
	}

	// Hub marking: the top decile by in-degree.
	markHubs(g)
	return g, nil
}

func (g *GeneratedNetwork) allBefore(i int) []string {
	out := make([]string, 0, i)
	for j := 0; j < i; j++ {
		out = append(out, g.Nodes[j].Name)
	}
	return out
}

func (g *GeneratedNetwork) campBefore(camp string, i int) []string {
	out := make([]string, 0, i)
	for j := 0; j < i; j++ {
		if g.Nodes[j].Camp == camp {
			out = append(out, g.Nodes[j].Name)
		}
	}
	return out
}

func (g *GeneratedNetwork) otherBefore(camp string, i int) []string {
	out := make([]string, 0, i)
	for j := 0; j < i; j++ {
		if g.Nodes[j].Camp != camp {
			out = append(out, g.Nodes[j].Name)
		}
	}
	return out
}

// drawDegreeWeighted picks one node from the pool with probability
// proportional to in-degree (preferential attachment).
func drawDegreeWeighted(rng *rand.Rand, pool []string, inDegree map[string]int) string {
	total := 0
	for _, name := range pool {
		d := inDegree[name]
		if d < 1 {
			d = 1 // every core node is attachable at least once
		}
		total += d
	}
	if total <= 0 {
		return ""
	}
	r := rng.IntN(total)
	for _, name := range pool {
		d := inDegree[name]
		if d < 1 {
			d = 1
		}
		if r < d {
			return name
		}
		r -= d
	}
	return pool[len(pool)-1]
}

// nodeDegree is one node's in-degree for the hub ranking.
type nodeDegree struct {
	name string
	d    int
}

// markHubs flags the top decile by total degree as hubs — the scale-free
// property lives in the degree distribution, and the follow graph is
// directed (in-degree alone can be zero for the youngest leaves even
// though they carry their m attachment edges).
func markHubs(g *GeneratedNetwork) {
	degs := make([]nodeDegree, 0, len(g.Nodes))
	degree := map[string]int{}
	for _, f := range g.Follows {
		degree[f[1]]++
		degree[f[0]]++
	}
	for _, n := range g.Nodes {
		degs = append(degs, nodeDegree{n.Name, degree[n.Name]})
	}
	sortDegs(degs)
	top := len(degs) / 10
	if top < 1 {
		top = 1
	}
	hubSet := map[string]bool{}
	for i := 0; i < top; i++ {
		hubSet[degs[i].name] = true
	}
	for i := range g.Nodes {
		g.Nodes[i].Hub = hubSet[g.Nodes[i].Name]
	}
}

func sortDegs(d []nodeDegree) {
	// insertion sort: the population is bounded, determinism matters
	// more than speed, and equal degrees keep roster order (stable).
	for i := 1; i < len(d); i++ {
		for j := i; j > 0 && d[j].d > d[j-1].d; j-- {
			d[j], d[j-1] = d[j-1], d[j]
		}
	}
}

func campPrefix(camp string) string {
	switch camp {
	case "red":
		return "red"
	case "blue":
		return "blue"
	default:
		out := make([]rune, 0, len(camp))
		for _, r := range camp {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
				out = append(out, r)
			}
		}
		if len(out) == 0 {
			return "node"
		}
		return string(out)
	}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
