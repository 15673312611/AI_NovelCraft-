package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"novel-backend-go/internal/service"
	"novel-backend-go/internal/store"
)

type NarrativeLedger struct {
	Facts            []StoryFact                `json:"facts,omitempty"`
	Protagonist      ProtagonistLedger          `json:"protagonist"`
	Characters       map[string]CharacterLedger `json:"characters"`
	Crises           []CrisisLedger             `json:"crises"`
	VolumeAnchors    []string                   `json:"volumeAnchors,omitempty"`    // 本卷不可逆核心定局大事实（整卷不淘汰）
	RecentMilestones []string                   `json:"recentMilestones,omitempty"` // 近期章节落地事实（滚动保留3-5条）
	Milestones       []string                   `json:"milestones,omitempty"`       // 兼容旧字段
	SeedBank         []SeedLedger               `json:"seedBank,omitempty"`
}

type ProtagonistLedger struct {
	Name           string   `json:"name"`
	PublicIdentity string   `json:"publicIdentity"`
	RevealedSkills []string `json:"revealedSkills"`
	HiddenCards    []string `json:"hiddenCards"`
}

type CharacterLedger struct {
	RoleType            string `json:"roleType,omitempty"` // "CORE" (核心骨架/免死), "ACTIVE" (主线涉案), "PASSING" (临时过客)
	Status              string `json:"status,omitempty"`   // "ACTIVE" (在场活跃), "DORMANT" (场外休眠/闭关/远征), "EXITED" (战死/退隐)
	Location            string `json:"location,omitempty"` // 场外具体去向（如“镇守北境战场”、“在后山闭关”）
	Attitude            string `json:"attitude"`
	KnownTruth          string `json:"knownTruth"`
	LastAppearedChapter int    `json:"lastAppearedChapter"`
}

type CrisisLedger struct {
	ID                string `json:"id"`
	Description       string `json:"description"`
	IntroducedChapter int    `json:"introducedChapter"`
	Urgency           string `json:"urgency"`
}

type SeedLedger struct {
	ID             string `json:"id"`
	Clue           string `json:"clue"`
	PlantedChapter int    `json:"plantedChapter"`
	Status         string `json:"status"` // "PENDING", "ACTIVATED", "RESOLVED"
}

func truncateRunesFromTail(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[len(runes)-limit:])
}

func extractJSONPayload(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "{}"
	}
	if strings.HasPrefix(raw, "```") {
		lines := strings.Split(raw, "\n")
		if len(lines) >= 2 {
			if strings.HasPrefix(lines[0], "```") {
				lines = lines[1:]
			}
			if len(lines) > 0 && strings.HasPrefix(lines[len(lines)-1], "```") {
				lines = lines[:len(lines)-1]
			}
			raw = strings.TrimSpace(strings.Join(lines, "\n"))
		}
	}
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start >= 0 && end > start {
		return raw[start : end+1]
	}
	return raw
}

func loadNarrativeLedgerRow(db *gorm.DB, schema *store.SchemaInspector, novelID int64, chapterNumber int) (*NarrativeLedger, int) {
	if db == nil || schema == nil || !schema.TableExists("chapter_narrative_states") || novelID <= 0 {
		return nil, 0
	}
	row := map[string]any{}
	err := db.Raw(`
		SELECT chapter_number, state_json
		FROM chapter_narrative_states
		WHERE novel_id = ? AND chapter_number < ?
		ORDER BY chapter_number DESC
		LIMIT 1
	`, novelID, chapterNumber).Scan(&row).Error
	if err != nil || len(row) == 0 {
		return nil, 0
	}
	actualChapter := pickCompatInt(row["chapter_number"], 0)
	rawJSON := firstPayloadText(row, "state_json", "stateJson")
	if strings.TrimSpace(rawJSON) == "" {
		return nil, actualChapter
	}
	var ledger NarrativeLedger
	if err := json.Unmarshal([]byte(rawJSON), &ledger); err != nil {
		log.Printf("failed to parse narrative ledger JSON for novel %d chapter %d: %v", novelID, actualChapter, err)
		return nil, actualChapter
	}
	if ledger.Characters == nil {
		ledger.Characters = make(map[string]CharacterLedger)
	}
	return &ledger, actualChapter
}

