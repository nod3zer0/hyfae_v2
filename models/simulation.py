# /// script
# requires-python = ">=3.10"
# dependencies = [
#     "marimo",
#     "networkx",
#     "matplotlib",
#     "numpy",
# ]
# ///

import marimo

__generated_with = "2026-07-03"
app = marimo.App(width="medium")


@app.cell
def _():
    import marimo as mo
    import networkx as nx
    import matplotlib
    import matplotlib.pyplot as plt
    import numpy as np
    import sqlite3
    import random
    from collections import defaultdict
    from dataclasses import dataclass, field
    from typing import Dict, Set, List, Optional, Tuple
    from matplotlib.colors import ListedColormap, BoundaryNorm
    return (
        BoundaryNorm,
        Dict,
        List,
        ListedColormap,
        Optional,
        Set,
        Tuple,
        defaultdict,
        mo,
        np,
        nx,
        plt,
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
        agent_type: str = "normal"  # "hub" or "normal"
        post_probability: float = 0.15
        cache_db_path: str = field(default="")
        knowledge_map: Dict[str, Set[str]] = field(default_factory=dict)
        connection_pool: Set[str] = field(default_factory=set)
        want_queue: Dict[str, Set[str]] = field(default_factory=dict)
        relay_stability: Dict[str, float] = field(default_factory=dict)
        churn_rate: float = 0.05
        active_relays: Dict[str, float] = field(default_factory=dict)
        topic_interests: Dict[str, float] = field(default_factory=dict)
        friends: Set[str] = field(default_factory=set)
        inbox_relay: Optional[str] = None
        outbox_relay: Optional[str] = None
        topic_relays: Set[str] = field(default_factory=set)
        demands: Dict[str, Set[str]] = field(default_factory=dict)

        def __post_init__(self):
            if not self.cache_db_path:
                self.cache_db_path = f"/tmp/agent_{self.id}.db"
            self._init_cache_db()

        def _init_cache_db(self):
            conn = sqlite3.connect(self.cache_db_path)
            cursor = conn.cursor()
            cursor.execute("""
                CREATE TABLE IF NOT EXISTS events (
                    id TEXT PRIMARY KEY,
                    topic TEXT,
                    timestamp REAL
                )
            """)
            conn.commit()
            conn.close()

        def add_event_to_cache(self, event_id: str, topic: str):
            conn = sqlite3.connect(self.cache_db_path)
            cursor = conn.cursor()
            cursor.execute(
                "INSERT OR IGNORE INTO events (id, topic, timestamp) VALUES (?, ?, ?)",
                (event_id, topic, random.random()),
            )
            conn.commit()
            conn.close()
            if topic not in self.knowledge_map:
                self.knowledge_map[topic] = set()
            self.knowledge_map[topic].add(event_id)

        def publish_demand(self, topic: str, relay_id: str):
            """Publish ephemeral demand: 'replicate this topic to this relay'."""
            if relay_id not in self.connection_pool:
                return
            if topic not in self.demands:
                self.demands[topic] = set()
            self.demands[topic].add(relay_id)

        def withdraw_demand(self, relay_id: str):
            """Remove all demands for a relay (called on disconnect)."""
            for topic in list(self.demands.keys()):
                self.demands[topic].discard(relay_id)
                if not self.demands[topic]:
                    del self.demands[topic]

        def check_relay_migration_needed(self, threshold: float = 0.5) -> Optional[str]:
            for relay_id, stability in self.relay_stability.items():
                if stability < threshold:
                    return relay_id
            return None

        def simulate_churn(self) -> Optional[str]:
            """Simulate disconnection from a topic relay. Inbox/outbox are stable."""
            if random.random() < self.churn_rate:
                if self.topic_relays:
                    disconnected = self.topic_relays.pop()
                    self.connection_pool.discard(disconnected)
                    self.withdraw_demand(disconnected)
                    self.active_relays.pop(disconnected, None)
                    self.relay_stability.pop(disconnected, None)
                    return disconnected
            return None

    return Agent


@app.cell
def _(Agent, defaultdict):
    """
    HyfaeNetwork class - orchestrates the rendezvous relay negotiation simulation.
    """

    FRESHNESS_WINDOW = 5
    HUB_FRACTION = 0.1
    HUB_POST_PROB = 0.8
    NORMAL_POST_PROB = 0.15
    HUB_FOLLOW_ATTRACTIVENESS = 4.0
    RECONNECT_INTERVAL = 3
    SEED_INTERVAL = 3
    BRIDGE_ANNOUNCEMENT_TTL = 5
    MAX_BRIDGERS_PER_AUTHOR = 3

    class HyfaeNetwork:
        """Decentralized Hyfae network simulator with demand-driven replication."""

        def __init__(
            self,
            num_nodes: int = 10,
            num_relays: int = 10,
            topology: str = "scale_free",
            interest_threshold: float = 0.4,
            friend_replication: bool = True,
            relay_max_topics: int = 4,
            relay_bandwidth: int = 10,
            agent_replication_budget: int = 8,
            max_connections: int = 4,
        ):
            self.num_nodes = num_nodes
            self.num_relays = num_relays
            self.topology = topology
            self.interest_threshold = interest_threshold
            self.friend_replication = friend_replication
            self.relay_max_topics = relay_max_topics
            self.relay_bandwidth = relay_bandwidth
            self.agent_replication_budget = agent_replication_budget
            self.max_connections = max_connections
            self.all_topics = ["technology", "science", "art", "news", "music", "gaming", "fitness", "travel"]
            self.agents: Dict[str, Agent] = {}
            self.relays: Dict[str, Dict] = {}
            self.network_graph = nx.Graph()
            self.current_tick = 0
            self.event_log: List[Dict] = []
            self.event_authors: Dict[str, str] = {}
            self._init_network()

        def _init_network(self):
            for i in range(self.num_nodes):
                agent_id = f"node_{i}"
                is_hub = random.random() < HUB_FRACTION
                if is_hub:
                    agent = Agent(id=agent_id, agent_type="hub", post_probability=HUB_POST_PROB)
                    num_interests = random.randint(1, 2)
                else:
                    agent = Agent(id=agent_id, agent_type="normal", post_probability=NORMAL_POST_PROB)
                    num_interests = random.randint(2, 4)
                hot_topics = random.sample(self.all_topics, k=num_interests)
                for topic in self.all_topics:
                    if topic in hot_topics:
                        agent.topic_interests[topic] = random.uniform(0.6, 1.0)
                    else:
                        agent.topic_interests[topic] = random.uniform(0.0, 0.15)
                self.agents[agent_id] = agent

            for i in range(self.num_relays):
                relay_id = f"relay_{i}"
                self.relays[relay_id] = {
                    "latency": random.uniform(20, 300),
                    "stability": random.uniform(0.3, 1.0),
                    "capacity": random.randint(5, 50),
                    "current_load": 0,
                    "max_topics": self.relay_max_topics,
                    "bandwidth": self.relay_bandwidth,
                    "bandwidth_used": 0,
                    "topic_events": defaultdict(set),
                    "topic_demands": defaultdict(int),
                    "bridge_status": {},
                    "bridge_announcements": {},
                    "relay_profile_notes": {},
                }

            self._setup_scale_free_topology()
            self._assign_random_topic_relays()

        def _setup_scale_free_topology(self):
            """Scale-free assignment for stable inbox/outbox relays, then smart topic relay selection."""
            self.network_graph.clear()

            for agent_id in self.agents:
                self.network_graph.add_node(agent_id, type="node")

            # --- Inbox/outbox: preferential attachment (stable, identity anchors) ---
            relay_degrees = {r: 0 for r in self.relays}

            for agent_id, agent in self.agents.items():
                total_weight = sum(relay_degrees[r] + 1 for r in self.relays)

                probs = [(relay_degrees[r] + 1) / total_weight for r in self.relays]
                agent.outbox_relay = np.random.choice(list(self.relays.keys()), p=probs)

                probs_inbox = [(relay_degrees[r] + 1) / total_weight if r != agent.outbox_relay else 0
                               for r in self.relays]
                total_inbox = sum(probs_inbox)
                if total_inbox > 0:
                    probs_inbox = [p / total_inbox for p in probs_inbox]
                    agent.inbox_relay = np.random.choice(list(self.relays.keys()), p=probs_inbox)
                else:
                    agent.inbox_relay = agent.outbox_relay

                relay_degrees[agent.outbox_relay] += 1
                relay_degrees[agent.inbox_relay] += 1

                agent.connection_pool.add(agent.outbox_relay)
                agent.connection_pool.add(agent.inbox_relay)
                agent.active_relays[agent.outbox_relay] = self.relays[agent.outbox_relay]["latency"]
                agent.active_relays[agent.inbox_relay] = self.relays[agent.inbox_relay]["latency"]
                agent.relay_stability[agent.outbox_relay] = self.relays[agent.outbox_relay]["stability"]
                agent.relay_stability[agent.inbox_relay] = self.relays[agent.inbox_relay]["stability"]

                self.relays[agent.outbox_relay]["current_load"] += 1
                self.relays[agent.inbox_relay]["current_load"] += 1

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

            # --- Follow connections: preferential attachment + topic affinity ---
            # Track in-degree (follower count) for preferential attachment
            follower_count = {a: 0 for a in self.agents}

            # Process in shuffled order so no agent has systematic advantage
            agent_order = list(self.agents.keys())
            random.shuffle(agent_order)

            for agent_id in agent_order:
                agent = self.agents[agent_id]
                candidates = [a for a in self.agents.keys() if a != agent_id]

                # Compute weights: preferential attachment * topic relevance * hub boost
                weights = []
                for other_id in candidates:
                    other = self.agents[other_id]
                    topic_sim = sum(
                        min(agent.topic_interests.get(t, 0), other.topic_interests.get(t, 0))
                        for t in self.all_topics
                    ) / len(self.all_topics)

                    pa = follower_count[other_id] + 1  # +1 so new nodes have a chance
                    hub_mult = HUB_FOLLOW_ATTRACTIVENESS if other.agent_type == "hub" else 1.0
                    w = pa * (topic_sim + 0.1) * hub_mult
                    weights.append(w)

                total_w = sum(weights)
                if total_w == 0:
                    continue
                probs = [w / total_w for w in weights]

                if agent.agent_type == "hub":
                    num_follows = random.randint(2, min(5, len(candidates)))
                else:
                    max_follows = min(max(5, self.num_nodes // 5), len(candidates))
                    num_follows = random.randint(5, max_follows)

                chosen = np.random.choice(
                    candidates, size=min(num_follows, len(candidates)),
                    replace=False, p=probs
                )

                agent.friends = set(chosen)
                for friend_id in chosen:
                    follower_count[friend_id] += 1
                    self.network_graph.add_edge(agent_id, friend_id, weight=0.8, edge_type="friend")

        def _assign_random_topic_relays(self):
            """Assign random initial topic relays so coverage starts low and builds up."""
            topic_slots = max(0, self.max_connections - 2)
            relay_ids = list(self.relays.keys())

            for agent_id, agent in self.agents.items():
                home = {agent.inbox_relay, agent.outbox_relay}
                candidates = [r for r in relay_ids if r not in home]
                if not candidates or topic_slots == 0:
                    continue
                picked = random.sample(candidates, min(topic_slots, len(candidates)))
                for r_id in picked:
                    agent.topic_relays.add(r_id)
                    agent.connection_pool.add(r_id)
                    agent.active_relays[r_id] = self.relays[r_id]["latency"]
                    agent.relay_stability[r_id] = self.relays[r_id]["stability"]
                    self.relays[r_id]["current_load"] += 1
                    self.network_graph.add_edge(agent_id, r_id, weight=0.5, edge_type="topic")

        def _topic_score_for_agent(self, agent, relay_id):
            """Topic-match + quality score, used as tiebreaker in set cover."""
            relay = self.relays[relay_id]
            score = 0.0
            for topic, evts in relay["topic_events"].items():
                if evts:
                    score += agent.topic_interests.get(topic, 0)
            quality = relay["stability"] * 0.3 + (1 - relay["latency"] / 300) * 0.2
            load_ratio = relay["current_load"] / max(1, relay["capacity"])
            quality += (1 - min(1, load_ratio)) * 0.1
            return score + quality

        def _friend_reachable_on_relay(self, friend_id, relay_id):
            """Check if friend's content is freshly reachable on this relay."""
            friend = self.agents.get(friend_id)
            if not friend:
                return False
            if friend.outbox_relay == relay_id:
                return True
            relay = self.relays[relay_id]
            for (bridger, author), last_tick in relay["bridge_status"].items():
                if author == friend_id and self.current_tick - last_tick <= FRESHNESS_WINDOW:
                    return True
            # Also reachable if someone is actively announcing they bridge this author here
            for (bridger, author), expiry in relay["bridge_announcements"].items():
                if author == friend_id and expiry > self.current_tick:
                    return True
            return False

        def _relay_follow_coverage(self, agent, relay_id):
            """Set of friend_ids reachable for agent on this relay."""
            return {f_id for f_id in agent.friends if self._friend_reachable_on_relay(f_id, relay_id)}

        def _reachable_friends(self, agent):
            """Set of friend_ids reachable via any relay in agent's connection_pool."""
            reachable = set()
            for friend_id in agent.friends:
                for r_id in agent.connection_pool:
                    if self._friend_reachable_on_relay(friend_id, r_id):
                        reachable.add(friend_id)
                        break
            return reachable

        def reconnect_topic_relays(self):
            """Incremental greedy set cover: keep topic relays that still provide
            unique follow coverage, only swap dead-weight slots."""
            topic_slots = max(0, self.max_connections - 2)

            for agent_id, agent in self.agents.items():
                if not agent.connection_pool:
                    continue
                if topic_slots == 0:
                    continue

                home_relays = {agent.inbox_relay, agent.outbox_relay}
                candidates = list(self._discover_candidate_relays(agent) - set(home_relays))

                relay_coverage = {r_id: self._relay_follow_coverage(agent, r_id) for r_id in candidates}

                covered_so_far = set()
                for r_id in home_relays:
                    if r_id is not None:
                        covered_so_far |= self._relay_follow_coverage(agent, r_id)

                # Evaluate current topic relays: keep those with unique coverage
                # Two-pass: first compute each relay's marginal value vs home only,
                # then greedily keep the most valuable ones
                current_topic_relays = list(agent.topic_relays)
                keep = []
                drop = []
                kept_coverage = set(covered_so_far)
                # Sort by coverage size descending so best relays are kept first
                current_topic_relays.sort(
                    key=lambda r: len(relay_coverage.get(r, set()) - kept_coverage),
                    reverse=True
                )
                for r_id in current_topic_relays:
                    cov = relay_coverage.get(r_id, set())
                    unique = cov - kept_coverage
                    if unique:
                        keep.append(r_id)
                        kept_coverage |= cov
                    else:
                        drop.append(r_id)

                # Disconnect dead-weight relays
                for r_id in drop:
                    if self.network_graph.has_edge(agent_id, r_id):
                        self.network_graph.remove_edge(agent_id, r_id)
                    agent.connection_pool.discard(r_id)
                    agent.topic_relays.discard(r_id)
                    self.relays[r_id]["current_load"] = max(0, self.relays[r_id]["current_load"] - 1)

                # Update covered_so_far with kept relays
                covered_so_far = kept_coverage

                # Greedy fill open slots
                open_slots = topic_slots - len(keep)
                selected = list(keep)
                for _ in range(open_slots):
                    best_relay = None
                    best_marginal = -1
                    best_tiebreak = -1.0

                    for r_id in candidates:
                        if r_id in selected:
                            continue
                        if r_id not in relay_coverage:
                            continue
                        marginal = len(relay_coverage[r_id] - covered_so_far)
                        tiebreak = self._score_candidate_relay(agent, r_id)
                        if marginal > best_marginal or (marginal == best_marginal and tiebreak > best_tiebreak):
                            best_marginal = marginal
                            best_relay = r_id
                            best_tiebreak = tiebreak

                    if best_relay is None:
                        break
                    selected.append(best_relay)
                    covered_so_far |= relay_coverage[best_relay]

                # Connect to newly selected relays (skip already-connected kept ones)
                for relay_id in selected:
                    if relay_id in keep:
                        continue
                    agent.topic_relays.add(relay_id)
                    agent.connection_pool.add(relay_id)
                    agent.active_relays[relay_id] = self.relays[relay_id]["latency"]
                    agent.relay_stability[relay_id] = self.relays[relay_id]["stability"]
                    self.relays[relay_id]["current_load"] += 1

                    self.network_graph.add_edge(
                        agent_id, relay_id,
                        weight=self.relays[relay_id]["stability"],
                        edge_type="topic"
                    )

        def _relay_can_accept_topic(self, relay, topic):
            """Check if relay has room for this topic (already carries it, or has a free slot)."""
            if topic in relay["topic_events"] and relay["topic_events"][topic]:
                return True
            return len([t for t, evts in relay["topic_events"].items() if evts]) < relay["max_topics"]

        def seed_events(self, topic: str, count: int = 3):
            """Inject new events onto relays that already carry this topic.
            Does NOT bootstrap topics onto empty relays — only reinforces existing content."""
            candidate_relays = [
                r_id for r_id, r in self.relays.items()
                if r["topic_events"].get(topic) and self._relay_can_accept_topic(r, topic)
            ]
            if not candidate_relays:
                return

            target_relays = random.sample(candidate_relays, k=min(2, len(candidate_relays)))

            for _ in range(count):
                event_id = f"event_{topic}_{self.current_tick}_{random.randint(0, 9999)}"
                for relay_id in target_relays:
                    connected = [a for a in self.agents.values() if relay_id in a.connection_pool]
                    if connected:
                        self.event_authors[event_id] = random.choice(connected).id
                    self.relays[relay_id]["topic_events"][topic].add(event_id)
                    for a in self.agents.values():
                        if relay_id in a.connection_pool and a.topic_interests.get(topic, 0) > self.interest_threshold:
                            a.add_event_to_cache(event_id, topic)

        def publish_agent_events(self):
            """Each agent has a chance to publish based on their type.
            Hubs post frequently (often multiple per tick), normal users rarely."""
            for agent_id, agent in self.agents.items():
                if not agent.outbox_relay:
                    continue
                hot_topics = [t for t, w in agent.topic_interests.items()
                              if w > self.interest_threshold]
                if not hot_topics:
                    continue

                # Hubs can post multiple times per tick
                posts_this_tick = 0
                max_posts = 3 if agent.agent_type == "hub" else 1
                for _ in range(max_posts):
                    if random.random() > agent.post_probability:
                        continue
                    topic = random.choice(hot_topics)
                    relay = self.relays[agent.outbox_relay]
                    if not self._relay_can_accept_topic(relay, topic):
                        continue
                    event_id = f"post_{agent_id}_{topic}_{self.current_tick}_{random.randint(0, 9999)}"
                    relay["topic_events"][topic].add(event_id)
                    self.event_authors[event_id] = agent_id
                    agent.add_event_to_cache(event_id, topic)
                    posts_this_tick += 1

        def publish_all_demands(self):
            """Each agent demands each wanted topic on ONE best relay (not all relays)."""
            for relay in self.relays.values():
                relay["topic_demands"].clear()

            for agent in self.agents.values():
                agent.demands.clear()

            for agent in self.agents.values():
                if not agent.connection_pool:
                    continue
                interested = [
                    (topic, interest) for topic, interest in agent.topic_interests.items()
                    if interest > self.interest_threshold
                ]
                if not interested:
                    continue

                # For each topic, pick the single best relay to demand it on
                for topic, _ in interested:
                    best_relay = None
                    best_score = -1
                    for relay_id in agent.connection_pool:
                        relay = self.relays[relay_id]
                        if not self._relay_can_accept_topic(relay, topic):
                            continue
                        # Prefer relays that already carry the topic
                        has_topic = 1.0 if relay["topic_events"].get(topic) else 0.0
                        # Prefer relays with fewer total topics (more room)
                        topic_load = len([t for t, e in relay["topic_events"].items() if e])
                        load_penalty = topic_load / max(1, relay["max_topics"])
                        score = has_topic * 2.0 + (1 - load_penalty) + random.uniform(0, 0.3)
                        if score > best_score:
                            best_score = score
                            best_relay = relay_id
                    if best_relay:
                        agent.publish_demand(topic, best_relay)
                        self.relays[best_relay]["topic_demands"][topic] += 1

            if self.friend_replication:
                for agent in self.agents.values():
                    if not agent.connection_pool:
                        continue
                    for friend_id in agent.friends:
                        friend = self.agents.get(friend_id)
                        if not friend:
                            continue
                        for topic, relay_ids in friend.demands.items():
                            # Only help friends with topics you have some interest in
                            if agent.topic_interests.get(topic, 0) < self.interest_threshold * 0.5:
                                continue
                            for relay_id in relay_ids:
                                if relay_id in agent.connection_pool:
                                    already = agent.demands.get(topic, set())
                                    if relay_id not in already:
                                        agent.publish_demand(topic, relay_id)
                                        self.relays[relay_id]["topic_demands"][topic] += 1

        def process_replication(self):
            """Bridge agents replicate demanded topics between relays using jitter.
            Enforces relay max_topics, relay bandwidth, and agent replication budget."""
            replication_count = 0
            agent_budget_used = defaultdict(int)

            for relay in self.relays.values():
                relay["bandwidth_used"] = 0

            for target_id, target_relay in self.relays.items():
                if target_relay["bandwidth_used"] >= target_relay["bandwidth"]:
                    continue

                demanded_topics = [t for t, c in target_relay["topic_demands"].items() if c > 0]
                demanded_topics.sort(key=lambda t: target_relay["topic_demands"][t], reverse=True)

                for topic in demanded_topics:
                    if target_relay["bandwidth_used"] >= target_relay["bandwidth"]:
                        break

                    if not self._relay_can_accept_topic(target_relay, topic):
                        continue

                    target_events = target_relay["topic_events"].get(topic, set())

                    source_relays = [
                        r_id for r_id, r in self.relays.items()
                        if r_id != target_id and len(r["topic_events"].get(topic, set()) - target_events) > 0
                    ]

                    if not source_relays:
                        continue

                    bridge_agents = []
                    for agent_id, agent in self.agents.items():
                        if agent_budget_used[agent_id] >= self.agent_replication_budget:
                            continue
                        if not agent.connection_pool or target_id not in agent.connection_pool:
                            continue
                        for src_id in source_relays:
                            if src_id in agent.connection_pool:
                                bridge_agents.append((agent_id, src_id))
                                break

                    if not bridge_agents:
                        continue

                    jittered = [(random.random(), a_id, s_id) for a_id, s_id in bridge_agents]
                    jittered.sort()
                    _, winner_id, winner_source = jittered[0]

                    source_events = self.relays[winner_source]["topic_events"].get(topic, set())
                    new_events = source_events - target_events

                    relay_remaining = target_relay["bandwidth"] - target_relay["bandwidth_used"]
                    agent_remaining = self.agent_replication_budget - agent_budget_used[winner_id]
                    budget = min(relay_remaining, agent_remaining, len(new_events))

                    copied = 0
                    for event_id in list(new_events)[:budget]:
                        target_relay["topic_events"][topic].add(event_id)
                        self.agents[winner_id].add_event_to_cache(event_id, topic)
                        copied += 1

                    target_relay["bandwidth_used"] += copied
                    agent_budget_used[winner_id] += copied
                    replication_count += copied

                    if copied > 0:
                        self.event_log.append({
                            "tick": self.current_tick,
                            "type": "replication",
                            "topic": topic,
                            "source_relay": winner_source,
                            "target_relay": target_id,
                            "bridge_agent": winner_id,
                            "events_copied": copied,
                            "candidates": len(bridge_agents),
                        })

            return replication_count

        def publish_relay_profiles(self):
            """Each agent publishes replaceable notes on connected relays describing
            what topics are available on their OTHER connected relays.
            Creates a decentralized map of relay content for discovery."""
            for agent_id, agent in self.agents.items():
                for hosting_relay_id in agent.connection_pool:
                    hosting_relay = self.relays[hosting_relay_id]
                    for described_relay_id in agent.connection_pool:
                        if described_relay_id == hosting_relay_id:
                            continue
                        described = self.relays[described_relay_id]
                        profile = {}
                        for topic, evts in described["topic_events"].items():
                            if evts:
                                profile[topic] = len(evts)
                        if profile:
                            hosting_relay["relay_profile_notes"][(agent_id, described_relay_id)] = profile

        def _discover_candidate_relays(self, agent):
            """Discover relay candidates from profile notes on connected relays
            and outbox relays of follows. Returns set of relay_ids."""
            candidates = set()
            # From relay profile notes on connected relays
            for r_id in agent.connection_pool:
                relay = self.relays[r_id]
                for (reporter, described_relay), profile in relay["relay_profile_notes"].items():
                    candidates.add(described_relay)
            # From follows' outbox relays (NIP-65 is public)
            for friend_id in agent.friends:
                friend = self.agents.get(friend_id)
                if friend and friend.outbox_relay:
                    candidates.add(friend.outbox_relay)
            # Remove home relays and already-connected relays
            candidates -= {agent.inbox_relay, agent.outbox_relay}
            return candidates

        def _score_candidate_relay(self, agent, relay_id):
            """Score a candidate relay using discovered profile notes and follow coverage.
            Higher = better match for this agent's interests and follows."""
            # Aggregate topic profiles from all reporters the agent can see
            topic_counts = defaultdict(int)
            for r_id in agent.connection_pool:
                relay = self.relays[r_id]
                for (reporter, described), profile in relay["relay_profile_notes"].items():
                    if described == relay_id:
                        for topic, count in profile.items():
                            topic_counts[topic] = max(topic_counts[topic], count)

            # Topic interest match
            topic_score = sum(
                agent.topic_interests.get(topic, 0) * min(count, 20) / 20
                for topic, count in topic_counts.items()
            )

            # Follow coverage: how many follows have their outbox here?
            follow_score = sum(
                1 for f_id in agent.friends
                if self.agents.get(f_id) and self.agents[f_id].outbox_relay == relay_id
            )

            # Active bridge announcements for agent's follows
            relay = self.relays[relay_id]
            bridge_score = sum(
                1 for (bridger, author), expiry in relay["bridge_announcements"].items()
                if author in agent.friends and expiry > self.current_tick
            )

            return topic_score + follow_score * 2 + bridge_score

        def publish_bridge_announcements(self):
            """Each agent announces which authors they can bridge to each connected relay.
            Announcements are replaceable notes with expiration (TTL ticks).
            Max MAX_BRIDGERS_PER_AUTHOR bridgers per author per relay."""
            # Prune expired announcements
            for relay in self.relays.values():
                relay["bridge_announcements"] = {
                    k: v for k, v in relay["bridge_announcements"].items()
                    if v > self.current_tick
                }

            for agent_id, agent in self.agents.items():
                for relay_id in agent.connection_pool:
                    relay = self.relays[relay_id]

                    for friend_id in agent.friends:
                        friend = self.agents.get(friend_id)
                        if not friend:
                            continue
                        outbox_id = friend.outbox_relay
                        # Can only bridge if connected to the outbox AND it's a different relay
                        if outbox_id == relay_id or outbox_id not in agent.connection_pool:
                            continue

                        # Already announcing this?
                        key = (agent_id, friend_id)
                        if key in relay["bridge_announcements"] and relay["bridge_announcements"][key] > self.current_tick:
                            # Renew
                            relay["bridge_announcements"][key] = self.current_tick + BRIDGE_ANNOUNCEMENT_TTL
                            continue

                        # Check how many active bridgers for this author on this relay
                        active_count = sum(
                            1 for (b, a), exp in relay["bridge_announcements"].items()
                            if a == friend_id and exp > self.current_tick
                        )
                        if active_count >= MAX_BRIDGERS_PER_AUTHOR:
                            continue

                        relay["bridge_announcements"][key] = self.current_tick + BRIDGE_ANNOUNCEMENT_TTL

        def process_follow_bridging(self):
            """Announcement-driven single-hop bridging: each bridger fulfills
            their active announcements by copying from outbox relays only."""
            bridge_count = 0
            agent_budget_used = defaultdict(int)

            for relay_id, relay in self.relays.items():
                if relay["bandwidth_used"] >= relay["bandwidth"]:
                    continue

                # Collect active bridge announcements for this relay
                active = {
                    (bridger, author): expiry
                    for (bridger, author), expiry in relay["bridge_announcements"].items()
                    if expiry > self.current_tick
                }
                if not active:
                    continue

                # Group by bridger
                bridger_authors = defaultdict(set)
                for (bridger, author), _ in active.items():
                    bridger_authors[bridger].add(author)

                for bridger_id, authors in bridger_authors.items():
                    agent = self.agents.get(bridger_id)
                    if not agent:
                        continue
                    if agent_budget_used[bridger_id] >= self.agent_replication_budget:
                        continue

                    for author_id in authors:
                        if relay["bandwidth_used"] >= relay["bandwidth"]:
                            break
                        if agent_budget_used[bridger_id] >= self.agent_replication_budget:
                            break

                        author_agent = self.agents.get(author_id)
                        if not author_agent:
                            continue
                        outbox_id = author_agent.outbox_relay
                        if outbox_id not in agent.connection_pool:
                            continue

                        source = self.relays[outbox_id]
                        follow_events = [
                            (e, topic)
                            for topic, evts in source["topic_events"].items()
                            for e in evts
                            if self.event_authors.get(e) == author_id
                        ]

                        copies = 0
                        for event_id, topic in follow_events:
                            if agent_budget_used[bridger_id] >= self.agent_replication_budget:
                                break
                            if relay["bandwidth_used"] >= relay["bandwidth"]:
                                break
                            if not self._relay_can_accept_topic(relay, topic):
                                continue
                            if event_id in relay["topic_events"].get(topic, set()):
                                continue

                            relay["topic_events"][topic].add(event_id)
                            relay["bandwidth_used"] += 1
                            agent_budget_used[bridger_id] += 1
                            bridge_count += 1
                            copies += 1

                        # Heartbeat: update bridge_status even if no new copies
                        relay["bridge_status"][(bridger_id, author_id)] = self.current_tick

                        if copies > 0:
                            self.event_log.append({
                                "tick": self.current_tick,
                                "type": "follow_bridging",
                                "bridge_agent": bridger_id,
                                "follow_author": author_id,
                                "source_relay": outbox_id,
                                "target_relay": relay_id,
                                "events_copied": copies,
                            })

            return bridge_count

        def process_wantlist_backfill(self):
            """Agents check connected relays for events in their want queue."""
            for agent_id, agent in self.agents.items():
                for topic in list(agent.want_queue.keys()):
                    wanted = agent.want_queue[topic]
                    if not wanted:
                        continue
                    for relay_id in agent.connection_pool:
                        relay_events = self.relays[relay_id]["topic_events"].get(topic, set())
                        available = wanted & relay_events
                        for event_id in available:
                            agent.add_event_to_cache(event_id, topic)
                        wanted -= available
                    if not wanted:
                        del agent.want_queue[topic]

        def check_relay_migrations(self):
            """Migrate unstable topic relays. Inbox/outbox are stable and never migrate."""
            threshold = 0.5
            for agent_id, agent in self.agents.items():
                for relay_id in list(agent.topic_relays):
                    if agent.relay_stability.get(relay_id, 1.0) >= threshold:
                        continue
                    if len(agent.connection_pool) > self.max_connections:
                        # Over cap — just drop the unstable relay
                        agent.topic_relays.discard(relay_id)
                        agent.connection_pool.discard(relay_id)
                        agent.withdraw_demand(relay_id)
                        self.relays[relay_id]["current_load"] = max(0, self.relays[relay_id]["current_load"] - 1)
                        continue

                    home_relays = {agent.inbox_relay, agent.outbox_relay}
                    better_relays = [
                        (r, s) for r, s in self.relays.items()
                        if s["stability"] > threshold and r not in agent.connection_pool and r not in home_relays
                    ]
                    if better_relays:
                        new_relay = max(better_relays, key=lambda x: x[1]["stability"])[0]
                        agent.topic_relays.discard(relay_id)
                        agent.connection_pool.discard(relay_id)
                        agent.withdraw_demand(relay_id)
                        self.relays[relay_id]["current_load"] = max(0, self.relays[relay_id]["current_load"] - 1)

                        agent.topic_relays.add(new_relay)
                        agent.connection_pool.add(new_relay)
                        agent.active_relays[new_relay] = self.relays[new_relay]["latency"]
                        agent.relay_stability[new_relay] = self.relays[new_relay]["stability"]
                        self.relays[new_relay]["current_load"] += 1

                        self.event_log.append({
                            "tick": self.current_tick,
                            "type": "migration",
                            "agent": agent_id,
                            "from_relay": relay_id,
                            "to_relay": new_relay,
                        })

        def apply_churn(self, churn_rate: float):
            for agent_id, agent in self.agents.items():
                agent.churn_rate = churn_rate
                disconnected = agent.simulate_churn()
                if disconnected:
                    self.event_log.append({
                        "tick": self.current_tick,
                        "type": "churn",
                        "agent": agent_id,
                        "relay": disconnected,
                    })

        def run_tick(self, churn_rate: float = 0.05):
            self.current_tick += 1

            self.apply_churn(churn_rate)

            self.publish_agent_events()

            self.publish_all_demands()

            self.process_replication()

            self.publish_relay_profiles()

            self.publish_bridge_announcements()

            self.process_follow_bridging()

            self.process_wantlist_backfill()

            self.check_relay_migrations()

            if self.current_tick % RECONNECT_INTERVAL == 0:
                self.reconnect_topic_relays()

            if self.current_tick % SEED_INTERVAL == 0:
                topic = random.choice(self.all_topics)
                self.seed_events(topic, count=random.randint(1, 3))

        def _build_recent_event_index(self):
            """Build index of recent events and their relay locations."""
            event_relays = defaultdict(set)
            recent_events = []
            for relay_id, relay in self.relays.items():
                for topic, evts in relay["topic_events"].items():
                    for e in evts:
                        event_relays[e].add(relay_id)
                        parts = e.rsplit("_", 2)
                        if len(parts) >= 2:
                            try:
                                evt_tick = int(parts[-2])
                                if self.current_tick - evt_tick <= FRESHNESS_WINDOW:
                                    recent_events.append((e, topic))
                            except ValueError:
                                pass
            seen = set()
            unique_recent = []
            for e, topic in recent_events:
                if e not in seen:
                    seen.add(e)
                    unique_recent.append((e, topic))
            return event_relays, unique_recent

        def _compute_topic_coverage(self, event_relays, unique_recent, topic_interested):
            """Avg fraction of interested agents reached per recent post."""
            if not unique_recent:
                return 0
            reach_scores = []
            for event_id, topic in unique_recent:
                interested = topic_interested.get(topic, [])
                if not interested:
                    continue
                relays_with_event = event_relays[event_id]
                reached = sum(1 for a in interested if a.connection_pool & relays_with_event)
                reach_scores.append(reached / len(interested))
            return np.mean(reach_scores) if reach_scores else 0

        def _compute_demand_fulfillment(self, event_relays, unique_recent, topic_interested):
            """Fraction of (agent, topic) pairs where at least one recent post reached the agent."""
            fulfilled = 0
            total_pairs = 0
            for topic in self.all_topics:
                interested = topic_interested.get(topic, [])
                if not interested:
                    continue
                topic_recent_relays = set()
                for event_id, t in unique_recent:
                    if t == topic:
                        topic_recent_relays |= event_relays[event_id]
                for a in interested:
                    total_pairs += 1
                    if a.connection_pool & topic_recent_relays:
                        fulfilled += 1
            return fulfilled / max(1, total_pairs), total_pairs

        def _compute_friend_coverage(self):
            """Avg fraction of follows freshly reachable per agent."""
            friend_coverages = []
            for agent in self.agents.values():
                if not agent.friends:
                    continue
                reachable = self._reachable_friends(agent)
                friend_coverages.append(len(reachable) / len(agent.friends))
            return float(np.mean(friend_coverages)) if friend_coverages else 0

        def get_statistics(self) -> Dict:
            total_events = sum(
                sum(len(evts) for evts in agent.knowledge_map.values())
                for agent in self.agents.values()
            )
            total_connections = sum(
                len(agent.connection_pool) for agent in self.agents.values()
            )
            avg_stability = np.mean([
                np.mean(list(agent.relay_stability.values()))
                for agent in self.agents.values()
                if agent.relay_stability
            ]) if self.agents else 0

            topic_interested = {
                topic: [a for a in self.agents.values()
                        if a.topic_interests.get(topic, 0) > self.interest_threshold]
                for topic in self.all_topics
            }

            event_relays, unique_recent = self._build_recent_event_index()
            topic_coverage = self._compute_topic_coverage(event_relays, unique_recent, topic_interested)
            demand_fulfillment, total_pairs = self._compute_demand_fulfillment(event_relays, unique_recent, topic_interested)
            avg_friend_coverage = self._compute_friend_coverage()

            replication_this_tick = len([
                e for e in self.event_log
                if e["tick"] == self.current_tick and e["type"] == "replication"
            ])

            relay_profiles = {
                relay_id: {topic: len(events) for topic, events in relay["topic_events"].items()}
                for relay_id, relay in self.relays.items()
            }

            friend_replications = sum(
                e.get("events_copied", 0) for e in self.event_log
                if e["tick"] == self.current_tick and e["type"] == "follow_bridging"
            )
            bridging_agents = len(set(
                e["bridge_agent"] for e in self.event_log
                if e["tick"] == self.current_tick and e["type"] == "follow_bridging"
            ))

            return {
                "tick": self.current_tick,
                "nodes": len(self.agents),
                "events_in_caches": total_events,
                "connections": total_connections,
                "avg_stability": round(avg_stability, 3),
                "topic_coverage": round(topic_coverage, 3),
                "demand_fulfillment": round(demand_fulfillment, 3),
                "replications": replication_this_tick,
                "active_demands": total_pairs,
                "relay_profiles": relay_profiles,
                "friend_coverage": round(avg_friend_coverage, 3),
                "friend_replications": friend_replications,
                "bridging_agents": bridging_agents,
            }

    return (FRESHNESS_WINDOW, HyfaeNetwork,)


@app.cell
def _(HyfaeNetwork, mo):
    """Main simulation notebook with UI controls and visualization."""

    num_nodes_slider = mo.ui.slider(
        start=5, stop=100, step=1, value=25, label="Nodes",
    )
    num_relays_slider = mo.ui.slider(
        start=3, stop=30, step=1, value=10, label="Relays",
    )
    churn_slider = mo.ui.slider(
        start=0.0, stop=0.5, step=0.01, value=0.05, label="Churn Rate",
    )
    ticks_slider = mo.ui.slider(
        start=1, stop=100, step=1, value=30, label="Ticks",
    )
    interest_threshold_slider = mo.ui.slider(
        start=0.1, stop=0.9, step=0.05, value=0.4, label="Demand Interest Threshold",
    )
    relay_max_topics_slider = mo.ui.slider(
        start=1, stop=8, step=1, value=4, label="Relay Max Topics",
    )
    relay_bandwidth_slider = mo.ui.slider(
        start=2, stop=50, step=1, value=10, label="Relay Bandwidth/tick",
    )
    agent_budget_slider = mo.ui.slider(
        start=2, stop=30, step=1, value=8, label="Agent Replication Budget/tick",
    )
    max_connections_slider = mo.ui.slider(
        start=2, stop=10, step=1, value=4, label="Max Relays/Agent (incl inbox+outbox)",
    )
    friend_replication_toggle = mo.ui.switch(
        value=True, label="Friend-Interest Replication",
    )
    run_button = mo.ui.run_button()

    return (
        agent_budget_slider,
        churn_slider,
        friend_replication_toggle,
        interest_threshold_slider,
        max_connections_slider,
        num_nodes_slider,
        num_relays_slider,
        relay_bandwidth_slider,
        relay_max_topics_slider,
        run_button,
        ticks_slider,
    )


@app.cell
def _(
    HyfaeNetwork,
    nx,
    num_nodes_slider,
    num_relays_slider,
    churn_slider,
    interest_threshold_slider,
    relay_max_topics_slider,
    relay_bandwidth_slider,
    agent_budget_slider,
    max_connections_slider,
    friend_replication_toggle,
    ticks_slider,
    run_button,
):
    """Run simulation and collect per-tick snapshots."""

    run_button

    _network = HyfaeNetwork(
        num_nodes=num_nodes_slider.value,
        num_relays=num_relays_slider.value,
        interest_threshold=interest_threshold_slider.value,
        friend_replication=friend_replication_toggle.value,
        relay_max_topics=relay_max_topics_slider.value,
        relay_bandwidth=relay_bandwidth_slider.value,
        agent_replication_budget=agent_budget_slider.value,
        max_connections=max_connections_slider.value,
    )

    sim_snapshots = []
    sim_stats_history = []
    for _tick in range(ticks_slider.value):
        _network.run_tick(churn_rate=churn_slider.value)
        _stats = _network.get_statistics()
        sim_stats_history.append(_stats)

        _snap = {
            "tick": _network.current_tick,
            "graph": nx.Graph(_network.network_graph),
            "relays": {
                r_id: {
                    "topic_events_count": {
                        t: len(evts) for t, evts in relay["topic_events"].items()
                    },
                    "topic_demands": dict(relay["topic_demands"]),
                }
                for r_id, relay in _network.relays.items()
            },
            "bridge_freshness": {
                r_id: {
                    author: last_tick
                    for (bridger, author), last_tick in relay["bridge_status"].items()
                }
                for r_id, relay in _network.relays.items()
            },
            "bridge_announcements": {
                r_id: {
                    author: sum(1 for (b, a), exp in relay["bridge_announcements"].items()
                                if a == author and exp > _network.current_tick)
                    for author in set(a for (b, a) in relay["bridge_announcements"])
                }
                for r_id, relay in _network.relays.items()
            },
            "relay_profiles": {
                r_id: len(relay["relay_profile_notes"])
                for r_id, relay in _network.relays.items()
            },
            "agents": {
                a_id: {
                    "demands": {
                        t: len(relays) for t, relays in agent.demands.items()
                    },
                    "connection_pool": set(agent.connection_pool),
                    "friends": set(agent.friends),
                    "outbox_relay": agent.outbox_relay,
                    "agent_type": agent.agent_type,
                }
                for a_id, agent in _network.agents.items()
            },
            "tick_events": [
                dict(e) for e in _network.event_log
                if e["tick"] == _network.current_tick
            ],
        }
        sim_snapshots.append(_snap)

    sim_all_topics = _network.all_topics
    sim_relay_names = sorted(_network.relays.keys())
    sim_agent_names = sorted(_network.agents.keys(), key=lambda x: int(x.split("_")[1]))
    sim_graph_pos = nx.spring_layout(_network.network_graph, k=2, iterations=50, seed=42)

    return (sim_snapshots, sim_stats_history, sim_all_topics, sim_relay_names, sim_agent_names, sim_graph_pos)


@app.cell
def _(mo, sim_snapshots):
    view_tick_slider = mo.ui.slider(
        start=0,
        stop=max(0, len(sim_snapshots) - 1),
        step=1,
        value=max(0, len(sim_snapshots) - 1),
        label="View Tick",
    )
    return (view_tick_slider,)


@app.cell
def _(BoundaryNorm, FRESHNESS_WINDOW, ListedColormap, np, nx, plt):
    """Rendering helpers for each visualization panel."""

    def render_network_graph(ax, snap, pos, nx_mod):
        graph = snap["graph"]
        node_colors, node_sizes = [], []
        for node in graph.nodes():
            if node.startswith("relay_"):
                relay_snap = snap["relays"].get(node, {})
                total_events = sum(relay_snap.get("topic_events_count", {}).values())
                node_colors.append((0.9, 0.2, 0.2))
                node_sizes.append(300 + min(total_events * 20, 700))
            else:
                a_type = snap["agents"].get(node, {}).get("agent_type", "normal")
                if a_type == "hub":
                    node_colors.append("#f39c12")
                    node_sizes.append(250)
                else:
                    node_colors.append("#3498db")
                    node_sizes.append(120)

        snap_pos = {n: pos[n] for n in graph.nodes() if n in pos}
        nx_mod.draw_networkx_nodes(graph, snap_pos, node_color=node_colors,
                                   node_size=node_sizes, ax=ax)

        edge_groups = {"friend": [], "inbox": [], "outbox": [], "topic": []}
        for u, v, data in graph.edges(data=True):
            if u not in snap_pos or v not in snap_pos:
                continue
            et = data.get("edge_type", "friend")
            edge_groups.get(et, edge_groups["outbox"]).append((u, v))

        if edge_groups["friend"]:
            nx_mod.draw_networkx_edges(graph, snap_pos, edgelist=edge_groups["friend"],
                                       edge_color="gray", alpha=0.2, width=0.5, ax=ax)
        for key, color, width in [
            ("inbox", (0.2, 0.8, 0.3, 0.4), 1.0),
            ("outbox", (0.8, 0.3, 0.2, 0.4), 1.0),
            ("topic", (0.3, 0.5, 0.9, 0.5), 1.5),
        ]:
            if edge_groups[key]:
                nx_mod.draw_networkx_edges(graph, snap_pos, edgelist=edge_groups[key],
                                           edge_color=[color] * len(edge_groups[key]), width=width, ax=ax)

        for evt_type, color, style, width, asize in [
            ("replication", "purple", "dashed", 2.5, 15),
            ("follow_bridging", "orange", "dotted", 2.0, 12),
        ]:
            edges = set()
            for e in snap["tick_events"]:
                if e["type"] == evt_type:
                    src, tgt = e["source_relay"], e["target_relay"]
                    if src in snap_pos and tgt in snap_pos:
                        edges.add((src, tgt))
            if edges:
                dg = nx_mod.DiGraph()
                dg.add_edges_from(edges)
                nx_mod.draw_networkx_edges(dg, snap_pos, edge_color=color,
                                           style=style, width=width, arrows=True,
                                           arrowsize=asize, ax=ax)

        relay_labels = {n: n.replace("relay_", "R") for n in graph.nodes() if n.startswith("relay_")}
        nx_mod.draw_networkx_labels(graph, snap_pos, labels=relay_labels, font_size=9, font_weight="bold", ax=ax)
        ax.set_title(f"Network (tick {snap['tick']})\nOrangeNode=Hub BlueNode=Normal | Green=Inbox Red=Outbox Blue=Topic", fontsize=9)
        ax.axis("off")

    def render_relay_heatmap(ax, snap, topics, relay_names):
        spec_data = np.zeros((len(topics), len(relay_names)))
        for j, relay_id in enumerate(relay_names):
            for i, topic in enumerate(topics):
                spec_data[i, j] = snap["relays"][relay_id]["topic_events_count"].get(topic, 0)
        rf = max(4, 8 - len(relay_names) // 6)
        im = ax.imshow(spec_data, cmap="YlOrRd", aspect="auto", interpolation="nearest")
        ax.set_xticks(np.arange(len(relay_names)))
        ax.set_xticklabels([r.replace("relay_", "R") for r in relay_names], fontsize=rf,
                           rotation=45 if len(relay_names) > 15 else 0,
                           ha="right" if len(relay_names) > 15 else "center")
        ax.set_yticks(np.arange(len(topics)))
        ax.set_yticklabels([t[:6] for t in topics], fontsize=rf)
        if len(relay_names) <= 20:
            for i in range(len(topics)):
                for j in range(len(relay_names)):
                    val = int(spec_data[i, j])
                    if val > 0:
                        ax.text(j, i, str(val), ha="center", va="center", color="black",
                                fontsize=max(5, 7 - len(relay_names) // 6))
        plt.colorbar(im, ax=ax, shrink=0.8, label="Events")
        ax.set_title("Relay Topic Specialization", fontsize=10)

    def render_convergence(ax, display_stats):
        ticks_x = [s["tick"] for s in display_stats]
        ax.plot(ticks_x, [s["topic_coverage"] for s in display_stats],
                label="Topic Coverage", color="#2ecc71", linewidth=2)
        ax.plot(ticks_x, [s["demand_fulfillment"] for s in display_stats],
                label="Demand Fulfillment", color="#3498db", linewidth=2)
        ax.set_xlabel("Tick")
        ax.set_ylabel("Rate (0-1)")
        ax.set_ylim(-0.05, 1.05)
        ax.legend(loc="lower right")
        ax_r = ax.twinx()
        ax_r.bar(ticks_x, [s["replications"] for s in display_stats],
                 alpha=0.2, color="#e74c3c", label="Replications")
        ax_r.set_ylabel("Replication Events", color="#e74c3c")
        ax_r.legend(loc="upper right")
        ax.set_title("Convergence Over Time", fontsize=10)

    def render_demand_bars(ax, snap, topics, relay_names):
        topic_colors = plt.cm.Set2(np.linspace(0, 1, len(topics)))
        x_pos = np.arange(len(relay_names))
        bottom = np.zeros(len(relay_names))
        rf = max(4, 8 - len(relay_names) // 6)
        for i, topic in enumerate(topics):
            demands = [snap["relays"][r]["topic_demands"].get(topic, 0) for r in relay_names]
            ax.bar(x_pos, demands, bottom=bottom, label=topic[:6], color=topic_colors[i], width=0.8)
            bottom += np.array(demands)
        ax.set_xticks(x_pos)
        ax.set_xticklabels([r.replace("relay_", "R") for r in relay_names], fontsize=rf,
                           rotation=45 if len(relay_names) > 15 else 0,
                           ha="right" if len(relay_names) > 15 else "center")
        ax.set_ylabel("Active Demands")
        ax.legend(fontsize=7, ncol=4, loc="upper right")
        ax.set_title("Demand Distribution per Relay", fontsize=10)

    def render_demand_heatmap(ax, snap, topics, relay_names):
        demand_data = np.zeros((len(topics), len(relay_names)))
        for j, relay_id in enumerate(relay_names):
            for i, topic in enumerate(topics):
                demand_data[i, j] = snap["relays"][relay_id]["topic_demands"].get(topic, 0)
        rf = max(4, 8 - len(relay_names) // 6)
        im = ax.imshow(demand_data, cmap="BuPu", aspect="auto", interpolation="nearest")
        ax.set_xticks(np.arange(len(relay_names)))
        ax.set_xticklabels([r.replace("relay_", "R") for r in relay_names], fontsize=rf,
                           rotation=45 if len(relay_names) > 15 else 0,
                           ha="right" if len(relay_names) > 15 else "center")
        ax.set_yticks(np.arange(len(topics)))
        ax.set_yticklabels([t[:6] for t in topics], fontsize=rf)
        if len(relay_names) <= 20:
            for i in range(len(topics)):
                for j in range(len(relay_names)):
                    val = int(demand_data[i, j])
                    if val > 0:
                        ax.text(j, i, str(val), ha="center", va="center",
                                color="white" if val > demand_data.max() * 0.6 else "black",
                                fontsize=max(5, 7 - len(relay_names) // 6))
        plt.colorbar(im, ax=ax, shrink=0.8, label="Demand Count")
        ax.set_title("Relay Demands Heatmap (who wants what where)", fontsize=10)

    def render_agent_demands(ax, snap, topics, agent_names):
        max_display = min(len(agent_names), 30)
        display_agents = agent_names[:max_display]
        af = max(4, 8 - max_display // 8)
        data = np.zeros((len(topics), len(display_agents)))
        for j, agent_id in enumerate(display_agents):
            for i, topic in enumerate(topics):
                data[i, j] = snap["agents"][agent_id]["demands"].get(topic, 0)
        im = ax.imshow(data, cmap="YlGnBu", aspect="auto", interpolation="nearest")
        ax.set_xticks(np.arange(len(display_agents)))
        ax.set_xticklabels([a.replace("node_", "N") for a in display_agents], fontsize=af, rotation=45, ha="right")
        ax.set_yticks(np.arange(len(topics)))
        ax.set_yticklabels([t[:6] for t in topics], fontsize=8)
        if max_display <= 20:
            for i in range(len(topics)):
                for j in range(len(display_agents)):
                    val = int(data[i, j])
                    if val > 0:
                        ax.text(j, i, str(val), ha="center", va="center",
                                color="white" if val > data.max() * 0.6 else "black", fontsize=5)
        plt.colorbar(im, ax=ax, shrink=0.8, label="# Relays Demanded")
        ax.set_title(f"Agent Topic Demands ({max_display}/{len(agent_names)} agents shown)", fontsize=10)

    def render_follow_coverage(ax, display_stats):
        ticks_x = [s["tick"] for s in display_stats]
        ax.plot(ticks_x, [s.get("friend_coverage", 0) for s in display_stats],
                label="Follow Coverage", color="#e67e22", linewidth=2)
        ax.set_xlabel("Tick")
        ax.set_ylabel("Coverage (0-1)", color="#e67e22")
        ax.set_ylim(-0.05, 1.05)
        ax.legend(loc="lower right")
        ax_r = ax.twinx()
        ax_r.bar(ticks_x, [s.get("friend_replications", 0) for s in display_stats],
                 alpha=0.25, color="#9b59b6", label="Follow Bridging")
        ax_r.set_ylabel("Events Bridged", color="#9b59b6")
        ax_r.legend(loc="upper right")
        ax.set_title("Follow Coverage & Community Bridging Over Time", fontsize=10)

    def render_reachability_matrix(ax, snap, agent_names, current_tick):
        max_reach = min(len(agent_names), 30)
        agents = agent_names[:max_reach]
        rf = max(4, 7 - max_reach // 8)
        cmap = ListedColormap(["#d9d9d9", "#e74c3c", "#2ecc71"])
        norm = BoundaryNorm([-0.5, 0.5, 1.5, 2.5], cmap.N)
        data = np.zeros((len(agents), len(agents)))
        for i, a_id in enumerate(agents):
            a_data = snap["agents"][a_id]
            for j, f_id in enumerate(agents):
                if f_id == a_id or f_id not in a_data["friends"]:
                    data[i, j] = 0
                    continue
                f_data = snap["agents"].get(f_id)
                if not f_data:
                    data[i, j] = 0
                    continue
                if f_data["outbox_relay"] in a_data["connection_pool"]:
                    data[i, j] = 2
                    continue
                found = False
                for r_id in a_data["connection_pool"]:
                    bridge_info = snap["bridge_freshness"].get(r_id, {})
                    last_bridge = bridge_info.get(f_id)
                    if last_bridge is not None and current_tick - last_bridge <= FRESHNESS_WINDOW:
                        found = True
                        break
                data[i, j] = 2 if found else 1
        im = ax.imshow(data, cmap=cmap, norm=norm, aspect="auto", interpolation="nearest")
        ax.set_xticks(np.arange(len(agents)))
        ax.set_xticklabels([a.replace("node_", "N") for a in agents], fontsize=rf, rotation=45, ha="right")
        ax.set_yticks(np.arange(len(agents)))
        ax.set_yticklabels([a.replace("node_", "N") for a in agents], fontsize=rf)
        cbar = plt.colorbar(im, ax=ax, shrink=0.8, ticks=[0, 1, 2])
        cbar.ax.set_yticklabels(["Not friend", "Unreachable", "Reachable"], fontsize=7)
        ax.set_title("Follow Reachability (green=reachable red=unreachable grey=not followed)", fontsize=9)

    def render_follow_graph(ax, snap, agent_names, nx_mod):
        follow_graph = nx_mod.DiGraph()
        for a_id in agent_names:
            follow_graph.add_node(a_id)
        for a_id in agent_names:
            for f_id in snap["agents"][a_id]["friends"]:
                if f_id in snap["agents"]:
                    follow_graph.add_edge(a_id, f_id)
        follower_counts = {a_id: follow_graph.in_degree(a_id) for a_id in agent_names}
        max_followers = max(follower_counts.values()) if follower_counts else 1
        fg_colors, fg_sizes = [], []
        for node in follow_graph.nodes():
            a_type = snap["agents"].get(node, {}).get("agent_type", "normal")
            fc = follower_counts.get(node, 0)
            if a_type == "hub":
                fg_colors.append("#f39c12")
                fg_sizes.append(200 + fc * 40)
            else:
                fg_colors.append("#3498db")
                fg_sizes.append(80 + fc * 20)
        fg_pos = nx_mod.spring_layout(follow_graph, k=1.5, iterations=50, seed=123)
        nx_mod.draw_networkx_nodes(follow_graph, fg_pos, node_color=fg_colors,
                                   node_size=fg_sizes, ax=ax, alpha=0.8)
        nx_mod.draw_networkx_edges(follow_graph, fg_pos, edge_color="gray",
                                   alpha=0.15, width=0.5, arrows=True, arrowsize=6, ax=ax)
        top_labels = {}
        for a_id in agent_names:
            a_type = snap["agents"].get(a_id, {}).get("agent_type", "normal")
            fc = follower_counts.get(a_id, 0)
            if a_type == "hub" or fc >= max(3, max_followers * 0.5):
                top_labels[a_id] = a_id.replace("node_", "N")
        if top_labels:
            nx_mod.draw_networkx_labels(follow_graph, fg_pos, labels=top_labels,
                                        font_size=7, font_weight="bold", ax=ax)
        hub_count = sum(1 for a in agent_names if snap["agents"].get(a, {}).get("agent_type") == "hub")
        ax.set_title(f"Follow Graph ({hub_count} hubs orange, {len(agent_names)-hub_count} normal blue)\nNode size = follower count", fontsize=9)
        ax.axis("off")
        return follower_counts

    def render_follower_distribution(ax, snap, agent_names, follower_counts):
        sorted_agents = sorted(agent_names, key=lambda a: follower_counts.get(a, 0), reverse=True)
        max_bar = min(len(sorted_agents), 30)
        bar_agents = sorted_agents[:max_bar]
        bf = max(4, 7 - max_bar // 8)
        bar_colors = [
            "#f39c12" if snap["agents"].get(a, {}).get("agent_type") == "hub" else "#3498db"
            for a in bar_agents
        ]
        bar_followers = [follower_counts.get(a, 0) for a in bar_agents]
        bar_following = [len(snap["agents"].get(a, {}).get("friends", set())) for a in bar_agents]
        x_bar = np.arange(max_bar)
        ax.bar(x_bar - 0.2, bar_followers, width=0.4, color=bar_colors, label="Followers", alpha=0.9)
        ax.bar(x_bar + 0.2, bar_following, width=0.4, color=bar_colors, label="Following", alpha=0.35)
        ax.set_xticks(x_bar)
        ax.set_xticklabels([a.replace("node_", "N") for a in bar_agents], fontsize=bf, rotation=45, ha="right")
        ax.set_ylabel("Count")
        ax.legend(fontsize=8)
        ax.set_title(f"Follower / Following Distribution (top {max_bar}, orange=hub)", fontsize=9)

    return (
        render_network_graph,
        render_relay_heatmap,
        render_convergence,
        render_demand_bars,
        render_demand_heatmap,
        render_agent_demands,
        render_follow_coverage,
        render_reachability_matrix,
        render_follow_graph,
        render_follower_distribution,
    )


@app.cell
def _(
    mo,
    np,
    nx,
    plt,
    sim_snapshots,
    sim_stats_history,
    sim_all_topics,
    sim_relay_names,
    sim_agent_names,
    sim_graph_pos,
    view_tick_slider,
    num_nodes_slider,
    num_relays_slider,
    churn_slider,
    ticks_slider,
    interest_threshold_slider,
    relay_max_topics_slider,
    relay_bandwidth_slider,
    agent_budget_slider,
    max_connections_slider,
    friend_replication_toggle,
    run_button,
    render_network_graph,
    render_relay_heatmap,
    render_convergence,
    render_demand_bars,
    render_demand_heatmap,
    render_agent_demands,
    render_follow_coverage,
    render_reachability_matrix,
    render_follow_graph,
    render_follower_distribution,
):
    """Visualization driven by tick slider."""
    snap = sim_snapshots[view_tick_slider.value]
    topics = sim_all_topics
    relay_names = sim_relay_names
    agent_names = sim_agent_names
    current_tick = snap["tick"]
    display_stats = sim_stats_history[: view_tick_slider.value + 1]

    fig, axes = plt.subplots(5, 2, figsize=(18, 38))

    render_network_graph(axes[0, 0], snap, sim_graph_pos, nx)
    render_relay_heatmap(axes[0, 1], snap, topics, relay_names)
    render_convergence(axes[1, 0], display_stats)
    render_demand_bars(axes[1, 1], snap, topics, relay_names)
    render_demand_heatmap(axes[2, 0], snap, topics, relay_names)
    render_agent_demands(axes[2, 1], snap, topics, agent_names)
    render_follow_coverage(axes[3, 0], display_stats)
    render_reachability_matrix(axes[3, 1], snap, agent_names, current_tick)
    follower_counts = render_follow_graph(axes[4, 0], snap, agent_names, nx)
    render_follower_distribution(axes[4, 1], snap, agent_names, follower_counts)

    plt.tight_layout()

    table_data = [{k: v for k, v in s.items() if k != "relay_profiles"} for s in display_stats]
    stats_df = mo.ui.table(table_data)

    mo.vstack([
        mo.hstack([num_nodes_slider, num_relays_slider, churn_slider, ticks_slider], justify="start"),
        mo.hstack([relay_max_topics_slider, relay_bandwidth_slider, agent_budget_slider, max_connections_slider], justify="start"),
        mo.hstack([interest_threshold_slider, friend_replication_toggle], justify="start"),
        run_button,
        view_tick_slider,
        fig,
        stats_df,
    ])


if __name__ == "__main__":
    app.run()
