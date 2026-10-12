package service

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"gorm.io/gorm"
)

// Editorial reuse is a local heuristic, not an AI judgement. Always compare
// with the last extraction, so many small saves cannot hide a large rewrite.
func isEditorialStoryEdit(baseline, current, archiveJSON string) bool {
	normalize := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) || unicode.IsPunct(r) {
				return -1
			}
			return r
		}, s)
	}
	old, next := normalize(baseline), normalize(current)
	if old == "" || next == "" {
		return false
	}
	if old == next {
		return true
	}
	a, b := []rune(old), []rune(next)
	if len(a) < 100 {
		return false
	}
	limit := min(30, max(3, len(a)/100))
	if !storyEditDistanceWithin(a, b, limit) {
		return false
	}
	// Basic plot changes stay on the synchronization path, even if only one
	// character changed. This deliberately does not attempt semantic parsing.
	for _, term := range []string{"不", "没", "未", "无", "死", "杀", "知道", "得知", "发现", "交给", "夺走", "拿走", "失去", "得到", "拥有", "归还", "背叛", "复活", "受伤", "离开", "答应", "拒绝", "同意"} {
		if strings.Count(old, term) != strings.Count(next, term) {
			return false
		}
	}
	numbers := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsNumber(r) || strings.ContainsRune("零〇一二三四五六七八九十百千万亿两", r) {
				return r
			}
			return -1
		}, s)
	}
	if numbers(old) != numbers(next) {
		return false
	}
	var archive struct {
		Protagonist struct {
			Name string `json:"name"`
		} `json:"protagonist"`
		Characters map[string]json.RawMessage `json:"characters"`
		Facts      []struct {
			Entity   string   `json:"entity"`
			Aliases  []string `json:"aliases"`
			Evidence string   `json:"evidence"`
		} `json:"facts"`
	}
	if json.Unmarshal([]byte(archiveJSON), &archive) != nil {
		return false
	}
	names := []string{archive.Protagonist.Name}
	for name := range archive.Characters {
		names = append(names, name)
	}
	for _, fact := range archive.Facts {
		names = append(names, fact.Entity)
		names = append(names, fact.Aliases...)
		// An inherited fact may come from another chapter; only protect evidence
		// actually present in this extraction's prose.
		quote := normalize(fact.Evidence)
		if quote != "" && strings.Contains(old, quote) && !strings.Contains(next, quote) {
			return false
		}
	}
	for _, name := range names {
		if name != "" && strings.Count(old, name) != strings.Count(next, name) {
			return false
		}
	}
	return true
}

// Banded Levenshtein distance handles multiple typos far apart without a
// quadratic full-chapter diff. At most 30 edits are relevant to reuse.
func storyEditDistanceWithin(a, b []rune, limit int) bool {
	if len(a) == 0 || len(b) == 0 {
		return max(len(a), len(b)) <= limit
	}
	if absStoryInt(len(a)-len(b)) > limit {
		return false
	}
	prev, row := make([]int, len(b)+1), make([]int, len(b)+1)
	for j := range prev {
		prev[j] = min(j, limit+1)
	}
	for i := 1; i <= len(a); i++ {
		left, right := max(1, i-limit), min(len(b), i+limit)
		row[0] = min(i, limit+1)
		if left > 1 {
			row[left-1] = limit + 1
		}
		best := limit + 1
		for j := left; j <= right; j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			row[j] = min(prev[j]+1, row[j-1]+1, prev[j-1]+cost)
			best = min(best, row[j])
		}
		if right < len(b) {
			row[right+1] = limit + 1
		}
		if best > limit {
			return false
		}
		prev, row = row, prev
	}
	return prev[len(b)] <= limit
}

func absStoryInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Called under the novel lock before invalidation. Keep the original archive
// and extraction hash as provenance; accepted_hash records the edited version.
func reuseEditorialStoryMemory(tx *gorm.DB, novelID int64, number int, previous, current string) (bool, error) {
	var job ChapterMemoryJob
	if err := tx.Where("novel_id = ? AND chapter_number = ?", novelID, number).Take(&job).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	accepted := job.AcceptedHash
	if accepted == "" {
		accepted = job.SourceHash
	}
	if job.State != "ready" || accepted != ContentHash(previous) {
		return false, nil
	}
	var archive StoryMemoryArchive
	if err := tx.Where("novel_id = ? AND chapter_number = ? AND source_hash = ?", novelID, number, job.SourceHash).Take(&archive).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	baseline := job.SourceContent
	if baseline == "" {
		baseline = previous
	}
	if !isEditorialStoryEdit(baseline, current, archive.StateJSON) {
		return false, nil
	}
	return true, tx.Model(&job).Updates(map[string]any{"accepted_hash": ContentHash(current), "source_content": baseline, "updated_at": time.Now()}).Error
}
