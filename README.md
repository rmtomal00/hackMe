# hackMe

hackMe is a Go command-line penetration-testing agent. It sends prompts to a model through OpenRouter. The model can search the web, read pages, run local shell commands, and consult notes from previous sessions. Once a prompt is submitted, the agent can take multiple actions without asking for confirmation.

## Environment requirements

The CLI loads `.env` from the directory where you launch it. When running from the project root, create or edit `.env` beside `main.go`. If you already export `DEEPSEEK` in your shell, the CLI uses that value and the file is optional.

For the startup check below, this is the entire `.env` file you need:

```dotenv
DEEPSEEK=placeholder
ROOT_PASS=<YourLinuxSudoPass>
```

`DEEPSEEK` is the variable the code reads for its OpenRouter API key. If startup reports `DEEPSEEK_API_KEY is required`, check the spelling of `DEEPSEEK` and make sure its value is nonempty. The shell tool separately reads `ROOT_PASS` for sudo authentication. Leave it unset for the startup check. Git already ignores `.env`.

## Change the model or API base URL

Both settings are defined in Go source. Changes take effect on the next `go run` or after you rebuild the executable.

| Setting | Where to edit | Current value |
| --- | --- | --- |
| Model | Set `modelName` in [agent/agent.go](agent/agent.go) to a model ID supported by your provider. | `deepseek/deepseek-v4.1-flash-1214` |
| API base URL | Change the URL passed to `option.WithBaseURL` in [agent/llmConfig.go](agent/llmConfig.go). The client expects an OpenAI-compatible Chat Completions API. | `https://openrouter.ai/api/v1` |

The client sends the key stored in `DEEPSEEK` to the configured endpoint. If you switch providers, use a key issued for the new endpoint.

## Linux quick start

Open a Linux terminal in the project root (the directory containing `go.mod`). Use Go 1.27.5 or later. On the first run, Go downloads any missing dependencies.

```sh
go version
printf 'quit\n' | DEEPSEEK=placeholder go run .
```

You should see the `hackMe agent` banner and a `>` prompt, then return to your shell. This checks compilation, configuration loading, and interactive startup. The CLI checks for a nonempty `DEEPSEEK` value at startup, so the placeholder is sufficient. The queued `quit` exits before the first API request. This check needs neither a live credential nor a browser.

## Windows quick start

Install Go 1.27.5 or later and have Chrome or Edge available (Edge ships with Windows). In PowerShell, from the project root:

```powershell
go build -o hackMe.exe .
.\hackMe.exe
```

To build the Windows executable from Linux instead, run `GOOS=windows GOARCH=amd64 go build -o hackMe.exe .` and copy `hackMe.exe` to the Windows machine. Keep `.env` in the directory you launch it from. Only `DEEPSEEK` is needed; `ROOT_PASS` is not used on Windows.

Commands run in Windows PowerShell. If hackMe is not already elevated, an interactive session asks whether to restart as Administrator. Answer `y` and accept the UAC prompt, and it continues in a new Administrator window. Put `DEEPSEEK` in `.env` for this, because a variable set only in the current terminal does not reach the new window. Single-prompt mode does not ask, so start it from an Administrator terminal when you need admin rights.

## Runtime behavior

- **Entry point.** [main.go](main.go) implements interactive sessions and single-prompt mode. Interactive sessions retain conversation context until the process exits. Typing `exit` or `quit` at the prompt ends the session.
- **Tool execution.** [agent/agent.go](agent/agent.go) dispatches model-selected tools and sends their results back to the model. The current CLI has no read-only mode. On Linux, the shell tool attempts sudo authentication and then passes the selected command to `sh`. On Windows, it passes the command to PowerShell with the rights hackMe was started with.
- **Session history.** On the first submitted prompt, the CLI creates a timestamped text file in `history/` under the working directory. It stores prompts, replies, tool calls, and full tool output there. The notes reader can load logs from earlier runs, so treat the directory as sensitive.

## License

[MIT](LICENSE)
