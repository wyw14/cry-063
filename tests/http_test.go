package tests

import (
	"net/http/httptest"
	"testing"
	"example.com/cry063/offlinepack/internal/application"
	"example.com/cry063/offlinepack/internal/repository"
	httpapi "example.com/cry063/offlinepack/internal/transport/http"
)

func TestHealthEndpointReturnsReady(t *testing.T) {
	app:=application.New(repository.NewMemoryStore())
	r:=httpapi.Routes(app,nil)
	req:=httptest.NewRequest("GET","/healthz",nil)
	res:=httptest.NewRecorder();r.ServeHTTP(res,req)
	if res.Code!=200 {t.Fatalf("status=%d",res.Code)}
}
