package main

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/ent/account"
	"github.com/Wei-Shaw/sub2api/ent/apikey"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func TestIssuerLoadsEntityDefaults(t *testing.T) {
	if apikey.DefaultCreatedAt == nil || account.DefaultCreatedAt == nil {
		t.Fatal("issuer needs Ent runtime hooks for newly created credentials")
	}
}

func TestSupplierURLs(t *testing.T) {
	for _, p := range []string{"deepseek", "gemini", "anthropic", "grok", "typesafe", "openai"} {
		creds, err := credentials(p, "fake")
		if err != nil {
			t.Fatal(err)
		}
		a := service.Account{Platform: p, Type: service.AccountTypeAPIKey, Credentials: creds}
		var endpoints []string
		switch p {
		case "deepseek":
			for _, name := range []string{"chat_completions", "responses", "anthropic"} {
				endpoints = append(endpoints, a.GetCNProtocolBaseURL(name))
			}
		case "openai":
			endpoints = []string{a.GetOpenAIBaseURL()}
		case "grok":
			endpoints = []string{a.GetGrokBaseURL()}
		case "typesafe":
			endpoints = []string{a.GetTypeSafeBaseURL()}
		case "gemini":
			endpoints = []string{a.GetGeminiBaseURL("wrong")}
		default:
			endpoints = []string{a.GetBaseURL()}
		}
		for _, url := range endpoints {
			if url != baseURL {
				t.Fatalf("%s endpoint %s", p, url)
			}
		}
	}
	if _, err := credentials("unknown", "fake"); err == nil {
		t.Fatal("unsupported provider")
	}
}
