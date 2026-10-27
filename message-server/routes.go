package main

import (
	"net/http"
	"os"

	"github.com/kaleb-white/letthemknow/message-server/handlers"
	"github.com/kaleb-white/letthemknow/message-server/middleware"
	"github.com/kaleb-white/letthemknow/message-server/models"
)

var getenv func(string) string = os.Getenv

func AddRoutes(
	mux *http.ServeMux,
	config *models.Config,
) {
	baseChain := middleware.Chain{middleware.DebugLogRequest}

	/* ----- Must have int id slug ----- */
	hasIdSlug := func(h http.Handler) http.Handler {return middleware.HasSlugs(h, []string{"id"})}
	hasId := append(baseChain, hasIdSlug)

	
	/* ----- Contacts ----- */
	// Read

	mux.Handle("GET /api/v1/contacts/{id}",
		hasId.FinishWith(
			handlers.HandleReadContact(
				config.ContactStore, 
				getenv,
			),
		),
	)

	// Write
	mux.Handle("POST /api/v1/contacts",
		baseChain.FinishWith(
			handlers.HandleWriteContact(
				config.ContactStore,
				getenv,
			),
		),
	)

	// Update
	mux.Handle("POST /api/v1/contacts/{id}",
		hasId.FinishWith(
			handlers.HandleWriteContactById(
				config.ContactStore, 
				getenv,
			),
		),
	)

 	// Delete	
	mux.Handle("DELETE /api/v1/contacts/{id}",
 		hasId.FinishWith(
			handlers.HandleDeleteContact(
				config.ContactStore, 
				getenv,
			),
		),
 	)

	/* ----- ContactDetails ----- */
	// Read
	mux.Handle("GET /api/v1/contactDetails/{id}",
		hasId.FinishWith(
			handlers.HandleReadContactDetail(
				config.ContactDetailStore, 
				getenv,
			),
		),
	)

	/* ----- ContactLists ----- */
	// Read
	mux.Handle("GET /api/v1/contactLists/{id}",
		hasId.FinishWith(
			handlers.HandleReadContactList(
				config.ContactListStore, 
				getenv,
			),
		),
	)

	// Write
	mux.Handle("POST /api/v1/contactLists",
		baseChain.FinishWith(
			handlers.HandleWriteContactList(
				config.ContactListStore,
				getenv,
			),
		),
	)

	// Update
	mux.Handle("POST /api/v1/contactLists/{id}",
		hasId.FinishWith(
			handlers.HandleWriteContactListById(
				config.ContactListStore, 
				getenv,
			),
		),
	)

	// Delete	
	mux.Handle("DELETE /api/v1/contactLists/{id}",
		hasId.FinishWith(
			handlers.HandleDeleteContactList(
				config.ContactListStore, 
				getenv,
			),
		),
	)

	// Add contacts
	mux.Handle("POST /api/v1/contactLists/{id}/addContacts",
		hasId.FinishWith(
			handlers.HandleAddContactsToContactList(
				config.ContactListStore, 
				config.ContactStore,
				getenv,
			),
		),
	)

	// Remove contacts
	mux.Handle("DELETE /api/v1/contactLists/{id}/removeContacts",
		hasId.FinishWith(
			handlers.HandleRemoveContactsFromContactList(
				config.ContactListStore, 
				getenv,
			),
		),
	)

	// 404
	mux.Handle("/*", baseChain.FinishWith(
		http.NotFoundHandler(),
	))
}
