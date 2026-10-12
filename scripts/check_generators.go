package main

import (
	"database/sql"
	"fmt"
	"log"

	_ "github.com/go-sql-driver/mysql"
)

func main() {
	db, err := sql.Open("mysql", "root:root@tcp(127.0.0.1:3306)/ai_novel?charset=utf8mb4&parseTime=True&loc=Local")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT id, name, category, description, CHAR_LENGTH(prompt) FROM ai_generator ORDER BY id")
	if err != nil {
		log.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, n int
		var name, cat, desc string
		if err := rows.Scan(&id, &name, &cat, &desc, &n); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("[%d] %s (%s) - %s (prompt len: %d)\n", id, name, cat, desc, n)
	}
}
