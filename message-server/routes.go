package main

import (
	"net/http"
	"os"

	"github.com/kaleb-white/letthemknow/message-server/constants"
	"github.com/kaleb-white/letthemknow/message-server/handlers"
	"github.com/kaleb-white/letthemknow/message-server/middleware"
)

var getenv func(string) string = os.Getenv

func AddRoutes(
	mux *http.ServeMux,
	config *Config,
) {
	/* ---- Dependency Injection ---- */
	// Middleware - auth
	requiresToken := func(h http.Handler) http.Handler { return middleware.RequiresToken(h, config.Oauth2Gateway) }
	requiresUser := func(h http.Handler) http.Handler { return middleware.IsUser(h, config.Oauth2Service, config.Oauth2Gateway, os.Getenv) }
	requiresSpecificUser := func(h http.Handler) http.Handler { return middleware.IsSluggedUser(h, constants.ROUTE_USER_ID_SLUG, config.Oauth2Service, config.Oauth2Gateway, os.Getenv) }

	// Middleware - other
	hasIdSlug := func(h http.Handler) http.Handler { return middleware.HasSlugs(h, []string{constants.ROUTE_OBJECT_ID_SLUG}) }

	// Handlers - auth
	handleCallback := handlers.HandleCallback(config.Oauth2Service, getenv)
	handleLogin := handlers.HandleLogin(config.Oauth2Gateway)
	handleLogout := handlers.HandleLogout(os.Getenv, config.Oauth2Gateway)
	handleRefresh := handlers.HandleRefresh(config.Oauth2Gateway, os.Getenv)
	
	// Handlers - contacts
	handleReadContact := handlers.HandleReadContact(config.ContactStore, os.Getenv)		
	handleWriteContact := handlers.HandleWriteContact(config.ContactStore, os.Getenv)
	handleWriteContactById := handlers.HandleWriteContactById(config.ContactStore, os.Getenv)
	handleDeleteContact := handlers.HandleDeleteContact(config.ContactStore, os.Getenv)

	// Handlers - contact details
	handleReadContactDetail := handlers.HandleReadContactDetail(config.ContactDetailStore, os.Getenv)

	// Handlers - contact lists
	handleReadContactList := handlers.HandleReadContactList(config.ContactListStore, os.Getenv)		
	handleWriteContactList := handlers.HandleWriteContactList(config.ContactListStore, os.Getenv)
	handleWriteContactListById := handlers.HandleWriteContactListById(config.ContactListStore, os.Getenv)
	handleDeleteContactList := handlers.HandleDeleteContactList(config.ContactListStore, os.Getenv)
	handleAddContactToList := handlers.HandleAddContactsToContactList(config.ContactListStore, config.ContactStore, os.Getenv)
	handleRemoveContactFromList := handlers.HandleRemoveContactsFromContactList(config.ContactListStore, os.Getenv)

	// Default
	handle404 := handlers.Handle404()


	/* ---- Chains ---- */
	baseChain := middleware.Chain{middleware.DebugLogRequest}

	/* ---- Authenticated request ---- */
	isAuthenticatedUser := baseChain.Continue(requiresToken).Continue(requiresUser)
	isResourceOwner := baseChain.Continue(requiresToken).Continue(requiresSpecificUser)


	/* ----- ObjectId slug check ----- */
	hasId := append(baseChain, hasIdSlug)

	/* ---- Routes ---- */

	/* ---- Auth ---- */
	// Callback
	mux.Handle(constants.ROUTE_OAUTH_CALLBACK, 
		baseChain.Then(handleCallback),
	)

	// Login
	mux.Handle(constants.ROUTE_OAUTH_LOGIN, 
		baseChain.Then(handleLogin),
	)

	// Logout
	mux.Handle(constants.ROUTE_OAUTH_LOGOUT, 
		isAuthenticatedUser.Then(handleLogout),
	)

	// Refresh
	mux.Handle(constants.ROUTE_OAUTH_REFRESH_TOKEN,
		isAuthenticatedUser.Then(handleRefresh),
	)

	/* ----- Contacts ----- */
	// Read
	mux.Handle(constants.ROUTE_CONTACT_READ,
		isResourceOwner.Then(hasId.Then(handleReadContact)),
	)

	// Write
	mux.Handle(constants.ROUTE_CONTACT_WRITE,
		isResourceOwner.Then(handleWriteContact),
	)

	// Update
	mux.Handle(constants.ROUTE_CONTACT_UPDATE,
		isResourceOwner.Then(hasId.Then(handleWriteContactById)),
	)

	// Delete
	mux.Handle(constants.ROUTE_CONTACT_DELETE,
		isResourceOwner.Then(hasId.Then(handleDeleteContact)),
	)

	/* ----- ContactDetails ----- */
	// Read
	mux.Handle(constants.ROUTE_CONTACT_DETAILS_READ,
		isResourceOwner.Then(hasId.Then(handleReadContactDetail)),
	)

	/* ----- ContactLists ----- */
	// Read
	mux.Handle(constants.ROUTE_CONTACT_LIST_READ,
		isResourceOwner.Then(hasId.Then(handleReadContactList)),
	)

	// Write
	mux.Handle(constants.ROUTE_CONTACT_LIST_WRITE,
		isResourceOwner.Then(handleWriteContactList),
	)

	// Update
	mux.Handle(constants.ROUTE_CONTACT_LIST_UPDATE,
		isResourceOwner.Then(hasId.Then(handleWriteContactListById)),
	)

	// Delete
	mux.Handle(constants.ROUTE_CONTACT_LIST_DELETE,
		isResourceOwner.Then(hasId.Then(handleDeleteContactList)),
	)

	// Add contacts
	mux.Handle(constants.ROUTE_CONTACT_LIST_ADD_CONTACTS,
		isResourceOwner.Then(hasId.Then(handleAddContactToList)),
	)

	// Remove contacts
	mux.Handle(constants.ROUTE_CONTACT_LIST_REMOVE_CONTACTS,
		isResourceOwner.Then(hasId.Then(handleRemoveContactFromList)),
	)

	/* ----- Catch-all ----- */
	mux.Handle("/", baseChain.Then(handle404))
}
