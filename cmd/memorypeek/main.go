package main

import (
	"database/sql"
	"flag"
	"fmt"
	"os"

	_ "modernc.org/sqlite"
)

func main() {
	dbPath := flag.String("db", "data/memory.db", "SQLite DB path")
	session := flag.String("session", "", "Filter by session id")
	limit := flag.Int("limit", 20, "Row limit")
	flag.Parse()

	db, err := sql.Open("sqlite", *dbPath)
	if err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}
	defer db.Close()

	q := `SELECT id, session_id, role, substr(content,1,140), created_at FROM memory_entries`
	args := []interface{}{}
	if *session != "" {
		q += ` WHERE session_id = ?`
		args = append(args, *session)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, *limit)

	rows, err := db.Query(q, args...)
	if err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(2)
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		var sid, role, content, ts string
		if err := rows.Scan(&id, &sid, &role, &content, &ts); err != nil {
			fmt.Println("ERROR:", err)
			os.Exit(3)
		}
		fmt.Printf("%d | %s | %s | %s | %s\n", id, sid, role, ts, content)
	}
}