func createInitialNarrativeLedger(db *gorm.DB, schema *store.SchemaInspector, novelID int64) *NarrativeLedger {
	ledger := &NarrativeLedger{
		Protagonist: ProtagonistLedger{
			Name:           "主角",
			PublicIdentity: "未公开/普通身份",
			RevealedSkills: []string{},
			HiddenCards:    []string{},
		},
		Characters: make(map[string]CharacterLedger),
		Crises:     make([]CrisisLedger, 0),
		Milestones: make([]string, 0),
		SeedBank:   make([]SeedLedger, 0),
	}
	if db == nil || schema == nil || novelID <= 0 {
		return ledger
	}

	// Try to locate protagonist from characters or profile tables
	charRows := make([]map[string]any, 0)
	if schema.TableExists("characters") {
		_ = db.Raw(`
			SELECT name, role, identity
			FROM characters
			WHERE novel_id = ?
			ORDER BY CASE WHEN role IN ('PROTAGONIST', '主角', '男主', '女主') THEN 0 ELSE 1 END, id ASC
			LIMIT 10
		`, novelID).Scan(&charRows).Error
	}
	if len(charRows) == 0 && schema.TableExists("novel_character_archives") {
		_ = db.Raw(`
			SELECT character_name AS name, 'PROTAGONIST' AS role, COALESCE(summary, description) AS identity
			FROM novel_character_archives
			WHERE novel_id = ? AND is_active = 1
			ORDER BY id ASC
			LIMIT 10
		`, novelID).Scan(&charRows).Error
	}

	for _, row := range charRows {
		name := strings.TrimSpace(firstPayloadText(row, "name", "character_name"))
		role := strings.ToUpper(strings.TrimSpace(firstPayloadText(row, "role", "role_type")))
		identity := strings.TrimSpace(firstPayloadText(row, "identity", "summary", "description"))
		if name == "" {
			continue
		}
		if role == "PROTAGONIST" || role == "主角" || role == "男主" || role == "女主" || ledger.Protagonist.Name == "主角" {
			ledger.Protagonist.Name = name
			if identity != "" {
				ledger.Protagonist.PublicIdentity = identity
			}
		} else {
			ledger.Characters[name] = CharacterLedger{
				Attitude:            "初次登场/正常往来",
				KnownTruth:          "仅了解表面身份，不知晓主角真实底牌",
				LastAppearedChapter: 0,
			}
		}
	}
	return ledger
}

func (h *CompatHandler) getNarrativeLedger(novelID int64, chapterNumber int) *NarrativeLedger {
	if h == nil || h.services == nil {
		return createInitialNarrativeLedger(nil, nil, novelID)
	}
	if h.services.Schema.TableExists("chapter_memory_jobs") {
		status, err := h.services.StoryMemoryStatus(novelID, chapterNumber)
		if err != nil {
			return createInitialNarrativeLedger(h.services.DB, h.services.Schema, novelID)
		}
		chapterNumber = status.ValidThrough + 1
	}
	if ledger, _ := loadNarrativeLedgerRow(h.services.DB, h.services.Schema, novelID, chapterNumber); ledger != nil {
		return ledger
	}
	return createInitialNarrativeLedger(h.services.DB, h.services.Schema, novelID)
}

