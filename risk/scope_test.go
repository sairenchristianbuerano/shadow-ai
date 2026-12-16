package risk

import "testing"

func TestPrivilegedScope(t *testing.T) {
	yes := []string{
		"Mail.ReadWrite", "Files.ReadWrite.All", "Sites.FullControl.All", "Directory.AccessAsUser.All",
		"user_impersonation", "Mail.Send", "application:Mail.ReadWrite",
		"https://graph.microsoft.com/Mail.ReadWrite",
		"api://00000000-0000-0000-0000-000000000000/access_as_user",
		"chat:write", "files:write", "admin", "channels:manage", "admin.users:read",
		"okta.users.manage", "write:jira-work", "delete_repo",
		"https://www.googleapis.com/auth/drive",
		"https://www.googleapis.com/auth/cloud-platform",
		"https://www.googleapis.com/auth/gmail.modify",
		"https://mail.google.com/",
		"https://www.googleapis.com/auth/admin.directory.user.readonly",
		"repo", "public_repo", "repo:status", "workflow", "gist", "user", "api", "sudo",
		"Group.Create", "https://www.googleapis.com/auth/calendar.events",
		"https://www.googleapis.com/auth/gmail.compose",
		"https://www.googleapis.com/auth/gmail.insert",
		"https://www.googleapis.com/auth/gmail.labels",
		"https://www.googleapis.com/auth/gmail.settings.basic",
		"https://www.googleapis.com/auth/youtube.upload",
	}
	no := []string{
		"", "Mail.Read", "Files.Read.All", "Sites.Read.All", "User.Read", "Calendars.Read",
		"00000003-0000-0ff1-ce00-000000000000/AllSites.Read", "application:Mail.Read",
		"rsc:ChannelMessage.Read.Group", "channels:history", "users:read", "files:read",
		"mcp.read", "tickets.read", "openid", "email", "offline_access",
		"https://www.googleapis.com/auth/drive.readonly",
		"https://www.googleapis.com/auth/drive.file",
		"https://www.googleapis.com/auth/userinfo.email",
		"https://www.googleapis.com/auth/gmail.readonly",
		"https://www.googleapis.com/auth/cloud-platform.read-only",
		"https://graph.microsoft.com/.default",
		"read:user", "read:org", "read_api", "User.ReadBasic.All",
		"https://www.googleapis.com/auth/calendar.events.readonly",
		"https://www.googleapis.com/auth/calendar.events.freebusy",
		"https://www.googleapis.com/auth/",
	}
	for _, s := range yes {
		if !PrivilegedScope(s) {
			t.Errorf("%q should be privileged", s)
		}
	}
	for _, s := range no {
		if PrivilegedScope(s) {
			t.Errorf("%q should not be privileged", s)
		}
	}
}

func TestReadScope(t *testing.T) {
	yes := []string{
		"Mail.Read", "User.ReadBasic.All", "read:org", "channels:history", "files:read",
		"mcp.read", "openid", "email", "profile", "offline_access",
		"00000003-0000-0ff1-ce00-000000000000/AllSites.Read", "rsc:ChannelMessage.Read.Group",
		"https://www.googleapis.com/auth/drive.readonly",
		"https://www.googleapis.com/auth/userinfo.email",
		"https://www.googleapis.com/auth/cloud-platform.read-only",
		"https://www.googleapis.com/auth/calendar.events.freebusy",
	}
	// Privileged scopes, and scopes this build does not know, are not read
	// scopes.
	no := []string{
		"", "repo", "files:write", "Mail.ReadWrite", "notifications",
		"https://www.googleapis.com/auth/drive",
		"https://www.googleapis.com/auth/drive.file",
		"https://www.googleapis.com/auth/drive.appdata",
		"https://www.googleapis.com/auth/gmail.metadata",
		"https://www.googleapis.com/auth/admin.directory.user.readonly",
		"https://graph.microsoft.com/.default",
	}
	for _, s := range yes {
		if !ReadScope(s) {
			t.Errorf("%q should be a read scope", s)
		}
	}
	for _, s := range no {
		if ReadScope(s) {
			t.Errorf("%q should not be a read scope", s)
		}
	}
}
