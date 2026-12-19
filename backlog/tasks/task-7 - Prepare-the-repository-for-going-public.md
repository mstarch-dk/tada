---
id: TASK-7
title: Prepare the repository for going public
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T09:48:00Z'
updated_date: '2026-12-19T09:57:00Z'
labels: []
dependencies: []
references:
  - >-
    docs/adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md
priority: medium
type: chore
ordinal: 36000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner is considering making tada public. A scan on 2026-12-19 of the files, all branches and pull requests, and the CI logs found no real secrets. It did find small private details in documents, a copied file without its licence, and no policy for security reports. Going public cannot be reliably undone, so this is settled first. The owner makes the switch.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Current documents do not mention the SSH key file, the home directory, or facts about the owner's private repositories
- [x] #2 Third-party material in the repository is listed with its source, copyright and licence
- [x] #3 SECURITY.md says how to report a vulnerability and which known findings are intended
- [x] #4 README says which licence applies, or that none has been chosen
- [x] #5 The secret scan passes for every branch and pull request on GitHub
- [x] #6 After the switch: branch protection, secret scanning with push protection, private vulnerability reporting, and approval of CI runs from outside contributors are on
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Remove private details from current documents. History keeps them; rewriting it is not worth it for details this small.
2. Add THIRD_PARTY_NOTICES.md, SECURITY.md and a licence section in the README. Choose no licence: that is the owner's decision, and U1 in ADR-0004 is open.
3. Run the checks and the secret scan.
4. The owner switches the visibility. Then do criterion 6 and correct the documents that call tada private (ADR-0016, README, ci.yml).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-19: criteria 1 to 5 are done. The scan covered all 27 refs on GitHub, including pull requests, and the working files: no leaks. make test generate-check lint helm-lint passes.

Earlier versions in the git history still contain the removed details, and so do the old pull requests. Deleting merged branches does not change that, because GitHub keeps the commits of every pull request.

Left for the owner: the visibility itself, a licence, U1 of ADR-0004, and whether to tell the Optio project about the isolation finding in docs/research/optio.md. A public repository does not need the GitHub Pro plan that ADR-0016 chose for branch rules. Criterion 6 can only be done after the switch.

2026-12-19: the owner merged the preparation and made the repository public. Read back from the API after the change: secret scanning and push protection on, with 0 alerts; private vulnerability reporting on; CI runs of all external contributors need approval; a ruleset on main with the settings of ADR-0016, and the owner as the only exception. No refusal was tried, because the only account is the owner's, which may bypass every rule.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada is public. Private details are gone from the current documents, third-party files are credited, and SECURITY.md says how to report a vulnerability. GitHub scans for secrets and blocks pushes that contain them, and protects main with the ruleset of ADR-0016. The documents no longer call tada private.

Open, outside this task: .github/CODEOWNERS from the list of protected paths, a licence, U1 of ADR-0004, and whether to tell the Optio project about the isolation finding.
<!-- SECTION:FINAL_SUMMARY:END -->
