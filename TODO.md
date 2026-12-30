# To do

Roughly in order within each group.

**Suggested first:** moving the log file. After that, agreeing on the API, because most of that group depends on it.

## Editor

Items marked † already exist on the local branch `worktree-vim-polish`. Port them by hand: the branch predates the current editor and conflicts with it.

- [x] Undo and redo: `u`, `ctrl+r`
- [x] Delete key deletes the character under the cursor
- [x] Syntax highlighting, automatic indentation, brackets, and `Shift+Tab`
- [ ] Suggest names already in the code, and keywords, while typing
- [ ] `w` and `b` stop at punctuation, plus `e` for end of word †
- [ ] More commands: `dw` `cw` `cc` `C` `D` `s` `r` `J` `X` `I` `^` †
  - The problem screen uses `t`, `m` and `:` itself, so it must let the editor finish `r` first
- [ ] `ctrl+w` in insert mode deletes the previous word †
- [ ] `i` on the selected editor goes straight to insert mode, skipping `Enter`

## API and accounts

- [ ] Agree on the API's requests and responses
- [ ] Download problems from the API and keep them locally
- [ ] Log in
- [ ] Sync submitted code between machines
- [ ] Submit solutions, keeping the draft when offline
- [ ] Run code against the test cases

## Small fixes

- [ ] Move `clicode.log` into `~/.clicode/`
- [ ] Problem 110's description repeats itself dozens of times
- [ ] Recover or discard crashed work one problem at a time
- [ ] Reopen a problem with the cursor and scroll position where they were