func (h *CompatHandler) renderNarrativeLedgerForProse(novelID int64, chapterNumber int, currentOutline string, previousChapterContent string) string {
	ledger := h.getNarrativeLedger(novelID, chapterNumber)
	if ledger == nil {
		return ""
	}

	var b strings.Builder
	b.WriteString("【前情核心账本】\n")

	// 1. Protagonist
	b.WriteString("• 主角战力与身份线：\n")
	b.WriteString(fmt.Sprintf("  - 主角姓名：%s\n", ledger.Protagonist.Name))
	if identity := strings.TrimSpace(ledger.Protagonist.PublicIdentity); identity != "" {
		b.WriteString(fmt.Sprintf("  - 公开身份：%s\n", identity))
	}
	if len(ledger.Protagonist.RevealedSkills) > 0 {
		b.WriteString(fmt.Sprintf("  - 已暴露能力：%s\n", strings.Join(ledger.Protagonist.RevealedSkills, "、")))
	} else {
		b.WriteString("  - 已暴露能力：暂无对外展现过人的超常能力\n")
	}
	if len(ledger.Protagonist.HiddenCards) > 0 {
		b.WriteString(fmt.Sprintf("  - 未暴露底牌：%s（注意：外界并不知情，切勿通过外界视角提前剧透）\n", strings.Join(ledger.Protagonist.HiddenCards, "、")))
	}

	// 2. Matched Characters in Current Outline
	matchedChars := make([]string, 0)
	if len(ledger.Characters) > 0 {
		type charEntry struct {
			name string
			char CharacterLedger
		}
		entries := make([]charEntry, 0, len(ledger.Characters))
		for name, char := range ledger.Characters {
			entries = append(entries, charEntry{name: name, char: char})
		}
		// Sort by most recently appeared
		sort.SliceStable(entries, func(i, j int) bool {
			if entries[i].char.LastAppearedChapter == entries[j].char.LastAppearedChapter {
				return entries[i].name < entries[j].name
			}
			return entries[i].char.LastAppearedChapter > entries[j].char.LastAppearedChapter
		})

		for _, entry := range entries {
			if strings.TrimSpace(currentOutline) != "" && outlineMatchesCharacterName(currentOutline, entry.name) {
				matchedChars = append(matchedChars, fmt.Sprintf("  - %s：态度【%s】；知情度【%s】", entry.name, entry.char.Attitude, entry.char.KnownTruth))
			}
		}

		// Fallback: if no characters explicitly matched the outline, take up to 2 most recent active characters (excluding dormant)
		if len(matchedChars) == 0 {
			for _, entry := range entries {
				if entry.char.LastAppearedChapter >= chapterNumber-2 && entry.char.Status != "DORMANT" && !strings.Contains(entry.char.Attitude, "战死") && !strings.Contains(entry.char.Attitude, "阵亡") && !strings.Contains(entry.char.Attitude, "牺牲") {
					matchedChars = append(matchedChars, fmt.Sprintf("  - %s：态度【%s】；知情度【%s】", entry.name, entry.char.Attitude, entry.char.KnownTruth))
					if len(matchedChars) >= 2 {
						break
					}
				}
			}
		}
	}

	if len(matchedChars) > 0 {
		b.WriteString("\n• 本章登场角色认知状态（严格按本章登场人物筛选）：\n")
		b.WriteString(strings.Join(matchedChars, "\n"))
		b.WriteString("\n")
	}

	// 3. Crises (at most 3)
	crises := ledger.Crises
	if len(crises) > 3 {
		crises = crises[:3]
	}
	if len(crises) > 0 {
		b.WriteString("\n• 悬而未决危机（当前压迫感）：\n")
		for _, crisis := range crises {
			urgency := crisis.Urgency
			if urgency == "" {
				urgency = "HIGH"
			}
			b.WriteString(fmt.Sprintf("  - [%s] %s\n", urgency, crisis.Description))
		}
	}

	// 4. Facts & Milestones
	if len(ledger.VolumeAnchors) > 0 {
		b.WriteString("\n• 本卷不可逆核心大事实基石（切勿重复反转）：\n")
		for _, anchor := range ledger.VolumeAnchors {
			b.WriteString(fmt.Sprintf("  - %s\n", anchor))
		}
	}
	recentMilestones := ledger.RecentMilestones
	if len(recentMilestones) == 0 {
		recentMilestones = ledger.Milestones
	}
	if len(recentMilestones) > 4 {
		recentMilestones = recentMilestones[len(recentMilestones)-4:]
	}
	if len(recentMilestones) > 0 {
		b.WriteString("\n• 近期阶段落地事实（微观局势铺垫）：\n")
		for _, milestone := range recentMilestones {
			b.WriteString(fmt.Sprintf("  - %s\n", milestone))
		}
	}

	// 5. Previous chapter tail (350~400 characters)
	if tail := strings.TrimSpace(truncateRunesFromTail(previousChapterContent, 380)); tail != "" {
		b.WriteString("\n• 上一章落脚现场（无缝接龙镜头）：\n")
		b.WriteString(tail)
		b.WriteString("\n")
	}

	return strings.TrimSpace(b.String())
}

