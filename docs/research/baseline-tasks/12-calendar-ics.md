# Export the calendar as an .ics file

Add `--ics` to `uv run radar calendar`. It writes the items of the calendar to a file that Outlook and Google Calendar can import.

1. The file goes into the exports folder, and the command prints its path.
2. `[NAME...]`, `--tag` and `--days` select the items as they do without `--ics`.
3. Every item is an event for the whole day, with the share or portfolio in its title and the reasons in its description. An earnings date that is a range covers the whole range.
4. The same item keeps the same identifier (UID) in every export, so that a second import updates it.
5. The file follows RFC 5545, including line ends, the folding of long lines and escaped characters. Use no new dependency.
6. The command warns that the file contains what you hold, and that a calendar may copy it to a cloud service. Nothing is written without `--ics`.
