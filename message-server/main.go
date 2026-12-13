package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"

	"github.com/kaleb-white/letthemknow/message-server/gateways/oauth2/keycloak"
	"github.com/kaleb-white/letthemknow/message-server/log"
	"github.com/kaleb-white/letthemknow/message-server/services/oauth2/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/stores/memory"
	"github.com/kaleb-white/letthemknow/message-server/stores/sqlite"
)

const SOURCE = "main"

// Centralized dependency injection and initialization
func initialize(ctx context.Context) (*Config, error) {
	c := Config{}

	/* ---- Auth ---- */
	oidcSessionStore := memory.OIDCSessionCache{}
	log.Log(SOURCE, "Initializing oidc session store...", log.INFO)
	err := oidcSessionStore.Init(ctx, os.Getenv)
	if err != nil {
		return nil, err
	}
	c.OIDCSessionStore = &oidcSessionStore
	log.Log(SOURCE, "Oidc session store initialized.", log.INFO)

	oauth2Gateway := keycloak.KeycloakGateway{}
	log.Log(SOURCE, "Initializing oauth2 gateway...", log.INFO)
	err = oauth2Gateway.Init(ctx, c.OIDCSessionStore, os.Getenv)
	if err != nil {
		return nil, err
	}
	c.Oauth2Gateway = &oauth2Gateway
	log.Log(SOURCE, "Oauth2 gateway initialized.", log.INFO)
	
	oauth2Service := oauth2.Oauth2Service{}
	log.Log(SOURCE, "Initializing oauth2 service...", log.INFO)
	err = oauth2Service.Init(ctx, c.OIDCSessionStore, c.Oauth2Gateway, os.Getenv)
	if err != nil {
		return nil, err
	}
	c.Oauth2Service = &oauth2Service
	log.Log(SOURCE, "Oauth2 service initialized.", log.INFO)

	/* ---- Contacts ---- */
	contactStore := sqlite.ContactStore{}
	log.Log(SOURCE, "Initializing contact store...", log.INFO)
	err = contactStore.Init(ctx)
	if err != nil {
		return nil, err
	}
	c.ContactStore = contactStore
	log.Log(SOURCE, "Contact store initialized.", log.INFO)

	contactListStore := sqlite.ContactListStore{}
	log.Log(SOURCE, "Initializing contact list store...", log.INFO)
	err = contactListStore.Init(ctx)
	if err != nil {
		return nil, err
	}
	c.ContactListStore = contactListStore
	log.Log(SOURCE, "Contact list store initialized.", log.INFO)

	contactDetailStore := sqlite.ContactDetailStore{}
	c.ContactDetailStore = contactDetailStore

	return &c, nil
}

func NewServer(
	config *Config,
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
	host := "0.0.0.0"
	if host == "" {
		return errors.New("Could not start server, env missing API_HOST")
	}
	port := getenv("API_PORT")
	if port == "" {
		return errors.New("Could not start server, env missing API_PORT")
	}
	uri := fmt.Sprintf("%s:%s", host, port)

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
