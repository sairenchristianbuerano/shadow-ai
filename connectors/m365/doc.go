// Package m365 reads a Microsoft 365 tenant for personal agents, past what the
// Entra connector's delegated grants hold: the application permissions an admin
// consented to for an agent app, which let it read data with no person signed
// in, and the resource-specific consents Teams owners gave it on a team. This
// connector only reads, and its app registration needs only read permissions
// of Microsoft Graph.
//
// It reads, from Microsoft Graph v1.0:
//
//   - GET /servicePrincipals: the apps in the tenant, to find the known
//     agents' (Application.Read.All);
//   - GET /servicePrincipals/{id}/appRoleAssignments: an agent app's
//     application permissions, named from its API's appRoles
//     (Application.Read.All);
//   - GET /teams and GET /teams/{id}/permissionGrants: resource-specific
//     consents on each team (Team.ReadBasic.All and
//     TeamsAppInstallation.ReadForTeam.All).
//
// None of these is a person's: an agent app's permissions belong to the tenant,
// so each is recorded on platform:entra:<appId>, the same record the Entra
// connector gives an admin's consent for everyone.
//
// It shares the Entra connector's token, address and refusal helpers and its
// Spec. A read Graph refuses is a gap in the output and the pass goes on.
package m365
