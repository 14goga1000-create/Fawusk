package main

import "testing"

func TestCLIPasswordEnvFallback(t *testing.T) {
	t.Setenv("FAWUSK_PASSWORD", "env-secret")
	set, pw := cliPasswordValue(map[string]string{}, map[string]bool{})
	if !set || pw != "env-secret" {
		t.Fatalf("env password not used: set=%v pw=%q", set, pw)
	}
	set, pw = cliPasswordValue(map[string]string{"password": "flag-secret"}, map[string]bool{"password": true})
	if !set || pw != "flag-secret" {
		t.Fatalf("flag must override env: set=%v pw=%q", set, pw)
	}
	set, pw = cliPasswordValue(map[string]string{"password": ""}, map[string]bool{"password": true})
	if !set || pw != "" {
		t.Fatalf("empty flag must stay visible for usage error: set=%v pw=%q", set, pw)
	}
	t.Setenv("FAWUSK_PASSWORD", "")
	set, pw = cliPasswordValue(map[string]string{}, map[string]bool{})
	if set || pw != "" {
		t.Fatalf("empty env must be ignored: set=%v pw=%q", set, pw)
	}
}
