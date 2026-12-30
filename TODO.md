# To do

Roughly in order within each group.

The API group starts with agreeing on it, because most of the rest depends on that.

## Editor

- [x] Undo and redo: `u`, `ctrl+r`
- [x] Delete key deletes the character under the cursor
- [x] Syntax highlighting, automatic indentation, brackets, and `Shift+Tab`
- [x] Suggest names already in the code, and keywords, while typing
- [x] `w` and `b` stop at punctuation, plus `e` for end of word
- [x] More commands: `d` `c` `y` with a motion, `cc` `C` `D` `s` `r` `J` `X` `I` `^` `>>` `<<`
- [x] `ctrl+w` in insert mode deletes the previous word
- [ ] `i` on the selected editor goes straight to insert mode, skipping `Enter`

## API and accounts

- [ ] Agree on the API's requests and responses
- [ ] Download problems from the API and keep them locally
- [ ] Log in
- [ ] Sync submitted code between machines
- [ ] Submit solutions, keeping the draft when offline
- [ ] Run code against the test cases

## Small fixes

- [x] Move `clicode.log` into `~/.clicode/`
- [x] Problem 110's description repeats itself dozens of times
- [ ] Recover or discard crashed work one problem at a time
- [x] Reopen a problem with the cursor and scroll position where they were
