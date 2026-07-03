# /// script
# requires-python = ">=3.10"
# dependencies = [
#     "marimo",
#     "networkx",
#     "matplotlib",
#     "numpy",
#     "sqlite3",
# ]
# ///

import marimo

__generated_with = "2026-07-03"
app = marimo.App(width="medium")


@app.cell
def _():
    import marimo as mo
    import networkx as nx
    import matplotlib.pyplot as plt
    import numpy as np
    import sqlite3
    import hashlib
    import random
    from dataclasses import dataclass, field
    from typing import Dict, Set, List, Optional, Tuple
    return (
        Dict,
        List,
        Optional,
        Set,
        Tuple,
        hashlib,
        matplotlib,
        mo,
        np,
        nx,
        random,
        sqlite3,
        dataclass,
        field,
    )


@app.cell
def _():
    """
    Agent class representing a node in the decentralized Hyfae network.
    Each agent maintains local state including cache, knowledge map, and connections.
    """

    @dataclass
    class Agent:
        """Represents an independent node in the Hyfae decentralized network."""

        id: str
        # Local SQLite cache storing event IDs
        cache_db_path: str = field(default="")
        # Knowledge map: topic -> set of event IDs known
        knowledge_map: Dict[str, Set[str]] = field(default_factory=dict)
        # Connection pool: set of active relay connections
        connection_pool: Set[str] = field(default_factory=set)
        # Topic manifests (Kind 30068) - what topics this node cares about
        topic_manifests: List[str] = field(default_factory=list)
        # Want queue: events this node wants but doesn't have
        want_queue: Dict[str, Set[str]] = field(default_factory=dict)
        # Have cache: events this node has received
        have_cache: Dict[str, Set[str]] = field(default_factory=dict)
        # Responsibility score per topic (for courier logic)
        responsibility_scores: Dict[str, float] = field(default_factory=dict)
        # Relay stability scores (relay_id -> stability 0-1)
        relay_stability: Dict[str, float] = field(default_factory=dict)
        # Node churn probability (disconnect rate)
        churn_rate: float = 0.05
        # Current connected relays with latency info
        active_relays: Dict[str, float] = field(default_factory=dict)  # relay_id -> latency ms
        # Personalized topic interests (topic -> interest level 0-1)
        topic_interests: Dict[str, float] = field(default_factory=dict)
        # Friend connections (set of node IDs)
        friends: Set[str] = field(default_factory=set)
        # Inbox relay (for receiving data)
        inbox_relay: Optional[str] = None
        # Outbox relay (for sending data)
        outbox_relay: Optional[str] = None

        def __post_init__(self):
            if not self.cache_db_path:
                self.cache_db_path = f"/tmp/agent_{self.id}.db"
            self._init_cache_db()

        def _init_cache_db(self):
            """Initialize local SQLite cache for event IDs."""
            conn = sqlite3.connect(self.cache_db_path)
            cursor = conn.cursor()
            cursor.execute("""
                CREATE TABLE IF NOT EXISTS events (
                    id TEXT PRIMARY KEY,
                    topic TEXT,
                    timestamp REAL
                )
            """)
            cursor.execute("""
                CREATE TABLE IF NOT EXISTS topics (
                    tag TEXT PRIMARY KEY,
                    manifest_id TEXT
                )
            """)
            conn.commit()
            conn.close()

        def add_event_to_cache(self, event_id: str, topic: str):
            """Add an event ID to local cache."""
            conn = sqlite3.connect(self.cache_db_path)
            cursor = conn.cursor()
            cursor.execute(
                "INSERT OR IGNORE INTO events (id, topic, timestamp) VALUES (?, ?, ?)",
                (event_id, topic, random.random()),
            )
            conn.commit()
            conn.close()
            # Update knowledge map
            if topic not in self.knowledge_map:
                self.knowledge_map[topic] = set()
            self.knowledge_map[topic].add(event_id)

        def get_cached_events(self, topic: str) -> Set[str]:
            """Get all cached event IDs for a topic."""
            conn = sqlite3.connect(self.cache_db_path)
            cursor = conn.cursor()
            cursor.execute("SELECT id FROM events WHERE topic = ?", (topic,))
            events = {row[0] for row in cursor.fetchall()}
            conn.close()
            return events

        def compute_bloom_filter(self, topic: str) -> int:
            """Simulate Bloom Filter for cache comparison."""
            events = self.get_cached_events(topic)
            if not events:
                return 0
            # Simple hash-based bloom representation
            bloom = 0
            for event_id in events:
                h = int(hashlib.md5(event_id.encode()).hexdigest()[:8], 16)
                bloom |= (1 << (h % 64))
            return bloom

        def calculate_responsibility_score(self, topic: str) -> float:
            """Calculate responsibility score for courier role."""
            # Score based on: uptime, cache size, connection stability
            cache_size = len(self.get_cached_events(topic))
            stable_connections = sum(
                1 for s in self.relay_stability.values() if s > 0.7
            )
            score = (cache_size * 0.3) + (stable_connections * 0.4) + (random.random() * 0.3)
            self.responsibility_scores[topic] = score
            return score

        def check_relay_migration_needed(self, threshold: float = 0.5) -> Optional[str]:
            """Check if current relay needs migration based on stability."""
            for relay_id, stability in self.relay_stability.items():
                if stability < threshold:
                    return relay_id
            return None

        def simulate_churn(self) -> bool:
            """Simulate node disconnection based on churn rate."""
            if random.random() < self.churn_rate:
                # Disconnect a random connection
                if self.connection_pool:
                    disconnected = self.connection_pool.pop()
                    return True
            return False

    return Agent


