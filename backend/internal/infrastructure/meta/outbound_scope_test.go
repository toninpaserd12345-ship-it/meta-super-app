package meta

import (
	"github.com/meta-super-app/backend/internal/domain"
	"testing"
)

func TestOutboundPageWorkspace(t *testing.T) {
	page := func(id, token string, connected bool) graphPage {
		return graphPage{MetaPage: domain.MetaPage{ID: id, Connected: connected}, AccessToken: token}
	}
	g := &GraphConnector{sessions: map[string]*graphSession{
		"shopA": {Pages: map[string]graphPage{"p": page("p", "fixture-a", true)}},
		"shopB": {Pages: map[string]graphPage{"p": page("p", "fixture-b", true), "q": page("q", "fixture-c", false)}},
	}}
	p, ok := g.findOutboundPage("shopA", "p")
	if !ok || p.AccessToken != "fixture-a" {
		t.Fatal("wrong tenant channel")
	}
	p, ok = g.findOutboundPage("shopB", "p")
	if !ok || p.AccessToken != "fixture-b" {
		t.Fatal("wrong second tenant")
	}
	if _, ok = g.findOutboundPage("shopC", "p"); ok {
		t.Fatal("foreign channel accepted")
	}
	if _, ok = g.findOutboundPage("shopB", "q"); ok {
		t.Fatal("disconnected channel accepted")
	}
}
