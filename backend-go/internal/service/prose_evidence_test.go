package service

import (
	"strings"
	"testing"
)

func TestSavedProseEvidenceKeepsExactSavedQuote(t *testing.T) {
	content := "苏棠说：‘我不知道。’\r\n　她收起信。"
	for _, quote := range []string{content, " 苏棠说：‘我不知道。’她收起信。 ", "苏棠说：‘我不知道。’\n她收起信。"} {
		actual, ok := SavedProseEvidence(content, quote)
		if !ok || actual != content || !strings.Contains(content, actual) {
			t.Fatalf("did not return the real saved quote: %q, %v", actual, ok)
		}
	}
	for _, quote := range []string{"", " \n　", "苏棠说：‘我知道。’", "苏棠说：我不知道。", "苏棠说……她收起信。", "她把信藏好了。"} {
		if actual, ok := SavedProseEvidence(content, quote); ok {
			t.Fatalf("changed words/punctuation/negation accepted: %q => %q", quote, actual)
		}
	}
}

func TestSavedProseEvidenceNormalizesEquivalentPunctuationWidth(t *testing.T) {
	prose := "她把左手缓缓收进袖子里，指尖按住了左腕那道月牙胎记。\n子时刚过，外市西角的破柴房里传出一阵轻微的木栓拨动声。赵四和王二猫着腰钻出柴房，左右张望两眼，见门口守夜的老兵正抱着长矛靠在柱子上打鼾，两人对视一眼，蹑手蹑脚顺着木栅栏阴影朝外市最偏僻的隔离棚摸去。雪地里脚印浅浅，很快消失在隔离棚后方的堆料场。"
	cases := []struct {
		quote string
		want  string
	}{
		{
			quote: "她把左手缓缓收进袖子里,指尖按住了左腕那道月牙胎记。",
			want:  "她把左手缓缓收进袖子里，指尖按住了左腕那道月牙胎记。",
		},
		{
			quote: "子时刚过,外市西角的破柴房里传出一阵轻微的木栓拨动声。赵四和王二猫着腰钻出柴房,左右张望两眼,见门口守夜的老兵正抱着长矛靠在柱子上打鼾,两人对视一眼,蹑手蹑脚顺着木栅栏阴影朝外市最偏僻的隔离棚摸去。雪地里脚印浅浅,很快消失在隔离棚后方的堆料场。",
			want:  "子时刚过，外市西角的破柴房里传出一阵轻微的木栓拨动声。赵四和王二猫着腰钻出柴房，左右张望两眼，见门口守夜的老兵正抱着长矛靠在柱子上打鼾，两人对视一眼，蹑手蹑脚顺着木栅栏阴影朝外市最偏僻的隔离棚摸去。雪地里脚印浅浅，很快消失在隔离棚后方的堆料场。",
		},
	}
	for _, tc := range cases {
		actual, ok := SavedProseEvidence(prose, tc.quote)
		if !ok || actual != tc.want || !strings.Contains(prose, actual) {
			t.Fatalf("quote = %q => actual = %q (ok=%v), want %q", tc.quote, actual, ok, tc.want)
		}
	}
	// Different punctuation mark (! vs 。) must still be rejected.
	if _, ok := SavedProseEvidence("他不知道。", "他不知道!"); ok {
		t.Fatal("different punctuation mark accepted")
	}
}