func (h *CompatHandler) rollNarrativeLedgerForChapter(ctx context.Context, userID, novelID int64, chapterNumber int, title, content, selectedModel string) error {
	if novelID <= 0 || chapterNumber <= 0 {
		return fmt.Errorf("invalid novelID %d or chapterNumber %d", novelID, chapterNumber)
	}

	attempt, claimErr := h.services.ClaimStoryMemoryIfNeeded(novelID, chapterNumber, content)
	if err := claimErr; err != nil {
		return err
	}
	if attempt == 0 {
		return nil
	}
	committed := false
	failure := fmt.Errorf("记忆同步未完成")
	defer func() {
		if !committed {
			if err := h.services.FailStoryMemory(novelID, chapterNumber, service.ContentHash(content), attempt, failure); err != nil {
				log.Printf("record memory failure: %v", err)
			}
		}
	}()
	prevLedger := h.getNarrativeLedger(novelID, chapterNumber)
	previousArchive := h.lastStoryArchive(novelID, chapterNumber)
	for name, char := range previousArchive.Characters {
		if strings.Contains(content, name) {
			prevLedger.Characters[name] = char
		}
	}
	for _, fact := range previousArchive.Facts {
		matched := strings.Contains(content, fact.Entity)
		for _, alias := range fact.Aliases {
			if alias != "" && strings.Contains(content, alias) {
				matched = true
			}
		}
		if matched {
			prevLedger.Facts = append(prevLedger.Facts, fact)
		}
	}
	// All seeds remain available during state extraction, including resolved ones.
	prevLedger.SeedBank = previousArchive.SeedBank
	prevJSONBytes, _ := json.MarshalIndent(prevLedger, "", "  ")
	prevJSON := string(prevJSONBytes)

	truncatedContent := content // Process the complete saved chapter, including its ending.
	prompt := h.buildNarrativeLedgerRollPrompt(prevJSON, chapterNumber, title, truncatedContent)
	prompt += "\n\n另外请输出 facts 数组，只提取本章新增或改变的重要事实，每项包含 entity（人物/物品/地点/技能名称）、aliases（别名数组）、kind（如知情度/持有者/生死/能力限制）、value（本章结束时的值）、evidence（必须逐字摘录本章原句）、certainty（explicit/claim/inferred）、removed（本章明确取消时为true）。角色说法用claim，推测用inferred，未来计划不可作为已发生事实。没有变化返回空数组。"
	if err := checkStoryMemoryPromptSize(prompt); err != nil {
		failure = err
		return failure
	}

	extractionModel := h.baseModelIDForExtraction(selectedModel)
	result, err := h.services.AI.Call(ctx, userID, prompt, extractionModel, nil, nil, "narrative_ledger_roll")

	if err != nil {
		failure = err
		return failure
	}
	newLedger, decodeErr := decodeStoryLedger(result.Content)
	if decodeErr != nil {
		failure = decodeErr
		return failure
	}

	for i := range newLedger.Facts {
		newLedger.Facts[i].SourceChapter = chapterNumber
		newLedger.Facts[i].SourceHash = service.ContentHash(content)
	}
	archive := mergeStoryArchive(previousArchive, newLedger, content)
	archiveJSONBytes, marshalErr := json.Marshal(archive)
	if marshalErr != nil {
		failure = marshalErr
		return failure
	}

	// Enforce hard programmatic guardrails
	if newLedger.Protagonist.Name == "" {
		newLedger.Protagonist = prevLedger.Protagonist
	}
	if len(newLedger.Crises) > 3 {
		newLedger.Crises = newLedger.Crises[:3]
	}

	// 1. Facts & Milestones Guardrails:
	// Inherit VolumeAnchors if AI didn't return any; VolumeAnchors are NEVER evicted in the volume!
	if len(newLedger.VolumeAnchors) == 0 && len(prevLedger.VolumeAnchors) > 0 {
		newLedger.VolumeAnchors = prevLedger.VolumeAnchors
	}
	if len(newLedger.VolumeAnchors) > 6 {
		newLedger.VolumeAnchors = newLedger.VolumeAnchors[:6]
	}
	if len(newLedger.RecentMilestones) > 4 {
		newLedger.RecentMilestones = newLedger.RecentMilestones[len(newLedger.RecentMilestones)-4:]
	}

	// Unify Milestones array for backward compatibility
	unifiedMilestones := make([]string, 0, len(newLedger.VolumeAnchors)+len(newLedger.RecentMilestones)+len(newLedger.Milestones))
	seenM := make(map[string]bool)
	for _, a := range newLedger.VolumeAnchors {
		if !seenM[a] && strings.TrimSpace(a) != "" {
			unifiedMilestones = append(unifiedMilestones, a)
			seenM[a] = true
		}
	}
	for _, m := range newLedger.RecentMilestones {
		if !seenM[m] && strings.TrimSpace(m) != "" {
			unifiedMilestones = append(unifiedMilestones, m)
			seenM[m] = true
		}
	}
	if len(unifiedMilestones) == 0 {
		for _, m := range newLedger.Milestones {
			if !seenM[m] && strings.TrimSpace(m) != "" {
				unifiedMilestones = append(unifiedMilestones, m)
				seenM[m] = true
			}
		}
	}
	newLedger.Milestones = unifiedMilestones

	// 2. Character Immunity & Lifecycle Guardrails:
	// Collect names of characters bound to Crises or SeedBank (IMMUNITY from pruning)
	bondedCharacters := make(map[string]bool)
	for _, c := range newLedger.Crises {
		for name := range newLedger.Characters {
			if strings.Contains(c.Description, name) {
				bondedCharacters[name] = true
			}
		}
	}
	for _, s := range newLedger.SeedBank {
		for name := range newLedger.Characters {
			if strings.Contains(s.Clue, name) {
				bondedCharacters[name] = true
			}
		}
	}
	// Inherit CORE roleType from prevLedger if prev was marked CORE
	for name, prevChar := range prevLedger.Characters {
		if prevChar.RoleType == "CORE" {
			if char, ok := newLedger.Characters[name]; ok {
				char.RoleType = "CORE"
				newLedger.Characters[name] = char
			} else {
				// If a CORE character wasn't mentioned in this chapter, preserve them in DORMANT!
				prevChar.Status = "DORMANT"
				if prevChar.Location == "" {
					prevChar.Location = "场外待命/暂时脱离主线视线"
				}
				newLedger.Characters[name] = prevChar
			}
		}
	}

	for name, char := range newLedger.Characters {
		if char.RoleType == "" {
			char.RoleType = "ACTIVE"
		}
		if char.Status == "" {
			char.Status = "ACTIVE"
		}

		isDead := strings.Contains(char.Attitude, "战死") || strings.Contains(char.Attitude, "阵亡") || strings.Contains(char.Attitude, "牺牲") || strings.Contains(char.KnownTruth, "战死") || strings.Contains(char.KnownTruth, "阵亡") || strings.Contains(char.KnownTruth, "牺牲")
		if isDead {
			char.Status = "EXITED"
			if char.LastAppearedChapter > 0 && char.LastAppearedChapter < chapterNumber-4 {
				delete(newLedger.Characters, name)
				continue
			}
			newLedger.Characters[name] = char
			continue
		}

		// CORE characters: NEVER deleted! If absent for >6 chapters, put in DORMANT (场外休眠)
		if char.RoleType == "CORE" {
			if char.LastAppearedChapter > 0 && char.LastAppearedChapter < chapterNumber-6 {
				char.Status = "DORMANT"
				if char.Location == "" {
					char.Location = "暂时脱离主线视线/场外待命"
				}
			} else {
				char.Status = "ACTIVE"
			}
			newLedger.Characters[name] = char
			continue
		}

		// Immunity: bound to Crises or SeedBank
		if bondedCharacters[name] {
			newLedger.Characters[name] = char
			continue
		}

		// Passing / minor characters:
		// If haven't appeared for 8+ chapters, prune from active ledger
		if (char.RoleType == "PASSING" || char.RoleType == "ACTIVE") && char.LastAppearedChapter > 0 && char.LastAppearedChapter < chapterNumber-8 {
			delete(newLedger.Characters, name)
			continue
		}
		newLedger.Characters[name] = char
	}

	// Keep only the short snapshot in the prompt-facing ledger; the complete
	// archive retains pruned entities, facts and resolved clues with a revision.
	newLedger.Facts = nil
	stateJSONBytes, marshalErr := json.Marshal(newLedger)
	if marshalErr != nil {
		failure = marshalErr
		return failure
	}
	volumeRow := h.agenticCurrentVolumeRow(novelID, chapterNumber)
	volumeID := pickCompatInt64(firstNonNil(volumeRow, "id", "volume_id", "volumeId"), 0)
	failure = h.services.CommitStoryMemory(novelID, chapterNumber, content, string(stateJSONBytes), string(archiveJSONBytes), service.MemorySummary(newLedger.Milestones, chapterNumber, title), volumeID, attempt)
	if failure != nil {
		return failure
	}
	committed = true
	return nil
}

