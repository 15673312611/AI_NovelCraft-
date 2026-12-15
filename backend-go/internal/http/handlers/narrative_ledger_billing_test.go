package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"novel-backend-go/internal/service"
)

func TestLedgerTargetIDAliasKeepsStrictIdentityChecks(t *testing.T) {
	for _, kind := range []string{"character", "fact", "crisis", "seed"} {
		t.Run(kind, func(t *testing.T) {
			raw := `{"type":"` + kind + `","scene":"PRESENT","certainty":"explicit","id":"target-id","` + kind + `":{}}`
			change, err := decodeLedgerChange(json.RawMessage(raw))
			if err != nil {
				t.Fatal(err)
			}
			ids := map[string]string{}
			switch kind {
			case "character":
				ids[kind] = change.Character.ID
			case "fact":
				ids[kind] = change.Fact.ID
			case "crisis":
				ids[kind] = change.Crisis.ID
			case "seed":
				ids[kind] = change.Seed.ID
			}
			if ids[kind] != "target-id" {
				t.Fatalf("lost target ID: %+v", change)
			}
			conflict := strings.Replace(raw, `"`+kind+`":{}`, `"`+kind+`":{"id":"other-id"}`, 1)
			if _, err := decodeLedgerChange(json.RawMessage(conflict)); err == nil {
				t.Fatal("conflicting outer and inner IDs were accepted")
			}
		})
	}
	for _, raw := range []string{
		`{"type":"milestone","id":"not-a-payload","text":"渡口交接","scene":"PRESENT","certainty":"explicit"}`,
		`{"type":"fact","id":"missing-payload","scene":"PRESENT","certainty":"explicit"}`,
		`{"type":"fact","id":"target-id","fact":{},"unexpected":true}`,
	} {
		if _, err := decodeLedgerChange(json.RawMessage(raw)); err == nil {
			t.Fatalf("invalid alias weakened the contract: %s", raw)
		}
	}
	previous := normalizeLedger(NarrativeLedger{Protagonist: ProtagonistLedger{Name: "林川"}, Facts: []StoryFact{{ID: "known-fact", Entity: "玉佩", Kind: "持有者", Value: "林川", Certainty: "explicit"}}})
	raw := `{"schemaVersion":2,"chapterSummary":"交接玉佩","changes":[{"type":"fact","id":"known-fact","scene":"PRESENT","certainty":"explicit","fact":{"value":"苏棠"}}]}`
	after, err := reduceNarrativeLedgerResult(previous, raw, 2, "渡口", "林川把玉佩交给苏棠。")
	if err != nil || after.Facts[0].ID != "known-fact" || after.Facts[0].Value != "苏棠" {
		t.Fatalf("real-world outer ID shape was not reduced: %+v %v", after, err)
	}
	if _, err := reduceNarrativeLedgerResult(previous, strings.Replace(raw, "known-fact", "unknown-fact", 1), 2, "渡口", "林川把玉佩交给苏棠。"); err == nil {
		t.Fatal("unknown target ID was accepted")
	}
}

func TestLegacyLedgerCannotInheritMissingInitialProtagonist(t *testing.T) {
	if _, err := reduceNarrativeLedgerResult(NarrativeLedger{}, `{"characters":{},"facts":[]}`, 1, "首章", "林川来到渡口。"); err == nil {
		t.Fatal("unusable initial checkpoint would cause recurring sync prompts")
	}
}

func TestLedgerSettlementFailureDoesNotRepeatModelCall(t *testing.T) {
	cause := errors.New("source revision changed")
	calls := 0
	_, err := extractValidatedNarrativeLedger(context.Background(), NarrativeLedger{}, 1, "渡口", "正文", "prompt", func(_ int, _ string) (string, error) {
		calls++
		return "", &service.AISettlementError{Err: cause}
	})
	if !errors.Is(err, cause) || calls != 1 {
		t.Fatalf("settlement failure triggered another paid request: calls=%d err=%v", calls, err)
	}
}

