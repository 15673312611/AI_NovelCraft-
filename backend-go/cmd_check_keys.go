//go:build ignore

// Standalone diagnostic script; exclude it from normal server builds.
package main

import (
	"fmt"
	"log"
	"novel-backend-go/internal/config"
	"novel-backend-go/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	services, err := service.NewServices(cfg)
	if err != nil {
		log.Fatal(err)
	}

	keys := []string{
		"volume.chapter_outline.next_batch.json.v2",
		"editing.trace_removal.system",
		"editing.manuscript_review.system",
	}

	for _, k := range keys {
		var row struct {
			Id       int64
			Category string
			Name     string
		}
		err := services.DB.Table("prompt_templates").Select("id, category, name").Where("prompt_key = ?", k).Scan(&row).Error
		fmt.Printf("Key: %s -> ID: %d, Category: %q, Name: %q, err: %v\n", k, row.Id, row.Category, row.Name, err)
	}
}