// This bounds input characters, not provider-specific token counts. Do not
// silently truncate prose or facts merely to fit a model request.
func checkStoryMemoryPromptSize(prompt string) error {
	if len([]rune(prompt)) > 64000 {
		return fmt.Errorf("本章正文与历史记忆合计超过 64000 字符，本次未调用模型；请拆分长章节或整理过长的记忆后重试")
	}
	return nil
}

func (h *CompatHandler) buildNarrativeLedgerRollPrompt(prevJSON string, chapterNumber int, title, content string) string {
	if template := managedPromptContent(h.services, "narrative.ledger.roll.v1"); template != "" {
		return renderPromptTemplate(template, map[string]any{
			"previous_ledger_json": prevJSON,
			"chapter_number":       chapterNumber,
			"chapter_title":        title,
			"chapter_content":      content,
		})
	}
	return fmt.Sprintf(`你是一个长篇网络小说「状态演化与叙事记账架构师」。
你的任务是：根据【上一章账本 JSON】与【本章正文】，进行精确的事实增量审计，输出【更新后的本章账本 JSON】。

## 核心铁律
1. **绝对禁止脑补未来**：只记录本章已经发生写成的事实，严禁推测后续。
2. **容量熔断控制**：
   - crises（未决危机）最多保留 3 条，已化解的立即删除，总数超过 3 条淘汰最不紧急的。
   - milestones（定局大事实）最多保留 5 条，每章至多新增 1 条大转折；超过 5 条自动淘汰最老的一条。
3. **角色字典动态增量管理**：
   - characters 必须是一个键值对字典（Key 是角色名，如 "李正"）。
   - 【新登场角色】：若本章正文中有新的具名配角出场，自动作为新 Key 加入 characters 字典，记录其态度、知情度与本章章节号。
   - 【已有登场角色】：用本章最新认知覆盖；本章未出场的角色，原样完整保留，严禁丢失。
   - 【战死/退场角色】：在 attitude 和 knownTruth 中明确注明（如“已壮烈牺牲/已重伤退隐”）。
4. **只返回纯 JSON**：严禁开场白、解释说明或 markdown 代码块标记。

## 数据结构格式
{
  "protagonist": {
    "name": "主角姓名",
    "publicIdentity": "外界当前已知的表面身份与定位",
    "revealedSkills": ["外界已亲眼见识过的能力/表现"],
    "hiddenCards": ["尚未暴露给外界的真实底牌、系统或实力"]
  },
  "characters": {
    "角色姓名": {
      "attitude": "当前对主角的态度与心理",
      "knownTruth": "当前对主角底细的具体知情度（核心！写清到底知不知道主角底牌，还是只当普通人）",
      "lastAppearedChapter": %d
    }
  },
  "crises": [
    {
      "id": "简短危机标识符",
      "description": "尚未解决的具体危机/悬念/倒计时",
      "introducedChapter": 1,
      "urgency": "HIGH / MEDIUM / LOW"
    }
  ],
  "milestones": [
    "第N章：一句话定局事实（仅记录产生永久影响的重大转折，普通日常不新增）"
  ],
  "seedBank": [
    {
      "id": "seed_xxx",
      "clue": "本章无意间埋下的微小线索或伏笔物品/奇异现象",
      "plantedChapter": %d,
      "status": "PENDING"
    }
  ]
}

【上一章账本状态】：
%s

【本章章节信息】：
章节号：第 %d 章
章节标题：%s

【本章正文内容】：
%s

请直接返回更新后的纯 JSON 数据：`, chapterNumber, chapterNumber, prevJSON, chapterNumber, title, content)
}

