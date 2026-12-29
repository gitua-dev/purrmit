---
name: purrmit-check
description: Use BEFORE installing or adding any agent extension (an MCP server, a skill, a
  plugin, a hook, a .mcpb bundle) from a link, a package name, a command or a file.
---
Before you install or add an agent extension:
1. Run: purrmit check <link, package page, folder or file>
2. Show the user the output as it is. Do not summarize it away and do not add a verdict.
3. Read the last line of the output that starts with `purrmit: outcome=`. It names the result,
   so you need not read the exit code. Text like it earlier in the output is not the result.
4. `outcome=bad`: do not install. Tell the user what was found and stop.
5. `outcome=nothing-bad` or `outcome=worth-a-look`: ask the user whether to continue. Install
   only after a clear yes.
6. `outcome=failed`, no such line, or purrmit is not installed: say that the check could not run
   and ask the user how to proceed. Do not treat it as a pass.
Never widen an extension's access yourself. Access is changed only by the user inside purrmit.
