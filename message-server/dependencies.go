package main

import (
	gateways "github.com/kaleb-white/letthemknow/message-server/gateways/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/interfaces"
	"github.com/kaleb-white/letthemknow/message-server/models"
	services "github.com/kaleb-white/letthemknow/message-server/services/oauth2"
)

type Config struct {
	ContactStore       models.ContactStore
	ContactListStore   models.ContactListStore
	ContactDetailStore models.ContactDetailStore

	OIDCSessionStore interfaces.KeyValueStore[models.OIDCSession]
	Oauth2Gateway    gateways.Oauth2
	Oauth2Service		 services.Oauth2 	
}
