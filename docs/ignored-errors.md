# Ignored errors

Each line names a file, a function in it, and why an error dropped there can be passed over. A new one is handled, logged or passed on, or gets its line here.

```text
src/cli/cli.go           refuse        No stream is left to report a failed write on.
src/run/pipe_edge.go     piped.start   The filter may have ended already, and the status of one that was killed says nothing.
src/run/signals_edge.go  abandon       The signal decides the status.
src/run/signals_edge.go  startPassing  It may have ended already.
```
