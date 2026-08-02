package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/actions"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/engine"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/inspect"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/scenarios"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/sim"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/tui"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/users"
)

var (
	eng        *engine.Engine
	userMgr    *users.Manager
	actionExec *actions.Executor
	inspector  *inspect.Inspector
	dbPath     string
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "testbench",
		Short: "Hyfae V2 testbench for manual testing",
		Long:  "A CLI tool for creating test accounts, simulating interactions, and inspecting data in Hyfae V2",
	}

	rootCmd.PersistentFlags().StringVar(&dbPath, "db-path", "testbench.db", "Path to database file (:memory: for ephemeral)")

	// Add commands
	rootCmd.AddCommand(initCmd())
	rootCmd.AddCommand(userCmd())
	rootCmd.AddCommand(actionCmd())
	rootCmd.AddCommand(scenarioCmd())
	rootCmd.AddCommand(inspectCmd())
	rootCmd.AddCommand(tuiCmd())
	rootCmd.AddCommand(simCmd())
	rootCmd.AddCommand(swarmCmd())

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func initEngine() error {
	if eng != nil {
		return nil
	}

	var err error
	eng, err = engine.NewEngine(dbPath)
	if err != nil {
		return err
	}

	userMgr = users.NewManager(eng.DB(), eng.IdentityService())
	actionExec = actions.NewExecutor(eng.TwitterService(), eng.NetworkService(), eng.ChatService())
	inspector = inspect.NewInspector(eng.DB(), eng.TwitterService(), eng.NetworkService())

	return nil
}

func initCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Initialize testbench",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}
			fmt.Println("Testbench initialized successfully")
			fmt.Printf("Database: %s\n", dbPath)
			return nil
		},
	}
}

func userCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "user",
		Short: "User management commands",
	}

	createCmd := &cobra.Command{
		Use:   "create <nickname>",
		Short: "Create a new test user",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			archetype, _ := cmd.Flags().GetString("archetype")
			user, err := userMgr.CreateUser(args[0], users.UserArchetype(archetype))
			if err != nil {
				return err
			}

			fmt.Printf("Created user: %s (%s)\n", user.Nickname, user.Archetype)
			fmt.Printf("  Npub: %s\n", user.Npub)
			fmt.Printf("  Hex Pub: %s\n", user.NostrPub)
			return nil
		},
	}
	createCmd.Flags().String("archetype", "regular", "User archetype (regular, prolific, lurker, trusted, controversial, bot)")

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List all test users",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			users := userMgr.ListUsers()
			if len(users) == 0 {
				fmt.Println("No users created yet")
				return nil
			}

			fmt.Printf("Users (%d):\n", len(users))
			for _, user := range users {
				active := ""
				if userMgr.ActiveUser() != nil && userMgr.ActiveUser().Nickname == user.Nickname {
					active = " (active)"
				}
				fmt.Printf("  - %s (%s)%s\n", user.Nickname, user.Archetype, active)
			}
			return nil
		},
	}

	bulkCmd := &cobra.Command{
		Use:   "bulk-create <count>",
		Short: "Create multiple test users",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			var count int
			fmt.Sscanf(args[0], "%d", &count)

			archetype, _ := cmd.Flags().GetString("archetype")
			prefix, _ := cmd.Flags().GetString("prefix")

			users, err := userMgr.BulkCreate(count, users.UserArchetype(archetype), prefix)
			if err != nil {
				return err
			}

			fmt.Printf("Created %d users with archetype %s\n", len(users), archetype)
			return nil
		},
	}
	bulkCmd.Flags().String("archetype", "regular", "User archetype")
	bulkCmd.Flags().String("prefix", "user", "Nickname prefix")

	cmd.AddCommand(createCmd, listCmd, bulkCmd)
	return cmd
}

func actionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "action",
		Short: "Execute user actions",
	}

	postCmd := &cobra.Command{
		Use:   "post",
		Short: "Create a post",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			username, _ := cmd.Flags().GetString("user")
			content, _ := cmd.Flags().GetString("content")
			tagsStr, _ := cmd.Flags().GetString("tags")

			user, err := userMgr.GetUser(username)
			if err != nil {
				return err
			}

			var tags []string
			if tagsStr != "" {
				tags = strings.Split(tagsStr, ",")
			}

			action := actions.NewPostAction(actionExec, content, tags)
			result, err := actionExec.Execute(eng.Context(), user, action)
			if err != nil {
				return err
			}

			fmt.Printf("Post created successfully\n")
			fmt.Printf("  Event ID: %s\n", result.EventID)
			return nil
		},
	}
	postCmd.Flags().String("user", "", "User nickname (required)")
	postCmd.Flags().String("content", "", "Post content (required)")
	postCmd.Flags().String("tags", "", "Comma-separated tags")
	postCmd.MarkFlagRequired("user")
	postCmd.MarkFlagRequired("content")

	replyCmd := &cobra.Command{
		Use:   "reply",
		Short: "Reply to a post",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			username, _ := cmd.Flags().GetString("user")
			postID, _ := cmd.Flags().GetString("post-id")
			content, _ := cmd.Flags().GetString("content")

			user, err := userMgr.GetUser(username)
			if err != nil {
				return err
			}

			action := actions.NewReplyAction(actionExec, postID, content)
			result, err := actionExec.Execute(eng.Context(), user, action)
			if err != nil {
				return err
			}

			fmt.Printf("Reply created successfully\n")
			fmt.Printf("  Event ID: %s\n", result.EventID)
			return nil
		},
	}
	replyCmd.Flags().String("user", "", "User nickname (required)")
	replyCmd.Flags().String("post-id", "", "Post ID to reply to (required)")
	replyCmd.Flags().String("content", "", "Reply content (required)")
	replyCmd.MarkFlagRequired("user")
	replyCmd.MarkFlagRequired("post-id")
	replyCmd.MarkFlagRequired("content")

	likeCmd := &cobra.Command{
		Use:   "like",
		Short: "Like/react to a post",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			username, _ := cmd.Flags().GetString("user")
			postID, _ := cmd.Flags().GetString("post-id")
			reaction, _ := cmd.Flags().GetString("reaction")

			user, err := userMgr.GetUser(username)
			if err != nil {
				return err
			}

			action := actions.NewLikeAction(actionExec, postID, reaction)
			_, err = actionExec.Execute(eng.Context(), user, action)
			if err != nil {
				return err
			}

			fmt.Printf("Reaction '%s' added successfully\n", reaction)
			return nil
		},
	}
	likeCmd.Flags().String("user", "", "User nickname (required)")
	likeCmd.Flags().String("post-id", "", "Post ID to like (required)")
	likeCmd.Flags().String("reaction", "+", "Reaction (default: +)")
	likeCmd.MarkFlagRequired("user")
	likeCmd.MarkFlagRequired("post-id")

	trustCmd := &cobra.Command{
		Use:   "trust",
		Short: "Evaluate trust for a user",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			username, _ := cmd.Flags().GetString("user")
			subject, _ := cmd.Flags().GetString("subject")
			tag, _ := cmd.Flags().GetString("tag")
			weight, _ := cmd.Flags().GetFloat64("weight")
			source, _ := cmd.Flags().GetString("source")
			note, _ := cmd.Flags().GetString("note")

			user, err := userMgr.GetUser(username)
			if err != nil {
				return err
			}

			action := actions.NewTrustEvaluateAction(actionExec, subject, tag, weight, source, note)
			_, err = actionExec.Execute(eng.Context(), user, action)
			if err != nil {
				return err
			}

			fmt.Printf("Trust evaluation set successfully\n")
			fmt.Printf("  Subject: %s\n", subject[:16]+"...")
			fmt.Printf("  Tag: %s\n", tag)
			fmt.Printf("  Weight: %.2f (WoT Score: %.1f)\n", weight, weight*5.0)
			return nil
		},
	}
	trustCmd.Flags().String("user", "", "User nickname (required)")
	trustCmd.Flags().String("subject", "", "Subject public key (required)")
	trustCmd.Flags().String("tag", "general", "Trust tag (default: general)")
	trustCmd.Flags().Float64("weight", 0.5, "Trust weight 0.0-1.0 (default: 0.5)")
	trustCmd.Flags().String("source", "manual", "Trust source (default: manual)")
	trustCmd.Flags().String("note", "", "Optional note")
	trustCmd.MarkFlagRequired("user")
	trustCmd.MarkFlagRequired("subject")

	friendCmd := &cobra.Command{
		Use:   "friend",
		Short: "Add a friend",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			username, _ := cmd.Flags().GetString("user")
			target, _ := cmd.Flags().GetString("target")

			user, err := userMgr.GetUser(username)
			if err != nil {
				return err
			}

			action := actions.NewFollowAction(actionExec, target)
			_, err = actionExec.Execute(eng.Context(), user, action)
			if err != nil {
				return err
			}

			fmt.Printf("Friend added successfully\n")
			fmt.Printf("  User: %s\n", user.Nickname)
			fmt.Printf("  Friend: %s\n", target[:16]+"...")
			return nil
		},
	}
	friendCmd.Flags().String("user", "", "User nickname (required)")
	friendCmd.Flags().String("target", "", "Target public key (required)")
	friendCmd.MarkFlagRequired("user")
	friendCmd.MarkFlagRequired("target")

	cmd.AddCommand(postCmd, replyCmd, likeCmd, trustCmd, friendCmd)
	return cmd
}

func scenarioCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "scenario",
		Short: "Scenario management commands",
	}

	runCmd := &cobra.Command{
		Use:   "run <path>",
		Short: "Run a scenario from YAML file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			scenarioEngine := scenarios.NewEngine(eng, userMgr, actionExec)

			// Load scenario
			scenario, err := scenarioEngine.LoadScenario(args[0])
			if err != nil {
				return fmt.Errorf("failed to load scenario: %w", err)
			}

			fmt.Printf("Running scenario: %s\n", scenario.Name)
			fmt.Printf("Description: %s\n\n", scenario.Description)

			// Execute scenario
			result, err := scenarioEngine.ExecuteScenario(eng.Context(), scenario)
			if err != nil {
				return fmt.Errorf("scenario execution failed: %w", err)
			}

			// Validate assertions
			fmt.Println()
			if err := scenarioEngine.ValidateAssertions(scenario, result); err != nil {
				return fmt.Errorf("assertion validation failed: %w", err)
			}

			fmt.Println("\n✓ Scenario completed successfully")
			return nil
		},
	}

	validateCmd := &cobra.Command{
		Use:   "validate <path>",
		Short: "Validate scenario YAML syntax",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			scenarioEngine := scenarios.NewEngine(eng, userMgr, actionExec)

			scenario, err := scenarioEngine.LoadScenario(args[0])
			if err != nil {
				return fmt.Errorf("validation failed: %w", err)
			}

			fmt.Printf("✓ Scenario is valid\n")
			fmt.Printf("  Name: %s\n", scenario.Name)
			fmt.Printf("  Users: %d\n", len(scenario.Users))
			fmt.Printf("  Steps: %d\n", len(scenario.Steps))
			fmt.Printf("  Assertions: %d\n", len(scenario.Assertions))
			return nil
		},
	}

	cmd.AddCommand(runCmd, validateCmd)
	return cmd
}

func inspectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "inspect",
		Short: "Inspect database state and visualize data",
	}

	feedCmd := &cobra.Command{
		Use:   "feed",
		Short: "View user's feed",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			username, _ := cmd.Flags().GetString("user")
			limit, _ := cmd.Flags().GetInt("limit")
			format, _ := cmd.Flags().GetString("format")

			user, err := userMgr.GetUser(username)
			if err != nil {
				return err
			}

			items, err := inspector.GetFeed(user.NostrPub, limit)
			if err != nil {
				return err
			}

			if format == "json" {
				jsonData, err := inspector.ExportToJSON(items)
				if err != nil {
					return err
				}
				fmt.Println(string(jsonData))
			} else {
				output := inspect.FormatFeedTable(items)
				fmt.Println(output)
			}

			return nil
		},
	}
	feedCmd.Flags().String("user", "", "User nickname (required)")
	feedCmd.Flags().Int("limit", 20, "Number of items to show")
	feedCmd.Flags().String("format", "table", "Output format (table, json)")
	feedCmd.MarkFlagRequired("user")

	trustGraphCmd := &cobra.Command{
		Use:   "trust-graph",
		Short: "View trust network graph",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			username, _ := cmd.Flags().GetString("user")
			depth, _ := cmd.Flags().GetInt("depth")
			format, _ := cmd.Flags().GetString("format")

			user, err := userMgr.GetUser(username)
			if err != nil {
				return err
			}

			graph, err := inspector.GetTrustGraph(user.NostrPub, depth)
			if err != nil {
				return err
			}

			if format == "json" {
				jsonData, err := inspector.ExportToJSON(graph)
				if err != nil {
					return err
				}
				fmt.Println(string(jsonData))
			} else {
				output := inspect.FormatTrustGraph(graph)
				fmt.Println(output)
			}

			return nil
		},
	}
	trustGraphCmd.Flags().String("user", "", "User nickname (required)")
	trustGraphCmd.Flags().Int("depth", 2, "Graph depth")
	trustGraphCmd.Flags().String("format", "text", "Output format (text, json)")
	trustGraphCmd.MarkFlagRequired("user")

	userProfileCmd := &cobra.Command{
		Use:   "user",
		Short: "View user profile",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			username, _ := cmd.Flags().GetString("nickname")

			user, err := userMgr.GetUser(username)
			if err != nil {
				return err
			}

			profile, err := inspector.GetUserProfile(user.NostrPub)
			if err != nil {
				return err
			}

			fmt.Printf("User Profile: %s\n", profile.Nickname)
			fmt.Printf("  Pubkey: %s\n", profile.Pubkey)
			fmt.Printf("  Friends: %d\n", profile.FriendCount)
			fmt.Printf("  Posts: %d\n", profile.PostCount)
			fmt.Printf("  Trust Scores:\n")
			for tag, score := range profile.TrustScores {
				fmt.Printf("    %s: %.1f\n", tag, score)
			}

			return nil
		},
	}
	userProfileCmd.Flags().String("nickname", "", "User nickname (required)")
	userProfileCmd.MarkFlagRequired("nickname")

	exportCmd := &cobra.Command{
		Use:   "export",
		Short: "Export database data",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			output, _ := cmd.Flags().GetString("output")
			queryType, _ := cmd.Flags().GetString("type")

			var data interface{}
			var err error

			switch queryType {
			case "users":
				data = userMgr.ListUsers()
			case "feed":
				username, _ := cmd.Flags().GetString("user")
				user, err := userMgr.GetUser(username)
				if err != nil {
					return err
				}
				data, err = inspector.GetFeed(user.NostrPub, 1000)
			case "graph":
				username, _ := cmd.Flags().GetString("user")
				user, err := userMgr.GetUser(username)
				if err != nil {
					return err
				}
				data, err = inspector.GetTrustGraph(user.NostrPub, 10)
			default:
				return fmt.Errorf("unknown export type: %s (use: users, feed, graph)", queryType)
			}

			if err != nil {
				return err
			}

			jsonData, err := inspector.ExportToJSON(data)
			if err != nil {
				return err
			}

			if output != "" {
				err = os.WriteFile(output, jsonData, 0644)
				if err != nil {
					return err
				}
				fmt.Printf("Data exported to: %s\n", output)
			} else {
				fmt.Println(string(jsonData))
			}

			return nil
		},
	}
	exportCmd.Flags().String("output", "", "Output file path (prints to stdout if empty)")
	exportCmd.Flags().String("type", "users", "Data type to export (users, feed, graph)")
	exportCmd.Flags().String("user", "", "User nickname (for feed/graph exports)")

	cmd.AddCommand(feedCmd, trustGraphCmd, userProfileCmd, exportCmd)
	return cmd
}

func tuiCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "tui",
		Short: "Launch interactive TUI",
		Long:  "Launch the interactive terminal user interface for browsing users, feeds, and executing actions",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}

			return tui.Run(eng, userMgr, actionExec, inspector)
		},
	}
}

func simCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sim",
		Short: "Run friendship protocol simulation with local relays",
		Long:  "Starts embedded Nostr relays and simulated users for testing the bilateral friendship handshake",
		RunE: func(cmd *cobra.Command, args []string) error {
			addr, _ := cmd.Flags().GetString("relay-addr")
			port, _ := cmd.Flags().GetInt("relay-port")
			relays, _ := cmd.Flags().GetInt("relays")
			count, _ := cmd.Flags().GetInt("users")
			hyfaeDB, _ := cmd.Flags().GetString("hyfae-db")

			coord, err := sim.NewCoordinatorWithDB(addr, port, relays, count, hyfaeDB)
			if err != nil {
				return err
			}
			coord.Start()
			defer coord.Stop()

			fmt.Printf("Relays (%d):\n", relays)
			for _, url := range coord.RelayURLs() {
				fmt.Printf("  %s\n", url)
			}
			fmt.Printf("\nUsers (%d):\n", count)
			for i, u := range coord.Users() {
				fmt.Printf("  %d. %-8s  pub: %s\n", i+1, u.Nickname, u.PubKeyHex)
			}
			fmt.Println()

			return tui.RunSim(coord)
		},
	}
	cmd.Flags().String("relay-addr", "[::1]", "Local relay bind address")
	cmd.Flags().Int("relay-port", 6970, "Base port for relays (increments for each)")
	cmd.Flags().Int("relays", 1, "Number of local relays to start")
	cmd.Flags().Int("users", 5, "Number of simulated users")
	cmd.Flags().String("hyfae-db", "", "Path to Hyfae DB to seed sim user nodes into (e.g. ~/Documents/hyfae.db)")
	return cmd
}

func swarmCall(operation string, payload interface{}) error {
	if err := initEngine(); err != nil {
		return err
	}
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		raw = b
	} else {
		raw = json.RawMessage(`{}`)
	}
	result, err := eng.SwarmService().Handle(operation, raw)
	if err != nil {
		return err
	}
	var pretty json.RawMessage
	if err := json.Unmarshal(result, &pretty); err == nil {
		out, _ := json.MarshalIndent(pretty, "", "  ")
		fmt.Println(string(out))
	} else {
		fmt.Println(string(result))
	}
	return nil
}

func swarmCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "swarm",
		Short: "P2P swarm commands",
	}

	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show swarm status",
		RunE: func(cmd *cobra.Command, args []string) error {
			return swarmCall("status", nil)
		},
	}

	startCmd := &cobra.Command{
		Use:   "start",
		Short: "Start the swarm node",
		RunE: func(cmd *cobra.Command, args []string) error {
			port, _ := cmd.Flags().GetInt("port")
			payload := map[string]interface{}{}
			if port > 0 {
				payload["port"] = port
			}
			return swarmCall("start", payload)
		},
	}
	startCmd.Flags().Int("port", 0, "Listen port (default from config)")

	stopCmd := &cobra.Command{
		Use:   "stop",
		Short: "Stop the swarm node",
		RunE: func(cmd *cobra.Command, args []string) error {
			return swarmCall("stop", nil)
		},
	}

	peersCmd := &cobra.Command{
		Use:   "peers",
		Short: "List connected peers",
		RunE: func(cmd *cobra.Command, args []string) error {
			return swarmCall("peers.list", nil)
		},
	}

	configGetCmd := &cobra.Command{
		Use:   "config-get",
		Short: "Get swarm configuration",
		RunE: func(cmd *cobra.Command, args []string) error {
			return swarmCall("config.get", nil)
		},
	}

	configSetCmd := &cobra.Command{
		Use:   "config-set",
		Short: "Set swarm configuration",
		RunE: func(cmd *cobra.Command, args []string) error {
			port, _ := cmd.Flags().GetString("port")
			role, _ := cmd.Flags().GetString("role")
			enabled, _ := cmd.Flags().GetString("enabled")
			payload := map[string]string{}
			if port != "" {
				payload["port"] = port
			}
			if role != "" {
				payload["role"] = role
			}
			if enabled != "" {
				payload["enabled"] = enabled
			}
			return swarmCall("config.set", payload)
		},
	}
	configSetCmd.Flags().String("port", "", "Listen port")
	configSetCmd.Flags().String("role", "", "Node role (desktop, server, mobile)")
	configSetCmd.Flags().String("enabled", "", "Enable P2P (true/false)")

	volunteerStartCmd := &cobra.Command{
		Use:   "volunteer-start",
		Short: "Start volunteering as upload relay",
		RunE: func(cmd *cobra.Command, args []string) error {
			return swarmCall("volunteer.start", nil)
		},
	}

	volunteerStopCmd := &cobra.Command{
		Use:   "volunteer-stop",
		Short: "Stop volunteering",
		RunE: func(cmd *cobra.Command, args []string) error {
			return swarmCall("volunteer.stop", nil)
		},
	}

	statsLocalCmd := &cobra.Command{
		Use:   "stats-local",
		Short: "Show local node statistics",
		RunE: func(cmd *cobra.Command, args []string) error {
			return swarmCall("stats.local", nil)
		},
	}

	statsCommunityCmd := &cobra.Command{
		Use:   "stats-community",
		Short: "Show community leaderboard (peer-attested)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return swarmCall("stats.community", nil)
		},
	}

	connectCmd := &cobra.Command{
		Use:   "connect <multiaddr>",
		Short: "Connect to a peer by multiaddr",
		Long:  "Connect to another swarm node (e.g. the Flutter app).\nExample: testbench swarm connect /ip4/192.168.1.5/tcp/4001/p2p/12D3KooW...",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return swarmCall("peers.connect", map[string]string{"multiaddr": args[0]})
		},
	}

	seedersCmd := &cobra.Command{
		Use:   "seeders <sha256>",
		Short: "Find seeders for a file hash",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return swarmCall("seeders.find", map[string]string{"sha256": args[0]})
		},
	}

	uploadRequestCmd := &cobra.Command{
		Use:   "upload-request",
		Short: "Request a volunteer to accept an upload",
		RunE: func(cmd *cobra.Command, args []string) error {
			sha256, _ := cmd.Flags().GetString("sha256")
			size, _ := cmd.Flags().GetInt64("size")
			mime, _ := cmd.Flags().GetString("mime")
			return swarmCall("upload.request", map[string]interface{}{
				"sha256":   sha256,
				"fileSize": size,
				"mimeType": mime,
			})
		},
	}
	uploadRequestCmd.Flags().String("sha256", "", "File SHA256 hash (required)")
	uploadRequestCmd.Flags().Int64("size", 0, "File size in bytes")
	uploadRequestCmd.Flags().String("mime", "", "MIME type")
	uploadRequestCmd.MarkFlagRequired("sha256")

	uploadStatusCmd := &cobra.Command{
		Use:   "upload-status <upload-id>",
		Short: "Check upload status",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return swarmCall("upload.status", map[string]string{"uploadId": args[0]})
		},
	}

	uploadsListCmd := &cobra.Command{
		Use:   "uploads",
		Short: "List all uploads",
		RunE: func(cmd *cobra.Command, args []string) error {
			return swarmCall("uploads.list", nil)
		},
	}

	storeCmd := &cobra.Command{
		Use:   "store <filepath>",
		Short: "Store a local file into the blockstore for seeding",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := initEngine(); err != nil {
				return err
			}
			data, err := os.ReadFile(args[0])
			if err != nil {
				return fmt.Errorf("failed to read file: %w", err)
			}
			payload := map[string]interface{}{
				"filePath": args[0],
				"size":     len(data),
			}
			fmt.Printf("Storing %s (%d bytes)...\n", args[0], len(data))
			return swarmCall("store", payload)
		},
	}

	cmd.AddCommand(
		statusCmd, startCmd, stopCmd, peersCmd, connectCmd,
		configGetCmd, configSetCmd,
		volunteerStartCmd, volunteerStopCmd,
		statsLocalCmd, statsCommunityCmd,
		seedersCmd,
		uploadRequestCmd, uploadStatusCmd, uploadsListCmd,
		storeCmd,
	)
	return cmd
}
