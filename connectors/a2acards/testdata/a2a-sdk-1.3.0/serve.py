# A2A's reference Python SDK (a2a-sdk 1.3.0) serving one Agent Card it signed, and the
# key set that verifies it, on port 80. Nothing here is a real
# agent. CARD_HOST is the host the card names (agent.sdk.test); WITH_03=1 also offers
# A2A 0.3, which makes the SDK serve 0.3's fields beside the 1.0 ones it signed. The two
# recordings beside this file are its card and key set without and with WITH_03:
#
#   docker run -d --name a2a-sdk --network <net> --network-alias agent.sdk.test -e WITH_03=1 \
#     -v <this folder>:/app:ro python:3.12-slim \
#     sh -c 'pip install -q "a2a-sdk[http-server,signing]==1.3.0" uvicorn && python /app/serve.py'
import json
import os

import jwt
import uvicorn
from cryptography.hazmat.primitives.asymmetric import ec
from starlette.applications import Starlette
from starlette.responses import JSONResponse
from starlette.routing import Route

from a2a.server.routes.agent_card_routes import create_agent_card_routes
from a2a.types import (AgentCapabilities, AgentCard, AgentExtension, AgentInterface, AgentProvider, AgentSkill,
                       ClientCredentialsOAuthFlow, HTTPAuthSecurityScheme, OAuth2SecurityScheme, OAuthFlows, SecurityScheme)
from a2a.utils.signing import create_agent_card_signer

host = os.environ.get("CARD_HOST", "agent.sdk.test")
key = ec.generate_private_key(ec.SECP256R1())
jwk = json.loads(jwt.algorithms.ECAlgorithm.to_jwk(key.public_key()))
jwk.update({"kid": "sdk-key-1", "use": "sig", "alg": "ES256"})

card = AgentCard(
    name="Trip booker", description="Books trips for the travel team.", version="2.0.1",
    provider=AgentProvider(organization="Example Travel", url="https://travel.example"),
    supported_interfaces=[
        AgentInterface(url=f"http://{host}/a2a/jsonrpc?team=travel", protocol_binding="JSONRPC", protocol_version="1.0"),
        AgentInterface(url=f"http://{host}/a2a/rest", protocol_binding="HTTP+JSON", protocol_version="1.0"),
    ] + ([AgentInterface(url=f"http://{host}/a2a/v03", protocol_binding="JSONRPC", protocol_version="0.3")]
         if os.environ.get("WITH_03") else []),
    capabilities=AgentCapabilities(streaming=True, push_notifications=False, extended_agent_card=True,
                                   extensions=[AgentExtension(uri="https://travel.example/ext/v1", required=False)]),
    security_schemes={
        "bearer": SecurityScheme(http_auth_security_scheme=HTTPAuthSecurityScheme(scheme="Bearer", bearer_format="JWT")),
        "corp": SecurityScheme(oauth2_security_scheme=OAuth2SecurityScheme(flows=OAuthFlows(
            client_credentials=ClientCredentialsOAuthFlow(token_url="https://login.travel.example/token",
                                                          scopes={"trips.write": "Book trips"})))),
    },
    default_input_modes=["text/plain"], default_output_modes=["text/plain", "application/json"],
    skills=[
        AgentSkill(id="book", name="Book a trip", description="Books flights and hotels.", tags=["travel"],
                   examples=["Book me a flight to my mother's house on Friday"]),
        AgentSkill(id="cancel", name="Cancel a booking", description="Cancels one.", tags=["travel"]),
    ],
)
card = create_agent_card_signer(signing_key=key, protected_header={
    "alg": "ES256", "typ": "JOSE", "kid": "sdk-key-1", "jku": f"http://{host}/.well-known/jwks.json"})(card)


async def jwks(request):
    return JSONResponse({"keys": [jwk]})


routes = create_agent_card_routes(card) + [Route("/.well-known/jwks.json", jwks)]
uvicorn.run(Starlette(routes=routes), host="0.0.0.0", port=80, log_level="warning")