// renderNarrativeLedgerForOutline renders continuity snapshot for 5~10 chapter outline generation in volume.go
func renderNarrativeLedgerForOutline(db *gorm.DB, schema *store.SchemaInspector, novelID int64, batchStartGlobal int) string {
	ledger, actualChapter := loadNarrativeLedgerRow(db, schema, novelID, batchStartGlobal)
	if ledger == nil {
		return ""
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("这是截至第 %d 章的叙事账本快照，记录了最新发生的确切事实：\n", actualChapter))

	// Protagonist
	b.WriteString(fmt.Sprintf("• 主角（%s）：公开身份【%s】\n", ledger.Protagonist.Name, ledger.Protagonist.PublicIdentity))
	if len(ledger.Protagonist.RevealedSkills) > 0 {
		b.WriteString(fmt.Sprintf("  - 已暴露手段：%s\n", strings.Join(ledger.Protagonist.RevealedSkills, "、")))
	}
	if len(ledger.Protagonist.HiddenCards) > 0 {
		b.WriteString(fmt.Sprintf("  - 未暴露底牌：%s（规划细纲时切勿让配角无端知晓）\n", strings.Join(ledger.Protagonist.HiddenCards, "、")))
	}

	// Active & Dormant Characters
	if len(ledger.Characters) > 0 {
		type charEntry struct {
			name string
			char CharacterLedger
		}
		activeEntries := make([]charEntry, 0, len(ledger.Characters))
		dormantEntries := make([]charEntry, 0, len(ledger.Characters))
		for name, char := range ledger.Characters {
			if char.Status == "DORMANT" || (char.RoleType == "CORE" && char.LastAppearedChapter < batchStartGlobal-6) {
				dormantEntries = append(dormantEntries, charEntry{name: name, char: char})
			} else if char.Status != "EXITED" {
				activeEntries = append(activeEntries, charEntry{name: name, char: char})
			}
		}
		sort.SliceStable(activeEntries, func(i, j int) bool {
			return activeEntries[i].char.LastAppearedChapter > activeEntries[j].char.LastAppearedChapter
		})

		if len(activeEntries) > 0 {
			b.WriteString("• 关键在场角色当前知情度与动态：\n")
			for _, entry := range activeEntries {
				if entry.char.LastAppearedChapter >= batchStartGlobal-8 || entry.char.RoleType == "CORE" {
					b.WriteString(fmt.Sprintf("  - %s：态度【%s】；知情度【%s】（最后出场：第%d章）\n", entry.name, entry.char.Attitude, entry.char.KnownTruth, entry.char.LastAppearedChapter))
				}
			}
		}

		if len(dormantEntries) > 0 {
			b.WriteString("• 场外可调度核心人物（暂不在场，规划本批细纲时可作为外力援军、通信或变数调度）：\n")
			for _, entry := range dormantEntries {
				loc := entry.char.Location
				if loc == "" {
					loc = "场外待命/暂时脱离主线视线"
				}
				b.WriteString(fmt.Sprintf("  - %s（核心人物）：位置【%s】；态度【%s】；知情度【%s】\n", entry.name, loc, entry.char.Attitude, entry.char.KnownTruth))
			}
		}
	}

	// Crises
	if len(ledger.Crises) > 0 {
		b.WriteString("• 悬而未决危机（本次批次细纲需重点解决或推进）：\n")
		for _, crisis := range ledger.Crises {
			b.WriteString(fmt.Sprintf("  - [%s] %s\n", crisis.Urgency, crisis.Description))
		}
	}

	// Facts & Milestones
	if len(ledger.VolumeAnchors) > 0 {
		b.WriteString("• 本卷不可逆核心大事实基石（整卷不破之势）：\n")
		for _, anchor := range ledger.VolumeAnchors {
			b.WriteString(fmt.Sprintf("  - %s\n", anchor))
		}
	}
	if len(ledger.RecentMilestones) > 0 {
		b.WriteString("• 近期阶段落地事实（微观走势）：\n")
		for _, milestone := range ledger.RecentMilestones {
			b.WriteString(fmt.Sprintf("  - %s\n", milestone))
		}
	} else if len(ledger.Milestones) > 0 {
		b.WriteString("• 近期既成事实（定局不可颠覆）：\n")
		for _, milestone := range ledger.Milestones {
			b.WriteString(fmt.Sprintf("  - %s\n", milestone))
		}
	}

	// Seed Bank
	if len(ledger.SeedBank) > 0 {
		b.WriteString("• 草蛇灰线·伏笔种子库（规划细纲时可伺机引动回收或发酵）：\n")
		for _, seed := range ledger.SeedBank {
			if seed.Status == "PENDING" || seed.Status == "ACTIVATED" {
				b.WriteString(fmt.Sprintf("  - [第%d章埋下] %s（状态：%s）\n", seed.PlantedChapter, seed.Clue, seed.Status))
			}
		}
	}

	return strings.TrimSpace(b.String())
}

