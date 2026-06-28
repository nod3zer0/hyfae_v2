package scenarios

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/actions"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/engine"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/users"
)

type SetupConfig struct {
	Database string `yaml:"database"`
}

type UserSpec struct {
	ID        string             `yaml:"id"`
	Nickname  string             `yaml:"nickname"`
	Archetype users.UserArchetype `yaml:"archetype"`
}

type RelationshipSpec struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
	Type string `yaml:"type"`
}

type Step struct {
	Name   string                 `yaml:"name"`
	User   string                 `yaml:"user"`
	Action string                 `yaml:"action"`
	Params map[string]interface{} `yaml:"params"`
	SaveAs string                 `yaml:"save_as"`
}

type Assertion struct {
	Description string                 `yaml:"description"`
	Query       string                 `yaml:"query"`
	Expected    interface{}            `yaml:"expected"`
	Validate    map[string]interface{} `yaml:"validate"`
}

type Scenario struct {
	Name          string             `yaml:"name"`
	Description   string             `yaml:"description"`
	Setup         SetupConfig        `yaml:"setup"`
	Users         []UserSpec         `yaml:"users"`
	Relationships []RelationshipSpec `yaml:"relationships"`
	Steps         []Step             `yaml:"steps"`
	Assertions    []Assertion        `yaml:"assertions"`
}

type StepResult struct {
	Result actions.ActionResult
	User   *users.TestUser
}

type ScenarioResult struct {
	Users       map[string]*users.TestUser
	StepResults map[string]StepResult
}

type Engine struct {
	eng        *engine.Engine
	userMgr    *users.Manager
	actionExec *actions.Executor
}

func NewEngine(eng *engine.Engine, userMgr *users.Manager, actionExec *actions.Executor) *Engine {
	return &Engine{
		eng:        eng,
		userMgr:    userMgr,
		actionExec: actionExec,
	}
}

// LoadScenario loads a scenario from a YAML file
func (e *Engine) LoadScenario(path string) (*Scenario, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read scenario file: %w", err)
	}

	var scenario Scenario
	if err := yaml.Unmarshal(data, &scenario); err != nil {
		return nil, fmt.Errorf("failed to parse scenario YAML: %w", err)
	}

	return &scenario, nil
}

// ExecuteScenario runs a scenario and returns the results
func (e *Engine) ExecuteScenario(ctx context.Context, scenario *Scenario) (*ScenarioResult, error) {
	result := &ScenarioResult{
		Users:       make(map[string]*users.TestUser),
		StepResults: make(map[string]StepResult),
	}

	// Create users
	fmt.Printf("Creating %d users...\n", len(scenario.Users))
	for _, userSpec := range scenario.Users {
		user, err := e.userMgr.CreateUser(userSpec.Nickname, userSpec.Archetype)
		if err != nil {
			return result, fmt.Errorf("failed to create user %s: %w", userSpec.Nickname, err)
		}
		result.Users[userSpec.ID] = user
		fmt.Printf("  ✓ Created %s (%s)\n", userSpec.Nickname, userSpec.Archetype)
	}

	// Establish relationships
	fmt.Printf("Establishing %d relationships...\n", len(scenario.Relationships))
	for _, rel := range scenario.Relationships {
		fromUser := result.Users[rel.From]
		toUser := result.Users[rel.To]

		if fromUser == nil || toUser == nil {
			return result, fmt.Errorf("invalid relationship: user not found")
		}

		action := actions.NewAddFriendAction(e.actionExec, toUser.Npub)
		_, err := e.actionExec.Execute(ctx, fromUser, action)
		if err != nil {
			return result, fmt.Errorf("failed to add friend: %w", err)
		}
		fmt.Printf("  ✓ %s → %s (%s)\n", fromUser.Nickname, toUser.Nickname, rel.Type)
	}

	// Execute steps
	fmt.Printf("Executing %d steps...\n", len(scenario.Steps))
	for i, step := range scenario.Steps {
		fmt.Printf("  [%d/%d] %s\n", i+1, len(scenario.Steps), step.Name)

		user := result.Users[step.User]
		if user == nil {
			return result, fmt.Errorf("step %d: user %s not found", i+1, step.User)
		}

		// Substitute variables in params
		params := e.substituteVars(step.Params, result)

		// Create action based on type
		var action actions.Action
		var err error

		switch step.Action {
		case "post":
			content := params["content"].(string)
			tags := []string{}
			if t, ok := params["tags"].([]interface{}); ok {
				for _, tag := range t {
					tags = append(tags, tag.(string))
				}
			}
			action = actions.NewPostAction(e.actionExec, content, tags)

		case "reply":
			postID := params["post_id"].(string)
			content := params["content"].(string)
			action = actions.NewReplyAction(e.actionExec, postID, content)

		case "like":
			postID := params["post_id"].(string)
			reaction := "+"
			if r, ok := params["reaction"].(string); ok {
				reaction = r
			}
			action = actions.NewLikeAction(e.actionExec, postID, reaction)

		case "trust_evaluate":
			subjectPub := params["subject"].(string)
			tag := params["tag"].(string)
			weight := params["weight"].(float64)
			source := "manual"
			if s, ok := params["source"].(string); ok {
				source = s
			}
			note := ""
			if n, ok := params["note"].(string); ok {
				note = n
			}
			action = actions.NewTrustEvaluateAction(e.actionExec, subjectPub, tag, weight, source, note)

		default:
			return result, fmt.Errorf("unknown action type: %s", step.Action)
		}

		actionResult, err := e.actionExec.Execute(ctx, user, action)
		if err != nil {
			return result, fmt.Errorf("step %d failed: %w", i+1, err)
		}

		if step.SaveAs != "" {
			result.StepResults[step.SaveAs] = StepResult{
				Result: actionResult,
				User:   user,
			}
		}
	}

	fmt.Println("✓ Scenario execution completed")
	return result, nil
}

