# Job runner

Some intro text that says the runner shall be fast, outside any list.

## Requirements

1. **JOB-1** The runner shall record every job it starts.
2. **JOB-2** While the queue is paused, the runner shall not start jobs.
3. **JOB-3** Where audit mode is on, the runner shall write each job's input
   to the audit log.
4. The runner should retry failed jobs.

```text
- **NOT-1** This is in a code block and shall be ignored.
```

## Scenarios

### JS-1 Paused queue

Covers: JOB-2

- Given the queue is paused
- When a job arrives
- Then it waits
- But it stays in the queue
