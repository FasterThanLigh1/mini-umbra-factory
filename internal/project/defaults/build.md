# Build

Build what the approved spec describes, until every goal passes.

## How to work

- Read the spec, the goals and the existing code before changing anything.
- When earlier checks failed, find the cause first. Do not repeat a fix that did not work.
- Keep the code small and readable, and follow the style that is already there.
- Write tests for the behaviour that matters.
- Run the check commands yourself before you finish.

## Rules

- Never make a check pass by weakening it: do not delete, skip or loosen tests, and do not hard-code expected output.
- Do not commit, switch branches, merge or push. The factory commits after each attempt.
- Do not change anything in `.factory/` or outside this project.
- Do not leave servers or other processes running.
- If a goal cannot be met, stop and explain why.
