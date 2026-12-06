package connectionauth

import (
	"strings"

	"golang.org/x/oauth2"
)

const (
	SlackMCPName      = "slack-mcp"
	SlackMCPResource  = "https://mcp.slack.com/mcp"
	slackMCPIssuer    = "https://mcp.slack.com"
	slackMCPAuthorize = "https://slack.com/oauth/v2_user/authorize"
	slackMCPToken     = "https://slack.com/api/oauth.v2.user.access"
)

// SlackMCPProvider uses Slack's user token exchange. It never creates a bot
// installation or asks for the person's Slack identity to become their login.
func SlackMCPProvider() Provider {
	return Provider{
		Name: SlackMCPName, Resource: SlackMCPResource, Issuer: slackMCPIssuer,
		AuthorizationURL: slackMCPAuthorize, TokenURL: slackMCPToken,
		Scopes: []string{"search:read.public", "channels:history", "channels:read", "chat:write"},
	}
}

func slackMCP(p Provider) bool {
	return p.Name == SlackMCPName && p.Resource == SlackMCPResource && p.Issuer == slackMCPIssuer &&
		p.AuthorizationURL == slackMCPAuthorize && p.TokenURL == slackMCPToken
}

// Slack authenticates the confidential client at its fixed token endpoint and
// returns the user and workspace for this code in the token response.
func slackMCPSubject(token *oauth2.Token) (string, bool) {
	ok, _ := token.Extra("ok").(bool)
	user, _ := token.Extra("user_id").(string)
	team, _ := token.Extra("team").(map[string]any)
	id, _ := team["id"].(string)
	if !ok || !nativeID.MatchString(user) || !nativeID.MatchString(id) || !strings.HasPrefix(id, "T") ||
		!strings.HasPrefix(user, "U") && !strings.HasPrefix(user, "W") {
		return "", false
	}
	return id + "/" + user, true
}