const ledgerBillingTestTransactions = `CREATE TABLE credit_transactions (id BIGINT AUTO_INCREMENT PRIMARY KEY, user_id BIGINT, type VARCHAR(30), amount DOUBLE, balance_before DOUBLE, balance_after DOUBLE, model_id VARCHAR(100), input_tokens INT, output_tokens INT, description TEXT, credit_source VARCHAR(30), created_at DATETIME)`

func assertLedgerBilling(t *testing.T, s *service.Services, paid bool) {
	t.Helper()
	var credit struct{ Balance, TotalConsumed float64 }
	if err := s.DB.Table("user_credits").Where("user_id=1").Take(&credit).Error; err != nil {
		t.Fatal(err)
	}
	var transactions int64
	if err := s.DB.Table("credit_transactions").Count(&transactions).Error; err != nil {
		t.Fatal(err)
	}
	if paid {
		if credit.TotalConsumed <= 0 || credit.Balance >= 10000000 || transactions != 1 {
			t.Fatalf("successful output was not charged exactly once: %+v transactions=%d", credit, transactions)
		}
	} else if credit.TotalConsumed != 0 || credit.Balance != 10000000 || transactions != 0 {
		t.Fatalf("failed sync consumed credits: %+v transactions=%d", credit, transactions)
	}
}

// Remove the base-model match so a successful call proves the route read the
// novel's saved model. The mock still captures and validates the provider call.
func useSavedLedgerModel(t *testing.T, s *service.Services) {
	t.Helper()
	if err := s.EnsureWritingExtractionSettingsSchema(); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Exec(`UPDATE ai_model SET display_name = '自选提取模型' WHERE id = 1`).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.SaveWritingExtractionModelID(1, 1); err != nil {
		t.Fatal(err)
	}
}

func TestLedgerSyncBillsOnlyValidatedCommittedAttempt(t *testing.T) {
	for _, mode := range []string{"invalid", "corrected", "valid", "stale_fact", "source_changed", "save_failed", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			s := ledgerTestServices(t)
			const prose = "林川把玉佩交给苏棠。"
			if err := s.DB.Table("chapters").Create(map[string]any{"id": 1, "novel_id": 1, "chapter_number": 1, "title": "渡口", "content": prose}).Error; err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			mockImportedMemoryAI(t, s, func(prompt string) (string, int) {
				calls++
				if !strings.Contains(prompt, "JSON 传输与短编号规则") {
					t.Error("runtime contract did not reach extraction prompt")
				}
				if mode == "source_changed" {
					if err := s.DB.Table("chapters").Where("id=1").Update("content", "林川决定留下玉佩。").Error; err != nil {
						t.Error(err)
					}
				}
				if mode == "save_failed" {
					if err := s.DB.Exec("DROP TABLE chapter_narrative_states").Error; err != nil {
						t.Error(err)
					}
				}
				if mode == "cancelled" {
					cancel()
				}
				if mode == "invalid" || mode == "corrected" && calls == 1 {
					return strings.Replace(extractionTestJSON(prose, "苏棠"), `"scene":"PRESENT"`, `"scene":"INVALID"`, 1), 200
				}
				if mode == "stale_fact" {
					return strings.Replace(extractionTestJSON(prose, "苏棠"), `"type":"fact"`, `"type":"fact","previousValue":"旧账本里没有这个值"`, 1), 200
				}
				return extractionTestJSON(prose, "苏棠"), 200
			})
			if err := s.DB.Exec(ledgerBillingTestTransactions).Error; err != nil {
				t.Fatal(err)
			}
			s.Schema.MarkTableExists("credit_transactions")
			h := &CompatHandler{services: s}
			if mode == "valid" {
				useSavedLedgerModel(t, s)
			}
			err := h.rollNarrativeLedgerForChapter(ctx, 1, 1, 1, "渡口", prose, "", false)
			paid := mode == "corrected" || mode == "valid" || mode == "stale_fact"
			wantCalls := 1
			if mode == "invalid" || mode == "corrected" {
				wantCalls = 2
			}
			if (err == nil) != paid || calls != wantCalls {
				t.Fatalf("calls=%d want=%d paid=%t err=%v", calls, wantCalls, paid, err)
			}
			assertLedgerBilling(t, s, paid)
			var job service.ChapterMemoryJob
			if err := s.DB.Where("novel_id=1 AND chapter_number=1").Take(&job).Error; err != nil {
				t.Fatal(err)
			}
			if (job.State == "ready") != paid {
				t.Fatalf("incorrect memory state after billing: %s", job.State)
			}
			var archives int64
			s.DB.Table("story_memory_archives").Count(&archives)
			if paid && archives != 1 || !paid && archives != 0 {
				t.Fatalf("partial/duplicate archive after settlement: %d", archives)
			}
			if paid {
				status, err := s.StoryMemoryStatus(1, 0)
				if err != nil || status.PendingCount != 0 {
					t.Fatalf("successful sync would reopen the memory gate: %+v %v", status, err)
				}
				if err := h.rollNarrativeLedgerForChapter(ctx, 1, 1, 1, "渡口", prose, "", false); err != nil || calls != wantCalls {
					t.Fatalf("stale sync request charged again: %d %v", calls, err)
				}
				assertLedgerBilling(t, s, true)
			}
		})
	}
}

