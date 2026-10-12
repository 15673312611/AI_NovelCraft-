package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func main() {
	secret := []byte("7YHwdieBtohB030wlGUDU3MuRy6tzbEVM-CoFyCuY1GHOt3ZMQJ75s_goESzEb3n")
	claims := jwt.MapClaims{
		"sub": "admin",
		"uid": int64(1),
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(24 * time.Hour).Unix(),
	}
	tokenObj := jwt.NewWithClaims(jwt.SigningMethodHS512, claims)
	token, err := tokenObj.SignedString(secret)
	if err != nil {
		log.Fatalf("sign token failed: %v", err)
	}

	req, _ := http.NewRequest("GET", "http://127.0.0.1:8080/api/ai-generator", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result map[string]any
	if err := json.Unmarshal(body, &result); err != nil {
		log.Fatalf("unmarshal error: %v, raw: %s", err, string(body))
	}

	data, _ := result["data"].([]any)
	fmt.Printf("HTTP GET /api/ai-generator returned %d items, status code: %d:\n\n", len(data), resp.StatusCode)
	for _, item := range data {
		m := item.(map[string]any)
		id := m["id"]
		name := m["name"]
		desc := m["description"]
		prompt, _ := m["prompt"].(string)
		runeLen := len([]rune(prompt))
		preview := ""
		if len(prompt) > 80 {
			preview = string([]rune(prompt)[:30]) + "..."
		}
		fmt.Printf("[%v] %-14s | 字数: %4d | 描述: %s | 预览: %s\n", id, name, runeLen, desc, preview)
	}
}
