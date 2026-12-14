# Envstack writes each service's config file for the instance

Many services read their connection details from a committed config file, such as `config/local.yaml`. A service's `config:` block names that file, how the service finds it (an env var, a flag, or running from a folder of its own) and the keys to set. Envstack writes the instance's own copy with those keys set to the addresses of the parts it started, keeps the file's comments and key order, and never changes the committed file. This plan runs `envstack` through Proofstack's cli steps against a console and a worker that read YAML config files, with a cache that runs real or as a stub and a platforms API that is only ever a mock.

## Requirements

- **REQ-1** The envstack CLI shall take each service's config file, how the service finds it (an env var, a flag or its own folder) and the keys to set from its config block.
- **REQ-2** When a service with a config block starts, the envstack CLI shall write the instance's own copy of its config file with the keys set, and leave the committed file unchanged.
- **REQ-3** The envstack CLI shall keep the committed file's comments, key order and quoting in the copy it writes.
- **REQ-4** When a set key points at a part, the envstack CLI shall give it that part's address in the mode the part runs in, and when the part is a set stub, keep the committed value and add the stub's keys.
- **REQ-5** When a service runs from its own folder, the envstack CLI shall copy its config folder there and start the service from there.
- **REQ-6** When I run envstack config show with a service's name, the envstack CLI shall print the file it wrote, and with --diff what changed from the committed file.
- **REQ-7** If a set key isn't in the committed file, then the envstack CLI shall warn in plan and up, naming the key and the file.
- **REQ-8** If a config file isn't YAML, then the envstack CLI shall exit 2 naming the formats it writes.

## Scenarios

### SC-1 The console gets its own config file and the committed one stays

Covers: REQ-1, REQ-2, REQ-3, REQ-4, REQ-6

- When I run envstack up --json with the console-only profile as instance cfgdemo
- Then it exits 0 with the cache stubbed, the platforms mock healthy and the console healthy
- When I ask the console for the config it read
- Then it reads the instance's file, with its cache off, the cache address it was committed with and the platforms mock's address
- When I run envstack config show console --diff --json
- Then it names the file it wrote, which keeps the committed comments, and the diff shows the platforms address replaced
- When I read the committed config file
- Then it still has its own address, cache and platforms values and no Envstack header

### SC-2 The full profile gives the real cache and runs the worker from its own folder

Covers: REQ-4, REQ-5

- When I run envstack up --json with the full profile on instance cfgdemo
- Then it exits 0 with the cache real and the console and worker healthy
- When I ask the console and the worker for the config they read
- Then both reach the real cache, and the worker read the copy in its own folder
- When I run envstack down for instance cfgdemo
- Then it exits 0

### SC-3 A renamed key warns and a file that isn't YAML is refused

Covers: REQ-6, REQ-7, REQ-8

- When I run envstack plan with a stack file whose console sets a key its file doesn't have
- Then it exits 0 with a warning naming the key and the file
- When I run envstack plan with a stack file whose console config is JSON
- Then it exits 2 naming the formats Envstack writes
- When I run envstack config show console for an instance that never started
- Then it exits 2 and says to run envstack up
