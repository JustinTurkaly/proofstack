# Evidence records the environment a run used

When Envstack brings up the environment for a plan, the run keeps a record of it: the stack and instance, each part and how it ran, the containers' images, the services' commit, the data and the health at the start. The evidence page sums it up, and says when a part's health changed during the run. This plan runs a tiny notes plan on the notes example stack, on two datasets and once with the database stopped mid-run.

## Requirements

- **REQ-1** When Envstack brought up a run's environment, the proofstack CLI shall record in the Run IR the stack name, the instance, every part with its mode and the plan or profile that chose it, the containers' image digests, the services' git commit, and the health report at the start.
- **REQ-2** When a dataset was loaded, the proofstack CLI shall record its name, its seed and a hash of the stack's factories and datasets.
- **REQ-3** The evidence page shall show a short summary of the environment, with the full health report one click away.
- **REQ-4** If a part's health changes during the run, then the evidence page shall say which part changed and when.

## Scenarios

### SC-1 The Run IR records what the scenarios ran against

Covers: REQ-1

- When a plan that requires the notes stack runs on dataset two
- Then its Run IR names the stack, the instance, each part with its mode, the database's image and digest, the commit and a healthy start
- And the health report holds no password

### SC-2 The same plan on another dataset records a different dataset

Covers: REQ-2

- When the same plan runs on dataset five
- Then the Run IR says five was loaded, with its seed and the data files' hash
- And beside the first run only the dataset differs: the hash and the images are the same

### SC-3 The evidence page sums up the environment, with the full report one click away

Covers: REQ-3

- When I open the evidence page for dataset five
- Then it says what it ran against, the dataset and seed, each part's mode, and has the full health report folded away

### SC-4 A part that goes down during the run shows on the page

Covers: REQ-4

- When a plan stops the database during its run
- Then the Run IR lists the database's change from healthy, with when it was seen
- And the evidence page says the database went from healthy to down, and when
