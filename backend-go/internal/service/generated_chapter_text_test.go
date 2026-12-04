package service

import "testing"

func TestSplitGeneratedChapterHeading(t *testing.T) {
	for _, tc := range []struct{ input, title, body string }{
		{"第5章：自己人也敢递刀？一拳打穿你胸膛！\n\n外头的刺骨寒风。", "自己人也敢递刀？一拳打穿你胸膛！", "外头的刺骨寒风。"},
		{"  第五章 归来\r\n\r\n他回来了。", "归来", "他回来了。"},
		{"## 第5章：归来\n他回来了。", "归来", "他回来了。"},
		{"**第5章：归来**\n他回来了。", "归来", "他回来了。"},
		{"第3章 归来  “走吧！”\n他点头。", "归来", "“走吧！”\n他点头。"},
		{"第3章 归来 “走吧！”\n他点头。", "归来", "“走吧！”\n他点头。"},
		{"第5章：归来", "归来", ""},
		{"他翻开第五章，继续读书。\n下一段。", "", "他翻开第五章，继续读书。\n下一段。"},
		{"  寒风吹来。\r\n他走出门。", "", "  寒风吹来。\r\n他走出门。"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			title, body := SplitGeneratedChapterHeading(tc.input)
			if title != tc.title || body != tc.body {
				t.Fatalf("got title %q body %q; want %q, %q", title, body, tc.title, tc.body)
			}
		})
	}
}
