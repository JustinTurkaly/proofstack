# Envstack runs instances of one stack side by side

Each instance of a stack has its own Compose project, logs and state, but a compose file or stack file that fixes a host port lets only one instance run. With `up --ports auto`, Envstack gives every part a free port instead, writes the override that clears the compose file's fixed ports, and asks for the same ports again on the next up while they're free. `--instance auto` names the instance after the git worktree, a lock stops two commands changing one instance at once, and `status` lists every instance. This plan runs `envstack` through Proofstack's cli steps against a Redis whose compose file fixes port 16379 and a service that fixes port 18090.

## Requirements

- **REQ-1** When I run envstack up with --ports auto, the envstack CLI shall give each part a free host port in place of the one its compose file or stack file fixes, so two instances of one stack run side by side.
- **REQ-2** When I pass --instance auto, the envstack CLI shall name the instance after the git worktree that holds the stack file.
- **REQ-3** When an instance started with --ports auto is started again, the envstack CLI shall use the same ports while they are free.
- **REQ-4** If another envstack command is changing the instance, then the envstack CLI shall exit 2 naming that command and its process.
- **REQ-5** When I run envstack status, the envstack CLI shall list every instance of the stack file and whether it is up.
- **REQ-6** When I run envstack down on one instance, the envstack CLI shall leave the other instances running.

## Scenarios

### SC-1 Two instances of a stack with fixed ports run side by side

Covers: REQ-1, REQ-5

- When I run envstack up --ports auto for instance a
- Then it exits 0 healthy, with the cache and the pinger on 127.0.0.1
- When I run envstack up --ports auto for instance b
- Then it exits 0 healthy too, while instance a still runs
- When I read instance b's compose override
- Then it replaces the cache's fixed port with one Compose picks on 127.0.0.1
- When I run envstack status --json for instance a
- Then it lists instances a and b, both up with free ports
- When I ask each instance's pinger whether its Redis answers
- Then both say ok, each with its own Redis

### SC-2 The lock, starting again and taking one instance down

Covers: REQ-3, REQ-4, REQ-6

- When I run envstack down on instance b while envstack up is still changing it
- Then it exits 2 naming the up command and its process
- When I start instance b again with --ports auto
- Then its parts come back on the same addresses
- When I run envstack down for instance a
- Then it exits 0
- When I run envstack health for instance b
- Then it exits 0 healthy
- When I run envstack down for instance b
- Then it exits 0

### SC-3 Instance names

Covers: REQ-2

- When I run envstack status --instance auto --json
- Then it names the instance after the checkout's folder
- When I run envstack status with an instance name that has capitals
- Then it exits 2 saying the name isn't usable
