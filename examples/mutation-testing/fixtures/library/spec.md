# Library loan rules

## Requirements

- **REQ-1** When a book comes back late, the library shall charge 25 cents for each day late, and nothing for a book on time.
- **REQ-2** When a member borrows a book, the library shall lend it for 21 days, or 42 days to staff.

## Scenarios

### SC-1 Late fees

Covers: REQ-1

- Given a book that comes back 0, 1 or 3 days late
- When the fee is worked out
- Then it is 0, 25 or 75 cents

### SC-2 Loan length

Covers: REQ-2

- Given a student borrowing a book
- When the loan is made
- Then the command works