// substituteVars replaces {{var}} placeholders in params
func (e *Engine) substituteVars(params map[string]interface{}, result *ScenarioResult) map[string]interface{} {
	substituted := make(map[string]interface{})

	for key, value := range params {
		if strVal, ok := value.(string); ok {
			substituted[key] = e.substituteString(strVal, result)
		} else {
			substituted[key] = value
		}
	}

	return substituted
}

// substituteString replaces {{...}} patterns in a string
func (e *Engine) substituteString(s string, result *ScenarioResult) string {
	re := regexp.MustCompile(`\{\{([^}]+)\}\}`)

	return re.ReplaceAllStringFunc(s, func(match string) string {
		// Extract variable name
		varName := match[2 : len(match)-2] // Remove {{ and }}

		// Handle users.x.pubkey or users.x.npub
		if strings.HasPrefix(varName, "users.") {
			parts := strings.Split(varName, ".")
			if len(parts) >= 2 {
				userID := parts[1]
				if user, ok := result.Users[userID]; ok {
					if len(parts) == 3 {
						switch parts[2] {
						case "pubkey", "npub":
							// Return npub (bech32) format for friend/trust actions
							return user.Npub
						case "hex":
							// Return raw hex if specifically requested
							return user.NostrPub
						}
					}
				}
			}
		}

		// Handle steps.x.result.eventId
		if strings.HasPrefix(varName, "steps.") {
			parts := strings.Split(varName, ".")
			if len(parts) >= 2 {
				stepName := parts[1]
				if stepResult, ok := result.StepResults[stepName]; ok {
					if len(parts) == 4 && parts[2] == "result" && parts[3] == "eventId" {
						return stepResult.Result.EventID
					}
				}
			}
		}

		return match // Return original if not found
	})
}

// ValidateAssertions checks scenario assertions
func (e *Engine) ValidateAssertions(scenario *Scenario, result *ScenarioResult) error {
	if len(scenario.Assertions) == 0 {
		return nil
	}

	fmt.Printf("Validating %d assertions...\n", len(scenario.Assertions))
	for i, assertion := range scenario.Assertions {
		fmt.Printf("  [%d/%d] %s\n", i+1, len(scenario.Assertions), assertion.Description)

		if assertion.Query != "" {
			// SQL query assertion
			query := e.substituteString(assertion.Query, result)

			rows, err := e.eng.DB().SQL().Query(query)
			if err != nil {
				return fmt.Errorf("assertion %d query failed: %w", i+1, err)
			}
			defer rows.Close()

			if !rows.Next() {
				return fmt.Errorf("assertion %d: no results", i+1)
			}

			var actual interface{}
			if err := rows.Scan(&actual); err != nil {
				return fmt.Errorf("assertion %d scan failed: %w", i+1, err)
			}

			// Compare with expected
			if fmt.Sprintf("%v", actual) != fmt.Sprintf("%v", assertion.Expected) {
				return fmt.Errorf("assertion %d failed: expected %v, got %v", i+1, assertion.Expected, actual)
			}
		}

		fmt.Printf("    ✓ Passed\n")
	}

	fmt.Println("✓ All assertions passed")
	return nil
}
