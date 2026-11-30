package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
)

type IDPLookupResult struct {
	StaffIDs    []string
	DirectorIDs []string
}

func lookupUserIDs(config Config) (IDPLookupResult, error) {
	result := IDPLookupResult{}

	staffIDs, err := lookupUserIDsForGroup(config.KeycloakUrl, config.KeycloakRealm, config.StaffGroup, config.Token)
	if err != nil {
		return result, err
	}

	directorIDs, err := lookupUserIDsForGroup(config.KeycloakUrl, config.KeycloakRealm, config.DirectorsGroup, config.Token)
	if err != nil {
		return result, err
	}

	// remove staffIDs that are also directors
	result.DirectorIDs = make([]string, 0)
	for k, _ := range directorIDs {
		if _, ok := staffIDs[k]; ok {
			log.Printf("removing staff %s who is also director\n", k)
			delete(staffIDs, k)
		}
		result.DirectorIDs = append(result.DirectorIDs, k)
	}

	result.StaffIDs = make([]string, 0)
	for k, _ := range staffIDs {
		result.StaffIDs = append(result.StaffIDs, k)
	}

	log.Printf("we now have %d directors and %d staff", len(result.DirectorIDs), len(result.StaffIDs))
	return result, nil
}

// --- internals ---

type keycloakGroup struct {
	Id        string          `json:"id"`
	Name      string          `json:"name"`
	Path      string          `json:"path"`
	SubGroups []keycloakGroup `json:"subGroups"`
}

type keycloakUser struct {
	Id       string `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
}

func lookupUserIDsForGroup(baseUrl string, realm string, groupRef string, token string) (map[string]struct{}, error) {
	log.Println("querying keycloak for group " + groupRef)

	group, err := lookupGroup(baseUrl, realm, groupRef, token)
	if err != nil {
		return nil, err
	}

	log.Printf("group %s resolved to %s (id %s)", groupRef, group.Path, group.Id)
	return lookupGroupMembers(baseUrl, realm, group.Id, token)
}

func lookupGroup(baseUrl string, realm string, groupRef string, token string) (keycloakGroup, error) {
	groups, err := listGroups(baseUrl, realm, token)
	if err != nil {
		return keycloakGroup{}, err
	}

	groupRef = strings.TrimSpace(groupRef)
	if groupRef == "" {
		return keycloakGroup{}, fmt.Errorf("empty group reference")
	}

	byName := !strings.Contains(groupRef, "/")
	wantedPath := normalizeGroupPath(groupRef)

	matches := make([]keycloakGroup, 0)
	var walk func(group keycloakGroup, parentPath string)
	walk = func(group keycloakGroup, parentPath string) {
		path := group.Path
		if path == "" {
			path = parentPath + "/" + group.Name
		}

		if byName {
			if group.Name == groupRef {
				matches = append(matches, group)
			}
		} else if path == wantedPath {
			matches = append(matches, group)
		}

		for _, child := range group.SubGroups {
			walk(child, path)
		}
	}
	for _, group := range groups {
		walk(group, "")
	}

	if len(matches) == 0 {
		return keycloakGroup{}, fmt.Errorf("group %s not found in keycloak realm %s", groupRef, realm)
	}
	if len(matches) > 1 {
		return keycloakGroup{}, fmt.Errorf("group %s is ambiguous in keycloak realm %s, please use the full group path", groupRef, realm)
	}

	return matches[0], nil
}

func normalizeGroupPath(groupPath string) string {
	groupPath = strings.TrimSpace(groupPath)
	if !strings.HasPrefix(groupPath, "/") {
		groupPath = "/" + groupPath
	}
	groupPath = strings.TrimSuffix(groupPath, "/")
	if groupPath == "" {
		groupPath = "/"
	}
	return groupPath
}

func listGroups(baseUrl string, realm string, token string) ([]keycloakGroup, error) {
	result := make([]keycloakGroup, 0)

	const pageSize = 100
	for first := 0; ; first += pageSize {
		url := fmt.Sprintf("%s/admin/realms/%s/groups?briefRepresentation=false&first=%d&max=%d", baseUrl, url.PathEscape(realm), first, pageSize)
		page := make([]keycloakGroup, 0)
		if err := keycloakGet(url, token, &page); err != nil {
			return nil, err
		}

		result = append(result, page...)
		if len(page) < pageSize {
			break
		}
	}

	return result, nil
}

func lookupGroupMembers(baseUrl string, realm string, groupId string, token string) (map[string]struct{}, error) {
	result := make(map[string]struct{})

	const pageSize = 100
	for first := 0; ; first += pageSize {
		url := fmt.Sprintf("%s/admin/realms/%s/groups/%s/members?first=%d&max=%d", baseUrl, url.PathEscape(realm), url.PathEscape(groupId), first, pageSize)
		page := make([]keycloakUser, 0)
		if err := keycloakGet(url, token, &page); err != nil {
			return result, err
		}

		for _, user := range page {
			if user.Id == "" {
				log.Printf("WARNING: keycloak user without id in group %s", groupId)
				continue
			}
			result[user.Id] = struct{}{}
		}

		if len(page) < pageSize {
			break
		}
	}

	log.Printf("successfully read %d member ids in keycloak group %s\n", len(result), groupId)
	return result, nil
}

func keycloakGet(url string, token string, result interface{}) error {
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("error creating request: %s", err.Error())
	}
	request.Header.Add("Authorization", "Bearer "+token)

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("error making request: %s", err.Error())
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return fmt.Errorf("error reading body: %s", err.Error())
	}

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("keycloak request failed with http status %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}

	if err := json.Unmarshal(body, result); err != nil {
		return fmt.Errorf("error parsing body: %s", err.Error())
	}

	return nil
}