// GetNarrativeLedger returns narrative ledger snapshot list and details for a chapter
func (h *CompatHandler) GetNarrativeLedger(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	if !h.services.Schema.TableExists("chapter_narrative_states") {
		c.JSON(http.StatusOK, gin.H{
			"status":         "success",
			"chapters":       []any{},
			"currentChapter": 0,
			"ledger":         nil,
		})
		return
	}

	type chapterItem struct {
		ChapterNumber int       `json:"chapterNumber"`
		Title         string    `json:"title"`
		UpdatedAt     time.Time `json:"updatedAt"`
	}
	var chapterRows []struct {
		ChapterNumber int       `json:"chapter_number"`
		UpdatedAt     time.Time `json:"updated_at"`
	}
	_ = h.services.DB.Raw(`
		SELECT chapter_number, updated_at
		FROM chapter_narrative_states
		WHERE novel_id = ?
		ORDER BY chapter_number ASC
	`, novelID).Scan(&chapterRows).Error

	titleMap := map[int]string{}
	if h.services.Schema.TableExists("chapters") {
		var titles []struct {
			ChapterNumber int    `json:"chapter_number"`
			Title         string `json:"title"`
		}
		_ = h.services.DB.Raw(`
			SELECT chapter_number, title
			FROM chapters
			WHERE novel_id = ?
		`, novelID).Scan(&titles).Error
		for _, t := range titles {
			titleMap[t.ChapterNumber] = t.Title
		}
	}

	chapters := make([]chapterItem, 0, len(chapterRows))
	for _, row := range chapterRows {
		t := titleMap[row.ChapterNumber]
		if t == "" {
			t = fmt.Sprintf("第%d章", row.ChapterNumber)
		}
		chapters = append(chapters, chapterItem{
			ChapterNumber: row.ChapterNumber,
			Title:         t,
			UpdatedAt:     row.UpdatedAt,
		})
	}

	targetChapter := 0
	if reqCh := c.Query("chapterNumber"); strings.TrimSpace(reqCh) != "" {
		targetChapter, _ = strconv.Atoi(reqCh)
	}
	if targetChapter <= 0 && len(chapterRows) > 0 {
		targetChapter = chapterRows[len(chapterRows)-1].ChapterNumber
	}

	var stateJSON string
	if targetChapter > 0 {
		_ = h.services.DB.Raw(`
			SELECT state_json
			FROM chapter_narrative_states
			WHERE novel_id = ? AND chapter_number = ?
			LIMIT 1
		`, novelID, targetChapter).Scan(&stateJSON).Error
	}

	var ledger *NarrativeLedger
	if strings.TrimSpace(stateJSON) != "" {
		var l NarrativeLedger
		if err := json.Unmarshal([]byte(stateJSON), &l); err == nil {
			ledger = &l
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":         "success",
		"chapters":       chapters,
		"currentChapter": targetChapter,
		"ledger":         ledger,
	})
}

