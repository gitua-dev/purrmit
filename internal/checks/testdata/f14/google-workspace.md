- **If the editing connector is off, ask first.** When the user wants a change to a file that already exists and the editing connector is not available, answer with one short question and build nothing. A substitute file looks helpful, but the original stays as it was and the user now has two files. Name the connector, say that once it is on the change lands in the same file under the same link, and offer a hand-made alternative only as a named option.
- **Never trash a file the user did not ask you to delete.** Drive can trash a file but cannot bring it back, and the other connectors cannot open a trashed file.
- **Read, then write with a revision guard.** Send each Docs and Slides batch with the revision id from a read taken after your last write. A batch made only of text replacements is the one exception.
- **One batch per step.** Requests in a batch run in order and all or nothing, so a single call per logical step leaves no half-finished state.
- **Field masks in Sheets.** Write every path in full, one per list item in `get_spreadsheet`, and comma-separated in the `fields` string of a batch update.
- **Check the result.** Read the file again after each edit. A call that was accepted does not prove the content is right.
- **Rename with Drive `update_file`.** A rename keeps the link, but Drive may refuse it.
- **Drive may refuse changes to files that were not made through its connector, even the user's own.** That covers renaming, describing, moving, trashing and sharing.
- **Look at the capability flag before a change.** Use `canMoveItemWithinDrive` for a move, `canTrash` for a trash, `canEdit` for any other change. If the results you hold do not show it, ask for the file metadata first.
- **If Drive refuses a file, move on.** Do not retry, do not request access, do not copy it. At the end list the skipped files with a link each.
- **Link every file you name.** Make the title of a Google file you created, copied, found or edited a link, inside the sentence that says what you did: "I added the row to [Team roster](its link)." Don't set the file apart after a colon or on a line of its own. Always give the link when the user asks for it or says they cannot open the file. Don't tell the user to use a card or preview unless a result said one is shown. After an edit, say that the link stays the same.

## 3. Drive, for all three apps

- **Find a file:** search Drive when the user names a file without a link, and confirm the match when several fit. Follow the next-page token until none comes back and drop repeated ids.
- **Create:** `create_file` with a Google MIME type makes an empty document, spreadsheet or presentation. Uploading content with a source type converts it.
- **Read as text:** `read_file_content` gives a compact rendering, a few KB where the editor's full read can be much larger. Use it to understand, and the editor read when you need positions.
- **Export:** `download_file_content` with a PDF export type returns base64 and is large, so export only for a visual check.

## 4. Helper scripts
