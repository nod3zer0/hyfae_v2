package main

import (
	"database/sql"
	"fmt"
	"sync"

	_ "github.com/mattn/go-sqlite3"
)

func main() {
	pool, err := sql.Open("sqlite3", "file:/tmp/fkcheck.db?_busy_timeout=5000")
	if err != nil {
		panic(err)
	}
	defer pool.Close()
	pool.Exec("DROP TABLE IF EXISTS child")
	pool.Exec("DROP TABLE IF EXISTS parent")
	if _, err := pool.Exec(`PRAGMA foreign_keys=ON;
CREATE TABLE parent(id INTEGER PRIMARY KEY);
CREATE TABLE child(id INTEGER PRIMARY KEY, parent_id INTEGER REFERENCES parent(id) ON DELETE CASCADE);
`); err != nil {
		panic(err)
	}
	pool.Exec("INSERT INTO parent(id) VALUES (1)")
	pool.Exec("INSERT INTO child(id, parent_id) VALUES (1,1)")

	// Force many concurrent connections to bypass idle-conn reuse.
	pool.SetMaxOpenConns(20)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			var v int
			pool.QueryRow("PRAGMA foreign_keys").Scan(&v)
			if v == 0 {
				fmt.Println("conn saw foreign_keys=OFF")
			}
		}(i)
	}
	wg.Wait()

	pool.Exec("DELETE FROM parent WHERE id=1")
	var cnt int
	pool.QueryRow("SELECT COUNT(*) FROM child").Scan(&cnt)
	fmt.Println("child rows remaining after parent delete:", cnt)
}
