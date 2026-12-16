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
