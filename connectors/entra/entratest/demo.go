package entratest

import "time"

// The demo tenant's names and ids. They are example values.
const (
	DemoTenant       = "corp.test"
	DemoClientID     = "6b5a0f3e-9c1d-4e0a-8a52-0d3f4c2b9e11"
	DemoClaudeAppID  = "08ad6f98-a4f8-4635-bb8d-f1a3044760f0"
	DemoChatGPTAppID = "4f1d2c3b-5a6e-4d7c-9b8a-1e2f3a4b5c6d"
	// DemoOrganizationID is what the stand-in's organization read answers.
	DemoOrganizationID = "d4000000-0000-4000-8000-000000000001"
	// DemoGraphMailReadRole is the demo's id for Microsoft Graph's Mail.Read
	// app role.
	DemoGraphMailReadRole = "810c84a8-4a9e-49e6-bf7d-12d183f40d01"
	// DemoTeamClaude is the team Claude's client was consented to on, and
	// DemoTeamEmpty a team with no consents.
	DemoTeamClaude = "c3000000-0000-4000-8000-000000000001"
	DemoTeamEmpty  = "c3000000-0000-4000-8000-000000000002"

	demoGraphAppID       = "00000003-0000-0000-c000-000000000000"
	demoSharePointAppID  = "00000003-0000-0ff1-ce00-000000000000"
	demoGraphExplorerApp = "de8bc8b5-d9f9-48b1-a8ad-b748da725064"
)

// Demo is the demo tenant: Claude's Microsoft 365 client granted Files and
// Sites by one person, a ChatGPT app an admin consented to for everyone and that
// people sign in to, and Graph Explorer, which is no agent. For the Microsoft
// 365 connector, ChatGPT's app holds Mail.Read for the tenant and Claude's client
// was consented to on one team. secret is the client secret the token endpoint
// accepts, and now anchors the sign-in log.
func Demo(secret string, now time.Time) *Fake {
	at := func(ago time.Duration) string { return now.Add(-ago).UTC().Format(time.RFC3339) }
	sp := func(id, appID, name, publisher string) map[string]any {
		return map[string]any{"id": id, "appId": appID, "displayName": name, "verifiedPublisher": map[string]any{"displayName": publisher}}
	}
	graph := sp("a1000000-0000-4000-8000-000000000003", demoGraphAppID, "Microsoft Graph", "Microsoft")
	graph["appRoles"] = []any{
		map[string]any{"id": DemoGraphMailReadRole, "value": "Mail.Read"},
		map[string]any{"id": "df021288-bdef-4463-88db-98f22de89214", "value": "User.Read.All"},
	}
	return &Fake{
		TenantID:     DemoTenant,
		ClientID:     DemoClientID,
		ClientSecret: secret,
		ServicePrincipals: map[string]map[string]any{
			"a1000000-0000-4000-8000-000000000001": sp("a1000000-0000-4000-8000-000000000001", DemoClaudeAppID, "M365 MCP Client for Claude", ""),
			"a1000000-0000-4000-8000-000000000002": sp("a1000000-0000-4000-8000-000000000002", DemoChatGPTAppID, "ChatGPT", "OpenAI"),
			"a1000000-0000-4000-8000-000000000003": graph,
			"a1000000-0000-4000-8000-000000000004": sp("a1000000-0000-4000-8000-000000000004", demoSharePointAppID, "Office 365 SharePoint Online", "Microsoft"),
			"a1000000-0000-4000-8000-000000000005": sp("a1000000-0000-4000-8000-000000000005", demoGraphExplorerApp, "Graph Explorer", "Microsoft"),
		},
		Users: map[string]map[string]any{
			"b2000000-0000-4000-8000-000000000001": {"userPrincipalName": "dana@corp.test", "mail": "dana@corp.test"},
			"b2000000-0000-4000-8000-000000000002": {"userPrincipalName": "Lee@Corp.test", "mail": "lee@corp.test"},
		},
		Grants: []map[string]any{
			{"id": "g1", "clientId": "a1000000-0000-4000-8000-000000000001", "consentType": "Principal", "principalId": "b2000000-0000-4000-8000-000000000001",
				"resourceId": "a1000000-0000-4000-8000-000000000003", "scope": "Files.Read.All Sites.Read.All User.Read"},
			{"id": "g2", "clientId": "a1000000-0000-4000-8000-000000000001", "consentType": "Principal", "principalId": "b2000000-0000-4000-8000-000000000001",
				"resourceId": "a1000000-0000-4000-8000-000000000004", "scope": "AllSites.Read"},
			{"id": "g3", "clientId": "a1000000-0000-4000-8000-000000000002", "consentType": "AllPrincipals", "principalId": nil,
				"resourceId": "a1000000-0000-4000-8000-000000000003", "scope": "Mail.Read Calendars.Read"},
			{"id": "g4", "clientId": "a1000000-0000-4000-8000-000000000005", "consentType": "Principal", "principalId": "b2000000-0000-4000-8000-000000000002",
				"resourceId": "a1000000-0000-4000-8000-000000000003", "scope": "User.Read"},
		},
		AppRoleAssignments: map[string][]map[string]any{
			"a1000000-0000-4000-8000-000000000002": {{"id": "r1", "appRoleId": DemoGraphMailReadRole, "resourceId": "a1000000-0000-4000-8000-000000000003",
				"resourceDisplayName": "Microsoft Graph", "principalType": "ServicePrincipal"}},
			"a1000000-0000-4000-8000-000000000005": {{"id": "r2", "appRoleId": "df021288-bdef-4463-88db-98f22de89214", "resourceId": "a1000000-0000-4000-8000-000000000003"}},
		},
		TeamGrants: map[string][]map[string]any{
			DemoTeamClaude: {{"id": "p1", "clientAppId": DemoClaudeAppID, "clientId": "a1000000-0000-4000-8000-000000000001",
				"resourceAppId": demoGraphAppID, "permissionType": "Application", "permission": "ChannelMessage.Read.Group"}},
			DemoTeamEmpty: {},
		},
		SignIns: []map[string]any{
			{"id": "s1", "createdDateTime": at(30 * time.Hour), "userPrincipalName": "lee@corp.test", "appId": DemoChatGPTAppID, "appDisplayName": "ChatGPT",
				"resourceDisplayName": "Microsoft Graph", "isInteractive": true, "status": map[string]any{"errorCode": 0}},
			{"id": "s2", "createdDateTime": at(3 * time.Hour), "userPrincipalName": "lee@corp.test", "appId": DemoChatGPTAppID, "appDisplayName": "ChatGPT",
				"resourceDisplayName": "Microsoft Graph", "isInteractive": true, "status": map[string]any{"errorCode": 0}},
			{"id": "s3", "createdDateTime": at(4 * time.Hour), "userPrincipalName": "kim@corp.test", "appId": DemoChatGPTAppID, "appDisplayName": "ChatGPT",
				"resourceDisplayName": "Microsoft Graph", "isInteractive": true, "status": map[string]any{"errorCode": 50126, "failureReason": "Invalid username or password."}},
			{"id": "s4", "createdDateTime": at(5 * time.Hour), "userPrincipalName": "dana@corp.test", "appId": demoGraphExplorerApp, "appDisplayName": "Graph Explorer",
				"resourceDisplayName": "Microsoft Graph", "isInteractive": true, "status": map[string]any{"errorCode": 0}},
		},
	}
}
