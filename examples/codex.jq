# Prints "session: <id>", "tool: <name>" as each command starts, then the final answer once the turn completes.
# Codex marks a message it writes along the way with the phase commentary, and some versions send no phase, so the last unmarked message is the answer.
# Holding that message takes state across events, so jq runs with -n and reads the stream through inputs.
foreach inputs as $event (null;
  if $event.type == "item.completed" and $event.item.type == "agent_message" and $event.item.phase != "commentary"
  then $event.item.text else . end;
  if $event.type == "thread.started" then "session: \($event.thread_id)"
  elif $event.type == "item.started" and $event.item.type == "command_execution" then "tool: shell"
  elif $event.type == "turn.completed" then . // empty
  else empty end)