// SaveNarrativeLedger saves manual adjustments to a chapter narrative ledger
func (h *CompatHandler) SaveNarrativeLedger(c *gin.Context) {
	novelID := paramInt64(c, "novelId")
	if !requireNovelOwner(c, h.services, novelID) {
		return
	}
	var payload struct {
		ChapterNumber int              `json:"chapterNumber"`
		Ledger        *NarrativeLedger `json:"ledger"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil || payload.ChapterNumber <= 0 || payload.Ledger == nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "message": "参数错误：缺少合法 chapterNumber 或 ledger 数据"})
		return
	}

	if !h.services.Schema.TableExists("chapter_narrative_states") {
		c.JSON(http.StatusOK, gin.H{"status": "error", "message": "chapter_narrative_states 表不存在"})
		return
	}

	stateJSONBytes, err := json.MarshalIndent(payload.Ledger, "", "  ")
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"status": "error", "message": "序列化账本 JSON 失败: " + err.Error()})
		return
	}
	stateJSON := string(stateJSONBytes)

	volumeRow := h.agenticCurrentVolumeRow(novelID, payload.ChapterNumber)
	volumeID := pickCompatInt64(firstNonNil(volumeRow, "id", "volume_id", "volumeId"), 0)

	previous := h.lastStoryArchive(novelID, payload.ChapterNumber+1)
	archive := mergeStoryArchive(previous, *payload.Ledger, "")
	// Author supplied current character states win over old extracted facts.
	for i, fact := range archive.Facts {
		if char, ok := payload.Ledger.Characters[fact.Entity]; ok && fact.Kind == "知情度" {
			archive.Facts[i].Value = char.KnownTruth
			archive.Facts[i].Certainty = "author_override"
			archive.Facts[i].Evidence = "作者修正"
		}
	}
	archiveBytes, _ := json.Marshal(archive)
	if err := h.services.SaveStoryMemoryOverride(novelID, payload.ChapterNumber, stateJSON, string(archiveBytes), volumeID); err != nil {
		c.JSON(http.StatusConflict, gin.H{"status": "error", "message": "保存账本失败：" + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "叙事状态账本保存成功",
		"data": gin.H{
			"chapterNumber": payload.ChapterNumber,
			"ledger":        payload.Ledger,
		},
	})
}
