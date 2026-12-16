from agents import Agent, function_tool


@function_tool
def lookup_order(order_id: str) -> str:
    return "shipped"


support_agent = Agent(
    name="support_agent",
    instructions="Answer questions about orders.",
    tools=[lookup_order],
)
