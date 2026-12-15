package copilotstudiotest

// The sample tenant: two environments, one whose Dataverse the connector may
// read and one it may not, so every path of the connector runs. Rows follow
// Microsoft's documented samples: the inventory row is the shape of the agent
// inventory page's example (the Customer Support Agent with its Excel connector
// operation), and the YAML is the shape of Microsoft's skills-for-copilot-studio
// templates.
const (
	SampleTenant       = "4b2a7c1e-5d3f-4a6b-9c8d-0e1f2a3b4c5d"
	SampleClientID     = "00001111-aaaa-2222-bbbb-3333cccc4444"
	SampleClientSecret = "fake-client-secret-for-tests-only"
	SampleRefreshToken = "refresh-0"
	// SampleDefaultEnvironment is read through the inventory and Dataverse.
	SampleDefaultEnvironment = "Default-4b2a7c1e-5d3f-4a6b-9c8d-0e1f2a3b4c5d"
	// SampleProductionEnvironment is read through the inventory only.
	SampleProductionEnvironment = "a0a0a0a0-bbbb-cccc-dddd-e1e1e1e1e1e1"

	// SampleHRHelper is read through both: the inventory in the default
	// environment, and Dataverse with its tools and knowledge.
	SampleHRHelper        = "5f3c9a1e-7b2d-4e8f-9a6c-1d2e3f4a5b6c"
	SampleCustomerSupport = "8c1b2a3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"
	SampleExpenseDraft    = "2b4d6f80-1a3c-4e5f-8a9b-0c1d2e3f4a5b"
	SampleClassicFAQ      = "0e1f2a3b-4c5d-4e6f-8a7b-9c0d1e2f3a4b"
)

// Sample is the sample tenant.
func Sample() Fixture {
	return Fixture{
		Tenant:       SampleTenant,
		ClientID:     SampleClientID,
		ClientSecret: SampleClientSecret,
		RefreshToken: SampleRefreshToken,
		Agents: []map[string]any{
			{
				"name": "inv-" + SampleCustomerSupport, "type": "microsoft.copilotstudio/agents",
				"tenantId": SampleTenant, "location": "unitedstates",
				"properties": map[string]any{
					"displayName": "Customer Support Agent", "createdIn": "Copilot Studio", "harness": "Standard",
					"name": SampleCustomerSupport, "botId": SampleCustomerSupport, "schemaName": "cr5e3_customerSupport",
					"environmentId": SampleProductionEnvironment, "createdAt": "2026-06-01T08:00:00Z",
					"lastPublishedAt": "2026-10-20T09:12:00Z", "orchestration": "Generative", "model": "gpt-4o",
					"powerPlatformConnectors": []any{
						map[string]any{"connectorId": "shared_excelonlinebusiness", "operations": []any{
							map[string]any{"operationId": "RunScriptProd", "usedAs": "Tool", "isEnabled": true, "requiresEndUserConsent": false, "whenCanBeUsed": "ViaDirectReferenceOnly", "connectionProvider": "Maker"},
						}},
						map[string]any{"connectorId": "shared_office365", "operations": []any{
							map[string]any{"operationId": "SendEmailV2", "usedAs": "Tool", "isEnabled": true, "connectionProvider": "User"},
							map[string]any{"operationId": "FlagEmail", "usedAs": "Tool", "isEnabled": false, "connectionProvider": "User"},
						}},
					},
					"capabilitiesCounts":             map[string]any{"distinctPowerPlatformConnectors": 2, "distinctPowerPlatformConnectorsOperations": 3},
					"isWebSearchEnabledForKnowledge": true,
				},
			},
			{
				"name": "inv-" + SampleHRHelper, "type": "microsoft.copilotstudio/agents",
				"tenantId": SampleTenant, "location": "unitedstates",
				"properties": map[string]any{
					"displayName": "HR helper", "createdIn": "Copilot Studio", "harness": "Standard",
					"name": SampleHRHelper, "schemaName": "cr5e3_hrHelper",
					"environmentId": SampleDefaultEnvironment, "createdAt": "2026-07-14T10:00:00Z",
					"lastPublishedAt": "2026-11-02T16:40:00Z", "orchestration": "Generative", "model": "gpt-4.1",
					"powerPlatformConnectors": []any{
						map[string]any{"connectorId": "shared_office365", "operations": []any{
							map[string]any{"operationId": "SendEmailV2", "usedAs": "Tool", "isEnabled": true, "connectionProvider": "User"},
						}},
					},
				},
			},
		},
		Environments: map[string]Environment{
			SampleDefaultEnvironment: {
				Bots: []map[string]any{
					{"botid": SampleHRHelper, "name": "HR helper", "schemaname": "cr5e3_hrHelper", "publishedon": "2026-11-02T16:40:00Z"},
					// A draft the inventory cannot see until it is published.
					{"botid": SampleExpenseDraft, "name": "Expense agent", "schemaname": "cr5e3_expenseAgent"},
					// A classic chatbot (Power Virtual Agents), which the inventory leaves out.
					{"botid": SampleClassicFAQ, "name": "Benefits FAQ (classic)", "schemaname": "cr5e3_benefitsFaq", "publishedon": "2024-03-01T12:00:00Z"},
				},
				Components: []map[string]any{
					{"botcomponentid": "c0000001-0000-4000-8000-000000000001", "_parentbotid_value": SampleHRHelper, "componenttype": 15,
						"name": "HR helper", "schemaname": "cr5e3_hrHelper.gpt.default", "content": agentYAML},
					{"botcomponentid": "c0000001-0000-4000-8000-000000000002", "_parentbotid_value": SampleHRHelper, "componenttype": 9,
						"name": "Send an email (V2)", "schemaname": "cr5e3_hrHelper.action.SendEmail", "content": connectorToolYAML},
					{"botcomponentid": "c0000001-0000-4000-8000-000000000003", "_parentbotid_value": SampleHRHelper, "componenttype": 9,
						"name": "GitHub", "schemaname": "cr5e3_hrHelper.action.GitHubMCP", "content": mcpToolYAML},
					{"botcomponentid": "c0000001-0000-4000-8000-000000000004", "_parentbotid_value": SampleHRHelper, "componenttype": 16,
						"name": "HR policies", "schemaname": "cr5e3_hrHelper.knowledge.HRPolicies", "content": sharePointYAML},
					{"botcomponentid": "c0000001-0000-4000-8000-000000000005", "_parentbotid_value": SampleHRHelper, "componenttype": 16,
						"name": "Benefits site", "schemaname": "cr5e3_hrHelper.knowledge.Benefits", "content": publicSiteYAML},
					{"botcomponentid": "c0000001-0000-4000-8000-000000000006", "_parentbotid_value": SampleHRHelper, "componenttype": 14,
						"name": "Handbook.pdf", "schemaname": "cr5e3_hrHelper.file.Handbook"},
					{"botcomponentid": "c0000001-0000-4000-8000-000000000007", "_parentbotid_value": SampleHRHelper, "componenttype": 9,
						"name": "Greeting", "schemaname": "cr5e3_hrHelper.topic.Greeting", "content": topicYAML},
					{"botcomponentid": "c0000001-0000-4000-8000-000000000008", "_parentbotid_value": SampleExpenseDraft, "componenttype": 9,
						"name": "Submit expense", "schemaname": "cr5e3_expenseAgent.action.Submit", "content": flowToolYAML},
					{"botcomponentid": "c0000001-0000-4000-8000-000000000009", "_parentbotid_value": SampleHRHelper, "componenttype": 9,
						"name": "Broken", "schemaname": "cr5e3_hrHelper.action.Broken", "content": "kind: [not, yaml"},
				},
				ConnectionReferences: []map[string]any{
					{"connectionreferencelogicalname": "cr5e3_sharedoffice365_abc12", "connectorid": "/providers/Microsoft.PowerApps/apis/shared_office365"},
					{"connectionreferencelogicalname": "cr5e3_githubmcp_d4e5", "connectorid": "/providers/Microsoft.PowerApps/apis/shared_github-mcp"},
				},
			},
		},
	}
}