func TestLedgerCompactionBillsOnlyValidatedCommittedOutput(t *testing.T) {
	for _, mode := range []string{"invalid", "valid", "source_changed"} {
		t.Run(mode, func(t *testing.T) {
			ledger, _ := orbitalLedgerFixture(t)
			s := ledgerTestServices(t)
			commitCompactionTestChapter(t, s, ledger, 1)
			calls := 0
			mockImportedMemoryAI(t, s, func(prompt string) (string, int) {
				calls++
				if mode == "invalid" {
					return `{"annotations":[],"groups":[]}`, 200
				}
				var input struct {
					Records []LedgerReadRecord `json:"records"`
				}
				if err := json.Unmarshal([]byte(prompt[strings.LastIndex(prompt, "\n")+1:]), &input); err != nil {
					t.Error(err)
				}
				if mode == "source_changed" {
					if err := s.DB.Table("chapters").Where("id=1").Update("content", "The saved ending changes.").Error; err != nil {
						t.Error(err)
					}
				}
				raw, _ := json.Marshal(compactionTestResponse(input.Records))
				return string(raw), 200
			})
			if err := s.DB.Exec(`INSERT INTO system_ai_config VALUES ('ledger.policy.novel.1','{"compaction":{"minNewChapters":1}}')`).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Exec(ledgerBillingTestTransactions).Error; err != nil {
				t.Fatal(err)
			}
			s.Schema.MarkTableExists("credit_transactions")
			h := &CompatHandler{services: s}
			if mode == "valid" {
				useSavedLedgerModel(t, s)
			}
			err := h.consolidateLedgerBeforeOutline(context.Background(), 1, 1, 2)
			paid := mode == "valid"
			wantCalls := 1
			if mode == "invalid" {
				wantCalls = 2 // The invalid model output gets one validation retry.
			}
			if (err == nil) != paid || calls != wantCalls {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
			assertLedgerBilling(t, s, paid)
			var row service.LedgerCompaction
			if err := s.DB.First(&row).Error; err != nil || (row.State == "ready") != paid {
				t.Fatalf("incorrect compaction state: %+v %v", row, err)
			}
		})
	}
}

func TestImportedLedgerBillsOnlyValidatedCommittedAttempt(t *testing.T) {
	for _, mode := range []string{"invalid", "corrected", "valid", "source_changed"} {
		t.Run(mode, func(t *testing.T) {
			s, chapters := importedMemoryTestServices(t, 2)
			calls := 0
			mockImportedMemoryAI(t, s, func(string) (string, int) {
				calls++
				if mode == "source_changed" {
					if err := s.DB.Table("chapters").Where("id=2").Update("content", "林川带着玉佩离开渡口。").Error; err != nil {
						t.Error(err)
					}
				}
				if mode == "invalid" || mode == "corrected" && calls == 1 {
					return `{"schemaVersion":2,"chapterSummary":"缺少变化数组"}`, 200
				}
				return importedTestResult(chapters), 200
			})
			if err := s.DB.Exec(ledgerBillingTestTransactions).Error; err != nil {
				t.Fatal(err)
			}
			s.Schema.MarkTableExists("credit_transactions")
			h := &CompatHandler{services: s}
			if mode == "valid" {
				useSavedLedgerModel(t, s)
			}
			err := h.rollImportedMemory(context.Background(), 1, 1, chapters, "", false)
			paid := mode == "valid" || mode == "corrected"
			wantCalls := 1
			if mode == "invalid" || mode == "corrected" {
				wantCalls = 2
			}
			if (err == nil) != paid || calls != wantCalls {
				t.Fatalf("calls=%d paid=%t err=%v", calls, paid, err)
			}
			assertLedgerBilling(t, s, paid)
			var archives int64
			s.DB.Table("story_memory_archives").Count(&archives)
			if paid && archives != 1 || !paid && archives != 0 {
				t.Fatalf("invalid imported checkpoint count: %d", archives)
			}
		})
	}
}

func TestChapterWritingBillingMatchesSavedProseAndLedger(t *testing.T) {
	for _, mode := range []string{"new_chapter", "replace_draft", "title_only", "source_changed", "memory_invalid"} {
		t.Run(mode, func(t *testing.T) {
			s := ledgerTestServices(t)
			if err := s.DB.Exec("ALTER TABLE novels ADD COLUMN created_by BIGINT DEFAULT 1").Error; err != nil {
				t.Fatal(err)
			}
			s.Schema.MarkColumnExists("novels", "created_by")
			const prose = "林川把玉佩交给苏棠。"
			if mode != "new_chapter" {
				if err := s.DB.Table("chapters").Create(map[string]any{"id": 1, "novel_id": 1, "chapter_number": 1, "title": "旧草稿", "content": "作者的旧草稿。"}).Error; err != nil {
					t.Fatal(err)
				}
			}
			calls := 0
			mockImportedMemoryAI(t, s, func(prompt string) (string, int) {
				calls++
				if strings.Contains(prompt, "JSON 传输与短编号规则") {
					if mode == "memory_invalid" {
						return "无效的账本格式", 200
					}
					return extractionTestJSON(prose, "苏棠"), 200
				}
				if mode == "source_changed" {
					if err := s.DB.Table("chapters").Where("id=1").Update("content", "作者生成期间的新修改。").Error; err != nil {
						t.Error(err)
					}
				}
				if mode == "title_only" {
					return "第1章 渡口", 200
				}
				return "第1章 渡口\n\n" + prose, 200
			})
			if err := s.DB.Exec(ledgerBillingTestTransactions).Error; err != nil {
				t.Fatal(err)
			}
			s.Schema.MarkTableExists("credit_transactions")
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest("POST", "/generation", nil)
			c.Set("userID", int64(1))
			h := &CompatHandler{services: s}
			h.agenticGenerateChaptersStream(c, map[string]any{"novelId": 1, "startChapter": 1, "count": 1})
			body := recorder.Body.String()
			var saved struct{ Title, Content string }
			if err := s.DB.Table("chapters").Where("novel_id=1 AND chapter_number=1").Take(&saved).Error; err != nil {
				t.Fatal(err)
			}
			var transactions int64
			s.DB.Table("credit_transactions").Count(&transactions)
			switch mode {
			case "new_chapter", "replace_draft":
				if transactions != 2 || calls != 2 || saved.Title != "渡口" || saved.Content != prose || !strings.Contains(body, "event: chapter_saved") || strings.Contains(body, "event: memory_pending") || strings.Contains(body, "event: error") {
					t.Fatalf("normal writing regressed: calls=%d transactions=%d saved=%+v events=%s", calls, transactions, saved, body)
				}
			case "memory_invalid":
				if transactions != 1 || calls != 3 || saved.Content != prose || !strings.Contains(body, "event: memory_pending") {
					t.Fatalf("failed memory charged or lost saved prose: calls=%d transactions=%d saved=%+v events=%s", calls, transactions, saved, body)
				}
			default:
				if transactions != 0 || calls != 1 || saved.Content == prose || !strings.Contains(body, "event: error") {
					t.Fatalf("unsaved writing was charged: calls=%d transactions=%d saved=%+v events=%s", calls, transactions, saved, body)
				}
				assertLedgerBilling(t, s, false)
			}
		})
	}
}
