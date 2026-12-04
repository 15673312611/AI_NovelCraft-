package service

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

func TestCreditTransactionDescription(t *testing.T) {
	tests := []struct {
		description string
		want        string
	}{
		{"chapter_writing", "章节正文生成"},
		{" CHAPTER_WRITING ", "章节正文生成"},
		{"chapter-memory-extraction", "章节记忆提取"},
		{"volume_chapter_outlines_regeneration", "分卷章节细纲重新生成"},
		{"narrative_ledger_roll", "叙事状态账本更新"},
		{"api_ai_chat_stream", "AI创作对话"},
		{"api_ai_remove_trace_stream", "AI痕迹消除"},
		{"trace_removal_strong", "AI强力消痕"},
		{"api_ai_review_manuscript_stream", "稿件审稿"},
		{"api_ai_polish_selection", "选中文本润色"},
		{"api_ai_proofread", "文本校对"},
		{"api_ai_generate_novel_creation_field", "小说书名与简介生成"},
		{"custom_v2_ai_chat_stream", "AI创作对话"},
		{"api_novels_123_rewrite_stream", "章节重写"},
		{"api_novel_craft_42_write_chapter_stream", "章节正文生成"},
		{"api_novel_craft_42_continue_chapter_stream", "章节续写"},
		{"/api/ai/chat-stream", "AI创作对话"},
		{"章节生成：《星海》第三章", "章节生成：《星海》第三章"},
		{"AI小说封面生成: 《星海》 (x2张)", "AI小说封面生成: 《星海》 (x2张)"},
		{"兑换码兑换: 活动赠送 (ABC123)", "兑换码兑换: 活动赠送 (ABC123)"},
		{"custom_task", "custom_task"},
		{"note: chapter_writing", "note: chapter_writing"},
		{"api_ai_chat_stream_extra", "api_ai_chat_stream_extra"},
		{"  管理员备注  ", "  管理员备注  "},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := CreditTransactionDescription(tt.description); got != tt.want {
				t.Fatalf("description = %q, want %q", got, tt.want)
			}
			if got := CreditTransactionDescription(tt.want); got != tt.want {
				t.Fatalf("localizing twice changed description to %q", got)
			}
		})
	}
}

// Catch new task identifiers that would otherwise silently appear in the
// settings page as English fields. Dynamic task names are covered above.
func TestBillingLabelsCoverAITaskCallSites(t *testing.T) {
	files := token.NewFileSet()
	packages, err := parser.ParseDir(files, "../http/handlers", func(info fs.FileInfo) bool {
		return !strings.HasSuffix(info.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, pkg := range packages {
		for _, file := range pkg.Files {
			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				method, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				receiver, ok := method.X.(*ast.SelectorExpr)
				if !ok || receiver.Sel.Name != "AI" {
					return true
				}
				index := 6
				switch method.Sel.Name {
				case "Call", "Stream", "CallMessages", "StreamMessages":
				case "CallWithConfig", "StreamWithConfig", "CallMessagesWithConfig", "StreamMessagesWithConfig":
					index = 7
				default:
					return true
				}
				if len(call.Args) <= index {
					return true
				}
				literal, ok := call.Args[index].(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					return true
				}
				task, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Fatal(err)
				}
				checked++
				label := CreditTransactionDescription(task)
				if !strings.ContainsFunc(label, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
					t.Errorf("%s: task %q has no Chinese billing description", files.Position(literal.Pos()), task)
				}
				return true
			})
		}
	}
	if checked == 0 {
		t.Fatal("no AI task call sites checked")
	}
}