@app.cell
def _(Agent):
    """
    HyfaeNetwork class - orchestrates the multi-agent simulation.
    """

    class HyfaeNetwork:
        """Decentralized Hyfae network simulator with agent-based modeling."""

        def __init__(
            self,
            num_nodes: int = 10,
            num_relays: int = 10,
            topology: str = "scale_free",
            tag_popularity: Dict[str, float] = None,
        ):
            self.num_nodes = num_nodes
            self.num_relays = num_relays
            self.topology = topology  # "scale_free", "random", "small_world"
            self.all_topics = ["technology", "science", "art", "news", "music", "gaming", "fitness", "travel"]
            self.tag_popularity = tag_popularity or {t: random.uniform(0.3, 0.9) for t in self.all_topics}
            self.agents: Dict[str, Agent] = {}
            self.relays: Dict[str, Dict] = {}  # relay_id -> {latency, stability, occupancy, capacity}
            self.network_graph = nx.Graph()
            self.current_tick = 0
            self.event_log: List[Dict] = []
            self._init_network()

        def _init_network(self):
            """Initialize network with nodes and relays."""
            # Create agents with randomized topic interests
            for i in range(self.num_nodes):
                agent_id = f"node_{i}"
                agent = Agent(id=agent_id)
                # Randomize topic interests for each user
                for topic in self.all_topics:
                    base_interest = self.tag_popularity.get(topic, 0.5)
                    agent.topic_interests[topic] = max(0, min(1, base_interest + random.gauss(0, 0.2)))
                self.agents[agent_id] = agent

            # Create more relays with randomized capacity and load
            for i in range(self.num_relays):
                relay_id = f"relay_{i}"
                self.relays[relay_id] = {
                    "latency": random.uniform(20, 300),
                    "stability": random.uniform(0.3, 1.0),
                    "occupancy": random.uniform(0.1, 0.9),
                    "capacity": random.randint(5, 50),  # Max connections
                    "current_load": 0,
                    "reliability_score": random.uniform(0.4, 1.0),
                }

            # Setup scale-free or other topology
            self._setup_scale_free_topology()

        def _setup_scale_free_topology(self):
            """Setup network using Barabasi-Albert scale-free algorithm for relay connections."""
            self.network_graph.clear()

            # Add nodes to graph
            for agent_id in self.agents:
                self.network_graph.add_node(agent_id, type="node")

            # Add relays to graph with degree tracking
            relay_degrees = {r: 0 for r in self.relays}

            for agent_id, agent in self.agents.items():
                # Select inbox/outbox relays using preferential attachment (scale-free)
                # Relays with higher current load are more likely to be chosen
                total_weight = sum(relay_degrees[r] + 1 for r in self.relays)

                # Select outbox relay (for sending)
                probs = [(relay_degrees[r] + 1) / total_weight for r in self.relays]
                agent.outbox_relay = np.random.choice(list(self.relays.keys()), p=probs)

                # Select inbox relay (for receiving) - different from outbox
                probs_inbox = [(relay_degrees[r] + 1) / total_weight if r != agent.outbox_relay else 0
                               for r in self.relays]
                total_inbox = sum(probs_inbox)
                if total_inbox > 0:
                    probs_inbox = [p / total_inbox for p in probs_inbox]
                    agent.inbox_relay = np.random.choice(list(self.relays.keys()), p=probs_inbox)
                else:
                    agent.inbox_relay = agent.outbox_relay

                # Update degrees and connection pools
                relay_degrees[agent.outbox_relay] += 1
                relay_degrees[agent.inbox_relay] += 1

                # Add to connection pool
                agent.connection_pool.add(agent.outbox_relay)
                agent.connection_pool.add(agent.inbox_relay)
                agent.active_relays[agent.outbox_relay] = self.relays[agent.outbox_relay]["latency"]
                agent.active_relays[agent.inbox_relay] = self.relays[agent.inbox_relay]["latency"]
                agent.relay_stability[agent.outbox_relay] = self.relays[agent.outbox_relay]["stability"]
                agent.relay_stability[agent.inbox_relay] = self.relays[agent.inbox_relay]["stability"]

                # Update relay load
                self.relays[agent.outbox_relay]["current_load"] += 1
                self.relays[agent.inbox_relay]["current_load"] += 1

                # Add edges to graph
                self.network_graph.add_edge(
                    agent_id, agent.outbox_relay,
                    weight=self.relays[agent.outbox_relay]["stability"],
                    edge_type="outbox"
                )
                self.network_graph.add_edge(
                    agent_id, agent.inbox_relay,
                    weight=self.relays[agent.inbox_relay]["stability"],
                    edge_type="inbox"
                )

            # Create friend relationships using preferential attachment
            # Nodes connect to others with similar interests or high degree
            for agent_id, agent in self.agents.items():
                other_agents = [a for a in self.agents.keys() if a != agent_id]

                # Calculate affinity scores based on topic interest similarity
                affinities = []
                for other_id in other_agents:
                    other = self.agents[other_id]
                    # Interest similarity (cosine-like)
                    common_topics = set(agent.topic_interests.keys()) & set(other.topic_interests.keys())
                    if common_topics:
                        similarity = sum(
                            min(agent.topic_interests[t], other.topic_interests[t])
                            for t in common_topics
                        ) / max(1, len(common_topics))
                    else:
                        similarity = 0

                    # Prefer connecting to well-connected nodes (scale-free property)
                    current_degree = self.network_graph.degree(other_id) if other_id in self.network_graph else 0
                    affinity = similarity * 0.6 + (current_degree + 1) * 0.4
                    affinities.append((other_id, affinity))

                # Select friends based on affinity (top 2-5 friends)
                num_friends = random.randint(2, min(5, len(affinities)))
                affinities.sort(key=lambda x: x[1], reverse=True)
                selected_friends = [f[0] for f in affinities[:num_friends]]

                agent.friends = set(selected_friends)
                for friend_id in selected_friends:
                    self.network_graph.add_edge(agent_id, friend_id, weight=0.8, edge_type="friend")

        def broadcast_want(self, agent_id: str, topic: str, event_id: str):
            """Node broadcasts 'Want' for a missing event."""
            self.event_log.append({
                "tick": self.current_tick,
                "type": "want",
                "agent": agent_id,
                "topic": topic,
                "event_id": event_id,
            })

            # Propagate to neighbors
            neighbors = list(self.network_graph.neighbors(agent_id))
            for neighbor_id in neighbors:
                if neighbor_id.startswith("node_"):
                    neighbor = self.agents[neighbor_id]
                    if topic not in neighbor.want_queue:
                        neighbor.want_queue[topic] = set()
                    neighbor.want_queue[topic].add(event_id)

        def check_have(self, agent_id: str, topic: str, event_id: str) -> bool:
            """Check if agent has the event ('Have' logic)."""
            agent = self.agents[agent_id]
            return event_id in agent.get_cached_events(topic)

        def perform_handoff(self, source_id: str, target_id: str, topic: str):
            """P2P data transfer between nodes."""
            source = self.agents[source_id]
            target = self.agents[target_id]

            # Compare caches using bloom filter simulation
            source_bloom = source.compute_bloom_filter(topic)
            target_bloom = target.compute_bloom_filter(topic)

            # Find events source has that target wants
            if topic in source.knowledge_map:
                for event_id in source.knowledge_map[topic]:
                    if event_id not in target.get_cached_events(topic):
                        # Transfer event
                        target.add_event_to_cache(event_id, topic)
                        self.event_log.append({
                            "tick": self.current_tick,
                            "type": "handoff",
                            "source": source_id,
                            "target": target_id,
                            "topic": topic,
                            "event_id": event_id,
                        })

        def gossip_topic_manifests(self):
            """Broadcast topic manifests (Kind 30068) across network."""
            for agent_id, agent in self.agents.items():
                # Generate manifest for topics with high interest
                for topic, popularity in self.tag_popularity.items():
                    if random.random() < popularity:
                        manifest_id = f"manifest_{topic}_{self.current_tick}"
                        agent.topic_manifests.append(manifest_id)
                        agent.add_event_to_cache(manifest_id, f"manifest:{topic}")

        def select_courier(self, topic: str) -> Optional[str]:
            """Select courier node for a topic (highest responsibility score)."""
            best_agent = None
            best_score = -1

            for agent_id, agent in self.agents.items():
                score = agent.calculate_responsibility_score(topic)
                if score > best_score:
                    best_score = score
                    best_agent = agent_id

            return best_agent

        def check_relay_migrations(self):
            """Gossip relay migrations when stability threshold is hit."""
            threshold = 0.5
            for agent_id, agent in self.agents.items():
                unstable_relay = agent.check_relay_migration_needed(threshold)
                if unstable_relay:
                    # Find better relay
                    better_relays = [
                        (r, s) for r, s in self.relays.items()
                        if s["stability"] > threshold and r not in agent.connection_pool
                    ]
                    if better_relays:
                        # Migrate to more stable relay
                        new_relay = max(better_relays, key=lambda x: x[1]["stability"])[0]
                        agent.connection_pool.discard(unstable_relay)
                        agent.connection_pool.add(new_relay)
                        agent.active_relays[new_relay] = self.relays[new_relay]["latency"]
                        agent.relay_stability[new_relay] = self.relays[new_relay]["stability"]

                        self.event_log.append({
                            "tick": self.current_tick,
                            "type": "migration",
                            "agent": agent_id,
                            "from_relay": unstable_relay,
                            "to_relay": new_relay,
                        })

        def apply_churn(self, churn_rate: float):
            """Apply node churn to the network."""
            for agent_id, agent in self.agents.items():
                agent.churn_rate = churn_rate
                if agent.simulate_churn():
                    self.event_log.append({
                        "tick": self.current_tick,
                        "type": "churn",
                        "agent": agent_id,
                    })

        def inject_missing_events(self, topic: str, count: int = 3):
            """Inject events that nodes will want to discover."""
            for _ in range(count):
                event_id = f"event_{topic}_{self.current_tick}_{random.randint(0, 1000)}"
                # Give to random subset of nodes
                recipients = random.sample(
                    list(self.agents.keys()),
                    k=max(1, int(len(self.agents) * 0.3))
                )
                for agent_id in recipients:
                    self.agents[agent_id].add_event_to_cache(event_id, topic)

                # Broadcast want from nodes that don't have it
                for agent_id in self.agents:
                    if event_id not in self.agents[agent_id].get_cached_events(topic):
                        self.broadcast_want(agent_id, topic, event_id)

        def run_tick(self, churn_rate: float = 0.05):
            """Run one simulation tick."""
            self.current_tick += 1

            # Apply churn
            self.apply_churn(churn_rate)

            # Gossip topic manifests
            self.gossip_topic_manifests()

            # Check for relay migrations
            self.check_relay_migrations()

            # Process wants and handoffs
            for agent_id, agent in self.agents.items():
                for topic, wanted_events in list(agent.want_queue.items()):
                    for event_id in list(wanted_events):
                        if self.check_have(agent_id, topic, event_id):
                            agent.want_queue[topic].discard(event_id)
                        else:
                            # Try to get from neighbors
                            neighbors = list(self.network_graph.neighbors(agent_id))
                            for neighbor_id in neighbors:
                                if neighbor_id.startswith("node_"):
                                    if self.check_have(neighbor_id, topic, event_id):
                                        self.perform_handoff(neighbor_id, agent_id, topic)
                                        agent.want_queue[topic].discard(event_id)
                                        break

            # Courier logic: ensure couriers maintain connections
            for topic in self.tag_popularity.keys():
                courier_id = self.select_courier(topic)
                if courier_id:
                    courier = self.agents[courier_id]
                    # Courier ensures relay connection is stable
                    if courier.connection_pool:
                        for relay_id in list(courier.connection_pool):
                            if self.relays[relay_id]["stability"] < 0.3:
                                # Courier finds replacement
                                stable_relays = [
                                    r for r, d in self.relays.items()
                                    if r not in courier.connection_pool and d["stability"] > 0.7
                                ]
                                if stable_relays:
                                    courier.connection_pool.discard(relay_id)
                                    courier.connection_pool.add(stable_relays[0])

        def get_statistics(self) -> Dict:
            """Get current network statistics."""
            total_events = sum(
                len(agent.knowledge_map) for agent in self.agents.values()
            )
            total_connections = sum(
                len(agent.connection_pool) for agent in self.agents.values()
            )
            avg_stability = np.mean([
                np.mean(list(agent.relay_stability.values()))
                for agent in self.agents.values()
                if agent.relay_stability
            ]) if self.agents else 0

            return {
                "tick": self.current_tick,
                "total_nodes": len(self.agents),
                "total_events": total_events,
                "total_connections": total_connections,
                "avg_relay_stability": avg_stability,
                "events_this_tick": len([e for e in self.event_log if e["tick"] == self.current_tick]),
            }

    return HyfaeNetwork


