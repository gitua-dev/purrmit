### Count before you mutate

The mutating form does not report how many Executions it matched until the job is
already running. Run the query through `count` first and put that number in front
of the user:

```bash
temporal workflow count --query 'ExecutionStatus="Running" AND WorkflowType="<YourType>"'
```

Use the byte-identical query string in both commands — a predicate dropped between
the `count` and the `terminate` silently widens the blast radius. A filter with no
narrowing term beyond `ExecutionStatus="Running"` matches every open Execution in
the Namespace.

### Running an approved batch

```bash
temporal workflow terminate \
    --query 'ExecutionStatus="Running" AND WorkflowType="<YourType>"' \
    --reason "<why>" \
    --rps <n> \        # throttle the batch; only valid with --query
    --yes              # proceed without the interactive prompt
```

Without `--yes` the command prompts `Start batch against approximately N
workflow(s)? y/N`. That prompt needs a terminal: with no terminal attached it
reads EOF, reports `user denied confirmation`, exits non-zero, and touches
nothing. So `--yes` is how an already-approved batch actually runs — and it is
also what suppresses the `N`, which is why the `count` above is not optional.
Get the user's approval on the scope, then run it with `--yes`; do not discover
the flag by retrying a command that failed the prompt.
