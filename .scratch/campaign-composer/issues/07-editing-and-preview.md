# 07: Editing and preview

**What to build:** The marketer edits the texts, can turn a channel off, and sees before approval how the message will look for real recipients.

**Blocked by:** 05 (Content generation)

**Status:** ready-for-agent

- [ ] Every save creates a new version; a save based on an old version is rejected and a refresh is requested
- [ ] The preview is shown with 3 real recipients, including the one who gets the longest message
- [ ] Length is measured after the variables are filled with the real values of all recipients; exceeding a limit for even one person gives a blocking error
- [ ] The character count counts Turkish letters as one character
- [ ] A percentage or amount typed by hand that is not in the brief only produces a warning
- [ ] The segment cannot be edited; the screen points to changing the brief and producing a new campaign
- [ ] The text is shown as plain text; HTML does not run
