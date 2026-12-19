# Prints "session: <id>", "tool: <name>" as each tool starts, then the final answer.
if .event == "init" then "session: \(.conversation_id)"
elif .event == "step_update" and .step_update.step_type == "tool" and .step_update.state == "ACTIVE" then "tool: \(.step_update.tool_name)"
elif .event == "result" then .result.response // empty | rtrimstr("\n")
else empty end
