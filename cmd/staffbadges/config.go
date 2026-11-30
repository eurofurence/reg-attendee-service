package main

import (
	"errors"
	"fmt"
	"gopkg.in/yaml.v2"
	"log"
	"os"
	"strings"
)

type Config struct {
	Token          string `yaml:"keycloak_token"`  // bearer token with permission to read groups/members via the keycloak admin api
	KeycloakUrl    string `yaml:"keycloak_url"`    // keycloak base url with no trailing /
	KeycloakRealm  string `yaml:"keycloak_realm"`  // keycloak realm name
	Jwt            string `yaml:"jwt"`             // can take from admin auth in regsys
	Auth           string `yaml:"auth"`            // can take from admin auth in regsys
	RegsysUrl      string `yaml:"regsys_url"`      // base url including context including /attsrv, no trailing /
	StaffGroup     string `yaml:"staff_group"`     // keycloak group name or full path, e.g. /staff
	DirectorsGroup string `yaml:"directors_group"` // keycloak group name or full path, e.g. /directors
}

func (c *Config) validate() error {
	if c.Token == "" {
		return errors.New("keycloak token empty")
	}
	if !strings.HasPrefix(c.KeycloakUrl, "https://") || strings.HasSuffix(c.KeycloakUrl, "/") {
		return errors.New("invalid keycloak url")
	}
	if c.KeycloakRealm == "" {
		return errors.New("keycloak realm missing")
	}
	if jwtParts := strings.Split(c.Jwt, "."); len(jwtParts) != 3 {
		return errors.New("invalid jwt cookie, must contain full jwt with all 3 parts")
	}
	if c.Auth == "" {
		return errors.New("invalid auth cookie")
	}
	if !strings.HasPrefix(c.RegsysUrl, "http") || strings.HasSuffix(c.RegsysUrl, "/") {
		return errors.New("invalid regsys base url")
	}
	if c.StaffGroup == "" {
		return errors.New("staff group missing")
	}
	if c.DirectorsGroup == "" {
		return errors.New("directors group missing")
	}
	return nil
}

func loadValidatedConfig() (Config, error) {
	log.Println("reading configuration")

	result := Config{}

	yamlFile, err := os.ReadFile("cmd/staffbadges/config.yaml")
	if err != nil {
		return result, fmt.Errorf("failed to load config.yaml: %s", err.Error())
	}

	if err := yaml.UnmarshalStrict(yamlFile, &result); err != nil {
		return result, fmt.Errorf("failed to parse config.yaml: %s", err.Error())
	}

	if err := result.validate(); err != nil {
		return result, fmt.Errorf("failed to validate configuration: %s", err.Error())
	}

	log.Println("successfully read and validated configuration")
	return result, nil
}
