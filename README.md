# CLICode

A retro terminal app for solving competitive programming problems with Vim keys: read the problem, write the code and edit the test cases without leaving the terminal.

```
 CLICODE › Pair With a Total   Easy                             Python ● UNSAVED

┌─[ PROBLEM ]─ TESTS ─ SUBMISSIONS ────┐╔═ EDITOR ═════════════════════════════╗
│ You have a gift card worth total, and│║  1 def find_pair(prices: list[int], …║
│ you want to use up all of it by      │║  2     seen = {}                     ║
│ buying exactly two items.            │║  3     for i, price in enumerate(pri…║
│                                      │║ ~                                    ║
└───────────────────────────────── 0% ─┘╚═══════════════════════════════ 3:18 ═╝
  INSERT    esc NORMAL MODE                                  AUTOSAVED 14:03:22
```

CLICode works entirely offline, with a small set of built-in problems. It can also get problems from a [CLICode server](#problems-from-a-server). It does not run code or submit it yet; see [Planned](#planned).

## Features

- **Problem, tests and code together.** The description, test cases and submissions are tabs beside the editor. Under 80 columns, one pane shows at a time.
- **Vim-style editor** with line numbers, system clipboard support and sideways scrolling for long lines.
- **Syntax highlighting** that follows the theme, for Python, C++, Java, Go and most other languages.
- **Typing help:** automatic indentation, closing brackets and quotes, and the matching bracket highlighted.
- **Word completion** from your own code, or from keywords and the standard library too, as you type or on `ctrl+n`.
- **Any supported language**, whether or not the problem has starter code for it. Each language keeps its own code.
- **Searchable problem list** by number, title, difficulty, platform or tag.
- **Autosave every 10 seconds.** Unsaved code and test case edits come back when you reopen the problem.
- **Crash recovery.** After an unexpected exit, CLICode asks whether to recover or discard unsaved work.
- **Three themes:** Amber CRT, Green phosphor and DOS blue.

## Installation

**macOS and Linux**, with [Homebrew](https://brew.sh):

```bash
brew install --cask aashish1502/tap/clicode
```

**Debian and Ubuntu**, with apt:

```bash
sudo mkdir -p /etc/apt/keyrings
sudo curl -fsSL https://aashish1502.github.io/CLICode/clicode.gpg -o /etc/apt/keyrings/clicode.gpg
echo "deb [signed-by=/etc/apt/keyrings/clicode.gpg] https://aashish1502.github.io/CLICode stable main" | sudo tee /etc/apt/sources.list.d/clicode.list
sudo apt update && sudo apt install clicode
```

**Windows:** download the `.zip` from the [latest release](https://github.com/aashish1502/CLICode/releases/latest), extract it and run `clicode.exe`.

Then start it with `clicode`.

### From source

You need Go 1.25 or newer, and a terminal with true colour for the themes to look right.

```bash
git clone https://github.com/aashish1502/CLICode.git
cd CLICode
go build -o clicode .
./clicode
```

During development, use `go run .` and `go test ./...`.

Every pull request is tested on macOS, Linux and Windows. [RELEASING.md](RELEASING.md) covers how a version is published.

## Keys

The bar along the bottom always shows the main keys for where you are.

**`ctrl+q` quits from anywhere.** `ctrl+c` goes back one screen, or leaves insert mode. With text selected, it copies.

**The mouse wheel** scrolls the problem list, or the pane under the pointer. The editor scrolls once you have entered it.

**Drag to copy.** On a problem, dragging selects text in one pane only, and letting go copies it. Code is copied without line numbers. For the terminal's own selection, which runs across both panes, hold `Fn` in macOS Terminal, `Option` in iTerm2 and VS Code, or `Shift` in most others.

### Menu and settings

| Key | Action |
|-----|--------|
| `j` / `k` | Move. In Settings › Theme, this changes the theme straight away |
| `Enter` | Select |
| `Esc` | Back. From the menu, quits |

### Problem list

| Key | Action |
|-----|--------|
| `j` / `k` | Move |
| `ctrl+d` / `ctrl+u` | Move half a page |
| `g` / `G` | First / last problem |
| `/` | Search. `Enter` keeps the results, `Esc` clears them |
| `Enter` | Open |
| `R` | Check the server for new and changed problems, if one is set |
| `q` | Back |

### Problem, Tests and Submissions tabs

| Key | Action |
|-----|--------|
| `Tab` / `Shift+Tab` | Next / previous tab |
| `t` | Switch between Problem and Tests |
| `j` / `k` | Scroll, or select a test case |
| `ctrl+d` / `ctrl+u` | Scroll half a page |
| `i` / `Enter` | Edit the selected test case |
| `r` | Reset the selected test case |
| `Esc` | Back to the Problem tab |
| `l` / `ctrl+w` | Select the editor. Then `Enter` starts editing, and `h` or `ctrl+w` goes back |
| `R` | Download the problem again, when it is missing or out of date |
| `ctrl+l` | Choose a language |
| `m` | Menu |
| `q` | Back |

While editing a test case, `Tab` switches between Input and Expected, and `Esc` finishes.

### Editor

| Key | Action |
|-----|--------|
| `i` `I` `a` `A` `o` `O` | Enter insert mode |
| `Esc` | Back to normal mode |
| `h` `j` `k` `l`, `w` `b` `e`, `0` `^` `$`, `gg` `G` | Move |
| `ctrl+d` / `ctrl+u` | Move half a page |
| `x` / `X` | Delete the character under / before the cursor |
| `r` + character | Replace the character under the cursor |
| `dd` / `yy` / `cc` | Cut / copy / rewrite a line |
| `d` `y` `c` + `w` `e` `b` `0` `^` `$` | Cut / copy / rewrite part of a line, such as `dw` or `c$` |
| `D` / `C` / `s` | Cut to the end of the line / rewrite to the end / rewrite a character |
| `J` | Join the next line onto this one |
| `>>` / `<<` | Move the line right / left |
| `p` / `P` | Paste after / before |
| `u` / `ctrl+r` | Undo / redo. One insert, or one paste, is one step |
| `Tab` / `Shift+Tab` | In insert mode: add four spaces / move the line left. `Backspace` takes back a whole tab |
| `t` | Go to the Tests tab |
| `ctrl+w` | Go to the left pane |
| `ctrl+l` | Choose a language |
| `m` | Menu |

In insert mode, `ctrl+w` deletes the word before the cursor. While suggestions are showing, `Tab` accepts one and `ctrl+n` / `ctrl+p` choose another; `ctrl+n` also asks for them. `Enter` is always a new line.

Cut, copy and paste use the system clipboard when there is one. `c`, `s` and `x` leave it alone, so you can replace a word and still paste what you copied. Your terminal's own paste works in both modes.

| Command | Action |
|---------|--------|
| `:w` | Save |
| `:wq` / `:x` | Save, and go back if it worked |
| `:e!` | Discard changes since the last save. `u` brings them back |
| `:q` | Menu. Unsaved code is kept as a draft |

## Saving and drafts

`:w` saves your solution. Autosave stores a separate draft and never changes what you last saved, so `● UNSAVED` means the editor differs from your last `:w`.

A problem reopens where you left it: same language, cursor and scroll position.

Drafts are also stored when you leave a problem or quit. If they cannot be stored, CLICode warns you before quitting. A crash can lose up to the last 10 seconds of typing.

## Files

Everything is kept in `~/.clicode/`:

| File | Contents |
|------|----------|
| `clicode.db` | SQLite database: problems, solutions, drafts, cursor positions and progress |
| `config.json` | Settings |
| `clicode.log` | Errors |
| `art/current.txt` | Optional. Your own art for the splash screen |

If the database cannot be opened, CLICode still runs from its built-in problems, but nothing is saved.

### config.json

```json
{
  "defaultLanguage": "python",
  "theme": "amber",
  "completion": "",
  "completionWords": "",
  "languages": ["python", "cpp", "java", "go"]
}
```

- `theme` is `amber`, `green` or `dos`. You can also change it in Settings › Theme.
- `completion` is `key` to suggest words only on `ctrl+n`, or `off`. Left empty, suggestions appear as you type.
- `completionWords` is `all` to include keywords and the standard library. Left empty, only names from your code are suggested. You can also change both in Settings › Completion.
- `languages` is what the language picker offers. Leave it out for the four above.
- `apiUrl` is the address of a server to get problems from. Left out, CLICode never uses the network.
- `authToken` also appears in this file. It is not used yet.

## Problems from a server

There is no public server yet. To use one you run yourself, add its address to `config.json`:

```json
"apiUrl": "http://localhost:8080"
```

- **The list** covers every problem on the server. CLICode asks for changes when it starts, when you press `R`, and when you open the list after 15 minutes.
- **A problem is downloaded when you open it.** The last 5 stay on your computer, along with any that have unsaved work.
- **Your code always stays,** including for problems that were changed, withdrawn or dropped to save space.
- **Without a connection,** built-in and kept problems still open, marked `OUT OF DATE` if the server had something newer. A problem you have open never changes until you reopen it or press `R`.

## Project structure

```
main.go
data/                  Built-in problems and splash art, embedded in the binary
internal/
├── api/               Talks to the server
├── catalog/           The only data source the screens see: database, server, or built-in problems
├── config/            config.json
├── design/            Themes, and every colour in the app
├── editor/            The Vim-style editor, with highlighting, completion, indentation and brackets
├── languages/         Supported languages
├── layout/            The frame every screen is drawn in
├── loader/            Reads the built-in problems
├── models/            Shared data types
├── screens/           Every screen, and the router that moves between them
└── store/             SQLite database and its migrations
```

Three rules keep this manageable:

- **Screens do not touch the database or the network.** They send a message, and the router does the work.
- **Editing stays in the editor.** Vim and language features live in `internal/editor`, which ignores every key until it is entered.
- **Migrations are append-only.** Never edit a file in `internal/store/migrations` that has been released; add the next number instead.

## Planned

- [x] Problems from a server
- [ ] Login, with submitted code synced between machines
- [ ] Running code against the test cases
- [ ] Submitting solutions

## Built with

[Bubble Tea](https://github.com/charmbracelet/bubbletea), [Bubbles](https://github.com/charmbracelet/bubbles) and [Lip Gloss](https://github.com/charmbracelet/lipgloss) for the interface, and [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) for storage, which needs no C compiler. [Chroma](https://github.com/alecthomas/chroma) reads the code for highlighting.

Inspired by terminal-first tools like `lazygit` and `k9s`.

## License

[MIT](LICENSE)
