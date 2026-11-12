package service

import (
	"testing"
)

func TestLedgerPolicyTaskBudgetsAreIndependent(t *testing.T) {
	policy := DefaultLedgerPolicy()
	if err := applyLedgerPolicyJSON(&policy, []byte(`{"tasks":{"writing":{"maxCharacters":3456,"maxOptionalRecords":7}},"slots":[{"prefix":"cargo/","memoryType":"STATE"}]}`)); err != nil {
		t.Fatal(err)
	}
	if policy.Budget("writing").MaxCharacters != 3456 || policy.Budget("outline").MaxCharacters != 20000 || len(policy.Slots) != 1 || policy.Slots[0].Prefix != "cargo/" {
		t.Fatalf("bad policy overlay: %+v", policy)
	}
	if err := applyLedgerPolicyJSON(&policy, []byte(`{"tasks":{"writing":{"maxCharacters":1234}}}`)); err != nil {
		t.Fatal(err)
	}
	if policy.Budget("writing").MaxOptionalRecords != 7 || policy.Budget("writing").MaxCharacters != 1234 {
		t.Fatal("partial task override reset the other budget")
	}
}

func TestLedgerCompactionTimeoutCannotOutliveLease(t *testing.T) {
	policy := DefaultLedgerPolicy()
	if err := validateLedgerPolicy(policy); err != nil {
		t.Fatal(err)
	}
	for _, timeout := range []int{0, policy.Compaction.LeaseSeconds, policy.Compaction.LeaseSeconds + 1} {
		policy.Compaction.TimeoutSeconds = timeout
		if err := validateLedgerPolicy(policy); err == nil {
			t.Fatalf("unsafe timeout accepted: %d", timeout)
		}
	}
}
