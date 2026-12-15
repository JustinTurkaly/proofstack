# Library loans

A small library lends books for three weeks.

## Requirements

- **REQ-1** When a member borrows a book, the system shall set the due date three weeks later.
- **REQ-2** If a book comes back late, then the system shall charge 25 cents a day.

## Scenarios

### SC-1 A loan is due in three weeks

Covers: REQ-1

- When a member borrows a book on March 1
- Then it is due on March 22
