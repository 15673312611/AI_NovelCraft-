package service

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestBuildMIMEMessageWrapsHTMLBody(t *testing.T) {
	html := strings.Repeat("中文验证码内容 <strong>123456</strong>", 100)
	message := buildMIMEMessage("sender@example.com", "小说系统", "receiver@example.com", "登录验证码", html)
	for _, line := range strings.Split(message, "\r\n") {
		if len([]byte(line)) > 998 {
			t.Fatalf("MIME line is %d bytes, exceeds SMTP limit", len([]byte(line)))
		}
	}

	marker := "Content-Transfer-Encoding: base64\r\n\r\n"
	index := strings.Index(message, marker)
	if index < 0 {
		t.Fatal("missing base64 transfer encoding header")
	}
	encoded := strings.ReplaceAll(message[index+len(marker):], "\r\n", "")
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode MIME body: %v", err)
	}
	if string(decoded) != html {
		t.Fatal("decoded MIME body does not match original HTML")
	}
}
