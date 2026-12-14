# Envstack runs parts real, as mocks or as stubs

A part of a stack can run real, as a mock or as a stub, and the stack file says which of those each part supports. A mock is a WireMock that Envstack starts from a folder of mappings and gives an address. A stub stands in for something the test should not use: `set` starts nothing and gives the services that need it config keys instead, and `serve: tcp` or `serve: http` runs a listener that records anything a caller sends. This plan runs `envstack` through Proofstack's cli steps against a small api whose platforms API is only ever a mock, whose billing service runs as a mock, whose audit service and cache run as stubs.

## Requirements

- **REQ-1** The envstack CLI shall take the modes each part supports from the stack file: real, mock with a WireMock folder, and stub with keys to set or a listener to serve.
- **REQ-2** When a part runs as a mock, the envstack CLI shall start WireMock from its folder with Compose and give the part an address.
- **REQ-3** When a part runs as a set stub, the envstack CLI shall start nothing for it and add its keys to the config of the services that need it.
- **REQ-4** When a part runs as a stub that serves tcp or http, the envstack CLI shall run a listener on its address that records what callers send.
- **REQ-5** If a caller sends data to a stub, then the envstack CLI shall warn in the report, naming the stub and the caller.
- **REQ-6** When up or health reports, the envstack CLI shall list each part's mode, and count mocks and stubs as ready once they answer.
- **REQ-7** If a profile or requires block asks for a mode a part doesn't support, then the envstack CLI shall exit 2 naming the part and the modes it supports.

## Scenarios

### SC-1 Mocks and stubs stand in for the api's neighbours

Covers: REQ-1, REQ-2, REQ-3, REQ-4, REQ-6

- When I run envstack up --json with the api-only profile as instance modes
- Then it exits 0 with the cache stubbed, the platforms and billing mocks healthy with addresses, the audit stub listening on tcp, the api real and healthy, and its surface passed
- When I ask the api for its status
- Then it says platforms and billing answered and its cache is off, the key the cache stub set

### SC-2 A stub that gets data is named in the report

Covers: REQ-4, REQ-5

- When I have the api send an audit event and run envstack health --json
- Then it exits 0 with a warning that names the audit stub and the api as the caller
- When I run envstack down for instance modes
- Then it exits 0

### SC-3 A mode a part doesn't have is refused

Covers: REQ-1, REQ-7

- When I run envstack plan with a requires block that asks for audit as a mock
- Then it exits 2 naming audit and the modes it supports
- When I run envstack up with the same requires block
- Then it exits 2 and starts nothing