@app.cell
def _(HyfaeNetwork, mo):
    """Main simulation notebook with UI controls and visualization."""

    # Simulation parameters
    num_nodes_slider = mo.ui.slider(
        start=5,
        stop=100,
        step=1,
        value=25,
        label="Number of Nodes",
    )

    num_relays_slider = mo.ui.slider(
        start=3,
        stop=30,
        step=1,
        value=10,
        label="Number of Relays",
    )

    churn_slider = mo.ui.slider(
        start=0.0,
        stop=0.5,
        step=0.01,
        value=0.05,
        label="Node Churn Rate",
    )

    topology_dropdown = mo.ui.dropdown(
        options=["scale_free", "random", "small_world"],
        value="scale_free",
        label="Network Topology",
    )

    ticks_slider = mo.ui.slider(
        start=1,
        stop=100,
        step=1,
        value=30,
        label="Simulation Ticks",
    )

    run_button = mo.ui.run_button()

    return (
        churn_slider,
        num_nodes_slider,
        num_relays_slider,
        run_button,
        ticks_slider,
        topology_dropdown,
    )


@app.cell
def _(
    HyfaeNetwork,
    matplotlib,
    mo,
    np,
    num_nodes_slider,
    num_relays_slider,
    churn_slider,
    topology_dropdown,
    ticks_slider,
    run_button,
):
    """Run simulation and display results."""

    # Initialize network with scale-free topology
    network = HyfaeNetwork(
        num_nodes=num_nodes_slider.value,
        num_relays=num_relays_slider.value,
        topology=topology_dropdown.value,
    )

    # Inject initial events based on topic popularity
    for topic, popularity in network.tag_popularity.items():
        if random.random() < popularity:
            network.inject_missing_events(topic, count=random.randint(3, 8))

    # Run simulation
    stats_history = []
    for tick in range(ticks_slider.value):
        network.run_tick(churn_rate=churn_slider.value)
        stats_history.append(network.get_statistics())

    # Display statistics table
    stats_df = mo.ui.table(stats_history)

    # Visualization: Network Graph with relay capacity and stability
    fig, axes = plt.subplots(1, 2, figsize=(18, 8))

    # Plot 1: Full network topology
    ax = axes[0]

    # Position nodes using spring layout
    pos = nx.spring_layout(network.network_graph, k=2, iterations=50, seed=42)

    # Draw nodes - size based on degree for scale-free visualization
    node_colors = []
    node_sizes = []
    for node in network.network_graph.nodes():
        # Check if it's a relay by checking against known relays
        if node.startswith("relay_"):
            # Relay size based on current load / capacity
            relay_data = network.relays.get(node, {})
            load = relay_data.get("current_load", 0)
            capacity = relay_data.get("capacity", 10)
            size_ratio = min(1.0, load / max(1, capacity))
            node_colors.append((0.9, 0.2, 0.2))  # Red for relays
            node_sizes.append(500 + size_ratio * 500)  # Larger if more loaded
        else:
            node_colors.append("#3498db")  # Blue for agents
            node_sizes.append(200)

    nx.draw_networkx_nodes(
        network.network_graph,
        pos,
        node_color=node_colors,
        node_size=node_sizes,
        ax=ax,
    )

    # Draw edges with stability-based coloring and type differentiation
    friend_edges = []
    inbox_edges = []
    outbox_edges = []
    edge_weights = {}

    for u, v, data in network.network_graph.edges(data=True):
        stability = data.get("weight", 0.5)
        edge_type = data.get("edge_type", "friend")
        edge_weights[(u, v)] = stability

        if edge_type == "friend":
            friend_edges.append((u, v))
        elif edge_type == "inbox":
            inbox_edges.append((u, v))
        else:  # outbox
            outbox_edges.append((u, v))

    # Draw friend edges (thin, gray)
    if friend_edges:
        nx.draw_networkx_edges(
            network.network_graph,
            pos,
            edgelist=friend_edges,
            edge_color="gray",
            alpha=0.3,
            width=0.5,
            ax=ax,
        )

    # Draw inbox/outbox edges with stability-based colors
    for edgelist, base_color in [(inbox_edges, (0.2, 0.8, 0.3)), (outbox_edges, (0.8, 0.3, 0.2))]:
        if edgelist:
            colors = [(*base_color, edge_weights.get(e, 0.5)) for e in edgelist]
            widths = [edge_weights.get(e, 0.5) * 2 for e in edgelist]
            nx.draw_networkx_edges(
                network.network_graph,
                pos,
                edgelist=edgelist,
                edge_color=colors,
                width=widths,
                ax=ax,
            )

    # Draw labels
    node_labels = {n: n for n in network.network_graph.nodes()}
    nx.draw_networkx_labels(network.network_graph, pos, labels=node_labels, font_size=8, ax=ax)

    ax.set_title(f"Hyfae Network (Tick: {network.current_tick})\nBlue=Nodes, Red=Relays(size~load), Gray=Friends, Green/Red=In/Out", fontsize=10)
    ax.axis("off")

    # Plot 2: Relay stability and capacity heatmap
    ax2 = axes[1]

    relay_names = list(network.relays.keys())
    relay_stabilities = [network.relays[r]["stability"] for r in relay_names]
    relay_loads = [network.relays[r]["current_load"] / max(1, network.relays[r]["capacity"]) for r in relay_names]
    relay_latencies = [network.relays[r]["latency"] for r in relay_names]

    x = np.arange(len(relay_names))
    y = np.arange(3)

    # Create heatmap data: rows=[stability, load, latency_norm], cols=relays
    heatmap_data = np.array([relay_stabilities, relay_loads, [l/300 for l in relay_latencies]])

    im = ax2.imshow(heatmap_data, cmap="RdYlGn", aspect="auto")

    ax2.set_xticks(x)
    ax2.set_xticklabels([r.replace("relay_", "") for r in relay_names])
    ax2.set_yticks(y)
    ax2.set_yticklabels(["Stability", "Load %", "Latency (inv)"])

    # Add text annotations
    for i in range(len(y)):
        for j in range(len(relay_names)):
            text = ax2.text(j, i, f"{heatmap_data[i, j]:.2f}",
                           ha="center", va="center", color="black", fontsize=9)

    ax2.set_title("Relay Metrics Heatmap\nGreen=Good, Red=Bad")

    # Add colorbar
    cbar = plt.colorbar(im, ax=axes[1], shrink=0.8)
    cbar.set_label("Score (0=bad, 1=good)")

    plt.tight_layout()

    # Display all controls and outputs
    mo.vstack([
        num_nodes_slider,
        num_relays_slider,
        churn_slider,
        topology_dropdown,
        ticks_slider,
        run_button,
        stats_df,
        fig,
    ])


if __name__ == "__main__":
    app.run()
