# Prints "session: <id>", "tool: <name>" as each tool starts, then the final answer.
if .type == "system" and .subtype == "init" then "session: \(.session_id)"
elif .type == "assistant" then .message.content[] | select(.type == "tool_use") | "tool: \(.name)"
elif .type == "result" then .result // empty
else empty end