const agentYAML = `mcs.metadata:
  componentName: HR helper
kind: GptComponentMetadata
displayName: HR helper
instructions: |
  You answer questions about HR policies and benefits.
  Send a summary by email when the person asks for one.
aISettings:
  model:
    modelNameHint: GPT5Chat
`

const connectorToolYAML = `kind: TaskDialog
inputs:
  - kind: AutomaticTaskInput
    propertyName: To
    description: Who receives the email
    entity: StringPrebuiltEntity
  - kind: AutomaticTaskInput
    propertyName: Subject
    description: The subject line
    entity: StringPrebuiltEntity
  - kind: AutomaticTaskInput
    propertyName: Body
    description: The message
    entity: StringPrebuiltEntity
modelDisplayName: Send an email (V2)
modelDescription: Sends an email from the signed-in person's mailbox.
outputs:
  - propertyName: Response
action:
  kind: InvokeConnectorTaskAction
  connectionReference: cr5e3_sharedoffice365_abc12
  connectionProperties:
    mode: Invoker
  operationId: SendEmailV2
outputMode: All
`

const mcpToolYAML = `kind: TaskDialog
modelDisplayName: GitHub
modelDescription: Reads issues and pull requests in the company's repositories.
action:
  kind: InvokeExternalAgentTaskAction
  connectionReference: cr5e3_githubmcp_d4e5
  connectionProperties:
    mode: Invoker
  operationDetails:
    kind: ModelContextProtocolMetadata
    operationId: mcp_GitHub
`

const flowToolYAML = `kind: TaskDialog
modelDisplayName: Submit expense
modelDescription: Files an expense report through the finance flow.
action:
  kind: InvokeFlowTaskAction
  flowId: 7a1b2c3d-0000-4000-8000-0000000000f1
`

const sharePointYAML = `kind: KnowledgeSourceConfiguration
source:
  kind: SharePointSearchSource
  site: https://acme.sharepoint.com/sites/HR/Shared%20Documents/Policies
`

const publicSiteYAML = `kind: KnowledgeSourceConfiguration
source:
  kind: PublicSiteSearchSource
  site: https://benefits.acme.corp.test/guide
`

const topicYAML = `kind: AdaptiveDialog
beginDialog:
  kind: OnConversationStart
  id: main
  actions:
    - kind: SendActivity
      id: sendMessage_M0LuhV
      activity:
        text:
          - Hello, I'm {System.Bot.Name}. How can I help?
`
