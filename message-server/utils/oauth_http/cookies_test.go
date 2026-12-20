package oauthhttp_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"github.com/kaleb-white/letthemknow/message-server/log"
	"github.com/kaleb-white/letthemknow/message-server/models"
	oauthhttp "github.com/kaleb-white/letthemknow/message-server/utils/oauth_http"
)

func TestReadTokenReturnsNilTokenOnBlankRequest(t *testing.T) {
	r := http.Request{}
	token := oauthhttp.ReadToken(&r, "TestReadTokenReturnsZeroValueTokenOnBlankRequest")

	if token != nil {
		t.Error("Non nil token returned")
		return
	}
}

func TestReadTokenReadsToken(t *testing.T) {
	token := &models.Token{
		AccessToken: "a",
		IdToken: "b",
		RefreshExpiresIn: 1,
		ExpiresIn: 2,
		RefreshToken: "c",
		TokenType: "d",
		Scope: "e",
	}

	r := http.Request{}
	oauthhttp.WriteTokenOnRequest(&r, token, "TestReadTokenReadsToken")
	tokenAfter := oauthhttp.ReadToken(&r, "TestReadTokenReadsToken")

	if reflect.ValueOf(*token).IsZero() {
		t.Errorf("Returned token was zero value struct")
	}

	if (
		token.AccessToken != tokenAfter.AccessToken ||
		token.IdToken != tokenAfter.IdToken ||
		token.RefreshExpiresIn != tokenAfter.RefreshExpiresIn ||
		token.ExpiresIn != tokenAfter.ExpiresIn ||
		token.RefreshToken != tokenAfter.RefreshToken ||
		token.TokenType != tokenAfter.TokenType ||
		token.Scope != tokenAfter.Scope){
		log.LogStruct("token before", *token, log.ERROR)
		log.LogStruct("token after", *tokenAfter, log.ERROR)
		t.Errorf("Tokens were not equal")		
	}
}

func TestReadTokenFromResponseReadsToken(t *testing.T) {
	token := &models.Token{
		AccessToken: "a",
		IdToken: "b",
		RefreshExpiresIn: 1,
		ExpiresIn: 2,
		RefreshToken: "c",
		TokenType: "d",
		Scope: "e",
	}

	w := httptest.ResponseRecorder{}
	oauthhttp.WriteToken(&w, token, "TestReadTokenFromResponseReadsToken")
	tokenAfter := oauthhttp.ReadTokenFromResponse(&w, "TestReadTokenFromResponseReadsToken")

	if reflect.ValueOf(*token).IsZero() {
		t.Errorf("Returned token was zero value struct")
	}

	if (
		token.AccessToken != tokenAfter.AccessToken ||
		token.IdToken != tokenAfter.IdToken ||
		token.RefreshExpiresIn != tokenAfter.RefreshExpiresIn ||
		token.ExpiresIn != tokenAfter.ExpiresIn ||
		token.RefreshToken != tokenAfter.RefreshToken ||
		token.TokenType != tokenAfter.TokenType ||
		token.Scope != tokenAfter.Scope){
		b := bytes.Buffer{}
		log.Configure(&b, &b, os.Getenv)
		log.LogStruct("token before", *token, log.ERROR)
		log.LogStruct("token after", *tokenAfter, log.ERROR)
		log.Configure(os.Stdout, os.Stderr, os.Getenv)
		println(b.String())
		t.Errorf("Tokens were not equal")		
	}
}
