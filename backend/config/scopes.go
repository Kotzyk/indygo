package config

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// EnabledESIScopes is the app registration allowlist for EVE SSO scopes.
//
// Keep this in sync with the scopes enabled in the EVE developer portal.
var EnabledESIScopes = []string{
	"publicData",
	"esi-skills.read_skills.v1",
	"esi-skills.read_skillqueue.v1",
	"esi-wallet.read_character_wallet.v1",
	"esi-search.search_structures.v1",
	"esi-characters.read_contacts.v1",
	"esi-universe.read_structures.v1",
	"esi-corporations.read_corporation_membership.v1",
	"esi-assets.read_assets.v1",
	"esi-characters.write_contacts.v1",
	"esi-markets.structure_markets.v1",
	"esi-corporations.read_structures.v1",
	"esi-characters.read_loyalty.v1",
	"esi-characters.read_chat_channels.v1",
	"esi-characters.read_medals.v1",
	"esi-characters.read_standings.v1",
	"esi-characters.read_agents_research.v1",
	"esi-industry.read_character_jobs.v1",
	"esi-markets.read_character_orders.v1",
	"esi-characters.read_blueprints.v1",
	"esi-characters.read_corporation_roles.v1",
	"esi-characters.read_fatigue.v1",
	"esi-corporations.track_members.v1",
	"esi-characters.read_notifications.v1",
	"esi-corporations.read_divisions.v1",
	"esi-corporations.read_contacts.v1",
	"esi-assets.read_corporation_assets.v1",
	"esi-corporations.read_titles.v1",
	"esi-corporations.read_blueprints.v1",
	"esi-corporations.read_standings.v1",
	"esi-corporations.read_starbases.v1",
	"esi-industry.read_corporation_jobs.v1",
	"esi-markets.read_corporation_orders.v1",
	"esi-corporations.read_container_logs.v1",
	"esi-industry.read_character_mining.v1",
	"esi-industry.read_corporation_mining.v1",
	"esi-corporations.read_facilities.v1",
	"esi-corporations.read_medals.v1",
	"esi-characters.read_titles.v1",
	"esi-alliances.read_contacts.v1",
	"esi-characters.read_fw_stats.v1",
	"esi-corporations.read_fw_stats.v1",
	"esi-corporations.read_projects.v1",
	"esi-corporations.read_freelance_jobs.v1",
	"esi-characters.read_freelance_jobs.v1",
}

var defaultESIScopes = []string{
	"publicData",
	"esi-skills.read_skills.v1",
	"esi-skills.read_skillqueue.v1",
	"esi-assets.read_assets.v1",
	"esi-wallet.read_character_wallet.v1",
	"esi-industry.read_character_jobs.v1",
	"esi-markets.read_character_orders.v1",
	"esi-characters.read_blueprints.v1",
}

func resolveESIScopes(raw string) ([]string, error) {
	scopes, err := parseScopes(raw)
	if err != nil {
		return nil, err
	}
	if len(scopes) == 0 {
		return append([]string(nil), defaultESIScopes...), nil
	}

	allowed := make(map[string]struct{}, len(EnabledESIScopes))
	for _, scope := range EnabledESIScopes {
		allowed[scope] = struct{}{}
	}

	var invalid []string
	for _, scope := range scopes {
		if _, ok := allowed[scope]; !ok {
			invalid = append(invalid, scope)
		}
	}
	if len(invalid) > 0 {
		sort.Strings(invalid)
		return nil, fmt.Errorf("EVE_ESI_SCOPES contains unsupported scopes: %s", strings.Join(invalid, ", "))
	}

	return scopes, nil
}

func parseScopes(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}

	var parsed []string
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			return nil, fmt.Errorf("parse EVE_ESI_SCOPES JSON array: %w", err)
		}
	} else {
		replacer := strings.NewReplacer(",", " ", "\n", " ", "\t", " ")
		parsed = strings.Fields(replacer.Replace(raw))
	}

	out := make([]string, 0, len(parsed))
	seen := make(map[string]struct{}, len(parsed))
	for _, scope := range parsed {
		scope = strings.TrimSpace(scope)
		scope = strings.Trim(scope, `"'`)
		if scope == "" {
			continue
		}
		if _, ok := seen[scope]; ok {
			continue
		}
		seen[scope] = struct{}{}
		out = append(out, scope)
	}

	return out, nil
}
