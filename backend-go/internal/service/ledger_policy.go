package service

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// Defaults are deployment data. Per-book overrides use the existing internal
// system_ai_config store; no author-facing setup or new settings screen.
//
//go:embed prompts/ledger_policy_defaults.json
var ledgerPolicyDefaults []byte

type LedgerBudget struct {
	MaxCharacters      int `json:"maxCharacters"`
	MaxOptionalRecords int `json:"maxOptionalRecords"`
}

type LedgerSlotRule struct {
	Prefix      string `json:"prefix"`
	MemoryType  string `json:"memoryType,omitempty"`
	Persistence string `json:"persistence,omitempty"`
}

func applyLedgerPolicyJSON(policy *LedgerPolicy, raw []byte) error {
	var overlay map[string]json.RawMessage
	if err := json.Unmarshal(raw, &overlay); err != nil {
		return err
	}
	tasks := overlay["tasks"]
	delete(overlay, "tasks")
	other, _ := json.Marshal(overlay)
	if err := json.Unmarshal(other, policy); err != nil {
		return err
	}
	if len(tasks) == 0 {
		return nil
	}
	var budgets map[string]json.RawMessage
	if err := json.Unmarshal(tasks, &budgets); err != nil {
		return err
	}
	if policy.Tasks == nil {
		policy.Tasks = map[string]LedgerBudget{}
	}
	for task, value := range budgets {
		budget := policy.Budget(task)
		if err := json.Unmarshal(value, &budget); err != nil {
			return err
		}
		policy.Tasks[task] = budget
	}
	return nil
}

type LedgerPolicy struct {
	Tasks      map[string]LedgerBudget `json:"tasks"`
	Slots      []LedgerSlotRule        `json:"slots"`
	Compaction struct {
		Enabled        bool `json:"enabled"`
		MinNewChapters int  `json:"minNewChapters"`
		TimeoutSeconds int  `json:"timeoutSeconds"`
		LeaseSeconds   int  `json:"leaseSeconds"`
	} `json:"compaction"`
}

func DefaultLedgerPolicy() LedgerPolicy {
	var policy LedgerPolicy
	_ = json.Unmarshal(ledgerPolicyDefaults, &policy)
	return policy
}

func (policy LedgerPolicy) Budget(task string) LedgerBudget {
	if budget, ok := policy.Tasks[task]; ok {
		return budget
	}
	return policy.Tasks["writing"]
}

func (s *Services) LedgerPolicy(novelID int64) (LedgerPolicy, error) {
	policy := DefaultLedgerPolicy()
	if s == nil || s.DB == nil || !s.Schema.TableExists("system_ai_config") {
		return policy, nil
	}
	for _, key := range []string{"ledger.policy.default", fmt.Sprintf("ledger.policy.novel.%d", novelID)} {
		var rows []struct{ ConfigValue string }
		if err := s.DB.Table("system_ai_config").Select("config_value").Where("config_key = ?", key).Limit(1).Scan(&rows).Error; err != nil {
			return policy, err
		}
		if len(rows) == 0 || rows[0].ConfigValue == "" {
			continue
		}
		if err := applyLedgerPolicyJSON(&policy, []byte(rows[0].ConfigValue)); err != nil {
			return policy, fmt.Errorf("invalid internal ledger policy: %w", err)
		}
	}
	return policy, validateLedgerPolicy(policy)
}

func validateLedgerPolicy(policy LedgerPolicy) error {
	for _, budget := range policy.Tasks {
		if budget.MaxCharacters < 0 || budget.MaxOptionalRecords < 0 {
			return fmt.Errorf("ledger budgets must be non-negative")
		}
	}
	if policy.Compaction.MinNewChapters < 1 || policy.Compaction.TimeoutSeconds < 1 || policy.Compaction.LeaseSeconds <= policy.Compaction.TimeoutSeconds {
		return fmt.Errorf("ledger compaction timeout must be positive and shorter than its lease")
	}
	return nil
}
