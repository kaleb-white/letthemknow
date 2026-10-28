package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"

	"github.com/kaleb-white/letthemknow/message-server/log"
	"github.com/kaleb-white/letthemknow/message-server/models"
	"github.com/kaleb-white/letthemknow/message-server/sqlite"
)

const SOURCE = "main"

// Centralized dependency injection and initialization
func initialize(ctx context.Context) (*models.Config, error) {
	c := models.Config{}
	
	contactStore := sqlite.ContactStore{}
	log.Log(SOURCE, "Initializing contact store...", log.DEBUG)
	err := contactStore.Init(ctx)
	if err != nil {
		return &c, err
	}
	c.ContactStore = contactStore

	contactListStore := sqlite.ContactListStore{}
	log.Log(SOURCE, "Initializing contact list store...", log.DEBUG)
	err = contactListStore.Init(ctx)
	if err != nil {
		return &c, err
	}
	c.ContactListStore = contactListStore

	contactDetailStore := sqlite.ContactDetailStore{}
	c.ContactDetailStore = contactDetailStore

	return &c, nil
}

func NewServer(
    config *models.Config,
) *http.ServeMux {
	mux := http.NewServeMux()
	AddRoutes(
			mux,
			config,
	)
	return mux
}

func run(
	ctx context.Context,  
	stdout, stderr io.Writer, 
	args []string,
	getenv func(string) string,
) error {
	s := &http.ServeMux{}

	// Stop on SIGINT / SIGKILL
	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, os.Kill)
	defer cancel()

	// Register logging package with given stdout, err
	log.Configure(stdout, stderr, getenv)

	log.Log(SOURCE, "Opening db...", log.INFO)
	sqlite.OpenDB()
	defer sqlite.CloseDB()

	// Run initialization
	log.Log(SOURCE, "Running initialization...", log.INFO)
	c, err := initialize(ctx)
	if err != nil {
		return err
	}
	
	// Build server	
	log.Log(SOURCE, "Creating server...", log.INFO)
	s = NewServer(c)

	// Build uri
	url := getenv("API_URL")
	if url == "" {
		return errors.New("Could not start server, env missing API_URL")
	}
	port := getenv("API_PORT")
	if port == "" {
		return errors.New("Could not start server, env missing API_PORT")
	}
	uri := fmt.Sprintf("%s:%s", url, port)	

	// Run server
	go func() {
		log.Log(SOURCE, fmt.Sprintf("Starting api on %s...", uri), log.INFO)
		err = http.ListenAndServe(uri, s)
		cancel()
	}()

	// Exit on interrupt
	<-ctx.Done()
	return err
}


func main() {
	ctx := context.Background()
	err := run(
		ctx,
		os.Stdout,
		os.Stdin,
		os.Args,
		os.Getenv,
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(1)
	}
}
