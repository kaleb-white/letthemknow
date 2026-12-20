package constants

const API_VERSION = "v1"

/* ---- Slugs ---- */
const ROUTE_OBJECT_ID_SLUG = "objectId"
const objectId = "{" + ROUTE_OBJECT_ID_SLUG + "}"

const ROUTE_USER_ID_SLUG = "userId"
const userId = "{" + ROUTE_USER_ID_SLUG + "}"

/* ---- Auth ---- */
const authPrefix = "/api/" + API_VERSION + "/auth" 
const ROUTE_OAUTH_CALLBACK_RAW = authPrefix + "/callback"
const ROUTE_OAUTH_CALLBACK = "GET " + authPrefix + "/callback"
const ROUTE_OAUTH_LOGIN = "GET " + authPrefix + "/login"
const ROUTE_OAUTH_LOGOUT_RAW = authPrefix + "/login"
const ROUTE_OAUTH_LOGOUT = "GET " + authPrefix + "/logout"
const ROUTE_OAUTH_REFRESH_TOKEN = "GET " + authPrefix + "/refreshToken"

/* ---- Landings ---- */
const ROUTE_USER_LANDING = "/user/landing"

/* ---- Contacts ---- */
const contactPrefix = "/api/" + API_VERSION + "/" + userId + "/contacts"
const ROUTE_CONTACT_READ = "GET " + contactPrefix + "/" + objectId 
const ROUTE_CONTACT_WRITE = "POST " + contactPrefix
const ROUTE_CONTACT_UPDATE = "PUT " + contactPrefix + "/" + objectId 
const ROUTE_CONTACT_DELETE = "DELETE " + contactPrefix + "/" + objectId 

/* ---- ContactDetails ---- */
const contactDetailsPrefix = "/api/" + API_VERSION + "/" + userId + "/contactDetails"
const ROUTE_CONTACT_DETAILS_READ = "GET " + contactDetailsPrefix + "/" + objectId

/* ---- ContactLists ---- */
const contactListPrefix = "/api/" + API_VERSION + "/" + userId + "/contactLists"
const ROUTE_CONTACT_LIST_READ = "GET " + contactListPrefix + "/" + objectId 
const ROUTE_CONTACT_LIST_WRITE = "POST " + contactListPrefix
const ROUTE_CONTACT_LIST_UPDATE = "PUT " + contactListPrefix + "/" + objectId 
const ROUTE_CONTACT_LIST_DELETE = "DELETE " + contactListPrefix + "/" + objectId 
const ROUTE_CONTACT_LIST_ADD_CONTACTS = "POST " + contactListPrefix + "/" + objectId + "/addContacts"
const ROUTE_CONTACT_LIST_REMOVE_CONTACTS = "POST " + contactListPrefix + "/" + objectId + "/removeContacts"


