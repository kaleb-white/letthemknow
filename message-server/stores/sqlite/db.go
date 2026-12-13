package sqlite

import (
	"database/sql"
	"fmt"
	"os"
	"sync"

	_ "github.com/mattn/go-sqlite3"

	"github.com/kaleb-white/letthemknow/message-server/log"
)

const SOURCE string = "db"

var dataSourceName string = os.Getenv("DATA_SOURCE_NAME")
var (
	db   *sql.DB
	once sync.Once
	err  error
)

func OpenDB() {
	once.Do(func() {
		log.Log(SOURCE, fmt.Sprintf("Opening db with DSN %s...", dataSourceName), log.DEBUG)
		db, err = sql.Open("sqlite3", dataSourceName)
		if err != nil {
			log.Log(SOURCE, fmt.Sprintf("Error while opening db: %s", err.Error()), log.ERROR)
			panic(fmt.Sprintf("Error while opening db: %s", err.Error()))
		}

		log.Log(SOURCE, "Pinging db...", log.DEBUG)
		err = db.Ping()
		if err != nil {
			log.Log(SOURCE, fmt.Sprintf("Error while pinging db: %s", err.Error()), log.ERROR)
			panic(fmt.Sprintf("Error while pinging db: %s", err.Error()))
		}
	})
}

func GetConnection() (*sql.DB, error) {
	if db == nil {
		log.Log(SOURCE, fmt.Sprintf("Failed to open db: %s", err.Error()), log.ERROR)
		return nil, err
	}

	if err != nil {
		log.Log(SOURCE, fmt.Sprintf("Error while opening db: %s", err.Error()), log.ERROR)
		return nil, err
	}

	return db, err
}

func CloseDB() error {
	// Handle connection failures gracefully
	if db == nil {
		return nil
	}

	err := db.Close()
	if err != nil {
		log.Log(SOURCE, fmt.Sprintf("Error while closing db: %s", log.ERROR))
		return err
	}
	return nil
}
